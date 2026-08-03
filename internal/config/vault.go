// Per-vault database location. Each Obsidian vault telar points at gets its
// own SQLite file inside it (rather than one global DB shared across every
// vault), so a vault's stories travel with it and different vaults never
// mix — see internal/vaultstore, which opens/switches this path.
package config

import (
	"os"
	"path/filepath"
)

// VaultDBPath returns (creating the parent .telar dir if needed) the SQLite
// database path for the given vault folder.
func VaultDBPath(vaultDir string) (string, error) {
	dir := filepath.Join(vaultDir, ".telar")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return filepath.Join(dir, "telar.db"), nil
}
