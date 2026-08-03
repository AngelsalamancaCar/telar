package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"telar/internal/review"
	"telar/internal/vaultstore"
)

func TestHandleListLibraryPromptsRequiresVault(t *testing.T) {
	store := vaultstore.New()
	req := httptest.NewRequest(http.MethodGet, "/api/library/prompts", nil)
	rec := httptest.NewRecorder()

	handleListLibraryPrompts(store)(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestHandleListLibraryPromptsReturnsAllFiveModesBuiltinByDefault(t *testing.T) {
	store, _ := newStoreWithSeededStory(t)

	req := httptest.NewRequest(http.MethodGet, "/api/library/prompts", nil)
	rec := httptest.NewRecorder()
	handleListLibraryPrompts(store)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body: %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	var got []libraryPromptDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(got) != 5 {
		t.Fatalf("expected 5 modes, got %d: %+v", len(got), got)
	}
	for _, dto := range got {
		if dto.Override != nil {
			t.Errorf("mode %q: expected no override yet, got %+v", dto.Mode, dto.Override)
		}
		if dto.BuiltinBody == "" {
			t.Errorf("mode %q: expected a non-empty builtin body", dto.Mode)
		}
		if dto.Placeholders == 0 {
			t.Errorf("mode %q: expected a non-zero placeholder count", dto.Mode)
		}
	}
}

func putJSONRequest(t *testing.T, url string, body any) *http.Request {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal body: %v", err)
	}
	return httptest.NewRequest(http.MethodPut, url, bytes.NewReader(data))
}

func TestHandleSaveLibraryPromptRejectsUnsupportedMode(t *testing.T) {
	store, _ := newStoreWithSeededStory(t)

	req := putJSONRequest(t, "/api/library/prompts/bogus", saveLibraryPromptRequest{Body: "%s"})
	req = withChiURLParam(req, "mode", "bogus")
	rec := httptest.NewRecorder()
	handleSaveLibraryPrompt(store)(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d, body: %s", rec.Code, http.StatusBadRequest, rec.Body.String())
	}
}

func TestHandleSaveLibraryPromptRejectsWrongPlaceholderCount(t *testing.T) {
	store, _ := newStoreWithSeededStory(t)

	req := putJSONRequest(t, "/api/library/prompts/validate", saveLibraryPromptRequest{Name: "x", Body: "solo un %s"})
	req = withChiURLParam(req, "mode", "validate")
	rec := httptest.NewRecorder()
	handleSaveLibraryPrompt(store)(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d, body: %s", rec.Code, http.StatusBadRequest, rec.Body.String())
	}
}

func TestHandleSaveLibraryPromptThenListShowsOverrideAndAffectsNextPrepare(t *testing.T) {
	store, storyID := newStoreWithSeededStory(t)
	conn, _, dbPath, ok := store.Current()
	if !ok {
		t.Fatal("expected an active vault")
	}

	overrideBody := "idioma %s, guarda en %s, entrada %s"
	req := putJSONRequest(t, "/api/library/prompts/validate", saveLibraryPromptRequest{Name: "mia", Body: overrideBody})
	req = withChiURLParam(req, "mode", "validate")
	rec := httptest.NewRecorder()
	handleSaveLibraryPrompt(store)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body: %s", rec.Code, http.StatusOK, rec.Body.String())
	}

	listReq := httptest.NewRequest(http.MethodGet, "/api/library/prompts", nil)
	listRec := httptest.NewRecorder()
	handleListLibraryPrompts(store)(listRec, listReq)
	var prompts []libraryPromptDTO
	if err := json.Unmarshal(listRec.Body.Bytes(), &prompts); err != nil {
		t.Fatalf("decode: %v", err)
	}
	found := false
	for _, dto := range prompts {
		if dto.Mode == "validate" {
			found = true
			if dto.Override == nil || dto.Override.Body != overrideBody {
				t.Fatalf("expected active override on validate, got %+v", dto.Override)
			}
		}
	}
	if !found {
		t.Fatal("validate mode missing from list response")
	}

	// The next PROMPT.md this story's validate mode prepares must use the
	// override, not the builtin — the whole point of the override.
	_, status, err := review.Run(conn, dbPath, storyID, review.ModeValidate, false)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if status.Ready {
		t.Fatal("expected to pause waiting for a result")
	}
	promptBytes, err := os.ReadFile(status.PromptPath)
	if err != nil {
		t.Fatalf("read PROMPT.md: %v", err)
	}
	if !bytes.Contains(promptBytes, []byte("idioma es")) {
		t.Errorf("expected the override's rendered text in PROMPT.md, got:\n%s", promptBytes)
	}
}

func TestHandleDeleteLibraryPromptRevertsToBuiltin(t *testing.T) {
	store, _ := newStoreWithSeededStory(t)

	saveReq := putJSONRequest(t, "/api/library/prompts/document", saveLibraryPromptRequest{Name: "x", Body: "a %s b %s c %s"})
	saveReq = withChiURLParam(saveReq, "mode", "document")
	handleSaveLibraryPrompt(store)(httptest.NewRecorder(), saveReq)

	delReq := httptest.NewRequest(http.MethodDelete, "/api/library/prompts/document", nil)
	delReq = withChiURLParam(delReq, "mode", "document")
	delRec := httptest.NewRecorder()
	handleDeleteLibraryPrompt(store)(delRec, delReq)

	if delRec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body: %s", delRec.Code, http.StatusOK, delRec.Body.String())
	}

	listReq := httptest.NewRequest(http.MethodGet, "/api/library/prompts", nil)
	listRec := httptest.NewRecorder()
	handleListLibraryPrompts(store)(listRec, listReq)
	var prompts []libraryPromptDTO
	if err := json.Unmarshal(listRec.Body.Bytes(), &prompts); err != nil {
		t.Fatalf("decode: %v", err)
	}
	for _, dto := range prompts {
		if dto.Mode == "document" && dto.Override != nil {
			t.Fatalf("expected no active override after delete, got %+v", dto.Override)
		}
	}
}

func TestHandleLibraryPromptHistoryListsPastOverrides(t *testing.T) {
	store, _ := newStoreWithSeededStory(t)

	for _, body := range []string{"v1 %s x %s y %s", "v2 %s x %s y %s"} {
		req := putJSONRequest(t, "/api/library/prompts/edge_cases", saveLibraryPromptRequest{Name: "n", Body: body})
		req = withChiURLParam(req, "mode", "edge_cases")
		handleSaveLibraryPrompt(store)(httptest.NewRecorder(), req)
	}

	histReq := httptest.NewRequest(http.MethodGet, "/api/library/prompts/edge_cases/history", nil)
	histReq = withChiURLParam(histReq, "mode", "edge_cases")
	histRec := httptest.NewRecorder()
	handleLibraryPromptHistory(store)(histRec, histReq)

	if histRec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body: %s", histRec.Code, http.StatusOK, histRec.Body.String())
	}
	var history []promptOverrideDTO
	if err := json.Unmarshal(histRec.Body.Bytes(), &history); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(history) != 1 || history[0].Body != "v1 %s x %s y %s" {
		t.Fatalf("expected exactly the first (now-deactivated) version in history, got %+v", history)
	}
}

func TestHandleLibraryHandoffsListsCompletedModes(t *testing.T) {
	store, storyID := newStoreWithSeededStory(t)
	conn, _, dbPath, ok := store.Current()
	if !ok {
		t.Fatal("expected an active vault")
	}

	_, status, err := review.Run(conn, dbPath, storyID, review.ModeValidate, false)
	if err != nil {
		t.Fatalf("first Run: %v", err)
	}
	if err := os.WriteFile(status.ResultPath, []byte(fixtureValidateResultForLibraryTest), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, status, err := review.Run(conn, dbPath, storyID, review.ModeValidate, false); err != nil || !status.Ready {
		t.Fatalf("second Run: status=%+v err=%v", status, err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/library/handoffs", nil)
	rec := httptest.NewRecorder()
	handleLibraryHandoffs(store)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body: %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	var got []handoffHistoryDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("expected 1 completed hand-off, got %+v", got)
	}
	if got[0].StoryID != storyID || got[0].Mode != "validate" {
		t.Errorf("unexpected handoff entry: %+v", got[0])
	}
	if got[0].PromptPath == "" {
		t.Error("expected a non-empty prompt_path")
	}
}

const fixtureValidateResultForLibraryTest = `{
  "total_score": 16,
  "readiness": "ready",
  "dimension_scores": {},
  "blocking_issues": [],
  "recommended_additions": [],
  "rewritten_goal": ""
}`
