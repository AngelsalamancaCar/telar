package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"telar/internal/diagnose"
)

func TestHandleDiagnoseRequiresInputDir(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/diagnose", strings.NewReader(`{}`))
	rec := httptest.NewRecorder()

	handleDiagnose()(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestHandleDiagnoseRejectsMissingDir(t *testing.T) {
	body := `{"input_dir":"` + jsonEscape(filepath.Join(t.TempDir(), "does-not-exist")) + `"}`
	req := httptest.NewRequest(http.MethodPost, "/api/diagnose", strings.NewReader(body))
	rec := httptest.NewRecorder()

	handleDiagnose()(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d, body: %s", rec.Code, http.StatusBadRequest, rec.Body.String())
	}
}

func TestHandleDiagnosePreviewsRoutesReadOnly(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "photo.png"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}

	body := `{"input_dir":"` + jsonEscape(dir) + `"}`
	req := httptest.NewRequest(http.MethodPost, "/api/diagnose", strings.NewReader(body))
	rec := httptest.NewRecorder()

	handleDiagnose()(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body: %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	var entries []diagnose.Entry
	if err := json.Unmarshal(rec.Body.Bytes(), &entries); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected 2 entries, got %d: %+v", len(entries), entries)
	}

	byFile := map[string]diagnose.Entry{}
	for _, e := range entries {
		byFile[e.File] = e
	}
	if byFile["photo.png"].Route != "native_image" {
		t.Errorf("photo.png route = %q, want native_image", byFile["photo.png"].Route)
	}
	if byFile["notes.txt"].Route != "unsupported" {
		t.Errorf("notes.txt route = %q, want unsupported", byFile["notes.txt"].Route)
	}

	// Read-only: no _preprocesamiento snapshot should have been created.
	if _, err := os.Stat(filepath.Join(dir, "_preprocesamiento")); !os.IsNotExist(err) {
		t.Errorf("expected no _preprocesamiento dir to be created, stat err = %v", err)
	}
}
