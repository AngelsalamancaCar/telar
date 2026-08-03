// Package pipeline orchestrates the six ingestion stages in order:
// ingest → diagnose → liteparse → payload → extract → vault. It is safe to
// call Run repeatedly with the
// same inputDir: every stage's own st.IsDone check makes an already-done
// stage a cheap no-op, so a second call naturally resumes where the first
// one left off — in particular, after extract pauses waiting for a
// hand-written extraction.json (see internal/extract), calling Run again
// once that file exists picks up right there and continues through vault
// generation.
package pipeline

import (
	"database/sql"
	"log"

	"telar/internal/config"
	"telar/internal/diagnose"
	"telar/internal/extract"
	"telar/internal/ingest"
	"telar/internal/liteparse"
	"telar/internal/payload"
	"telar/internal/review"
	"telar/internal/state"
	"telar/internal/vault"
)

// supportedLanguages is the set of output languages a run may request; the
// value is passed through to the extraction prompt and the vault templates.
var supportedLanguages = map[string]bool{
	"es": true, "en": true, "fr": true, "pt": true, "de": true,
}

type StageStatus struct {
	Stage string `json:"stage"`
	Done  bool   `json:"done"`
}

type RunResult struct {
	Stages         []StageStatus `json:"stages"`
	WaitingExtract bool          `json:"waiting_extract"`
	PromptPath     string        `json:"prompt_path,omitempty"`
	ResultPath     string        `json:"result_path,omitempty"`
	Done           bool          `json:"done"`
	VaultDir       string        `json:"vault_dir,omitempty"`
}

// ProgressFunc is invoked at each stage boundary with one of "running",
// "done", "waiting", or "error". A nil ProgressFunc is a no-op, so existing
// callers that don't care about live progress are unaffected.
type ProgressFunc func(stage, status string)

// Run executes (or resumes) the ingestion pipeline for inputDir, writing the
// resulting vault folder inside vaultDir. force clears all checkpoints
// first, so every stage re-runs instead of resuming. conn seeds the review pipeline's
// `stories` table (see internal/review) once the vault is generated. progress,
// if non-nil, is called at each stage boundary — see internal/server's
// pipeline_runner.go, which uses it to serve GET /api/pipeline/status while a
// run is in flight.
func Run(inputDir, vaultDir, language string, force bool, litBinaryPath string, conn *sql.DB, progress ProgressFunc) (*RunResult, error) {
	report := func(stage, status string) {
		if progress != nil {
			progress(stage, status)
		}
	}

	if !supportedLanguages[language] {
		language = "es"
	}

	cfg := config.NewPipelineConfig(inputDir, language)
	if err := cfg.EnsureDirs(); err != nil {
		return nil, err
	}

	st, err := state.Load(cfg.StatePath())
	if err != nil {
		return nil, err
	}

	if force {
		if err := st.ClearCompleted(); err != nil {
			return nil, err
		}
	}

	report("ingest", "running")
	if _, err := ingest.Run(cfg, st); err != nil {
		report("ingest", "error")
		return nil, err
	}
	report("ingest", "done")

	report("diagnose", "running")
	diagnostico, err := diagnose.Run(cfg, st)
	if err != nil {
		report("diagnose", "error")
		return nil, err
	}
	report("diagnose", "done")

	report("parse_local", "running")
	parsedTexts, err := liteparse.Run(cfg, st, diagnostico, litBinaryPath)
	if err != nil {
		report("parse_local", "error")
		return nil, err
	}
	report("parse_local", "done")

	report("build_payload", "running")
	if _, err := payload.Run(cfg, st, diagnostico, parsedTexts); err != nil {
		report("build_payload", "error")
		return nil, err
	}
	report("build_payload", "done")

	report("extract", "running")
	extraction, status, err := extract.Run(cfg, st, diagnostico, parsedTexts, conn)
	if err != nil {
		report("extract", "error")
		return nil, err
	}
	if !status.Ready {
		report("extract", "waiting")
		return &RunResult{
			Stages:         stageStatuses(st),
			WaitingExtract: true,
			PromptPath:     status.PromptPath,
			ResultPath:     cfg.ExtractionPath(),
		}, nil
	}
	report("extract", "done")

	report("generate_vault", "running")
	vaultPath, err := vault.Run(cfg, st, extraction, vaultDir)
	if err != nil {
		report("generate_vault", "error")
		return nil, err
	}
	report("generate_vault", "done")

	if err := review.SeedStories(conn, extraction, vaultPath, language); err != nil {
		log.Printf("[pipeline] warning: could not seed review stories: %v", err)
	}

	return &RunResult{
		Stages:   stageStatuses(st),
		Done:     true,
		VaultDir: vaultPath,
	}, nil
}

func stageStatuses(st *state.Manager) []StageStatus {
	out := make([]StageStatus, len(state.Stages))
	for i, s := range state.Stages {
		out[i] = StageStatus{Stage: s, Done: st.IsDone(s)}
	}
	return out
}
