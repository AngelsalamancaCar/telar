package review

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

var fencePattern = regexp.MustCompile("(?s)```(?:json)?\\s*(.*?)\\s*```")

// CleanJSON strips a Markdown code fence if the result is wrapped in one
// (common even when the prompt asks for none) and trims to the outermost
// JSON object or array, then validates it actually parses.
func CleanJSON(raw []byte) ([]byte, error) {
	text := strings.TrimSpace(string(raw))
	if m := fencePattern.FindStringSubmatch(text); m != nil {
		text = strings.TrimSpace(m[1])
	}

	start := strings.IndexAny(text, "{[")
	if start < 0 {
		return nil, fmt.Errorf("no JSON object or array found in result")
	}
	var end int
	if text[start] == '{' {
		end = strings.LastIndex(text, "}")
	} else {
		end = strings.LastIndex(text, "]")
	}
	if end < start {
		return nil, fmt.Errorf("unterminated JSON in result")
	}

	cleaned := []byte(text[start : end+1])
	var js any
	if err := json.Unmarshal(cleaned, &js); err != nil {
		return nil, fmt.Errorf("invalid JSON: %w", err)
	}
	return cleaned, nil
}

// DimensionScore is one entry of ValidateOutput.DimensionScores.
type DimensionScore struct {
	Score   int    `json:"score"`
	Comment string `json:"comment"`
}

// ValidateOutput is the "validate" mode's output shape, ported from
// storyforge's ai.ValidateOutput.
type ValidateOutput struct {
	TotalScore           int                       `json:"total_score"`
	Readiness            string                    `json:"readiness"`
	DimensionScores      map[string]DimensionScore `json:"dimension_scores"`
	BlockingIssues       []string                  `json:"blocking_issues"`
	RecommendedAdditions []string                  `json:"recommended_additions"`
	RewrittenGoal        string                    `json:"rewritten_goal"`
}

var validReadiness = map[string]bool{"ready": true, "needs_refinement": true, "blocked": true}

// MaxScore returns the maximum possible total_score for this output: 2 per
// dimension actually present, so 10-dimension (Phase E) and legacy
// 8-dimension outputs both score against their own scale. Outputs with no
// dimension_scores fall back to the legacy 16.
func (o *ValidateOutput) MaxScore() int {
	if n := len(o.DimensionScores); n > 0 {
		return 2 * n
	}
	return 16
}

// ParseValidate cleans+parses a "validate" result, enforcing the same
// constraints the prompt asked for (score range, readiness enum). The score
// range is checked against the dimensions present (see MaxScore), so both
// the current 10-dimension outputs and legacy 8-dimension ones parse.
func ParseValidate(raw []byte) (json.RawMessage, *ValidateOutput, error) {
	cleaned, err := CleanJSON(raw)
	if err != nil {
		return nil, nil, err
	}
	var out ValidateOutput
	if err := json.Unmarshal(cleaned, &out); err != nil {
		return nil, nil, fmt.Errorf("does not match the validate schema: %w", err)
	}
	if out.TotalScore < 0 || out.TotalScore > out.MaxScore() {
		return nil, nil, fmt.Errorf("total_score %d is out of range 0-%d", out.TotalScore, out.MaxScore())
	}
	if !validReadiness[out.Readiness] {
		return nil, nil, fmt.Errorf("readiness %q is not one of ready|needs_refinement|blocked", out.Readiness)
	}
	return cleaned, &out, nil
}

// EdgeCase is one entry of the "edge_cases" mode's output array, ported
// from storyforge's ai.EdgeCase.
type EdgeCase struct {
	ID          string `json:"id"`
	Category    string `json:"category"`
	Description string `json:"description"`
	Expected    string `json:"expected"`
	Risk        string `json:"risk"`
	TestType    string `json:"test_type"`
}

// ParseEdgeCases cleans+parses an "edge_cases" result.
func ParseEdgeCases(raw []byte) (json.RawMessage, []EdgeCase, error) {
	cleaned, err := CleanJSON(raw)
	if err != nil {
		return nil, nil, err
	}
	var cases []EdgeCase
	if err := json.Unmarshal(cleaned, &cases); err != nil {
		return nil, nil, fmt.Errorf("does not match the edge_cases schema: %w", err)
	}
	for i, c := range cases {
		if c.ID == "" || c.Category == "" || c.Description == "" {
			return nil, nil, fmt.Errorf("edge_cases[%d]: missing required field", i)
		}
	}
	return cleaned, cases, nil
}

// ParseMarkdown validates a "translate"/"document" result is non-empty
// prose — these modes have no JSON shape to enforce beyond that.
func ParseMarkdown(raw []byte) (string, error) {
	text := strings.TrimSpace(string(raw))
	if text == "" {
		return "", fmt.Errorf("result is empty")
	}
	return text, nil
}
