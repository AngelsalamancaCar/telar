package review

import "testing"

func TestCleanJSONStripsFence(t *testing.T) {
	raw := []byte("Aquí está el resultado:\n```json\n{\"a\": 1}\n```\n")
	cleaned, err := CleanJSON(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(cleaned) != `{"a": 1}` {
		t.Fatalf("got %q", cleaned)
	}
}

func TestCleanJSONNoFence(t *testing.T) {
	raw := []byte(`  {"a": 1}  `)
	cleaned, err := CleanJSON(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(cleaned) != `{"a": 1}` {
		t.Fatalf("got %q", cleaned)
	}
}

func TestCleanJSONArray(t *testing.T) {
	raw := []byte("```\n[1, 2, 3]\n```")
	cleaned, err := CleanJSON(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(cleaned) != "[1, 2, 3]" {
		t.Fatalf("got %q", cleaned)
	}
}

func TestCleanJSONInvalid(t *testing.T) {
	if _, err := CleanJSON([]byte("no json here")); err == nil {
		t.Fatal("expected error for non-JSON input")
	}
}

// validValidateFixture is a current (Phase E) 10-dimension result.
const validValidateFixture = `{
  "total_score": 17,
  "readiness": "needs_refinement",
  "dimension_scores": {
    "persona_clarity": {"score": 2, "comment": "clara"},
    "goal_precision": {"score": 2, "comment": "precisa"},
    "value_statement": {"score": 2, "comment": "valor claro"},
    "scenario_coverage": {"score": 1, "comment": "falta caso negativo"},
    "nfr_presence": {"score": 2, "comment": "presentes"},
    "dependency_clarity": {"score": 2, "comment": "declaradas"},
    "scope_definition": {"score": 2, "comment": "acotado"},
    "estimability": {"score": 2, "comment": "estimable"},
    "criteria_testability": {"score": 1, "comment": "un criterio ambiguo"},
    "technical_readiness": {"score": 1, "comment": "faltan entidades"}
  },
  "blocking_issues": [],
  "recommended_additions": ["agregar criterios de error"],
  "rewritten_goal": ""
}`

func TestParseValidateAccepts(t *testing.T) {
	_, out, err := ParseValidate([]byte(validValidateFixture))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.TotalScore != 17 || out.Readiness != "needs_refinement" {
		t.Fatalf("unexpected result: %+v", out)
	}
	if out.MaxScore() != 20 {
		t.Fatalf("MaxScore() = %d, want 20", out.MaxScore())
	}
}

// TestParseValidateToleratesLegacy8Dimensions: old stored/hand-written
// results with the pre-Phase-E 8 dimensions keep parsing, scored against
// the dimensions present.
func TestParseValidateToleratesLegacy8Dimensions(t *testing.T) {
	data := `{
	  "total_score": 16,
	  "readiness": "ready",
	  "dimension_scores": {
	    "persona_clarity": {"score": 2}, "goal_precision": {"score": 2},
	    "value_statement": {"score": 2}, "scenario_coverage": {"score": 2},
	    "nfr_presence": {"score": 2}, "dependency_clarity": {"score": 2},
	    "scope_definition": {"score": 2}, "estimability": {"score": 2}
	  }
	}`
	_, out, err := ParseValidate([]byte(data))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.MaxScore() != 16 {
		t.Fatalf("MaxScore() = %d, want 16", out.MaxScore())
	}
}

// TestParseValidateEmptyDimensionsFallsBackToLegacyMax: no dimension_scores
// at all → legacy 0-16 range assumed.
func TestParseValidateEmptyDimensionsFallsBackToLegacyMax(t *testing.T) {
	data := `{"total_score": 16, "readiness": "ready", "dimension_scores": {}}`
	_, out, err := ParseValidate([]byte(data))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.MaxScore() != 16 {
		t.Fatalf("MaxScore() = %d, want 16", out.MaxScore())
	}
}

func TestParseValidateRejectsBadReadiness(t *testing.T) {
	data := `{"total_score": 10, "readiness": "maybe"}`
	if _, _, err := ParseValidate([]byte(data)); err == nil {
		t.Fatal("expected error for invalid readiness enum")
	}
}

func TestParseValidateRejectsOutOfRangeScore(t *testing.T) {
	data := `{"total_score": 99, "readiness": "ready"}`
	if _, _, err := ParseValidate([]byte(data)); err == nil {
		t.Fatal("expected error for out-of-range total_score")
	}
}

// TestParseValidateRejectsScoreExceedingDimensionsPresent: total_score must
// fit within 2 points per dimension actually returned.
func TestParseValidateRejectsScoreExceedingDimensionsPresent(t *testing.T) {
	data := `{"total_score": 12, "readiness": "ready",
	  "dimension_scores": {"persona_clarity": {"score": 2, "comment": "x"}}}`
	if _, _, err := ParseValidate([]byte(data)); err == nil {
		t.Fatal("expected error for total_score exceeding dimensions present")
	}
}

const validEdgeCasesFixture = `[
  {"id": "EC-001", "category": "security", "description": "token expirado", "expected": "rechaza la petición", "risk": "high", "test_type": "integration"}
]`

func TestParseEdgeCasesAccepts(t *testing.T) {
	_, cases, err := ParseEdgeCases([]byte(validEdgeCasesFixture))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(cases) != 1 || cases[0].ID != "EC-001" {
		t.Fatalf("unexpected result: %+v", cases)
	}
}

func TestParseEdgeCasesRejectsMissingField(t *testing.T) {
	data := `[{"category": "security", "description": "x"}]`
	if _, _, err := ParseEdgeCases([]byte(data)); err == nil {
		t.Fatal("expected error for missing id field")
	}
}

func TestParseMarkdownRejectsEmpty(t *testing.T) {
	if _, err := ParseMarkdown([]byte("   \n  ")); err == nil {
		t.Fatal("expected error for empty result")
	}
}

func TestParseMarkdownAccepts(t *testing.T) {
	text, err := ParseMarkdown([]byte("  ## Spec\ncontent  "))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if text != "## Spec\ncontent" {
		t.Fatalf("got %q", text)
	}
}
