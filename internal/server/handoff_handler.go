// Serves the content of already-prepared hand-off packages (ingestion
// extract, review modes) plus whether their result file has landed yet —
// read-only, so the Phase B PromptHandoff frontend component can show a
// live "Copiar prompt" card and auto-detect completion without ever
// (re)writing a package itself. Preparation stays exactly where it already
// lives: pipeline.Run / extract.Prepare for ingestion, review.Run for
// review modes.
package server

import (
	"net/http"
	"os"
	"path/filepath"

	"github.com/go-chi/chi/v5"

	"telar/internal/config"
	"telar/internal/review"
	"telar/internal/vaultstore"
)

type handoffResponse struct {
	PromptPath   string `json:"prompt_path"`
	Content      string `json:"content"`
	ResultPath   string `json:"result_path"`
	ResultExists bool   `json:"result_exists"`
}

// handlePipelinePrompt serves the ingestion pipeline's extract hand-off
// package for input_dir. 404s if pipeline.Run hasn't prepared one yet.
func handlePipelinePrompt() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		inputDir := r.URL.Query().Get("input_dir")
		if inputDir == "" {
			writeJSONError(w, http.StatusBadRequest, "input_dir is required")
			return
		}

		// Language only affects prompt *content* at prepare-time, never the
		// path layout, so it's irrelevant to a read-only path lookup here.
		cfg := config.NewPipelineConfig(inputDir, "es")
		promptPath := filepath.Join(cfg.ExtractPackageDir, "PROMPT.md")
		resultPath := cfg.ExtractionPath()

		content, err := os.ReadFile(promptPath)
		if err != nil {
			writeJSONError(w, http.StatusNotFound, "no extraction package prepared yet for this input_dir")
			return
		}
		_, statErr := os.Stat(resultPath)

		writeJSON(w, handoffResponse{
			PromptPath:   promptPath,
			Content:      string(content),
			ResultPath:   resultPath,
			ResultExists: statErr == nil,
		})
	}
}

// handleStoryPrompt serves one story's review-mode hand-off package. 404s
// if review.Run hasn't prepared one yet for (id, mode).
func handleStoryPrompt(store *vaultstore.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		conn, dbPath, ok := requireVault(w, store)
		if !ok {
			return
		}

		id := chi.URLParam(r, "id")
		mode := r.URL.Query().Get("mode")
		if !review.ValidMode(review.Mode(mode)) {
			writeJSONError(w, http.StatusBadRequest, "unsupported mode: "+mode)
			return
		}

		story, err := review.GetStory(conn, id)
		if err != nil {
			writeJSONError(w, http.StatusNotFound, "story not found: "+err.Error())
			return
		}

		dir, err := config.StoryPackageDir(dbPath, story.ID, story.HUID, mode)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		promptPath := filepath.Join(dir, "PROMPT.md")
		resultPath := filepath.Join(dir, config.ResultFileName(mode))

		content, err := os.ReadFile(promptPath)
		if err != nil {
			writeJSONError(w, http.StatusNotFound, "no package prepared yet for this mode")
			return
		}
		_, statErr := os.Stat(resultPath)

		writeJSON(w, handoffResponse{
			PromptPath:   promptPath,
			Content:      string(content),
			ResultPath:   resultPath,
			ResultExists: statErr == nil,
		})
	}
}
