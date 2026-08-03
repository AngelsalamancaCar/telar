// Package promptlib manages per-vault prompt overrides (Phase D,
// fableplan.md) against internal/db/schema.go's prompt_overrides table.
// It is shared by internal/extract and internal/review — both prepare
// hand-off packages from a template but otherwise don't depend on each
// other, and "extract" isn't one of review.Mode's four values, so the
// override CRUD lives here instead of inside either package.
package promptlib

import (
	"database/sql"
	"fmt"
	"slices"
	"strings"
)

// Mode is one of the five hand-off templates telar can prepare.
type Mode string

const (
	ModeExtract   Mode = "extract"
	ModeValidate  Mode = "validate"
	ModeTranslate Mode = "translate"
	ModeDocument  Mode = "document"
	ModeEdgeCases Mode = "edge_cases"
)

// Modes lists every overridable prompt, in the order the Library UI shows them.
var Modes = []Mode{ModeExtract, ModeValidate, ModeTranslate, ModeDocument, ModeEdgeCases}

// PlaceholderCounts is the exact number of %s verbs each mode's template
// must contain, enforced on every override save. Review modes interpolate
// (language, result path, input JSON) via fmt.Sprintf; extract's template
// only interpolates language — its document list and JSON schema are
// appended to the package separately, not via Sprintf.
var PlaceholderCounts = map[Mode]int{
	ModeExtract:   1,
	ModeValidate:  3,
	ModeTranslate: 3,
	ModeDocument:  3,
	ModeEdgeCases: 3,
}

// ValidMode reports whether mode is one of the five supported prompts.
func ValidMode(mode Mode) bool {
	return slices.Contains(Modes, mode)
}

// Override is one prompt_overrides row.
type Override struct {
	ID        int64
	Mode      Mode
	Name      string
	Body      string
	Active    bool
	CreatedAt string
	UpdatedAt string
}

// Active returns the currently active override for mode, or nil if the
// builtin template is in effect (no row, not an error).
func Active(conn *sql.DB, mode Mode) (*Override, error) {
	row := conn.QueryRow(`
		SELECT id, mode, name, body, active, created_at, updated_at
		FROM prompt_overrides WHERE mode = ? AND active = 1`, string(mode))
	return scanOverride(row)
}

// Set validates body's placeholder count against PlaceholderCounts,
// deactivates mode's current override (if any), and inserts a new active
// row — edits are append-only, so past bodies survive in History.
func Set(conn *sql.DB, mode Mode, name, body string) (*Override, error) {
	if !ValidMode(mode) {
		return nil, fmt.Errorf("unsupported mode: %q", mode)
	}
	want := PlaceholderCounts[mode]
	if got := strings.Count(body, "%s"); got != want {
		return nil, fmt.Errorf("body must contain exactly %d %%s placeholder(s), found %d", want, got)
	}

	tx, err := conn.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`UPDATE prompt_overrides SET active = 0, updated_at = datetime('now') WHERE mode = ? AND active = 1`, string(mode)); err != nil {
		return nil, err
	}

	row := tx.QueryRow(`
		INSERT INTO prompt_overrides (mode, name, body, active) VALUES (?, ?, ?, 1)
		RETURNING id, created_at, updated_at`, string(mode), name, body)
	o := &Override{Mode: mode, Name: name, Body: body, Active: true}
	if err := row.Scan(&o.ID, &o.CreatedAt, &o.UpdatedAt); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return o, nil
}

// Delete deactivates mode's current override, reverting to the builtin
// template. A no-op if none is active.
func Delete(conn *sql.DB, mode Mode) error {
	_, err := conn.Exec(`UPDATE prompt_overrides SET active = 0, updated_at = datetime('now') WHERE mode = ? AND active = 1`, string(mode))
	return err
}

// History returns mode's past (deactivated) overrides, most recently
// updated first.
func History(conn *sql.DB, mode Mode) ([]Override, error) {
	rows, err := conn.Query(`
		SELECT id, mode, name, body, active, created_at, updated_at
		FROM prompt_overrides WHERE mode = ? AND active = 0
		ORDER BY updated_at DESC, id DESC`, string(mode))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Override
	for rows.Next() {
		o, err := scanOverride(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *o)
	}
	return out, rows.Err()
}

func scanOverride(row interface{ Scan(...any) error }) (*Override, error) {
	var o Override
	var active int
	if err := row.Scan(&o.ID, &o.Mode, &o.Name, &o.Body, &active, &o.CreatedAt, &o.UpdatedAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	o.Active = active == 1
	return &o, nil
}
