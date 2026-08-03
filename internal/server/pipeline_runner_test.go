package server

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"telar/internal/db"
)

// TestPipelineRunnerStartRejectsConcurrent verifies only one run is ever
// active — Start returns false without touching state while one is already
// running.
func TestPipelineRunnerStartRejectsConcurrent(t *testing.T) {
	runner := newPipelineRunner()
	runner.running = true // simulate an in-flight run without needing real I/O

	if runner.Start("in", "vault", "es", false, "", nil) {
		t.Fatal("expected Start to return false while a run is already active")
	}
}

// TestPipelineRunnerSnapshotReflectsProgress drives a real (hermetic, no
// external binaries) run through pipelineRunner.Start and polls Snapshot
// until it settles, mirroring pipeline_test.go's fixture but exercised
// through the async runner + status snapshot path used by
// GET /api/pipeline/status.
func TestPipelineRunnerSnapshotReflectsProgress(t *testing.T) {
	inputDir := t.TempDir()
	vaultDir := t.TempDir()

	conn, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	if err := os.WriteFile(filepath.Join(inputDir, "design.png"), nil, 0o644); err != nil {
		t.Fatal(err)
	}

	runner := newPipelineRunner()
	if !runner.Start(inputDir, vaultDir, "es", false, "", conn) {
		t.Fatal("expected Start to launch a run")
	}

	snap := waitUntilNotRunning(t, runner)
	if !snap.WaitingExtract {
		t.Fatalf("expected WaitingExtract=true, got %+v", snap)
	}
	if snap.PromptPath == "" {
		t.Fatal("expected a non-empty PromptPath in the snapshot")
	}
	if snap.Error != "" {
		t.Fatalf("unexpected error in snapshot: %s", snap.Error)
	}

	var extractStatus, ingestStatus string
	for _, s := range snap.Stages {
		switch s.Stage {
		case "extract":
			extractStatus = s.Status
		case "ingest":
			ingestStatus = s.Status
		}
	}
	if extractStatus != "waiting" {
		t.Errorf("extract stage status = %q, want %q", extractStatus, "waiting")
	}
	if ingestStatus != "done" {
		t.Errorf("ingest stage status = %q, want %q", ingestStatus, "done")
	}
}

func waitUntilNotRunning(t *testing.T, runner *pipelineRunner) pipelineStatus {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		snap := runner.Snapshot()
		if !snap.Running {
			return snap
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("pipeline run did not finish within the test deadline")
	return pipelineStatus{}
}
