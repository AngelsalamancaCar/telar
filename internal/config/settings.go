// Settings persists small user preferences across sessions — currently the
// Ingest screen's default input/vault folders — independent of any one
// pipeline run's InputDir. Stored next to telar.db in the OS config dir so
// it survives reinstalls of the binary but not a fresh machine.
package config

import (
	"encoding/json"
	"os"
	"path/filepath"

	"telar/internal/state"
)

type Settings struct {
	DefaultInputDir string      `json:"default_input_dir"`
	DefaultVaultDir string      `json:"default_vault_dir"`
	RecentRuns      []RecentRun `json:"recent_runs,omitempty"`
}

// RecentRuns is capped at this many entries — enough for a "recientes" list
// on the Ingest page without the settings file growing unbounded.
const maxRecentRuns = 8

// RecentRun records one successful pipeline run start, for the Ingest page's
// "Recientes" list (C3).
type RecentRun struct {
	InputDir  string `json:"input_dir"`
	VaultDir  string `json:"vault_dir"`
	Language  string `json:"language"`
	LastRunAt string `json:"last_run_at"` // RFC3339
}

// WithRecentRun returns Settings with run prepended to RecentRuns, deduped
// by (input_dir, vault_dir) pair (an existing entry for the same pair is
// dropped in favor of the new one, which carries the latest timestamp) and
// capped at maxRecentRuns, most-recent-first.
func (s Settings) WithRecentRun(run RecentRun) Settings {
	kept := make([]RecentRun, 0, len(s.RecentRuns)+1)
	for _, r := range s.RecentRuns {
		if r.InputDir == run.InputDir && r.VaultDir == run.VaultDir {
			continue
		}
		kept = append(kept, r)
	}
	s.RecentRuns = append([]RecentRun{run}, kept...)
	if len(s.RecentRuns) > maxRecentRuns {
		s.RecentRuns = s.RecentRuns[:maxRecentRuns]
	}
	return s
}

// SettingsPath returns the settings.json path, creating its parent dir.
func SettingsPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir = filepath.Join(dir, "telar")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return filepath.Join(dir, "settings.json"), nil
}

// LoadSettings reads settings.json, returning a zero-value Settings if it
// hasn't been written yet.
func LoadSettings() (Settings, error) {
	path, err := SettingsPath()
	if err != nil {
		return Settings{}, err
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return Settings{}, nil
	}
	if err != nil {
		return Settings{}, err
	}
	var s Settings
	if err := json.Unmarshal(data, &s); err != nil {
		return Settings{}, err
	}
	return s, nil
}

// SaveSettings atomically overwrites settings.json.
func SaveSettings(s Settings) error {
	path, err := SettingsPath()
	if err != nil {
		return err
	}
	return state.AtomicWrite(path, s)
}
