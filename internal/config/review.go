// Review-pipeline path helpers. Unlike the ingestion pipeline's
// ExtractPackageDir (scoped to one run's InputDir, which may not exist by
// the time a human gets around to a review hand-off), review packages are
// scoped to the SQLite database file's location — stories live in the DB,
// decoupled from any particular ingestion run's input folder.
package config

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
)

// ReviewPackagesDir returns the root directory for review hand-off
// packages, next to the SQLite database file.
func ReviewPackagesDir(dbPath string) string {
	return filepath.Join(filepath.Dir(dbPath), "review_packages")
}

// StoryPackageDir returns (creating if needed) the hand-off package
// directory for one (story, mode) pair. The folder name includes the
// human-readable huID — not just a hash — so the person doing the manual
// hand-off can find it by browsing, plus a short hash of the full storyID
// for uniqueness across platforms that happen to share an huID.
func StoryPackageDir(dbPath, storyID, huID, mode string) (string, error) {
	hash := sha256.Sum256([]byte(storyID))
	dirName := huID + "-" + hex.EncodeToString(hash[:])[:8]
	dir := filepath.Join(ReviewPackagesDir(dbPath), dirName, mode)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
}

// ResultFileName returns the file name a human is expected to save a mode's
// result under, inside the directory StoryPackageDir returns.
func ResultFileName(mode string) string {
	switch mode {
	case "validate", "edge_cases":
		return "output.json"
	default:
		return "output.md"
	}
}
