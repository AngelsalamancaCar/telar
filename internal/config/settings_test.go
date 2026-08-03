package config

import "testing"

func TestWithRecentRunDedupesAndCaps(t *testing.T) {
	var s Settings

	// Add 9 distinct pairs; the cap is 8, so the oldest (first added) must
	// be dropped and the most recent must be first.
	for i := range 9 {
		s = s.WithRecentRun(RecentRun{
			InputDir:  "in" + string(rune('0'+i)),
			VaultDir:  "vault" + string(rune('0'+i)),
			Language:  "es",
			LastRunAt: "t" + string(rune('0'+i)),
		})
	}

	if len(s.RecentRuns) != maxRecentRuns {
		t.Fatalf("len(RecentRuns) = %d, want %d", len(s.RecentRuns), maxRecentRuns)
	}
	if s.RecentRuns[0].InputDir != "in8" {
		t.Errorf("most recent run should be first, got %+v", s.RecentRuns[0])
	}
	for _, r := range s.RecentRuns {
		if r.InputDir == "in0" {
			t.Errorf("expected oldest entry (in0) to be evicted, found: %+v", r)
		}
	}

	// Re-running the same (input_dir, vault_dir) pair replaces the old entry
	// in place at the front rather than appending a duplicate.
	s = s.WithRecentRun(RecentRun{InputDir: "in5", VaultDir: "vault5", Language: "en", LastRunAt: "t-latest"})
	count := 0
	for _, r := range s.RecentRuns {
		if r.InputDir == "in5" && r.VaultDir == "vault5" {
			count++
		}
	}
	if count != 1 {
		t.Errorf("expected exactly 1 entry for (in5, vault5), got %d", count)
	}
	if s.RecentRuns[0].Language != "en" || s.RecentRuns[0].LastRunAt != "t-latest" {
		t.Errorf("expected the re-run entry at front with updated fields, got %+v", s.RecentRuns[0])
	}
	if len(s.RecentRuns) != maxRecentRuns {
		t.Errorf("len(RecentRuns) after dedupe re-run = %d, want %d", len(s.RecentRuns), maxRecentRuns)
	}
}
