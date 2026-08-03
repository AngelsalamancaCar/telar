package db

import (
	"database/sql"
	"fmt"
)

// schemaDDL creates the review-pipeline tables (Phase 2) if they don't
// already exist. Every statement is idempotent — safe to run on every
// startup, no migration framework needed for a single schema version.
//
// Trimmed from the schema of storyforge, the multi-user web app this was
// ported from: no workspace_id/assignee_id/sprint/token_usage (single local
// user, no budget concept), no input_hash/model/tokens_used/latency_ms on
// story_outputs (nothing meters a live API call here — see internal/review's
// hand-off pattern). audit_log is kept, but carries no metadata columns
// either, since there's no local source of truth for them.
const schemaDDL = `
CREATE TABLE IF NOT EXISTS stories (
  id               TEXT PRIMARY KEY,
  platform         TEXT NOT NULL,
  hu_id            TEXT NOT NULL,
  vault_dir        TEXT NOT NULL,
  language         TEXT NOT NULL DEFAULT 'es',
  status           TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','validated','spec')),
  persona          TEXT NOT NULL DEFAULT '',
  goal             TEXT NOT NULL DEFAULT '',
  value            TEXT NOT NULL DEFAULT '',
  criteria         TEXT NOT NULL DEFAULT '',
  domain_tags      TEXT NOT NULL DEFAULT '[]',
  template_data    TEXT NOT NULL DEFAULT '{}',
  completeness     INTEGER NOT NULL DEFAULT 0,
  priority         TEXT NOT NULL DEFAULT '',
  estimate         TEXT NOT NULL DEFAULT '',
  dependencies     TEXT NOT NULL DEFAULT '[]',
  technical        TEXT NOT NULL DEFAULT '{}',
  source_note_path TEXT NOT NULL DEFAULT '',
  created_at       TEXT NOT NULL DEFAULT (datetime('now')),
  updated_at       TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_stories_platform_hu ON stories(platform, hu_id);

CREATE TABLE IF NOT EXISTS story_outputs (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  story_id    TEXT NOT NULL REFERENCES stories(id),
  mode        TEXT NOT NULL CHECK (mode IN ('validate','translate','document','edge_cases')),
  version     INTEGER NOT NULL,
  output_json TEXT,
  output_text TEXT,
  created_at  TEXT NOT NULL DEFAULT (datetime('now')),
  UNIQUE(story_id, mode, version)
);
CREATE INDEX IF NOT EXISTS idx_outputs_story_mode ON story_outputs(story_id, mode, version DESC);

CREATE TABLE IF NOT EXISTS audit_log (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  story_id   TEXT NOT NULL,
  mode       TEXT NOT NULL DEFAULT '',
  action     TEXT NOT NULL,
  created_at TEXT NOT NULL DEFAULT (datetime('now'))
);

CREATE TABLE IF NOT EXISTS prompt_overrides (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  mode       TEXT NOT NULL CHECK (mode IN ('extract','validate','translate','document','edge_cases')),
  name       TEXT NOT NULL DEFAULT '',
  body       TEXT NOT NULL,
  active     INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL DEFAULT (datetime('now')),
  updated_at TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_prompt_overrides_active
  ON prompt_overrides(mode) WHERE active = 1;
`

// storiesV2Columns are Phase E's additive story-structure columns —
// dependencies/technical hold JSON blobs (SQLite, single user; no join
// tables needed). Fresh databases already get them via schemaDDL's CREATE
// TABLE; ensureColumn upgrades pre-Phase-E vault databases in place on
// open, keeping the no-migration-framework property.
var storiesV2Columns = []struct{ name, ddl string }{
	{"priority", `priority TEXT NOT NULL DEFAULT ''`},
	{"estimate", `estimate TEXT NOT NULL DEFAULT ''`},
	{"dependencies", `dependencies TEXT NOT NULL DEFAULT '[]'`},
	{"technical", `technical TEXT NOT NULL DEFAULT '{}'`},
}

// applySchema creates the review-pipeline tables if missing and adds any
// additive columns older databases lack.
func applySchema(conn *sql.DB) error {
	if _, err := conn.Exec(schemaDDL); err != nil {
		return err
	}
	for _, col := range storiesV2Columns {
		if err := ensureColumn(conn, "stories", col.name, col.ddl); err != nil {
			return err
		}
	}
	return nil
}

// ensureColumn adds col to table if PRAGMA table_info doesn't list it yet.
func ensureColumn(conn *sql.DB, table, col, ddl string) error {
	rows, err := conn.Query(fmt.Sprintf(`PRAGMA table_info(%s)`, table))
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dflt any
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return err
		}
		if name == col {
			return nil
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}

	_, err = conn.Exec(fmt.Sprintf(`ALTER TABLE %s ADD COLUMN %s`, table, ddl))
	return err
}
