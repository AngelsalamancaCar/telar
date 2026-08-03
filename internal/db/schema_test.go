package db

import (
	"path/filepath"
	"testing"
)

func TestOpenAppliesSchemaIdempotently(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.db")

	conn, err := Open(path)
	if err != nil {
		t.Fatalf("first open: %v", err)
	}
	conn.Close()

	// Re-opening the same file re-runs applySchema — every statement must
	// be IF NOT EXISTS, so this must not error.
	conn2, err := Open(path)
	if err != nil {
		t.Fatalf("second open: %v", err)
	}
	defer conn2.Close()

	for _, table := range []string{"stories", "story_outputs", "audit_log"} {
		var name string
		row := conn2.QueryRow(`SELECT name FROM sqlite_master WHERE type='table' AND name=?`, table)
		if err := row.Scan(&name); err != nil {
			t.Errorf("expected table %q to exist: %v", table, err)
		}
	}
}
