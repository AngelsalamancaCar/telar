package review

import (
	"path/filepath"
	"testing"

	"telar/internal/schema"
)

func TestLatestOutputsByModeReturnsHighestVersionPerMode(t *testing.T) {
	conn := openTestDB(t)
	vaultDir := filepath.Join(t.TempDir(), "Plataforma-Gestion-De-Inventario")

	extraction := &schema.ExtraccionDiseno{
		Objetivo: "Optimizar la gestión de inventario",
		HistoriasUsuario: []schema.HistoriaUsuario{
			{ID: "HU-001", Rol: "almacenista", Necesidad: "ver el stock", Beneficio: "tomar decisiones"},
		},
	}
	if err := SeedStories(conn, extraction, vaultDir, "es"); err != nil {
		t.Fatalf("seed: %v", err)
	}
	stories, err := ListStories(conn)
	if err != nil || len(stories) != 1 {
		t.Fatalf("list stories: %v (%d)", err, len(stories))
	}
	storyID := stories[0].ID

	// validate: two versions, expect v2 to win.
	if _, err := InsertOutput(conn, storyID, ModeValidate, []byte(`{"v":1}`), ""); err != nil {
		t.Fatalf("insert validate v1: %v", err)
	}
	if _, err := InsertOutput(conn, storyID, ModeValidate, []byte(`{"v":2}`), ""); err != nil {
		t.Fatalf("insert validate v2: %v", err)
	}
	// translate: single version.
	if _, err := InsertOutput(conn, storyID, ModeTranslate, nil, "spec text"); err != nil {
		t.Fatalf("insert translate: %v", err)
	}
	// document/edge_cases: left empty on purpose.

	out, err := LatestOutputsByMode(conn, storyID)
	if err != nil {
		t.Fatalf("LatestOutputsByMode: %v", err)
	}

	if len(out) != 2 {
		t.Fatalf("expected outputs for exactly 2 modes, got %d: %+v", len(out), out)
	}
	v, ok := out[ModeValidate]
	if !ok {
		t.Fatalf("expected a validate output")
	}
	if v.Version != 2 {
		t.Errorf("expected validate latest version 2, got %d", v.Version)
	}
	if string(v.OutputJSON) != `{"v":2}` {
		t.Errorf("expected validate v2 payload, got %q", v.OutputJSON)
	}

	tr, ok := out[ModeTranslate]
	if !ok {
		t.Fatalf("expected a translate output")
	}
	if tr.OutputText != "spec text" {
		t.Errorf("expected translate output text, got %q", tr.OutputText)
	}

	if _, ok := out[ModeDocument]; ok {
		t.Errorf("expected no document output")
	}
}
