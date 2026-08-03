package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"

	"telar/internal/vaultstore"
)

type pipelineRunRequest struct {
	InputDir string `json:"input_dir"`
	VaultDir string `json:"vault_dir"`
	Language string `json:"language"`
	Force    bool   `json:"force"`
}

// handlePipelineRun starts or resumes the ingestion pipeline for the given
// input/vault directories in the background and returns immediately — see
// pipeline_runner.go. Poll GET /api/pipeline/status for live progress and the
// eventual result. It's safe to call repeatedly with the same input_dir —
// see internal/pipeline's doc comment: each call resumes from wherever the
// last one left off, including past an extract pause once extraction.json
// has been hand-written. Every call makes vault_dir the active (and
// persisted default) vault, so its seeded stories show up on the Pipeline
// page immediately after a run completes. 409s if a run is already active,
// matching the one-active-vault-connection reality.
func handlePipelineRun(litBinaryPath string, store *vaultstore.Store, runner *pipelineRunner) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req pipelineRunRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
			return
		}

		if err := validateDir(req.InputDir); err != nil {
			writeJSONError(w, http.StatusBadRequest, "input_dir "+err.Error())
			return
		}
		if err := validateDir(req.VaultDir); err != nil {
			writeJSONError(w, http.StatusBadRequest, "vault_dir "+err.Error())
			return
		}

		conn, err := store.Switch(req.VaultDir)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}

		if !runner.Start(req.InputDir, req.VaultDir, req.Language, req.Force, litBinaryPath, conn) {
			writeJSONError(w, http.StatusConflict, "a pipeline run is already active")
			return
		}

		recordRecentRun(req.InputDir, req.VaultDir, req.Language)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		_ = json.NewEncoder(w).Encode(map[string]bool{"started": true})
	}
}

// handlePipelineStatus returns the current (or last completed) run's
// snapshot — all six stages' pending/running/done/waiting/error status, the
// extract pause's prompt/result paths when applicable, and the final
// pipeline.RunResult once done. Poll-friendly; reloading the Ingest page
// mid-run recovers state from this endpoint alone.
func handlePipelineStatus(runner *pipelineRunner) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, runner.Snapshot())
	}
}

func validateDir(path string) error {
	if path == "" {
		return fmt.Errorf("is required")
	}
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("not found: %s", path)
	}
	if !info.IsDir() {
		return fmt.Errorf("is not a directory: %s", path)
	}
	return nil
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
