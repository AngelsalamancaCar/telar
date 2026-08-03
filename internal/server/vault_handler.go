package server

import (
	"database/sql"
	"encoding/json"
	"net/http"

	"telar/internal/review"
	"telar/internal/vaultstore"
)

type vaultResponse struct {
	Dir      string `json:"dir"`
	Selected bool   `json:"selected"`
}

// handleGetVault reports the currently active vault, if any.
func handleGetVault(store *vaultstore.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, dir, _, ok := store.Current()
		writeJSON(w, vaultResponse{Dir: dir, Selected: ok})
	}
}

type switchVaultRequest struct {
	Dir string `json:"dir"`
}

type scanResponse struct {
	Dir      string `json:"dir"`
	Selected bool   `json:"selected"`
	Created  int    `json:"created"`
	Updated  int    `json:"updated"`
}

// handleSwitchVault makes the given folder the active (and persisted
// default) vault, then immediately scans it for HU notes so the Pipeline
// board reflects it without a separate manual step.
func handleSwitchVault(store *vaultstore.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req switchVaultRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
			return
		}
		if err := validateDir(req.Dir); err != nil {
			writeJSONError(w, http.StatusBadRequest, "dir "+err.Error())
			return
		}

		conn, err := store.Switch(req.Dir)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}

		created, updated, err := review.ScanVault(conn, req.Dir)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}

		writeJSON(w, scanResponse{Dir: req.Dir, Selected: true, Created: created, Updated: updated})
	}
}

// handleScanVault re-scans the currently active vault, refreshing story
// text without touching review progress (see review.ScanVault).
func handleScanVault(store *vaultstore.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		conn, dir, _, ok := store.Current()
		if !ok {
			writeJSONError(w, http.StatusBadRequest, "no vault selected yet")
			return
		}

		created, updated, err := review.ScanVault(conn, dir)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}

		writeJSON(w, scanResponse{Dir: dir, Selected: true, Created: created, Updated: updated})
	}
}

// requireVault resolves the active vault's connection/dbPath, writing a 400
// and returning ok=false if none has been selected yet.
func requireVault(w http.ResponseWriter, store *vaultstore.Store) (conn *sql.DB, dbPath string, ok bool) {
	conn, _, dbPath, ok = store.Current()
	if !ok {
		writeJSONError(w, http.StatusBadRequest, "no vault selected yet")
		return nil, "", false
	}
	return conn, dbPath, true
}
