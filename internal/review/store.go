package review

import (
	"database/sql"
	"encoding/json"
	"fmt"
)

// Story mirrors a `stories` row. Dependencies and Technical carry the raw
// JSON blobs their columns store (`[]` / `{}` when empty).
type Story struct {
	ID             string
	Platform       string
	HUID           string
	VaultDir       string
	Language       string
	Status         string
	Persona        string
	Goal           string
	Value          string
	Criteria       string
	Priority       string
	Estimate       string
	Dependencies   string
	Technical      string
	DomainTags     string
	TemplateData   string
	Completeness   int
	SourceNotePath string
	CreatedAt      string
	UpdatedAt      string
}

const storyColumns = `id, platform, hu_id, vault_dir, language, status, persona, goal, value, criteria,
	priority, estimate, dependencies, technical,
	domain_tags, template_data, completeness, source_note_path, created_at, updated_at`

func scanStory(row interface{ Scan(...any) error }) (*Story, error) {
	var s Story
	if err := row.Scan(
		&s.ID, &s.Platform, &s.HUID, &s.VaultDir, &s.Language, &s.Status,
		&s.Persona, &s.Goal, &s.Value, &s.Criteria,
		&s.Priority, &s.Estimate, &s.Dependencies, &s.Technical,
		&s.DomainTags, &s.TemplateData, &s.Completeness, &s.SourceNotePath,
		&s.CreatedAt, &s.UpdatedAt,
	); err != nil {
		return nil, err
	}
	return &s, nil
}

// GetStory fetches one story by its primary key.
func GetStory(conn *sql.DB, id string) (*Story, error) {
	row := conn.QueryRow(`SELECT `+storyColumns+` FROM stories WHERE id = ?`, id)
	s, err := scanStory(row)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("not found")
		}
		return nil, err
	}
	return s, nil
}

// ListStories returns every story, ordered for stable display.
func ListStories(conn *sql.DB) ([]Story, error) {
	rows, err := conn.Query(`SELECT ` + storyColumns + ` FROM stories ORDER BY platform, hu_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Story
	for rows.Next() {
		s, err := scanStory(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *s)
	}
	return out, rows.Err()
}

// LatestOutput returns the highest-version story_outputs row for
// (storyID, mode), or ok=false if none exists yet.
func LatestOutput(conn *sql.DB, storyID string, mode Mode) (*Output, bool, error) {
	row := conn.QueryRow(`
		SELECT version, output_json, output_text, created_at
		FROM story_outputs WHERE story_id = ? AND mode = ?
		ORDER BY version DESC LIMIT 1`, storyID, string(mode))

	var o Output
	var outJSON, outText sql.NullString
	o.Mode = mode
	if err := row.Scan(&o.Version, &outJSON, &outText, &o.CreatedAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, false, nil
		}
		return nil, false, err
	}
	if outJSON.Valid {
		o.OutputJSON = json.RawMessage(outJSON.String)
	}
	if outText.Valid {
		o.OutputText = outText.String
	}
	return &o, true, nil
}

// LatestOutputsByMode returns the latest output for every mode that has one,
// via a single windowed query rather than one round trip per mode.
func LatestOutputsByMode(conn *sql.DB, storyID string) (map[Mode]*Output, error) {
	rows, err := conn.Query(`
		SELECT mode, version, output_json, output_text, created_at FROM (
			SELECT *, ROW_NUMBER() OVER (PARTITION BY mode ORDER BY version DESC) rn
			FROM story_outputs WHERE story_id = ?
		) WHERE rn = 1`, storyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := map[Mode]*Output{}
	for rows.Next() {
		var mode string
		var o Output
		var outJSON, outText sql.NullString
		if err := rows.Scan(&mode, &o.Version, &outJSON, &outText, &o.CreatedAt); err != nil {
			return nil, err
		}
		o.Mode = Mode(mode)
		if outJSON.Valid {
			o.OutputJSON = json.RawMessage(outJSON.String)
		}
		if outText.Valid {
			o.OutputText = outText.String
		}
		out[o.Mode] = &o
	}
	return out, rows.Err()
}

// ListDoneModes returns, for every story with at least one persisted
// output, the set of modes that have one — a single query so the Pipeline
// board can show per-mode progress without round-tripping per story.
func ListDoneModes(conn *sql.DB) (map[string][]string, error) {
	rows, err := conn.Query(`SELECT DISTINCT story_id, mode FROM story_outputs`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := map[string][]string{}
	for rows.Next() {
		var id, mode string
		if err := rows.Scan(&id, &mode); err != nil {
			return nil, err
		}
		out[id] = append(out[id], mode)
	}
	return out, rows.Err()
}

// InsertOutput appends a new version for (storyID, mode) — story_outputs is
// append-only, so re-running a mode never destroys the previous result.
func InsertOutput(conn *sql.DB, storyID string, mode Mode, outputJSON json.RawMessage, outputText string) (*Output, error) {
	var maxVersion int
	row := conn.QueryRow(`SELECT COALESCE(MAX(version), 0) FROM story_outputs WHERE story_id = ? AND mode = ?`, storyID, string(mode))
	if err := row.Scan(&maxVersion); err != nil {
		return nil, err
	}
	version := maxVersion + 1

	var jsonVal, textVal any
	if len(outputJSON) > 0 {
		jsonVal = string(outputJSON)
	}
	if outputText != "" {
		textVal = outputText
	}

	row = conn.QueryRow(
		`INSERT INTO story_outputs (story_id, mode, version, output_json, output_text) VALUES (?, ?, ?, ?, ?) RETURNING created_at`,
		storyID, string(mode), version, jsonVal, textVal,
	)
	var createdAt string
	if err := row.Scan(&createdAt); err != nil {
		return nil, err
	}

	return &Output{Mode: mode, Version: version, OutputJSON: outputJSON, OutputText: outputText, CreatedAt: createdAt}, nil
}

// SetStoryStatus advances a story's review stage.
func SetStoryStatus(conn *sql.DB, id, status string) error {
	_, err := conn.Exec(`UPDATE stories SET status = ?, updated_at = datetime('now') WHERE id = ?`, status, id)
	return err
}

// SetCompleteness records validate's total_score, scaled to 0-100.
func SetCompleteness(conn *sql.DB, id string, completeness int) error {
	_, err := conn.Exec(`UPDATE stories SET completeness = ?, updated_at = datetime('now') WHERE id = ?`, completeness, id)
	return err
}

// InsertAudit appends a minimal local activity record — no token/cost
// metadata, since nothing here meters a live API call.
func InsertAudit(conn *sql.DB, storyID, mode, action string) error {
	_, err := conn.Exec(`INSERT INTO audit_log (story_id, mode, action) VALUES (?, ?, ?)`, storyID, mode, action)
	return err
}
