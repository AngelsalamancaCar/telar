// Package ingest is stage 1: it copies supported input documents into
// raw_inputs/ for reproducibility, skipping re-copies when the source
// file's content hasn't changed.
package ingest

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"telar/internal/config"
	"telar/internal/state"
)

// Run copies supported input files into cfg.RawInputsDir. It returns the
// list of copied paths (inside raw_inputs/) — every later stage reads from
// that snapshot, never from the original input directory.
func Run(cfg config.PipelineConfig, st *state.Manager) ([]string, error) {
	if st.IsDone("ingest") {
		log.Println("[ingest] already done, skipping.")
		return listDir(cfg.RawInputsDir)
	}

	if err := cfg.EnsureDirs(); err != nil {
		return nil, err
	}

	sources, err := supportedSources(cfg.InputDir)
	if err != nil {
		return nil, err
	}
	if len(sources) == 0 {
		return nil, fmt.Errorf(
			"no supported documents found in %s (expected extensions: pdf, docx, png, jpg, jpeg)",
			cfg.InputDir,
		)
	}

	copied := make([]string, 0, len(sources))
	for _, src := range sources {
		name := filepath.Base(src)
		dst := filepath.Join(cfg.RawInputsDir, name)
		key := "raw:" + name

		dstExists := fileExists(dst)
		changed := false
		if dstExists {
			changed, err = st.HashChanged(key, src)
			if err != nil {
				return nil, err
			}
		}

		if dstExists && !changed {
			log.Printf("[ingest] %s unchanged, skipping copy.", name)
		} else {
			data, err := os.ReadFile(src)
			if err != nil {
				return nil, err
			}
			if err := state.AtomicWriteBytes(dst, data); err != nil {
				return nil, err
			}
			hash, err := state.HashFile(src)
			if err != nil {
				return nil, err
			}
			if err := st.SetHash(key, hash); err != nil {
				return nil, err
			}
			log.Printf("[ingest] copied %s", name)
		}
		copied = append(copied, dst)
	}

	if err := st.MarkDone("ingest"); err != nil {
		return nil, err
	}
	log.Printf("[ingest] done — %d file(s).", len(copied))
	return copied, nil
}

func supportedSources(inputDir string) ([]string, error) {
	entries, err := os.ReadDir(inputDir)
	if err != nil {
		return nil, err
	}
	var sources []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if config.SupportedExtensions[ext] {
			sources = append(sources, filepath.Join(inputDir, e.Name()))
		}
	}
	return sources, nil
}

func listDir(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	paths := make([]string, 0, len(entries))
	for _, e := range entries {
		paths = append(paths, filepath.Join(dir, e.Name()))
	}
	return paths, nil
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
