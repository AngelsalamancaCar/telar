// Package db opens the local SQLite database that will back telar's review
// pipeline (Phase 2). Modeled directly on storyforge/backend/internal/db/db.go.
package db

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

// Open opens (and creates if missing) the SQLite database at path. Foreign
// keys and a busy timeout are enabled via DSN pragmas so concurrent requests
// don't immediately fail with SQLITE_BUSY. WAL journal mode + NORMAL
// synchronous trade a small durability window (survivable on a local,
// single-user binary) for much lower per-write latency; WAL adds `-wal`/
// `-shm` sidecar files next to telar.db inside <vault>/.telar/. The
// review-pipeline schema (stories/story_outputs/audit_log, see schema.go) is
// applied on every open.
func Open(path string) (*sql.DB, error) {
	if dir := filepath.Dir(path); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("create db dir: %w", err)
		}
	}

	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)", path)
	conn, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	// SQLite allows only one writer at a time; a single connection avoids
	// "database is locked" errors under concurrent handlers.
	conn.SetMaxOpenConns(1)

	if err := conn.Ping(); err != nil {
		conn.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}

	if err := applySchema(conn); err != nil {
		conn.Close()
		return nil, fmt.Errorf("apply schema: %w", err)
	}
	return conn, nil
}
