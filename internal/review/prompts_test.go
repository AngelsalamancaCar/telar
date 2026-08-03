package review

import (
	"database/sql"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"telar/internal/db"
	"telar/internal/promptlib"
)

func openPromptTestDB(t *testing.T) *sql.DB {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

func fixtureStory() *Story {
	return &Story{
		ID: "Plataforma-X-abc123_HU-001", HUID: "HU-001", Language: "es",
		Persona: "almacenista", Goal: "ver el stock", Value: "tomar decisiones",
		Criteria: "dado que hay stock, cuando lo consulto, entonces lo veo",
	}
}

func TestBuildPromptValidateEmbedsStoryAndResultPath(t *testing.T) {
	prompt, err := BuildPrompt(ModeValidate, validateTemplate, fixtureStory(), PromptInputs{}, "/tmp/out/output.json")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, want := range []string{"almacenista", "ver el stock", "/tmp/out/output.json", "Idioma de salida: es"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt missing %q:\n%s", want, prompt)
		}
	}
}

func TestBuildPromptTranslateFallsBackToStoryFields(t *testing.T) {
	prompt, err := BuildPrompt(ModeTranslate, translateTemplate, fixtureStory(), PromptInputs{}, "/tmp/out/output.md")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if strings.Contains(prompt, "validacion") {
		t.Error("expected no validation key when no validate output exists")
	}
	if !strings.Contains(prompt, "almacenista") {
		t.Error("expected story fields to be embedded as fallback")
	}
}

func TestBuildPromptTranslateIncludesValidateOutputWhenPresent(t *testing.T) {
	inputs := PromptInputs{ValidateOutput: json.RawMessage(`{"total_score": 10}`)}
	prompt, err := BuildPrompt(ModeTranslate, translateTemplate, fixtureStory(), inputs, "/tmp/out/output.md")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(prompt, "validacion") || !strings.Contains(prompt, "total_score") {
		t.Errorf("expected validate output embedded:\n%s", prompt)
	}
}

func TestBuildPromptDocumentFallsBackToStoryFieldsWithoutSpec(t *testing.T) {
	prompt, err := BuildPrompt(ModeDocument, documentTemplate, fixtureStory(), PromptInputs{}, "/tmp/out/output.md")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(prompt, "almacenista") {
		t.Error("expected story fields as fallback when no spec exists")
	}
	if strings.Contains(strings.ToLower(prompt), "typescript") || strings.Contains(strings.ToLower(prompt), "express") {
		t.Error("document prompt should stay technology-agnostic, not hardcode a stack")
	}
}

func TestBuildPromptDocumentUsesSpecWhenPresent(t *testing.T) {
	inputs := PromptInputs{SpecText: "## Historia técnica\ncontenido del spec"}
	prompt, err := BuildPrompt(ModeDocument, documentTemplate, fixtureStory(), inputs, "/tmp/out/output.md")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(prompt, "contenido del spec") {
		t.Errorf("expected spec text embedded:\n%s", prompt)
	}
}

func TestBuildPromptEdgeCasesFallsBackToStoryFields(t *testing.T) {
	prompt, err := BuildPrompt(ModeEdgeCases, edgeCasesTemplate, fixtureStory(), PromptInputs{}, "/tmp/out/output.json")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(prompt, "almacenista") {
		t.Error("expected story fields as fallback when no spec exists")
	}
}

func TestBuildPromptUnsupportedMode(t *testing.T) {
	if _, err := BuildPrompt(Mode("bogus"), "", fixtureStory(), PromptInputs{}, "/tmp/out.json"); err == nil {
		t.Fatal("expected error for unsupported mode")
	}
}

func TestResolveTemplateFallsBackToBuiltin(t *testing.T) {
	conn := openPromptTestDB(t)
	body, custom, err := ResolveTemplate(conn, ModeValidate)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if custom {
		t.Error("expected custom=false with no override present")
	}
	if body != validateTemplate {
		t.Error("expected the builtin validateTemplate")
	}
}

func TestResolveTemplateUsesActiveOverride(t *testing.T) {
	conn := openPromptTestDB(t)
	overrideBody := "idioma %s, guarda en %s, entrada %s"
	if _, err := promptlib.Set(conn, promptlib.ModeValidate, "custom", overrideBody); err != nil {
		t.Fatalf("Set: %v", err)
	}

	body, custom, err := ResolveTemplate(conn, ModeValidate)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !custom {
		t.Error("expected custom=true with an active override")
	}
	if body != overrideBody {
		t.Errorf("expected override body, got %q", body)
	}
}
