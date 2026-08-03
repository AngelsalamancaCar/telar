// Phase 3: writing internal/review's per-story outputs back into the vault
// as additional notes alongside the ones vault.Run already wrote.
// Deliberately separate from Run(): these
// notes are written incrementally, one mode at a time, long after Run() has
// already returned and marked "generate_vault" done — so each call here
// re-reads/re-writes only its own note + manifest entry, never touching the
// 00-60 ingestion-owned notes.
package vault

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"telar/internal/state"
)

// reviewSection describes one review-pipeline mode's vault placement.
// Numbered 70+ to stay visually and numerically distinct from the
// ingestion pipeline's 00-60 sections — this range is owned exclusively by
// internal/review, never regenerated wholesale the way 00-60 is.
type reviewSection struct {
	Dir, Tipo, Sufijo string
}

var reviewSections = map[string]reviewSection{
	"validate":   {"70 - Validación de historias", "validacion", "Validación"},
	"translate":  {"71 - Especificaciones técnicas", "spec-tecnico", "Spec"},
	"document":   {"72 - Documentación técnica", "documentacion-tecnica", "Código"},
	"edge_cases": {"73 - Casos borde", "casos-borde", "Casos borde"},
}

// DimensionScoreView is one named dimension in a ValidacionView.
type DimensionScoreView struct {
	Name    string
	Score   int
	Comment string
}

// ValidacionView is validacion.tmpl's render context.
type ValidacionView struct {
	HUID                 string
	HUNoteLink           string // wikilink target, e.g. "21 - Historias de usuario/HU-001 - almacenista"
	TotalScore           int
	Readiness            string
	Dimensions           []DimensionScoreView
	BlockingIssues       []string
	RecommendedAdditions []string
	RewrittenGoal        string
}

// MarkdownNoteView is spec.tmpl's and documentacion.tmpl's shared render
// context — both modes produce a markdown body with nothing else to embed.
type MarkdownNoteView struct {
	HUID       string
	HUNoteLink string
	Body       string
}

// EdgeCaseView is one row in an EdgeCasesView.
type EdgeCaseView struct {
	ID, Category, Description, Expected, Risk, TestType string
}

// EdgeCasesView is casos_borde.tmpl's render context.
type EdgeCasesView struct {
	HUID       string
	HUNoteLink string
	Cases      []EdgeCaseView
}

func RenderValidacion(v ValidacionView) (string, error) { return render("validacion.tmpl", v) }
func RenderSpec(v MarkdownNoteView) (string, error)     { return render("spec.tmpl", v) }
func RenderDocumentacion(v MarkdownNoteView) (string, error) {
	return render("documentacion.tmpl", v)
}
func RenderCasosBorde(v EdgeCasesView) (string, error) { return render("casos_borde.tmpl", v) }

// manifestMu serializes manifest.json read-modify-write cycles — review
// modes for different stories can complete concurrently (separate HTTP
// requests), and AtomicWriteBytes only makes one write atomic, not the
// read-then-write around it.
var manifestMu sync.Mutex

// ReviewNotePath returns the path WriteReviewNote would write to for
// (huID, mode), without writing anything — used to report a note's
// location for outputs that were already persisted in an earlier call.
func ReviewNotePath(vaultDir, huID, mode string) (string, error) {
	section, ok := reviewSections[mode]
	if !ok {
		return "", fmt.Errorf("unknown review mode %q", mode)
	}
	return filepath.Join(vaultDir, section.Dir, huID+" - "+section.Sufijo+".md"), nil
}

// WriteReviewNote renders content into vaultDir's review-pipeline subfolder
// for mode (huID + mode identify the note) and upserts its manifest.json
// entry by id. Safe to call repeatedly — re-running a mode (force) just
// overwrites its own note and manifest entry, never anyone else's.
func WriteReviewNote(vaultDir, huID, mode, content string) (string, error) {
	notePath, err := ReviewNotePath(vaultDir, huID, mode)
	if err != nil {
		return "", err
	}
	section := reviewSections[mode]
	if err := state.AtomicWriteBytes(notePath, []byte(content)); err != nil {
		return "", err
	}

	rel, err := filepath.Rel(vaultDir, notePath)
	if err != nil {
		return "", err
	}
	entry := manifestEntry{
		ID:      huID + "-" + mode,
		Tipo:    section.Tipo,
		Ruta:    filepath.ToSlash(rel),
		Titulo:  huID + " — " + section.Sufijo,
		Enlaces: []string{huID},
	}
	if err := upsertManifestEntry(vaultDir, entry); err != nil {
		return "", err
	}
	return notePath, nil
}

func upsertManifestEntry(vaultDir string, entry manifestEntry) error {
	manifestMu.Lock()
	defer manifestMu.Unlock()

	manifestPath := filepath.Join(vaultDir, "manifest.json")
	var entries []manifestEntry
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		if !os.IsNotExist(err) {
			return err
		}
	} else if err := json.Unmarshal(data, &entries); err != nil {
		return fmt.Errorf("parse existing manifest.json: %w", err)
	}

	replaced := false
	for i, e := range entries {
		if e.ID == entry.ID {
			entries[i] = entry
			replaced = true
			break
		}
	}
	if !replaced {
		entries = append(entries, entry)
	}
	return state.AtomicWrite(manifestPath, entries)
}
