package vault

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteReviewNoteWritesFileAndManifestEntry(t *testing.T) {
	vaultDir := t.TempDir()

	content, err := RenderValidacion(ValidacionView{
		HUID: "HU-001", HUNoteLink: "21 - Historias de usuario/HU-001 - almacenista",
		TotalScore: 14, Readiness: "ready",
		Dimensions: []DimensionScoreView{{Name: "persona_clarity", Score: 2, Comment: "clara"}},
	})
	if err != nil {
		t.Fatalf("render: %v", err)
	}

	notePath, err := WriteReviewNote(vaultDir, "HU-001", "validate", content)
	if err != nil {
		t.Fatalf("WriteReviewNote: %v", err)
	}

	wantPath, err := ReviewNotePath(vaultDir, "HU-001", "validate")
	if err != nil {
		t.Fatalf("ReviewNotePath: %v", err)
	}
	if notePath != wantPath {
		t.Errorf("notePath = %q, want %q", notePath, wantPath)
	}

	data, err := os.ReadFile(notePath)
	if err != nil {
		t.Fatalf("read note: %v", err)
	}
	if !strings.Contains(string(data), "persona_clarity") || !strings.Contains(string(data), "HU-001 - almacenista") {
		t.Errorf("note content missing expected fields:\n%s", data)
	}

	entries := readManifest(t, vaultDir)
	if len(entries) != 1 {
		t.Fatalf("expected 1 manifest entry, got %d: %+v", len(entries), entries)
	}
	if entries[0].ID != "HU-001-validate" || len(entries[0].Enlaces) != 1 || entries[0].Enlaces[0] != "HU-001" {
		t.Errorf("unexpected manifest entry: %+v", entries[0])
	}
}

func TestWriteReviewNoteUpsertsByID(t *testing.T) {
	vaultDir := t.TempDir()

	if _, err := WriteReviewNote(vaultDir, "HU-001", "validate", "v1"); err != nil {
		t.Fatalf("first write: %v", err)
	}
	if _, err := WriteReviewNote(vaultDir, "HU-001", "validate", "v2"); err != nil {
		t.Fatalf("second write (force re-run): %v", err)
	}

	entries := readManifest(t, vaultDir)
	if len(entries) != 1 {
		t.Fatalf("expected re-running the same mode to upsert, not append — got %d entries", len(entries))
	}

	notePath, _ := ReviewNotePath(vaultDir, "HU-001", "validate")
	data, err := os.ReadFile(notePath)
	if err != nil {
		t.Fatalf("read note: %v", err)
	}
	if string(data) != "v2" {
		t.Errorf("expected note to be overwritten with v2, got %q", data)
	}
}

func TestWriteReviewNoteMultipleModesCoexist(t *testing.T) {
	vaultDir := t.TempDir()

	for _, mode := range []string{"validate", "translate", "document", "edge_cases"} {
		if _, err := WriteReviewNote(vaultDir, "HU-001", mode, "contenido de "+mode); err != nil {
			t.Fatalf("write %s: %v", mode, err)
		}
	}

	entries := readManifest(t, vaultDir)
	if len(entries) != 4 {
		t.Fatalf("expected 4 distinct manifest entries (one per mode), got %d: %+v", len(entries), entries)
	}

	seen := map[string]bool{}
	for _, e := range entries {
		seen[e.ID] = true
	}
	for _, want := range []string{"HU-001-validate", "HU-001-translate", "HU-001-document", "HU-001-edge_cases"} {
		if !seen[want] {
			t.Errorf("expected manifest entry %q, got %+v", want, entries)
		}
	}
}

func TestWriteReviewNoteUnknownMode(t *testing.T) {
	if _, err := WriteReviewNote(t.TempDir(), "HU-001", "bogus", "x"); err == nil {
		t.Fatal("expected error for unknown mode")
	}
}

func readManifest(t *testing.T, vaultDir string) []manifestEntry {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(vaultDir, "manifest.json"))
	if err != nil {
		t.Fatalf("read manifest.json: %v", err)
	}
	var entries []manifestEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		t.Fatalf("parse manifest.json: %v", err)
	}
	return entries
}
