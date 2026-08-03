// Serves Phase D's prompt library: every hand-off template telar uses
// (browsable/copyable), per-mode overrides stored in
// internal/promptlib's prompt_overrides table, and a history of past
// review-mode hand-offs (internal/review.ListHandoffHistory) so an older
// prompt can be reopened via the existing B1 endpoints.
package server

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	"telar/internal/extract"
	"telar/internal/promptlib"
	"telar/internal/review"
	"telar/internal/vaultstore"
)

func builtinBody(mode promptlib.Mode) string {
	if mode == promptlib.ModeExtract {
		return extract.BuiltinTemplate()
	}
	return review.BuiltinTemplate(review.Mode(mode))
}

type promptOverrideDTO struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Body      string `json:"body"`
	UpdatedAt string `json:"updated_at"`
}

type libraryPromptDTO struct {
	Mode         string             `json:"mode"`
	BuiltinBody  string             `json:"builtin_body"`
	Override     *promptOverrideDTO `json:"override"`
	Placeholders int                `json:"placeholders"`
}

// handleListLibraryPrompts returns all five modes with their builtin body,
// active override (if any), and expected %s placeholder count.
func handleListLibraryPrompts(store *vaultstore.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		conn, _, ok := requireVault(w, store)
		if !ok {
			return
		}

		out := make([]libraryPromptDTO, 0, len(promptlib.Modes))
		for _, mode := range promptlib.Modes {
			ov, err := promptlib.Active(conn, mode)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, err.Error())
				return
			}
			dto := libraryPromptDTO{
				Mode:         string(mode),
				BuiltinBody:  builtinBody(mode),
				Placeholders: promptlib.PlaceholderCounts[mode],
			}
			if ov != nil {
				dto.Override = &promptOverrideDTO{ID: ov.ID, Name: ov.Name, Body: ov.Body, UpdatedAt: ov.UpdatedAt}
			}
			out = append(out, dto)
		}
		writeJSON(w, out)
	}
}

type saveLibraryPromptRequest struct {
	Name string `json:"name"`
	Body string `json:"body"`
}

// handleSaveLibraryPrompt validates and saves a new override for {mode},
// deactivating whatever was previously active. Rejects a body whose %s
// count doesn't match promptlib.PlaceholderCounts.
func handleSaveLibraryPrompt(store *vaultstore.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		conn, _, ok := requireVault(w, store)
		if !ok {
			return
		}

		mode := promptlib.Mode(chi.URLParam(r, "mode"))
		if !promptlib.ValidMode(mode) {
			writeJSONError(w, http.StatusBadRequest, "unsupported mode: "+string(mode))
			return
		}

		var req saveLibraryPromptRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
			return
		}

		ov, err := promptlib.Set(conn, mode, req.Name, req.Body)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, promptOverrideDTO{ID: ov.ID, Name: ov.Name, Body: ov.Body, UpdatedAt: ov.UpdatedAt})
	}
}

// handleDeleteLibraryPrompt deactivates {mode}'s current override, reverting
// to the builtin template for any newly-generated package.
func handleDeleteLibraryPrompt(store *vaultstore.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		conn, _, ok := requireVault(w, store)
		if !ok {
			return
		}

		mode := promptlib.Mode(chi.URLParam(r, "mode"))
		if !promptlib.ValidMode(mode) {
			writeJSONError(w, http.StatusBadRequest, "unsupported mode: "+string(mode))
			return
		}

		if err := promptlib.Delete(conn, mode); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, map[string]bool{"reverted": true})
	}
}

// handleLibraryPromptHistory returns {mode}'s past (deactivated) overrides,
// most recently updated first.
func handleLibraryPromptHistory(store *vaultstore.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		conn, _, ok := requireVault(w, store)
		if !ok {
			return
		}

		mode := promptlib.Mode(chi.URLParam(r, "mode"))
		if !promptlib.ValidMode(mode) {
			writeJSONError(w, http.StatusBadRequest, "unsupported mode: "+string(mode))
			return
		}

		history, err := promptlib.History(conn, mode)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		out := make([]promptOverrideDTO, len(history))
		for i, h := range history {
			out[i] = promptOverrideDTO{ID: h.ID, Name: h.Name, Body: h.Body, UpdatedAt: h.UpdatedAt}
		}
		writeJSON(w, out)
	}
}

type handoffHistoryDTO struct {
	StoryID    string `json:"story_id"`
	HUID       string `json:"hu_id"`
	Platform   string `json:"platform"`
	Mode       string `json:"mode"`
	CreatedAt  string `json:"created_at"`
	PackageDir string `json:"package_dir"`
	PromptPath string `json:"prompt_path"`
}

// handleLibraryHandoffs lists recent completed review-mode hand-offs so any
// past prompt can be reopened/copied via GET /api/review/stories/{id}/prompt.
func handleLibraryHandoffs(store *vaultstore.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		conn, dbPath, ok := requireVault(w, store)
		if !ok {
			return
		}

		items, err := review.ListHandoffHistory(conn, dbPath)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		out := make([]handoffHistoryDTO, len(items))
		for i, it := range items {
			out[i] = handoffHistoryDTO{
				StoryID: it.StoryID, HUID: it.HUID, Platform: it.Platform, Mode: it.Mode,
				CreatedAt: it.CreatedAt, PackageDir: it.PackageDir, PromptPath: it.PromptPath,
			}
		}
		writeJSON(w, out)
	}
}
