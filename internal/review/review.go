// Package review implements telar's Phase 2 review pipeline — per-story
// validate/translate/document/edge_cases passes — using the exact same
// manual hand-off mechanism internal/extract already established for the
// ingestion pipeline's single platform-wide extraction call: Run checks for
// a human-supplied result file and, if absent, (re)writes a self-contained
// PROMPT.md package and reports "not ready" instead of calling an API.
//
// There is no "extract" mode here: the ingestion pipeline's own extract
// stage already fills each story's persona/goal/value/criteria directly
// (see seed.go), playing the role storyforge's "story JSON fallback" plays
// when no separate extract-mode output exists.
//
// Phase 3 (vault round-trip): persistResult also writes each completed
// mode's output back into the vault as a note (internal/vault's
// WriteReviewNote), alongside — never overwriting — the notes vault.Run
// already wrote. The vault write happens before the DB insert so a vault
// failure never leaves a DB row with no corresponding note: the result
// file stays on disk either way, so a retry re-attempts both.
package review

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"telar/internal/config"
	"telar/internal/state"
	"telar/internal/vault"
)

// Mode is one of the four review-pipeline passes.
type Mode string

const (
	ModeValidate  Mode = "validate"
	ModeTranslate Mode = "translate"
	ModeDocument  Mode = "document"
	ModeEdgeCases Mode = "edge_cases"
)

// Modes lists every supported mode.
var Modes = []Mode{ModeValidate, ModeTranslate, ModeDocument, ModeEdgeCases}

// stageAfter mirrors storyforge's stage-advance map: only validate/translate
// move a story into a new review stage; document/edge_cases are leaf
// artifacts that never change story.status.
var stageAfter = map[Mode]string{
	ModeValidate:  "validated",
	ModeTranslate: "spec",
}

// Status reports the outcome of Run when a mode's result isn't ready yet.
type Status struct {
	Ready      bool
	PromptPath string
	ResultPath string
}

// Output is a persisted story_outputs row.
type Output struct {
	Mode          Mode
	Version       int
	OutputJSON    json.RawMessage
	OutputText    string
	CreatedAt     string
	VaultNotePath string // absolute path of the vault note this output was written to (Phase 3)
}

// Run checks for a hand-written result file for (storyID, mode). If one
// already exists as a persisted story_outputs row and force is false, that
// row is returned as-is (Ready=true, no re-prepare). Otherwise it looks for
// the result file on disk: if present, it parses+validates it, persists it
// as the next version, advances the story's status if mode is
// stage-advancing, and returns Ready=true. If absent, it (re)writes the
// hand-off PROMPT.md and returns Ready=false with both paths — safe to call
// repeatedly, same resumable shape as internal/extract.Run.
func Run(conn *sql.DB, dbPath, storyID string, mode Mode, force bool) (*Output, Status, error) {
	if !ValidMode(mode) {
		return nil, Status{}, fmt.Errorf("unsupported mode: %q", mode)
	}

	story, err := GetStory(conn, storyID)
	if err != nil {
		return nil, Status{}, fmt.Errorf("story %q: %w", storyID, err)
	}

	if !force {
		if out, ok, err := LatestOutput(conn, storyID, mode); err != nil {
			return nil, Status{}, err
		} else if ok {
			return out, Status{Ready: true}, nil
		}
	}

	dir, err := config.StoryPackageDir(dbPath, storyID, story.HUID, string(mode))
	if err != nil {
		return nil, Status{}, err
	}
	resultPath := filepath.Join(dir, config.ResultFileName(string(mode)))

	if data, err := os.ReadFile(resultPath); err == nil {
		out, perr := persistResult(conn, story, mode, data)
		if perr != nil {
			return nil, Status{}, fmt.Errorf("%s exists but failed validation: %w", resultPath, perr)
		}
		return out, Status{Ready: true}, nil
	}

	promptPath, err := prepare(conn, story, mode, dir, resultPath)
	if err != nil {
		return nil, Status{}, err
	}
	log.Printf("[review] %s/%s: no result yet — package prepared at %s", storyID, mode, promptPath)
	return nil, Status{Ready: false, PromptPath: promptPath, ResultPath: resultPath}, nil
}

// NotePath returns the vault note path mode's output was (or would be)
// written to for story — VaultNotePath on a freshly-completed Output is
// already populated, but a persisted row loaded back from the DB later
// (e.g. for GET /api/review/stories/{id}) isn't, since the path is fully
// deterministic from (vault_dir, hu_id, mode) and not worth a DB column.
func NotePath(story *Story, mode Mode) (string, error) {
	return vault.ReviewNotePath(story.VaultDir, story.HUID, string(mode))
}

// ValidMode reports whether mode is one of the four supported review modes.
func ValidMode(mode Mode) bool {
	return slices.Contains(Modes, mode)
}

// prepare writes the hand-off package and returns the prompt file's path.
func prepare(conn *sql.DB, story *Story, mode Mode, dir, resultPath string) (string, error) {
	inputs, err := gatherInputs(conn, story.ID, mode)
	if err != nil {
		return "", err
	}
	template, _, err := ResolveTemplate(conn, mode)
	if err != nil {
		return "", err
	}
	prompt, err := BuildPrompt(mode, template, story, inputs, resultPath)
	if err != nil {
		return "", err
	}
	promptPath := filepath.Join(dir, "PROMPT.md")
	if err := state.AtomicWriteBytes(promptPath, []byte(prompt)); err != nil {
		return "", err
	}
	return promptPath, nil
}

// gatherInputs fetches whichever prior-mode output exists, if any — see
// PromptInputs' doc comment for the graceful-fallback rationale.
func gatherInputs(conn *sql.DB, storyID string, mode Mode) (PromptInputs, error) {
	var in PromptInputs
	switch mode {
	case ModeTranslate:
		if out, ok, err := LatestOutput(conn, storyID, ModeValidate); err != nil {
			return in, err
		} else if ok {
			in.ValidateOutput = out.OutputJSON
		}
	case ModeDocument, ModeEdgeCases:
		if out, ok, err := LatestOutput(conn, storyID, ModeTranslate); err != nil {
			return in, err
		} else if ok {
			in.SpecText = out.OutputText
		}
	}
	return in, nil
}

func persistResult(conn *sql.DB, story *Story, mode Mode, data []byte) (*Output, error) {
	huNoteLink := strings.TrimSuffix(story.SourceNotePath, ".md")

	var outJSON json.RawMessage
	var outText string
	var noteContent string

	switch mode {
	case ModeValidate:
		cleaned, parsed, err := ParseValidate(data)
		if err != nil {
			return nil, err
		}
		outJSON = cleaned
		if err := SetCompleteness(conn, story.ID, scoreToCompleteness(parsed.TotalScore, parsed.MaxScore())); err != nil {
			return nil, err
		}

		dims := make([]vault.DimensionScoreView, 0, len(parsed.DimensionScores))
		for name, d := range parsed.DimensionScores {
			dims = append(dims, vault.DimensionScoreView{Name: name, Score: d.Score, Comment: d.Comment})
		}
		sort.Slice(dims, func(i, j int) bool { return dims[i].Name < dims[j].Name })

		noteContent, err = vault.RenderValidacion(vault.ValidacionView{
			HUID: story.HUID, HUNoteLink: huNoteLink,
			TotalScore: parsed.TotalScore, Readiness: parsed.Readiness, Dimensions: dims,
			BlockingIssues: parsed.BlockingIssues, RecommendedAdditions: parsed.RecommendedAdditions,
			RewrittenGoal: parsed.RewrittenGoal,
		})
		if err != nil {
			return nil, err
		}

	case ModeEdgeCases:
		cleaned, cases, err := ParseEdgeCases(data)
		if err != nil {
			return nil, err
		}
		outJSON = cleaned

		views := make([]vault.EdgeCaseView, len(cases))
		for i, c := range cases {
			views[i] = vault.EdgeCaseView{
				ID: c.ID, Category: c.Category, Description: c.Description,
				Expected: c.Expected, Risk: c.Risk, TestType: c.TestType,
			}
		}
		noteContent, err = vault.RenderCasosBorde(vault.EdgeCasesView{HUID: story.HUID, HUNoteLink: huNoteLink, Cases: views})
		if err != nil {
			return nil, err
		}

	case ModeTranslate, ModeDocument:
		text, err := ParseMarkdown(data)
		if err != nil {
			return nil, err
		}
		outText = text

		view := vault.MarkdownNoteView{HUID: story.HUID, HUNoteLink: huNoteLink, Body: text}
		if mode == ModeTranslate {
			noteContent, err = vault.RenderSpec(view)
		} else {
			noteContent, err = vault.RenderDocumentacion(view)
		}
		if err != nil {
			return nil, err
		}

	default:
		return nil, fmt.Errorf("unsupported mode: %q", mode)
	}

	notePath, err := vault.WriteReviewNote(story.VaultDir, story.HUID, string(mode), noteContent)
	if err != nil {
		return nil, fmt.Errorf("write vault note: %w", err)
	}

	out, err := InsertOutput(conn, story.ID, mode, outJSON, outText)
	if err != nil {
		return nil, err
	}
	out.VaultNotePath = notePath

	if status, ok := stageAfter[mode]; ok {
		if err := SetStoryStatus(conn, story.ID, status); err != nil {
			return nil, err
		}
	}
	if err := InsertAudit(conn, story.ID, string(mode), "completed"); err != nil {
		return nil, err
	}

	return out, nil
}

// scoreToCompleteness scales a validate total_score to 0-100 against the
// output's own maximum (2 × dimensions present — see ValidateOutput.MaxScore),
// so legacy 8-dimension outputs and Phase E's 10-dimension ones both map to
// the same 0-100 range.
func scoreToCompleteness(totalScore, maxScore int) int {
	if maxScore <= 0 {
		return 0
	}
	return int(math.Round(float64(totalScore) / float64(maxScore) * 100))
}
