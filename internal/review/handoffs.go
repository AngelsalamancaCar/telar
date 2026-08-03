package review

import (
	"database/sql"
	"path/filepath"

	"telar/internal/config"
)

// maxHandoffHistory caps the Library page's "Historial de hand-offs" table
// (Phase D3) — recent activity is what's useful; audit_log otherwise grows
// unbounded.
const maxHandoffHistory = 100

// HandoffHistoryItem is one past completed review-mode hand-off, joined
// against its story for display.
type HandoffHistoryItem struct {
	StoryID    string
	HUID       string
	Platform   string
	Mode       string
	CreatedAt  string
	PackageDir string
	PromptPath string
}

// ListHandoffHistory returns the most recent completed review-mode
// hand-offs (audit_log's "completed" rows, which are the only ones written —
// see persistResult) joined with their story, most recent first. dbPath
// resolves each row's deterministic package directory (internal/config.
// StoryPackageDir) so a past prompt can be reopened/copied via the
// GET /api/review/stories/{id}/prompt endpoint without re-deriving the path
// in JS.
func ListHandoffHistory(conn *sql.DB, dbPath string) ([]HandoffHistoryItem, error) {
	rows, err := conn.Query(`
		SELECT a.story_id, s.hu_id, s.platform, a.mode, a.created_at
		FROM audit_log a
		JOIN stories s ON s.id = a.story_id
		WHERE a.mode != ''
		ORDER BY a.created_at DESC, a.id DESC
		LIMIT ?`, maxHandoffHistory)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []HandoffHistoryItem
	for rows.Next() {
		var item HandoffHistoryItem
		if err := rows.Scan(&item.StoryID, &item.HUID, &item.Platform, &item.Mode, &item.CreatedAt); err != nil {
			return nil, err
		}
		dir, err := config.StoryPackageDir(dbPath, item.StoryID, item.HUID, item.Mode)
		if err != nil {
			return nil, err
		}
		item.PackageDir = dir
		item.PromptPath = filepath.Join(dir, "PROMPT.md")
		out = append(out, item)
	}
	return out, rows.Err()
}
