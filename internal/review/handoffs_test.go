package review

import (
	"os"
	"strings"
	"testing"
)

func TestListHandoffHistoryReturnsCompletedModesNewestFirst(t *testing.T) {
	conn, dbPath := openTestDBWithPath(t)
	storyID := seedOneStory(t, conn)

	_, status, err := Run(conn, dbPath, storyID, ModeValidate, false)
	if err != nil {
		t.Fatalf("first Run: %v", err)
	}
	if err := os.WriteFile(status.ResultPath, []byte(fixtureValidateResult), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, status, err := Run(conn, dbPath, storyID, ModeValidate, false); err != nil || !status.Ready {
		t.Fatalf("second Run: status=%+v err=%v", status, err)
	}

	_, status, err = Run(conn, dbPath, storyID, ModeDocument, false)
	if err != nil {
		t.Fatalf("document first Run: %v", err)
	}
	if err := os.WriteFile(status.ResultPath, []byte("## Plan\n1. a\n2. b\n3. c"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, status, err := Run(conn, dbPath, storyID, ModeDocument, false); err != nil || !status.Ready {
		t.Fatalf("document second Run: status=%+v err=%v", status, err)
	}

	history, err := ListHandoffHistory(conn, dbPath)
	if err != nil {
		t.Fatalf("ListHandoffHistory: %v", err)
	}
	if len(history) != 2 {
		t.Fatalf("expected 2 handoff history rows, got %d: %+v", len(history), history)
	}
	if history[0].Mode != "document" || history[1].Mode != "validate" {
		t.Fatalf("expected document (newest) before validate, got %+v", history)
	}
	for _, item := range history {
		if item.StoryID != storyID {
			t.Errorf("expected story_id %q, got %q", storyID, item.StoryID)
		}
		if !strings.HasSuffix(item.PromptPath, "PROMPT.md") {
			t.Errorf("expected prompt path to end in PROMPT.md, got %q", item.PromptPath)
		}
	}
}

func TestListHandoffHistoryEmptyWhenNothingCompleted(t *testing.T) {
	conn, dbPath := openTestDBWithPath(t)
	seedOneStory(t, conn)

	history, err := ListHandoffHistory(conn, dbPath)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(history) != 0 {
		t.Fatalf("expected no history yet, got %+v", history)
	}
}
