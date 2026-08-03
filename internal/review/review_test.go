package review

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"telar/internal/db"
)

func openTestDBWithPath(t *testing.T) (*sql.DB, string) {
	path := filepath.Join(t.TempDir(), "t.db")
	conn, err := db.Open(path)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn, path
}

func seedOneStory(t *testing.T, conn *sql.DB) string {
	vaultDir := filepath.Join(t.TempDir(), "Plataforma-Gestion-De-Inventario")
	if err := SeedStories(conn, fixtureExtraction(), vaultDir, "es"); err != nil {
		t.Fatalf("seed: %v", err)
	}
	stories, err := ListStories(conn)
	if err != nil || len(stories) == 0 {
		t.Fatalf("expected at least 1 seeded story, err=%v", err)
	}
	return stories[0].ID
}

const fixtureValidateResult = `{
  "total_score": 16,
  "readiness": "ready",
  "dimension_scores": {},
  "blocking_issues": [],
  "recommended_additions": [],
  "rewritten_goal": ""
}`

func TestRunWritesPromptThenResumes(t *testing.T) {
	conn, dbPath := openTestDBWithPath(t)
	storyID := seedOneStory(t, conn)

	out, status, err := Run(conn, dbPath, storyID, ModeValidate, false)
	if err != nil {
		t.Fatalf("first Run: %v", err)
	}
	if status.Ready {
		t.Fatalf("expected Ready=false on first call, got %+v", status)
	}
	if out != nil {
		t.Fatalf("expected nil output while waiting, got %+v", out)
	}
	if status.PromptPath == "" || status.ResultPath == "" {
		t.Fatalf("expected both paths set, got %+v", status)
	}
	if _, err := os.Stat(status.PromptPath); err != nil {
		t.Fatalf("expected PROMPT.md on disk: %v", err)
	}

	if err := os.WriteFile(status.ResultPath, []byte(fixtureValidateResult), 0o644); err != nil {
		t.Fatal(err)
	}

	out2, status2, err := Run(conn, dbPath, storyID, ModeValidate, false)
	if err != nil {
		t.Fatalf("second Run: %v", err)
	}
	if !status2.Ready {
		t.Fatalf("expected Ready=true after writing result, got %+v", status2)
	}
	if out2 == nil || out2.Version != 1 {
		t.Fatalf("expected version 1 output, got %+v", out2)
	}

	story, err := GetStory(conn, storyID)
	if err != nil {
		t.Fatalf("get story: %v", err)
	}
	if story.Status != "validated" {
		t.Errorf("expected status=validated after validate completes, got %q", story.Status)
	}
	if story.Completeness != 100 {
		t.Errorf("expected completeness=100 for total_score=16, got %d", story.Completeness)
	}
}

func TestRunCachesWithoutForce(t *testing.T) {
	conn, dbPath := openTestDBWithPath(t)
	storyID := seedOneStory(t, conn)

	_, status, err := Run(conn, dbPath, storyID, ModeValidate, false)
	if err != nil || status.Ready {
		t.Fatalf("expected first call to pause waiting for a result: status=%+v err=%v", status, err)
	}
	if err := os.WriteFile(status.ResultPath, []byte(fixtureValidateResult), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, status, err := Run(conn, dbPath, storyID, ModeValidate, false); err != nil || !status.Ready {
		t.Fatalf("expected second call to complete: status=%+v err=%v", status, err)
	}

	// A third call without force must not require the result file anymore
	// (it's already persisted) — remove it to prove Run doesn't re-read it.
	if err := os.Remove(status.ResultPath); err != nil {
		t.Fatal(err)
	}
	out, status3, err := Run(conn, dbPath, storyID, ModeValidate, false)
	if err != nil {
		t.Fatalf("third Run: %v", err)
	}
	if !status3.Ready || out == nil {
		t.Fatalf("expected cached output without the result file present, got status=%+v out=%+v", status3, out)
	}
}

func TestRunDocumentModeDoesNotAdvanceStatus(t *testing.T) {
	conn, dbPath := openTestDBWithPath(t)
	storyID := seedOneStory(t, conn)

	_, status, err := Run(conn, dbPath, storyID, ModeDocument, false)
	if err != nil {
		t.Fatalf("first Run: %v", err)
	}
	if status.Ready {
		t.Fatal("expected to pause waiting for a result")
	}
	if err := os.WriteFile(status.ResultPath, []byte("## Plan\n1. hacer\n2. probar\n3. lanzar"), 0o644); err != nil {
		t.Fatal(err)
	}

	story, err := GetStory(conn, storyID)
	if err != nil {
		t.Fatalf("get story: %v", err)
	}
	statusBefore := story.Status

	if _, status, err := Run(conn, dbPath, storyID, ModeDocument, false); err != nil || !status.Ready {
		t.Fatalf("second Run: status=%+v err=%v", status, err)
	}

	story, err = GetStory(conn, storyID)
	if err != nil {
		t.Fatalf("get story: %v", err)
	}
	if story.Status != statusBefore {
		t.Errorf("expected document mode to leave status unchanged, got %q -> %q", statusBefore, story.Status)
	}
}
