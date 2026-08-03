// Package vaultstore holds the single "active vault" the running telar
// server reads and writes stories against, and the SQLite connection that
// backs it. Switching vaults closes the previous connection and opens
// (creating if needed) <vaultDir>/.telar/telar.db, per config.VaultDBPath —
// each vault owns its own database rather than sharing one global file.
package vaultstore

import (
	"database/sql"
	"fmt"
	"os"
	"sync"

	"telar/internal/config"
	"telar/internal/db"
)

// Store is safe for concurrent use; the server has exactly one, shared by
// every request handler.
type Store struct {
	mu     sync.Mutex
	dir    string
	dbPath string
	conn   *sql.DB
}

// New returns an empty Store with no active vault.
func New() *Store {
	return &Store{}
}

// Init opens the persisted default vault folder (Settings.DefaultVaultDir),
// if one was saved and is still a valid directory. Failures are non-fatal —
// the server just starts with no active vault and the UI prompts the user
// to pick one.
func (s *Store) Init() {
	settings, err := config.LoadSettings()
	if err != nil || settings.DefaultVaultDir == "" {
		return
	}
	if _, err := s.Switch(settings.DefaultVaultDir); err != nil {
		fmt.Printf("warning: could not reopen default vault %q: %v\n", settings.DefaultVaultDir, err)
	}
}

// Current returns the active connection, vault directory, and resolved DB
// path. ok is false if no vault has been selected yet.
func (s *Store) Current() (conn *sql.DB, vaultDir, dbPath string, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.conn, s.dir, s.dbPath, s.conn != nil
}

// Switch validates vaultDir, opens (creating if needed) its
// .telar/telar.db, closes the previously active connection (if any), and
// persists vaultDir as the new default vault folder so future launches
// resume here automatically.
func (s *Store) Switch(vaultDir string) (*sql.DB, error) {
	info, err := os.Stat(vaultDir)
	if err != nil {
		return nil, fmt.Errorf("vault dir: not found: %s", vaultDir)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("vault dir: not a directory: %s", vaultDir)
	}

	dbPath, err := config.VaultDBPath(vaultDir)
	if err != nil {
		return nil, fmt.Errorf("resolve vault db path: %w", err)
	}
	conn, err := db.Open(dbPath)
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	old := s.conn
	s.conn, s.dir, s.dbPath = conn, vaultDir, dbPath
	s.mu.Unlock()

	if old != nil {
		old.Close()
	}

	settings, err := config.LoadSettings()
	if err != nil {
		settings = config.Settings{}
	}
	settings.DefaultVaultDir = vaultDir
	if err := config.SaveSettings(settings); err != nil {
		fmt.Printf("warning: could not persist default vault dir: %v\n", err)
	}

	return conn, nil
}
