package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"telar/internal/vaultstore"
)

// TestHandlePipelineRunStartsAsyncAndStatusReflectsIt drives the real
// (hermetic, no external binaries — see pipeline_test.go's fixture pattern)
// POST /api/pipeline/run -> GET /api/pipeline/status path end to end: the
// POST must return 202 immediately, and polling status must eventually show
// the extract pause.
func TestHandlePipelineRunStartsAsyncAndStatusReflectsIt(t *testing.T) {
	withRestoredSettings(t)

	inputDir := t.TempDir()
	vaultDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(inputDir, "design.png"), nil, 0o644); err != nil {
		t.Fatal(err)
	}

	store := vaultstore.New()
	runner := newPipelineRunner()

	body := `{"input_dir":"` + jsonEscape(inputDir) + `","vault_dir":"` + jsonEscape(vaultDir) + `","language":"es"}`
	req := httptest.NewRequest(http.MethodPost, "/api/pipeline/run", strings.NewReader(body))
	rec := httptest.NewRecorder()
	handlePipelineRun("", store, runner)(rec, req)
	if conn, _, _, ok := store.Current(); ok {
		t.Cleanup(func() { conn.Close() })
	}

	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want %d, body: %s", rec.Code, http.StatusAccepted, rec.Body.String())
	}
	var started map[string]bool
	if err := json.Unmarshal(rec.Body.Bytes(), &started); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !started["started"] {
		t.Fatal("expected started=true")
	}

	snap := waitUntilNotRunning(t, runner)
	if !snap.WaitingExtract {
		t.Fatalf("expected the status snapshot to show WaitingExtract=true, got %+v", snap)
	}

	statusReq := httptest.NewRequest(http.MethodGet, "/api/pipeline/status", nil)
	statusRec := httptest.NewRecorder()
	handlePipelineStatus(runner)(statusRec, statusReq)
	if statusRec.Code != http.StatusOK {
		t.Fatalf("status endpoint code = %d, want %d", statusRec.Code, http.StatusOK)
	}
	var got pipelineStatus
	if err := json.Unmarshal(statusRec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode status response: %v", err)
	}
	if got.Running {
		t.Error("expected Running=false once the run has paused at extract")
	}
	if got.PromptPath == "" {
		t.Error("expected a non-empty prompt_path in the status response")
	}
}

// TestHandlePipelineRunConflictWhileRunning verifies a second start attempt
// while one run is already active gets 409, not a silently dropped request.
func TestHandlePipelineRunConflictWhileRunning(t *testing.T) {
	withRestoredSettings(t)

	inputDir := t.TempDir()
	vaultDir := t.TempDir()

	store := vaultstore.New()
	runner := newPipelineRunner()
	runner.running = true // simulate an in-flight run

	body := `{"input_dir":"` + jsonEscape(inputDir) + `","vault_dir":"` + jsonEscape(vaultDir) + `","language":"es"}`
	req := httptest.NewRequest(http.MethodPost, "/api/pipeline/run", strings.NewReader(body))
	rec := httptest.NewRecorder()
	handlePipelineRun("", store, runner)(rec, req)
	if conn, _, _, ok := store.Current(); ok {
		t.Cleanup(func() { conn.Close() })
	}

	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d, body: %s", rec.Code, http.StatusConflict, rec.Body.String())
	}
}

func jsonEscape(s string) string {
	encoded, _ := json.Marshal(s)
	return strings.Trim(string(encoded), `"`)
}
