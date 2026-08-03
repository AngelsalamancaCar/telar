// pipelineRunner makes POST /api/pipeline/run non-blocking: it starts
// pipeline.Run in a goroutine and lets the caller poll GET
// /api/pipeline/status for live per-stage progress instead of waiting on the
// whole (possibly slow, external-binary-shelling) run synchronously. Only
// one run is ever active at a time — matching the reality that the server
// has a single active vault connection — so Start reports whether it
// actually launched a run.
package server

import (
	"database/sql"
	"sync"
	"time"

	"telar/internal/pipeline"
	"telar/internal/state"
)

type stageProgress struct {
	Stage  string `json:"stage"`
	Status string `json:"status"` // pending, running, done, waiting, error
}

type pipelineStatus struct {
	Running        bool                `json:"running"`
	InputDir       string              `json:"input_dir,omitempty"`
	VaultDir       string              `json:"vault_dir,omitempty"`
	Language       string              `json:"language,omitempty"`
	StartedAt      string              `json:"started_at,omitempty"`
	Stages         []stageProgress     `json:"stages"`
	WaitingExtract bool                `json:"waiting_extract,omitempty"`
	PromptPath     string              `json:"prompt_path,omitempty"`
	ResultPath     string              `json:"result_path,omitempty"`
	Result         *pipeline.RunResult `json:"result,omitempty"`
	Error          string              `json:"error,omitempty"`
}

type pipelineRunner struct {
	mu sync.Mutex

	running   bool
	inputDir  string
	vaultDir  string
	language  string
	startedAt time.Time
	stages    map[string]string
	result    *pipeline.RunResult
	err       string
}

func newPipelineRunner() *pipelineRunner {
	return &pipelineRunner{}
}

// Start launches a new run if none is active. It returns false without doing
// anything if a run is already in flight — the caller should respond 409.
func (p *pipelineRunner) Start(inputDir, vaultDir, language string, force bool, litBinaryPath string, conn *sql.DB) bool {
	p.mu.Lock()
	if p.running {
		p.mu.Unlock()
		return false
	}

	stages := make(map[string]string, len(state.Stages))
	for _, s := range state.Stages {
		stages[s] = "pending"
	}

	p.running = true
	p.inputDir = inputDir
	p.vaultDir = vaultDir
	p.language = language
	p.startedAt = time.Now()
	p.stages = stages
	p.result = nil
	p.err = ""
	p.mu.Unlock()

	go func() {
		result, err := pipeline.Run(inputDir, vaultDir, language, force, litBinaryPath, conn, p.report)

		p.mu.Lock()
		defer p.mu.Unlock()
		p.running = false
		if err != nil {
			p.err = err.Error()
		} else {
			p.result = result
		}
	}()

	return true
}

func (p *pipelineRunner) report(stage, status string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.stages[stage] = status
}

// Snapshot returns the current state for GET /api/pipeline/status.
func (p *pipelineRunner) Snapshot() pipelineStatus {
	p.mu.Lock()
	defer p.mu.Unlock()

	stages := make([]stageProgress, len(state.Stages))
	for i, s := range state.Stages {
		status := p.stages[s]
		if status == "" {
			status = "pending"
		}
		stages[i] = stageProgress{Stage: s, Status: status}
	}

	snap := pipelineStatus{
		Running:  p.running,
		InputDir: p.inputDir,
		VaultDir: p.vaultDir,
		Language: p.language,
		Stages:   stages,
		Error:    p.err,
	}
	if !p.startedAt.IsZero() {
		snap.StartedAt = p.startedAt.Format(time.RFC3339)
	}
	if p.result != nil {
		snap.Result = p.result
		snap.WaitingExtract = p.result.WaitingExtract
		snap.PromptPath = p.result.PromptPath
		snap.ResultPath = p.result.ResultPath
	}
	return snap
}
