package pipeline

import (
	"os"
	"path/filepath"
	"testing"

	"telar/internal/db"
)

// TestRunPausesAtExtractThenResumes is a hermetic end-to-end test of the
// orchestrator with no external binaries required: a single empty
// "design.png" is routed by extension alone (diagnose.go and ingest.go never
// inspect file content), so neither `lit` nor poppler-utils are ever
// invoked. It exercises ingest->diagnose->liteparse(no-op)->payload->extract
// down to the WaitingExtract pause, then hand-writes a fixture
// extraction.json and calls Run again to verify it resumes through
// vault.Run.
func TestRunPausesAtExtractThenResumes(t *testing.T) {
	inputDir := t.TempDir()
	vaultDir := t.TempDir()

	conn, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	if err := os.WriteFile(filepath.Join(inputDir, "design.png"), nil, 0o644); err != nil {
		t.Fatal(err)
	}

	result, err := Run(inputDir, vaultDir, "es", false, "", conn, nil)
	if err != nil {
		t.Fatalf("first Run: %v", err)
	}
	if !result.WaitingExtract {
		t.Fatalf("expected WaitingExtract=true, got %+v", result)
	}
	if result.PromptPath == "" {
		t.Fatal("expected a non-empty PromptPath")
	}
	if _, err := os.Stat(result.PromptPath); err != nil {
		t.Fatalf("expected prompt package at %s: %v", result.PromptPath, err)
	}

	for _, want := range []string{"ingest", "diagnose", "parse_local", "build_payload"} {
		if !stageDone(result.Stages, want) {
			t.Errorf("expected stage %q done before extract, stages=%+v", want, result.Stages)
		}
	}
	if stageDone(result.Stages, "extract") {
		t.Error("extract should not be marked done while waiting")
	}

	extractionPath := filepath.Join(inputDir, "_preprocesamiento", "extraction.json")
	fixture := `{
		"objetivo": "Optimizar la gestión",
		"alcance": "Todo el almacén",
		"limites_exclusiones": "Ninguno",
		"actores": [],
		"historias_usuario": [{"id": "HU-001", "rol": "almacenista", "necesidad": "ver stock", "beneficio": "decidir"}],
		"requisitos_funcionales": [],
		"requisitos_no_funcionales": [],
		"restricciones_tecnicas": "Ninguna",
		"glosario": [],
		"riesgos_supuestos": []
	}`
	if err := os.WriteFile(extractionPath, []byte(fixture), 0o644); err != nil {
		t.Fatal(err)
	}

	result2, err := Run(inputDir, vaultDir, "es", false, "", conn, nil)
	if err != nil {
		t.Fatalf("second Run: %v", err)
	}
	if result2.WaitingExtract {
		t.Fatalf("expected to proceed past extract, got %+v", result2)
	}
	if !result2.Done {
		t.Fatalf("expected Done=true, got %+v", result2)
	}
	if _, err := os.Stat(filepath.Join(result2.VaultDir, "manifest.json")); err != nil {
		t.Errorf("expected manifest.json in vault dir: %v", err)
	}
	if _, err := os.Stat(filepath.Join(result2.VaultDir, "21 - Historias de usuario", "HU-001 - almacenista.md")); err != nil {
		t.Errorf("expected HU-001 note: %v", err)
	}

	var storyCount int
	if err := conn.QueryRow(`SELECT COUNT(*) FROM stories WHERE hu_id = 'HU-001'`).Scan(&storyCount); err != nil {
		t.Fatalf("query stories: %v", err)
	}
	if storyCount != 1 {
		t.Errorf("expected 1 seeded story for HU-001, got %d", storyCount)
	}
}

// TestRunProgressCallback verifies the ProgressFunc hook fires "running"
// then the correct terminal status for every stage reached, in state.Stages
// order, across both the paused-at-extract call and the resuming call.
func TestRunProgressCallback(t *testing.T) {
	inputDir := t.TempDir()
	vaultDir := t.TempDir()

	conn, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	if err := os.WriteFile(filepath.Join(inputDir, "design.png"), nil, 0o644); err != nil {
		t.Fatal(err)
	}

	var events []string
	record := func(stage, status string) { events = append(events, stage+":"+status) }

	if _, err := Run(inputDir, vaultDir, "es", false, "", conn, record); err != nil {
		t.Fatalf("first Run: %v", err)
	}
	wantFirst := []string{
		"ingest:running", "ingest:done",
		"diagnose:running", "diagnose:done",
		"parse_local:running", "parse_local:done",
		"build_payload:running", "build_payload:done",
		"extract:running", "extract:waiting",
	}
	if !equalSlices(events, wantFirst) {
		t.Fatalf("first Run events = %v, want %v", events, wantFirst)
	}

	extractionPath := filepath.Join(inputDir, "_preprocesamiento", "extraction.json")
	fixture := `{
		"objetivo": "Optimizar la gestión",
		"alcance": "Todo el almacén",
		"limites_exclusiones": "Ninguno",
		"actores": [],
		"historias_usuario": [{"id": "HU-001", "rol": "almacenista", "necesidad": "ver stock", "beneficio": "decidir"}],
		"requisitos_funcionales": [],
		"requisitos_no_funcionales": [],
		"restricciones_tecnicas": "Ninguna",
		"glosario": [],
		"riesgos_supuestos": []
	}`
	if err := os.WriteFile(extractionPath, []byte(fixture), 0o644); err != nil {
		t.Fatal(err)
	}

	events = nil
	if _, err := Run(inputDir, vaultDir, "es", false, "", conn, record); err != nil {
		t.Fatalf("second Run: %v", err)
	}
	wantSecond := []string{
		"ingest:running", "ingest:done",
		"diagnose:running", "diagnose:done",
		"parse_local:running", "parse_local:done",
		"build_payload:running", "build_payload:done",
		"extract:running", "extract:done",
		"generate_vault:running", "generate_vault:done",
	}
	if !equalSlices(events, wantSecond) {
		t.Fatalf("second Run events = %v, want %v", events, wantSecond)
	}
}

func equalSlices(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func stageDone(stages []StageStatus, name string) bool {
	for _, s := range stages {
		if s.Stage == name {
			return s.Done
		}
	}
	return false
}
