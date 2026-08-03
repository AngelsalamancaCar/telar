// Package state is the pipeline's checkpoint/resume manager. state.json
// records which stages have completed (completed_stages) and a content hash
// per input file (input_hashes), so a re-run skips finished work and
// re-does only what changed.
package state

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
)

// Stages lists the pipeline stages in order. The names are the keys written
// into state.json and the ids reported by GET /api/pipeline/status, so
// renaming one invalidates existing checkpoint files.
var Stages = []string{
	"ingest",
	"diagnose",
	"parse_local",
	"build_payload",
	"extract",
	"generate_vault",
}

type fileState struct {
	CompletedStages []string          `json:"completed_stages"`
	InputHashes     map[string]string `json:"input_hashes"`
}

type Manager struct {
	path  string
	state fileState
}

// Load reads (or initializes) the checkpoint file at path.
func Load(path string) (*Manager, error) {
	m := &Manager{path: path, state: fileState{InputHashes: map[string]string{}}}

	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return m, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &m.state); err != nil {
		return nil, err
	}
	if m.state.InputHashes == nil {
		m.state.InputHashes = map[string]string{}
	}
	return m, nil
}

func (m *Manager) save() error {
	return AtomicWrite(m.path, m.state)
}

func (m *Manager) IsDone(stage string) bool {
	for _, s := range m.state.CompletedStages {
		if s == stage {
			return true
		}
	}
	return false
}

func (m *Manager) MarkDone(stage string) error {
	if !m.IsDone(stage) {
		m.state.CompletedStages = append(m.state.CompletedStages, stage)
	}
	return m.save()
}

func (m *Manager) GetHash(key string) (string, bool) {
	v, ok := m.state.InputHashes[key]
	return v, ok
}

func (m *Manager) SetHash(key, value string) error {
	m.state.InputHashes[key] = value
	return m.save()
}

// HashChanged reports whether path's current sha256 differs from the stored
// hash under key, updating the stored hash as a side effect — so a caller
// that asks twice gets true then false.
func (m *Manager) HashChanged(key, path string) (bool, error) {
	current, err := HashFile(path)
	if err != nil {
		return false, err
	}
	stored, ok := m.GetHash(key)
	if !ok || stored != current {
		if err := m.SetHash(key, current); err != nil {
			return false, err
		}
		return true, nil
	}
	return false, nil
}

// InvalidateFrom drops stage and every later stage from completed_stages.
func (m *Manager) InvalidateFrom(stage string) error {
	idx := len(Stages)
	for i, s := range Stages {
		if s == stage {
			idx = i
			break
		}
	}
	toRemove := map[string]bool{}
	for _, s := range Stages[idx:] {
		toRemove[s] = true
	}
	kept := make([]string, 0, len(m.state.CompletedStages))
	for _, s := range m.state.CompletedStages {
		if !toRemove[s] {
			kept = append(kept, s)
		}
	}
	m.state.CompletedStages = kept
	return m.save()
}

// ClearCompleted clears all checkpoints, forcing every stage of the next
// run to re-execute — this is what pipeline.Run's force option calls.
func (m *Manager) ClearCompleted() error {
	m.state.CompletedStages = nil
	return m.save()
}

func HashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// AtomicWrite JSON-encodes data and writes it to path via a temp file in the
// same directory followed by os.Rename. Same directory matters: os.Rename is
// only atomic within a filesystem, so a temp file elsewhere could turn the
// swap into a non-atomic copy.
func AtomicWrite(path string, data any) error {
	encoded, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}
	return AtomicWriteBytes(path, encoded)
}

// AtomicWriteBytes writes data to path via a temp file in the same directory
// followed by os.Rename — the atomic-write primitive every stage uses.
func AtomicWriteBytes(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer func() {
		if tmpPath != "" {
			os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	tmpPath = ""
	return nil
}
