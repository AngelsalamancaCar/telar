package server

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	"telar/internal/review"
	"telar/internal/vaultstore"
)

type storyListItem struct {
	ID           string   `json:"id"`
	Platform     string   `json:"platform"`
	HUID         string   `json:"hu_id"`
	Persona      string   `json:"persona"`
	Goal         string   `json:"goal"`
	Status       string   `json:"status"`
	Priority     string   `json:"priority"`
	Completeness int      `json:"completeness"`
	ModesDone    []string `json:"modes_done"`
}

// handleListStories lists every seeded story for the Pipeline kanban board.
func handleListStories(store *vaultstore.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		conn, _, ok := requireVault(w, store)
		if !ok {
			return
		}

		stories, err := review.ListStories(conn)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		modesDone, err := review.ListDoneModes(conn)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		out := make([]storyListItem, len(stories))
		for i, s := range stories {
			out[i] = storyListItem{
				ID: s.ID, Platform: s.Platform, HUID: s.HUID,
				Persona: s.Persona, Goal: s.Goal, Status: s.Status, Priority: s.Priority,
				Completeness: s.Completeness, ModesDone: modesDone[s.ID],
			}
		}
		writeJSON(w, out)
	}
}

type outputDTO struct {
	Version       int             `json:"version"`
	OutputJSON    json.RawMessage `json:"output_json,omitempty"`
	OutputText    string          `json:"output_text,omitempty"`
	CreatedAt     string          `json:"created_at"`
	VaultNotePath string          `json:"vault_note_path,omitempty"`
}

type storyDetail struct {
	ID             string               `json:"id"`
	Platform       string               `json:"platform"`
	HUID           string               `json:"hu_id"`
	VaultDir       string               `json:"vault_dir"`
	Status         string               `json:"status"`
	Persona        string               `json:"persona"`
	Goal           string               `json:"goal"`
	Value          string               `json:"value"`
	Criteria       string               `json:"criteria"`
	Priority       string               `json:"priority"`
	Estimate       string               `json:"estimate"`
	Dependencies   []string             `json:"dependencies"`
	Technical      json.RawMessage      `json:"technical"`
	SourceNotePath string               `json:"source_note_path"`
	Completeness   int                  `json:"completeness"`
	Outputs        map[string]outputDTO `json:"outputs"`
}

// storyDependencies decodes the stories.dependencies JSON column, always
// returning a non-nil slice so the field serializes as [] rather than null.
func storyDependencies(s *review.Story) []string {
	deps := []string{}
	_ = json.Unmarshal([]byte(s.Dependencies), &deps)
	if deps == nil {
		deps = []string{}
	}
	return deps
}

// storyTechnical passes the stories.technical JSON column through, guarding
// against a hand-corrupted blob breaking the whole response.
func storyTechnical(s *review.Story) json.RawMessage {
	if s.Technical != "" && json.Valid([]byte(s.Technical)) {
		return json.RawMessage(s.Technical)
	}
	return json.RawMessage("{}")
}

// handleGetStory returns one story plus its latest output per mode.
func handleGetStory(store *vaultstore.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		conn, _, ok := requireVault(w, store)
		if !ok {
			return
		}

		id := chi.URLParam(r, "id")
		story, err := review.GetStory(conn, id)
		if err != nil {
			writeJSONError(w, http.StatusNotFound, "story not found: "+err.Error())
			return
		}
		outputs, err := review.LatestOutputsByMode(conn, id)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}

		detail := storyDetail{
			ID: story.ID, Platform: story.Platform, HUID: story.HUID, VaultDir: story.VaultDir,
			Status: story.Status, Persona: story.Persona, Goal: story.Goal, Value: story.Value,
			Criteria: story.Criteria, Priority: story.Priority, Estimate: story.Estimate,
			Dependencies: storyDependencies(story), Technical: storyTechnical(story),
			SourceNotePath: story.SourceNotePath, Completeness: story.Completeness,
			Outputs: map[string]outputDTO{},
		}
		for mode, out := range outputs {
			notePath, _ := review.NotePath(story, mode)
			detail.Outputs[string(mode)] = outputDTO{
				Version: out.Version, OutputJSON: out.OutputJSON, OutputText: out.OutputText,
				CreatedAt: out.CreatedAt, VaultNotePath: notePath,
			}
		}
		writeJSON(w, detail)
	}
}

type runModeRequest struct {
	Mode  string `json:"mode"`
	Force bool   `json:"force"`
}

// handleRunStoryMode runs (or resumes) one review mode's hand-off for a
// story. Safe to call repeatedly — mirrors POST /api/pipeline/run's
// ready/waiting duality.
func handleRunStoryMode(store *vaultstore.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		conn, dbPath, ok := requireVault(w, store)
		if !ok {
			return
		}

		id := chi.URLParam(r, "id")

		var req runModeRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
			return
		}

		out, status, err := review.Run(conn, dbPath, id, review.Mode(req.Mode), req.Force)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}

		if !status.Ready {
			writeJSON(w, map[string]any{
				"ready":       false,
				"mode":        req.Mode,
				"prompt_path": status.PromptPath,
				"result_path": status.ResultPath,
			})
			return
		}

		story, err := review.GetStory(conn, id)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, map[string]any{
			"ready": true,
			"mode":  req.Mode,
			"output": outputDTO{
				Version: out.Version, OutputJSON: out.OutputJSON, OutputText: out.OutputText,
				CreatedAt: out.CreatedAt, VaultNotePath: out.VaultNotePath,
			},
			"story_status": story.Status,
		})
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
