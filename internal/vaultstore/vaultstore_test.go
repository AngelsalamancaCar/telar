package vaultstore

import (
	"os"
	"path/filepath"
	"testing"

	"telar/internal/config"
)

// withRestoredSettings snapshots the real (OS-global) settings.json around
// the test and restores it afterward — Switch persists whatever vault dir
// it's given as the new default, and we don't want a test run to clobber
// the developer's actual default vault.
func withRestoredSettings(t *testing.T) {
	t.Helper()
	original, err := config.LoadSettings()
	if err != nil {
		t.Fatalf("snapshot settings: %v", err)
	}
	t.Cleanup(func() {
		if err := config.SaveSettings(original); err != nil {
			t.Errorf("restore settings: %v", err)
		}
	})
}

// closeOnCleanup closes s's active connection (if any) when the test ends —
// registered after t.TempDir() so it runs first (LIFO), releasing the
// SQLite file before TempDir tries to remove the directory it lives in.
func closeOnCleanup(t *testing.T, s *Store) {
	t.Helper()
	t.Cleanup(func() {
		if conn, _, _, ok := s.Current(); ok {
			conn.Close()
		}
	})
}

func TestSwitchOpensAndPersists(t *testing.T) {
	withRestoredSettings(t)

	vaultA := t.TempDir()
	s := New()
	closeOnCleanup(t, s)

	conn, err := s.Switch(vaultA)
	if err != nil {
		t.Fatalf("Switch: %v", err)
	}
	if err := conn.Ping(); err != nil {
		t.Fatalf("new connection should be usable: %v", err)
	}

	gotConn, gotDir, gotDBPath, ok := s.Current()
	if !ok {
		t.Fatal("expected a vault to be selected")
	}
	if gotDir != vaultA {
		t.Errorf("dir = %q, want %q", gotDir, vaultA)
	}
	wantDBPath := filepath.Join(vaultA, ".telar", "telar.db")
	if gotDBPath != wantDBPath {
		t.Errorf("dbPath = %q, want %q", gotDBPath, wantDBPath)
	}
	if gotConn != conn {
		t.Error("Current returned a different connection than Switch")
	}
	if _, err := os.Stat(wantDBPath); err != nil {
		t.Errorf("expected db file on disk: %v", err)
	}

	settings, err := config.LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings: %v", err)
	}
	if settings.DefaultVaultDir != vaultA {
		t.Errorf("persisted default vault = %q, want %q", settings.DefaultVaultDir, vaultA)
	}
}

func TestSwitchClosesPreviousConnection(t *testing.T) {
	withRestoredSettings(t)

	vaultA, vaultB := t.TempDir(), t.TempDir()
	s := New()
	closeOnCleanup(t, s)

	oldConn, err := s.Switch(vaultA)
	if err != nil {
		t.Fatalf("Switch #1: %v", err)
	}

	if _, err := s.Switch(vaultB); err != nil {
		t.Fatalf("Switch #2: %v", err)
	}

	if err := oldConn.Ping(); err == nil {
		t.Error("expected the previous connection to be closed after switching")
	}
}

func TestSwitchRejectsMissingOrNonDir(t *testing.T) {
	withRestoredSettings(t)

	missing := filepath.Join(t.TempDir(), "does-not-exist")
	file := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	s := New()
	closeOnCleanup(t, s)

	if _, err := s.Switch(missing); err == nil {
		t.Error("expected an error for a missing directory")
	}
	if _, err := s.Switch(file); err == nil {
		t.Error("expected an error when vaultDir is a file")
	}
}

func TestInitWithNoDefaultLeavesStoreEmpty(t *testing.T) {
	withRestoredSettings(t)
	if err := config.SaveSettings(config.Settings{}); err != nil {
		t.Fatalf("clear settings: %v", err)
	}

	s := New()
	closeOnCleanup(t, s)
	s.Init()

	if _, _, _, ok := s.Current(); ok {
		t.Error("expected no active vault when no default is persisted")
	}
}

func TestInitReopensPersistedDefault(t *testing.T) {
	withRestoredSettings(t)

	vault := t.TempDir()
	if err := config.SaveSettings(config.Settings{DefaultVaultDir: vault}); err != nil {
		t.Fatalf("seed settings: %v", err)
	}

	s := New()
	closeOnCleanup(t, s)
	s.Init()

	_, gotDir, _, ok := s.Current()
	if !ok {
		t.Fatal("expected Init to open the persisted default vault")
	}
	if gotDir != vault {
		t.Errorf("dir = %q, want %q", gotDir, vault)
	}
}
