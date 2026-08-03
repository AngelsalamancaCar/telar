package review

import (
	"os"
	"strings"
	"testing"
)

// TestRunWritesVaultNoteOnCompletion is Phase 3's core contract: a
// completed mode must produce both a story_outputs row AND a note inside
// the vault (the "vault round-trip"), and the latter must be
// retryable independently of the former — see review.go's persistResult
// doc comment for why the vault write happens before the DB insert.
func TestRunWritesVaultNoteOnCompletion(t *testing.T) {
	conn, dbPath := openTestDBWithPath(t)
	storyID := seedOneStory(t, conn)

	_, status, err := Run(conn, dbPath, storyID, ModeValidate, false)
	if err != nil || status.Ready {
		t.Fatalf("expected to pause waiting for a result: status=%+v err=%v", status, err)
	}
	if err := os.WriteFile(status.ResultPath, []byte(fixtureValidateResult), 0o644); err != nil {
		t.Fatal(err)
	}

	out, status2, err := Run(conn, dbPath, storyID, ModeValidate, false)
	if err != nil || !status2.Ready {
		t.Fatalf("second Run: status=%+v err=%v", status2, err)
	}

	if out.VaultNotePath == "" {
		t.Fatal("expected VaultNotePath to be populated")
	}
	data, err := os.ReadFile(out.VaultNotePath)
	if err != nil {
		t.Fatalf("expected a vault note on disk at %s: %v", out.VaultNotePath, err)
	}
	if !strings.Contains(string(data), "HU-001") {
		t.Errorf("note content missing HU id:\n%s", data)
	}

	// NotePath must agree with what Run actually wrote, since GET-story
	// responses recompute it instead of storing it in the DB.
	story, err := GetStory(conn, storyID)
	if err != nil {
		t.Fatalf("get story: %v", err)
	}
	computed, err := NotePath(story, ModeValidate)
	if err != nil {
		t.Fatalf("NotePath: %v", err)
	}
	if computed != out.VaultNotePath {
		t.Errorf("NotePath() = %q, want %q", computed, out.VaultNotePath)
	}
}

// TestRunTranslateNoteEmbedsSpecBody confirms the markdown-output modes
// (translate/document) carry their body through into the vault note
// verbatim, not just the validate mode's structured JSON.
func TestRunTranslateNoteEmbedsSpecBody(t *testing.T) {
	conn, dbPath := openTestDBWithPath(t)
	storyID := seedOneStory(t, conn)

	_, status, err := Run(conn, dbPath, storyID, ModeTranslate, false)
	if err != nil || status.Ready {
		t.Fatalf("expected to pause waiting for a result: status=%+v err=%v", status, err)
	}
	specBody := "## Historia técnica\nContenido de la especificación de prueba."
	if err := os.WriteFile(status.ResultPath, []byte(specBody), 0o644); err != nil {
		t.Fatal(err)
	}

	out, status2, err := Run(conn, dbPath, storyID, ModeTranslate, false)
	if err != nil || !status2.Ready {
		t.Fatalf("second Run: status=%+v err=%v", status2, err)
	}

	data, err := os.ReadFile(out.VaultNotePath)
	if err != nil {
		t.Fatalf("read vault note: %v", err)
	}
	if !strings.Contains(string(data), "Contenido de la especificación de prueba.") {
		t.Errorf("note missing spec body:\n%s", data)
	}
}
