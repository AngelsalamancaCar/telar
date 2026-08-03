package liteparse

import (
	"log"
	"os"
	"path/filepath"
	"strings"

	"telar/internal/config"
	"telar/internal/diagnose"
	"telar/internal/state"
)

// Run is the pipeline's parse_local stage: parse every document routed to
// "liteparse" and write its text to parsed/. Returns {filename: text}.
func Run(cfg config.PipelineConfig, st *state.Manager, diagnostico []diagnose.Entry, binaryPath string) (map[string]string, error) {
	result := map[string]string{}

	if st.IsDone("parse_local") {
		log.Println("[parse_local] already done, skipping.")
		for _, e := range diagnostico {
			if e.Route != "liteparse" {
				continue
			}
			out := filepath.Join(cfg.ParsedDir, stem(e.File)+".txt")
			if data, err := os.ReadFile(out); err == nil {
				result[e.File] = string(data)
			}
		}
		return result, nil
	}

	var liteparseEntries []diagnose.Entry
	for _, e := range diagnostico {
		if e.Route == "liteparse" {
			liteparseEntries = append(liteparseEntries, e)
		}
	}

	if len(liteparseEntries) > 0 {
		client, err := NewClient(binaryPath)
		if err != nil {
			return nil, err
		}
		for _, e := range liteparseEntries {
			src := filepath.Join(cfg.RawInputsDir, e.File)
			out := filepath.Join(cfg.ParsedDir, stem(e.File)+".txt")
			log.Printf("[parse_local] parsing %s with LiteParse...", e.File)
			text, err := client.ParseText(src)
			if err != nil {
				return nil, err
			}
			if err := state.AtomicWriteBytes(out, []byte(text)); err != nil {
				return nil, err
			}
			result[e.File] = text
			log.Printf("[parse_local] %s → %d chars", e.File, len(text))
		}
	} else {
		log.Println("[parse_local] no documents require local parsing.")
	}

	if err := st.MarkDone("parse_local"); err != nil {
		return nil, err
	}
	return result, nil
}

func stem(filename string) string {
	ext := filepath.Ext(filename)
	return strings.TrimSuffix(filename, ext)
}
