package daemon

import (
	"context"
	"database/sql"
	"fmt"
)

// sessionCols is the sessionRow columns every sessions query selects.
const sessionCols = `id, repo_id, COALESCE(worktree_path,''), COALESCE(branch,''), agent, started_at, COALESCE(ended_at,0),
 COALESCE(head_before_oid,''), COALESCE(head_after_oid,''), receipt, detection, confidence`

// sessionRows lists agent_sessions rows of every detection (hooked, mcp when there were no hooks, and inferred), live
// first.
func (d *Daemon) sessionRows(ctx context.Context, repoID, sessionID string, limit int) ([]sessionRow, error) {
	q := `SELECT ` + sessionCols + ` FROM agent_sessions WHERE detection IN ('hooked','mcp','inferred')`
	var args []any
	if repoID != "" {
		q += ` AND repo_id = ?`
		args = append(args, repoID)
	}
	if sessionID != "" {
		q += ` AND id = ?`
		args = append(args, sessionID)
	}
	q += ` ORDER BY (ended_at IS NULL) DESC, started_at DESC, id LIMIT ?`
	args = append(args, limit)
	rs, err := d.files.Ledger().Readers().QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("daemon: sessions: %w", err)
	}
	defer rs.Close()
	var out []sessionRow
	for rs.Next() {
		var r sessionRow
		var rc sql.NullString
		if err := rs.Scan(&r.id, &r.repoID, &r.worktree, &r.branch, &r.agent, &r.started, &r.ended, &r.headBefore, &r.headAfter, &rc, &r.detection, &r.confidence); err != nil {
			return nil, fmt.Errorf("daemon: sessions: %w", err)
		}
		if rc.Valid {
			r.receipt = []byte(rc.String)
		}
		out = append(out, r)
	}
	return out, rs.Err()
}
