package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/go-chi/chi/v5"

	"telar/internal/config"
	"telar/internal/review"
	"telar/internal/schema"
	"telar/internal/vaultstore"
)

func TestHandlePipelinePromptRequiresInputDir(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/pipeline/prompt", nil)
	rec := httptest.NewRecorder()

	handlePipelinePrompt()(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestHandlePipelinePromptNotPreparedYet(t *testing.T) {
	inputDir := t.TempDir()
	req := httptest.NewRequest(http.MethodGet, "/api/pipeline/prompt?input_dir="+inputDir, nil)
	rec := httptest.NewRecorder()

	handlePipelinePrompt()(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
}

func TestHandlePipelinePromptServesContentAndDetectsResult(t *testing.T) {
	inputDir := t.TempDir()
	cfg := config.NewPipelineConfig(inputDir, "es")
	if err := cfg.EnsureDirs(); err != nil {
		t.Fatalf("EnsureDirs: %v", err)
	}
	if err := os.MkdirAll(cfg.ExtractPackageDir, 0o755); err != nil {
		t.Fatalf("mkdir extract package dir: %v", err)
	}
	promptPath := filepath.Join(cfg.ExtractPackageDir, "PROMPT.md")
	if err := os.WriteFile(promptPath, []byte("hello prompt"), 0o644); err != nil {
		t.Fatalf("write PROMPT.md: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/pipeline/prompt?input_dir="+inputDir, nil)
	rec := httptest.NewRecorder()
	handlePipelinePrompt()(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body: %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	var got handoffResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got.Content != "hello prompt" {
		t.Errorf("content = %q, want %q", got.Content, "hello prompt")
	}
	if got.ResultExists {
		t.Error("expected result_exists=false before extraction.json is written")
	}
	if got.PromptPath != promptPath {
		t.Errorf("prompt_path = %q, want %q", got.PromptPath, promptPath)
	}

	// Now simulate the human hand-off having saved extraction.json.
	if err := os.WriteFile(cfg.ExtractionPath(), []byte(`{}`), 0o644); err != nil {
		t.Fatalf("write extraction.json: %v", err)
	}

	rec2 := httptest.NewRecorder()
	handlePipelinePrompt()(rec2, req)
	var got2 handoffResponse
	if err := json.Unmarshal(rec2.Body.Bytes(), &got2); err != nil {
		t.Fatalf("decode second response: %v", err)
	}
	if !got2.ResultExists {
		t.Error("expected result_exists=true after extraction.json is written")
	}
}

func TestHandleStoryPromptRequiresVault(t *testing.T) {
	store := vaultstore.New()
	req := httptest.NewRequest(http.MethodGet, "/api/review/stories/x/prompt?mode=validate", nil)
	req = withChiURLParam(req, "id", "x")
	rec := httptest.NewRecorder()

	handleStoryPrompt(store)(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestHandleStoryPromptRejectsInvalidMode(t *testing.T) {
	store, storyID := newStoreWithSeededStory(t)

	req := httptest.NewRequest(http.MethodGet, "/api/review/stories/"+storyID+"/prompt?mode=bogus", nil)
	req = withChiURLParam(req, "id", storyID)
	rec := httptest.NewRecorder()

	handleStoryPrompt(store)(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d, body: %s", rec.Code, http.StatusBadRequest, rec.Body.String())
	}
}

func TestHandleStoryPromptNotPreparedYet(t *testing.T) {
	store, storyID := newStoreWithSeededStory(t)

	req := httptest.NewRequest(http.MethodGet, "/api/review/stories/"+storyID+"/prompt?mode=validate", nil)
	req = withChiURLParam(req, "id", storyID)
	rec := httptest.NewRecorder()

	handleStoryPrompt(store)(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d, body: %s", rec.Code, http.StatusNotFound, rec.Body.String())
	}
}

func TestHandleStoryPromptServesContentAndDetectsResult(t *testing.T) {
	store, storyID := newStoreWithSeededStory(t)
	_, dbPath, ok := requireVaultForTest(store)
	if !ok {
		t.Fatal("expected an active vault")
	}

	dir, err := config.StoryPackageDir(dbPath, storyID, "HU-001", "validate")
	if err != nil {
		t.Fatalf("StoryPackageDir: %v", err)
	}
	promptPath := filepath.Join(dir, "PROMPT.md")
	if err := os.WriteFile(promptPath, []byte("validate me"), 0o644); err != nil {
		t.Fatalf("write PROMPT.md: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/review/stories/"+storyID+"/prompt?mode=validate", nil)
	req = withChiURLParam(req, "id", storyID)
	rec := httptest.NewRecorder()
	handleStoryPrompt(store)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body: %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	var got handoffResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got.Content != "validate me" {
		t.Errorf("content = %q, want %q", got.Content, "validate me")
	}
	if got.ResultExists {
		t.Error("expected result_exists=false before output.json is written")
	}
}

// withRestoredSettings snapshots the real (OS-global) settings.json around
// the test and restores it afterward — vaultstore.Switch persists whatever
// vault dir it's given as the new default, and a test run must not clobber
// the developer's actual default vault.
func withRestoredSettings(t *testing.T) {
	t.Helper()
	original, err := config.LoadSettings()
	if err != nil {
		t.Fatalf("snapshot settings: %v", err)
	}
	t.Cleanup(func() {
		if err := config.SaveSettings(original); err != nil {
			t.Errorf("restore settings: %v", err)
		}
	})
}

// withChiURLParam attaches a chi route context carrying key=value, mimicking
// what the router would set up for a {id}-style path parameter.
func withChiURLParam(req *http.Request, key, value string) *http.Request {
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add(key, value)
	return req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
}

// newStoreWithSeededStory opens a fresh temp vault, seeds one HU-001 story
// into it, and returns the store (already switched to that vault) plus the
// seeded story's id.
func newStoreWithSeededStory(t *testing.T) (*vaultstore.Store, string) {
	t.Helper()
	withRestoredSettings(t)
	vaultDir := t.TempDir()
	store := vaultstore.New()
	conn, err := store.Switch(vaultDir)
	if err != nil {
		t.Fatalf("Switch: %v", err)
	}
	t.Cleanup(func() { conn.Close() })

	extraction := &schema.ExtraccionDiseno{
		Objetivo: "Optimizar la gestión de inventario",
		HistoriasUsuario: []schema.HistoriaUsuario{
			{ID: "HU-001", Rol: "almacenista", Necesidad: "ver el stock", Beneficio: "tomar decisiones"},
		},
	}
	if err := review.SeedStories(conn, extraction, vaultDir, "es"); err != nil {
		t.Fatalf("SeedStories: %v", err)
	}
	stories, err := review.ListStories(conn)
	if err != nil || len(stories) != 1 {
		t.Fatalf("ListStories: %v (%d)", err, len(stories))
	}
	return store, stories[0].ID
}

func requireVaultForTest(store *vaultstore.Store) (string, string, bool) {
	_, dir, dbPath, ok := store.Current()
	return dir, dbPath, ok
}
