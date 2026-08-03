package server

import (
	"encoding/json"
	"net/http"

	"telar/internal/config"
)

// handleGetSettings returns the persisted user preferences (currently just
// the Ingest screen's default folders).
func handleGetSettings(w http.ResponseWriter, r *http.Request) {
	s, err := config.LoadSettings()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(s)
}

// handleSaveSettings overwrites the persisted user preferences.
func handleSaveSettings(w http.ResponseWriter, r *http.Request) {
	var s config.Settings
	if err := json.NewDecoder(r.Body).Decode(&s); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	if err := config.SaveSettings(s); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(s)
}
