// Package server owns the HTTP router, the embedded static UI, and the
// browser auto-open helper.
package server

import (
	"io/fs"
	"net/http"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"

	"telar/internal/vaultstore"
)

// NewRouter builds the chi router: a liveness check, the ingestion pipeline
// run API, the vault-selection + review pipeline API, and the embedded
// StoryForge-styled static UI (web/) for everything else. litBinaryPath is
// forwarded to the liteparse stage of every pipeline run (empty resolves to
// liteparse's documented default cache location). store resolves the
// active vault's SQLite connection per request — see internal/vaultstore;
// every vault owns its own `stories`/`story_outputs` tables and hand-off
// package directory (internal/config.StoryPackageDir), rather than one
// global database shared across vaults.
func NewRouter(litBinaryPath string, store *vaultstore.Store) (http.Handler, error) {
	r := chi.NewRouter()
	r.Use(chimw.Logger)
	r.Use(chimw.Recoverer)

	r.Get("/healthz", func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"ok"}`))
	})

	runner := newPipelineRunner()
	r.Post("/api/pipeline/run", handlePipelineRun(litBinaryPath, store, runner))
	r.Get("/api/pipeline/status", handlePipelineStatus(runner))
	r.Get("/api/pipeline/prompt", handlePipelinePrompt())
	r.Post("/api/diagnose", handleDiagnose())

	r.Get("/api/pick-folder", handlePickFolder)
	r.Get("/api/settings", handleGetSettings)
	r.Post("/api/settings", handleSaveSettings)

	r.Get("/api/vault", handleGetVault(store))
	r.Post("/api/vault", handleSwitchVault(store))
	r.Post("/api/vault/scan", handleScanVault(store))

	r.Get("/api/review/stories", handleListStories(store))
	r.Get("/api/review/stories/{id}", handleGetStory(store))
	r.Post("/api/review/stories/{id}/run", handleRunStoryMode(store))
	r.Get("/api/review/stories/{id}/prompt", handleStoryPrompt(store))

	r.Get("/api/library/prompts", handleListLibraryPrompts(store))
	r.Put("/api/library/prompts/{mode}", handleSaveLibraryPrompt(store))
	r.Delete("/api/library/prompts/{mode}", handleDeleteLibraryPrompt(store))
	r.Get("/api/library/prompts/{mode}/history", handleLibraryPromptHistory(store))
	r.Get("/api/library/handoffs", handleLibraryHandoffs(store))

	sub, err := fs.Sub(webFS, "web")
	if err != nil {
		return nil, err
	}
	r.Handle("/*", http.FileServer(http.FS(sub)))

	return r, nil
}
