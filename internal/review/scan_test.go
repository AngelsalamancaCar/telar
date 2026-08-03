package review

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"telar/internal/config"
	"telar/internal/db"
	"telar/internal/state"
	"telar/internal/vault"
)

const fixtureHUNote = `---
id: HU-001
tipo: historia-usuario
tags: [historia-usuario]
estado: extraido
---

# HU-001 — Como Cliente quiero comprar productos para ahorrar tiempo

**Criterios de aceptación**

- Puedo ver el carrito
- Puedo pagar con tarjeta

## Relacionado
- Objetivo: [[10 - Objetivo]]
`

func writeFixturePlatform(t *testing.T, vaultDir string) (platformDir string) {
	t.Helper()
	platformDir = filepath.Join(vaultDir, "Plataforma-Demo")
	notesDir := filepath.Join(platformDir, "21 - Historias de usuario")
	if err := os.MkdirAll(notesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	notePath := filepath.Join(notesDir, "HU-001 - Cliente.md")
	if err := os.WriteFile(notePath, []byte(fixtureHUNote), 0o644); err != nil {
		t.Fatal(err)
	}

	manifest := []manifestEntry{
		{ID: "HU-001", Tipo: "historia-usuario", Ruta: "21 - Historias de usuario/HU-001 - Cliente.md"},
	}
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(platformDir, "manifest.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	return platformDir
}

func TestScanVaultCreatesStory(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	vaultDir := t.TempDir()
	platformDir := writeFixturePlatform(t, vaultDir)

	created, updated, err := ScanVault(conn, vaultDir)
	if err != nil {
		t.Fatalf("ScanVault: %v", err)
	}
	if created != 1 || updated != 0 {
		t.Fatalf("created=%d updated=%d, want 1/0", created, updated)
	}

	story, err := GetStory(conn, "Plataforma-Demo_HU-001")
	if err != nil {
		t.Fatalf("GetStory: %v", err)
	}
	if story.Persona != "Cliente" || story.Goal != "comprar productos" || story.Value != "ahorrar tiempo" {
		t.Errorf("parsed fields wrong: %+v", story)
	}
	if story.Criteria != "Puedo ver el carrito\nPuedo pagar con tarjeta" {
		t.Errorf("criteria = %q", story.Criteria)
	}
	if story.Status != "draft" || story.Completeness != 0 {
		t.Errorf("expected a fresh draft story, got status=%q completeness=%d", story.Status, story.Completeness)
	}
	if story.VaultDir != platformDir {
		t.Errorf("vault_dir = %q, want %q", story.VaultDir, platformDir)
	}
}

func TestScanVaultRefreshesWithoutClobberingProgress(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	vaultDir := t.TempDir()
	platformDir := writeFixturePlatform(t, vaultDir)

	if _, _, err := ScanVault(conn, vaultDir); err != nil {
		t.Fatalf("first scan: %v", err)
	}
	if err := SetStoryStatus(conn, "Plataforma-Demo_HU-001", "validated"); err != nil {
		t.Fatalf("SetStoryStatus: %v", err)
	}
	if err := SetCompleteness(conn, "Plataforma-Demo_HU-001", 80); err != nil {
		t.Fatalf("SetCompleteness: %v", err)
	}

	// Hand-edit the note, then rescan.
	editedNote := []byte(`# HU-001 — Como Cliente quiero comprar productos rápido para ahorrar tiempo

**Criterios de aceptación**

- Puedo ver el carrito
`)
	notePath := filepath.Join(platformDir, "21 - Historias de usuario", "HU-001 - Cliente.md")
	if err := os.WriteFile(notePath, editedNote, 0o644); err != nil {
		t.Fatal(err)
	}

	created, updated, err := ScanVault(conn, vaultDir)
	if err != nil {
		t.Fatalf("second scan: %v", err)
	}
	if created != 0 || updated != 1 {
		t.Fatalf("created=%d updated=%d, want 0/1", created, updated)
	}

	story, err := GetStory(conn, "Plataforma-Demo_HU-001")
	if err != nil {
		t.Fatalf("GetStory: %v", err)
	}
	if story.Goal != "comprar productos rápido" {
		t.Errorf("goal not refreshed: %q", story.Goal)
	}
	if story.Status != "validated" || story.Completeness != 80 {
		t.Errorf("rescan clobbered review progress: status=%q completeness=%d", story.Status, story.Completeness)
	}
}

// TestScanVaultRoundTripV2 renders a v2 extraction with the real vault
// templates, scans it back, and checks every new field survives the trip —
// the fragility scan.go's old H1-regex-only parsing had is exactly what
// this guards against.
func TestScanVaultRoundTripV2(t *testing.T) {
	conn := openTestDB(t)
	outputBase := t.TempDir()

	cfg := config.NewPipelineConfig(t.TempDir(), "es")
	if err := cfg.EnsureDirs(); err != nil {
		t.Fatal(err)
	}
	st, err := state.Load(cfg.StatePath())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := vault.Run(cfg, st, fixtureExtraction(), outputBase); err != nil {
		t.Fatalf("vault.Run: %v", err)
	}

	created, _, err := ScanVault(conn, outputBase)
	if err != nil {
		t.Fatalf("ScanVault: %v", err)
	}
	if created != 2 {
		t.Fatalf("created = %d, want 2", created)
	}

	s1, err := GetStory(conn, "Plataforma-Optimizar-La-Gestión-De_HU-001")
	if err != nil {
		t.Fatalf("GetStory HU-001: %v", err)
	}
	if s1.Persona != "almacenista" || s1.Goal != "ver el stock" || s1.Value != "tomar decisiones" {
		t.Errorf("persona/goal/value wrong: %+v", s1)
	}
	if s1.Priority != "must" || s1.Estimate != "S" {
		t.Errorf("priority/estimate wrong: priority=%q estimate=%q", s1.Priority, s1.Estimate)
	}
	if s1.Criteria != "Dado que hay stock, cuando lo consulto, entonces lo veo" {
		t.Errorf("criteria = %q", s1.Criteria)
	}
	if !strings.Contains(s1.Technical, "inventario") {
		t.Errorf("technical = %q, want componentes to survive", s1.Technical)
	}

	s2, err := GetStory(conn, "Plataforma-Optimizar-La-Gestión-De_HU-002")
	if err != nil {
		t.Fatalf("GetStory HU-002: %v", err)
	}
	var deps []string
	if err := json.Unmarshal([]byte(s2.Dependencies), &deps); err != nil {
		t.Fatalf("dependencies %q: %v", s2.Dependencies, err)
	}
	if len(deps) != 1 || deps[0] != "HU-001" {
		t.Errorf("dependencies = %v, want [HU-001]", deps)
	}
}

func TestParseFrontmatterQuotedEscapes(t *testing.T) {
	note := "---\n" +
		"rol: \"analista \\\"senior\\\" de C:\\\\datos\"\n" +
		"dependencias: [HU-001, HU-002]\n" +
		"---\n\nbody\n"
	scalars, lists := parseFrontmatter(note)
	if got := scalars["rol"]; got != `analista "senior" de C:\datos` {
		t.Errorf("rol = %q", got)
	}
	if got := lists["dependencias"]; len(got) != 2 || got[0] != "HU-001" || got[1] != "HU-002" {
		t.Errorf("dependencias = %v", got)
	}
}

func TestScanVaultIgnoresNonPlatformFolders(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	vaultDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(vaultDir, "Not-A-Platform"), 0o755); err != nil {
		t.Fatal(err)
	}

	created, updated, err := ScanVault(conn, vaultDir)
	if err != nil {
		t.Fatalf("ScanVault: %v", err)
	}
	if created != 0 || updated != 0 {
		t.Fatalf("created=%d updated=%d, want 0/0", created, updated)
	}
}
