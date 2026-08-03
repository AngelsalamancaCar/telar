package server

import (
	"log"
	"time"

	"telar/internal/config"
)

// recordRecentRun persists (input_dir, vault_dir, language, now) to
// Settings.RecentRuns for the Ingest page's "Recientes" list. Best-effort —
// a settings read/write failure never fails the pipeline run itself.
func recordRecentRun(inputDir, vaultDir, language string) {
	settings, err := config.LoadSettings()
	if err != nil {
		settings = config.Settings{}
	}
	settings = settings.WithRecentRun(config.RecentRun{
		InputDir:  inputDir,
		VaultDir:  vaultDir,
		Language:  language,
		LastRunAt: time.Now().Format(time.RFC3339),
	})
	if err := config.SaveSettings(settings); err != nil {
		log.Printf("warning: could not persist recent run: %v", err)
	}
}
