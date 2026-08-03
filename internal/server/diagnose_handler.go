package server

import (
	"encoding/json"
	"net/http"

	"telar/internal/diagnose"
)

type diagnoseRequest struct {
	InputDir string `json:"input_dir"`
}

// handleDiagnose previews how internal/diagnose would route every file in
// input_dir, without touching _preprocesamiento or state.json — so the
// Ingest page can show a file/route table (and flag unsupported files)
// before the user clicks "Run pipeline".
func handleDiagnose() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req diagnoseRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
			return
		}
		if err := validateDir(req.InputDir); err != nil {
			writeJSONError(w, http.StatusBadRequest, "input_dir "+err.Error())
			return
		}

		entries, err := diagnose.Preview(req.InputDir)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, entries)
	}
}
