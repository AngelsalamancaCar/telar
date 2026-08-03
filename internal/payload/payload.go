// Package payload is pure bookkeeping: it records, per document, how that
// document will be presented during extraction (native image/PDF vs.
// liteparse-extracted text).
//
// It deliberately stops at the manifest. Assembling actual API content
// blocks (base64-encoding the native ones) would only be needed for a live
// Anthropic call, and extraction is instead handed off to a human-run Claude
// Code session that reads the documents itself — see internal/extract. The
// manifest is kept because it makes a run's routing decisions auditable
// after the fact.
package payload

import (
	"encoding/json"
	"fmt"
	"log"
	"os"

	"telar/internal/config"
	"telar/internal/diagnose"
	"telar/internal/state"
)

type ManifestEntry struct {
	File      string `json:"file"`
	BlockType string `json:"block_type"`
}

func manifestPath(cfg config.PipelineConfig) string {
	return cfg.PayloadDir + "/manifest.json"
}

// Run assembles the payload manifest. It errors rather than producing an
// empty one: a package with no documents would send the extraction hand-off
// off to do nothing.
func Run(cfg config.PipelineConfig, st *state.Manager, diagnostico []diagnose.Entry, parsedTexts map[string]string) ([]ManifestEntry, error) {
	if st.IsDone("build_payload") {
		log.Println("[build_payload] already done, skipping.")
		return loadManifest(manifestPath(cfg))
	}

	var manifest []ManifestEntry
	for _, e := range diagnostico {
		switch e.Route {
		case "native_image":
			manifest = append(manifest, ManifestEntry{File: e.File, BlockType: "image"})
			log.Printf("[build_payload] %s → image block", e.File)
		case "native_pdf":
			manifest = append(manifest, ManifestEntry{File: e.File, BlockType: "pdf_native"})
			log.Printf("[build_payload] %s → native PDF block", e.File)
		case "liteparse":
			text := parsedTexts[e.File]
			if text == "" {
				log.Printf("[build_payload] WARNING: no parsed text for %s, skipping.", e.File)
				continue
			}
			manifest = append(manifest, ManifestEntry{File: e.File, BlockType: "text"})
			log.Printf("[build_payload] %s → text block (%d chars)", e.File, len(text))
		case "unsupported":
			log.Printf("[build_payload] skipping unsupported file: %s", e.File)
		}
	}

	if len(manifest) == 0 {
		return nil, fmt.Errorf("no content blocks assembled — cannot prepare an extraction package with no documents")
	}

	if err := state.AtomicWrite(manifestPath(cfg), manifest); err != nil {
		return nil, err
	}
	if err := st.MarkDone("build_payload"); err != nil {
		return nil, err
	}
	log.Printf("[build_payload] done — %d block(s).", len(manifest))
	return manifest, nil
}

func loadManifest(path string) ([]ManifestEntry, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var manifest []ManifestEntry
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, err
	}
	return manifest, nil
}
