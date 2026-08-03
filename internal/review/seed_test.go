package review

import (
	"database/sql"
	"path/filepath"
	"testing"

	"telar/internal/db"
	"telar/internal/schema"
)

func fixtureExtraction() *schema.ExtraccionDiseno {
	return &schema.ExtraccionDiseno{
		Objetivo: "Optimizar la gestión de inventario",
		HistoriasUsuario: []schema.HistoriaUsuario{
			{ID: "HU-001", Rol: "almacenista", Necesidad: "ver el stock", Beneficio: "tomar decisiones",
				Prioridad: "must", Estimacion: "S",
				CriteriosAceptacion: []schema.CriterioAceptacion{
					{Dado: "que hay stock", Cuando: "lo consulto", Entonces: "lo veo"},
				},
				Tecnica: schema.AspectosTecnicos{ComponentesAfectados: []string{"inventario"}}},
			{ID: "HU-002", Rol: "comprador", Necesidad: "pedir reposición", Beneficio: "evitar quiebres",
				Dependencias: []string{"HU-001"}},
		},
	}
}

func openTestDB(t *testing.T) *sql.DB {
	conn, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

func TestSeedStoriesOneRowPerHU(t *testing.T) {
	conn := openTestDB(t)
	vaultDir := filepath.Join(t.TempDir(), "Plataforma-Gestion-De-Inventario")

	if err := SeedStories(conn, fixtureExtraction(), vaultDir, "es"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	stories, err := ListStories(conn)
	if err != nil {
		t.Fatalf("list stories: %v", err)
	}
	if len(stories) != 2 {
		t.Fatalf("expected 2 stories, got %d: %+v", len(stories), stories)
	}

	got, err := GetStory(conn, stories[0].ID)
	if err != nil {
		t.Fatalf("get story: %v", err)
	}
	if got.Persona == "" || got.Goal == "" || got.SourceNotePath == "" {
		t.Errorf("expected persona/goal/source_note_path to be populated: %+v", got)
	}
}

func TestSeedStoriesIdempotent(t *testing.T) {
	conn := openTestDB(t)
	vaultDir := filepath.Join(t.TempDir(), "Plataforma-Gestion-De-Inventario")
	extraction := fixtureExtraction()

	if err := SeedStories(conn, extraction, vaultDir, "es"); err != nil {
		t.Fatalf("first seed: %v", err)
	}
	if err := SeedStories(conn, extraction, vaultDir, "es"); err != nil {
		t.Fatalf("second seed: %v", err)
	}

	stories, err := ListStories(conn)
	if err != nil {
		t.Fatalf("list stories: %v", err)
	}
	if len(stories) != 2 {
		t.Fatalf("expected re-seeding to stay idempotent, got %d stories", len(stories))
	}
}

func TestSeedStoriesCollisionSafeAcrossVaultDirs(t *testing.T) {
	conn := openTestDB(t)
	extraction := fixtureExtraction()

	// Two distinct ingestion runs that happen to resolve to the exact same
	// platformName (e.g. re-run after the vault folder was renamed/moved,
	// or an unrelated platform with the same first 4 words in its
	// objetivo) must not collide on `stories.id`.
	vaultDirA := filepath.Join(t.TempDir(), "Plataforma-Gestion-De-Inventario")
	vaultDirB := filepath.Join(t.TempDir(), "Plataforma-Gestion-De-Inventario")

	if err := SeedStories(conn, extraction, vaultDirA, "es"); err != nil {
		t.Fatalf("seed A: %v", err)
	}
	if err := SeedStories(conn, extraction, vaultDirB, "es"); err != nil {
		t.Fatalf("seed B: %v", err)
	}

	stories, err := ListStories(conn)
	if err != nil {
		t.Fatalf("list stories: %v", err)
	}
	// 2 HUs x 2 distinct vault dirs = 4 distinct stories, not 2.
	if len(stories) != 4 {
		t.Fatalf("expected 4 collision-safe stories across 2 vault dirs, got %d: %+v", len(stories), stories)
	}

	platforms := map[string]bool{}
	for _, s := range stories {
		platforms[s.Platform] = true
	}
	if len(platforms) != 2 {
		t.Fatalf("expected 2 distinct platform ids, got %d: %v", len(platforms), platforms)
	}
}
