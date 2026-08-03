package promptlib

import (
	"database/sql"
	"path/filepath"
	"testing"

	"telar/internal/db"
)

func openTestDB(t *testing.T) *sql.DB {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

func TestActiveReturnsNilWhenNoOverride(t *testing.T) {
	conn := openTestDB(t)
	ov, err := Active(conn, ModeValidate)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ov != nil {
		t.Fatalf("expected nil override, got %+v", ov)
	}
}

func TestSetRejectsWrongPlaceholderCount(t *testing.T) {
	conn := openTestDB(t)
	if _, err := Set(conn, ModeValidate, "custom", "solo un %s"); err == nil {
		t.Fatal("expected error for wrong placeholder count")
	}
}

func TestSetRejectsUnsupportedMode(t *testing.T) {
	conn := openTestDB(t)
	if _, err := Set(conn, Mode("bogus"), "custom", "%s"); err == nil {
		t.Fatal("expected error for unsupported mode")
	}
}

func TestSetThenActiveRoundTrips(t *testing.T) {
	conn := openTestDB(t)
	body := "idioma %s, guarda en %s, entrada %s"
	saved, err := Set(conn, ModeValidate, "mi version", body)
	if err != nil {
		t.Fatalf("Set: %v", err)
	}
	if saved.ID == 0 {
		t.Fatal("expected a non-zero ID")
	}

	ov, err := Active(conn, ModeValidate)
	if err != nil {
		t.Fatalf("Active: %v", err)
	}
	if ov == nil || ov.Body != body || ov.Name != "mi version" {
		t.Fatalf("expected active override to round-trip, got %+v", ov)
	}
}

func TestSetTwiceKeepsOnlyOneActiveAndOneHistoryRow(t *testing.T) {
	conn := openTestDB(t)
	if _, err := Set(conn, ModeValidate, "v1", "a %s b %s c %s"); err != nil {
		t.Fatalf("first Set: %v", err)
	}
	if _, err := Set(conn, ModeValidate, "v2", "x %s y %s z %s"); err != nil {
		t.Fatalf("second Set: %v", err)
	}

	ov, err := Active(conn, ModeValidate)
	if err != nil {
		t.Fatalf("Active: %v", err)
	}
	if ov == nil || ov.Name != "v2" {
		t.Fatalf("expected v2 active, got %+v", ov)
	}

	hist, err := History(conn, ModeValidate)
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	if len(hist) != 1 || hist[0].Name != "v1" {
		t.Fatalf("expected exactly one history row for v1, got %+v", hist)
	}
}

func TestDeleteRevertsToBuiltin(t *testing.T) {
	conn := openTestDB(t)
	if _, err := Set(conn, ModeEdgeCases, "custom", "a %s b %s c %s"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if err := Delete(conn, ModeEdgeCases); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	ov, err := Active(conn, ModeEdgeCases)
	if err != nil {
		t.Fatalf("Active: %v", err)
	}
	if ov != nil {
		t.Fatalf("expected no active override after delete, got %+v", ov)
	}
	hist, err := History(conn, ModeEdgeCases)
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	if len(hist) != 1 {
		t.Fatalf("expected the deleted override to survive in history, got %+v", hist)
	}
}

func TestDeleteWithNoActiveOverrideIsNoop(t *testing.T) {
	conn := openTestDB(t)
	if err := Delete(conn, ModeDocument); err != nil {
		t.Fatalf("expected no error deleting when nothing is active: %v", err)
	}
}
