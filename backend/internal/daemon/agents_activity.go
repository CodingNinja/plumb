package daemon

import (
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"plumb.app/backend/internal/protocol/gen"
)

// The agents.activity topic (nt-03) reads the hook sessions the spool ingester recorded: the live ones, and the
// current state of sessions a subscriber saw live that have since ended. The topic (service/agents) polls this and
// publishes the differences, so the ingester itself is unchanged.

// activityCap is the snapshot's schema limit on live sessions.
const activityCap = 200

// AgentActivity returns the live hooked sessions of repoID (all when empty), newest first, and the stored state of
// each session in track that is no longer live (ended). It ingests the spool first so the newest hooks are in it.
func (d *Daemon) AgentActivity(ctx context.Context, repoID string, track []string) (live, ended []gen.AgentSession, err error) {
	if _, err := d.IngestSpool(ctx); err != nil {
		d.log.WarnContext(ctx, "daemon: hook spool", "err", err) // answer with what is stored
	}
	rows, err := d.activityRows(ctx, repoID, `ended_at IS NULL`, nil, activityCap)
	if err != nil {
		return nil, nil, err
	}
	live = make([]gen.AgentSession, 0, len(rows))
	seen := map[string]bool{}
	for i := range rows {
		seen[rows[i].id] = true
		live = append(live, d.activitySession(ctx, &rows[i]))
	}
	var gone []any
	for _, id := range track {
		if !seen[id] {
			gone = append(gone, id)
		}
	}
	if len(gone) == 0 {
		return live, nil, nil
	}
	marks := strings.TrimSuffix(strings.Repeat("?,", len(gone)), ",")
	endedRows, err := d.activityRows(ctx, repoID, `ended_at IS NOT NULL AND id IN (`+marks+`)`, gone, len(gone))
	if err != nil {
		return nil, nil, err
	}
	for i := range endedRows {
		ended = append(ended, d.activitySession(ctx, &endedRows[i]))
	}
	return live, ended, nil
}

func (d *Daemon) activityRows(ctx context.Context, repoID, cond string, args []any, limit int) ([]sessionRow, error) {
	q := `SELECT id, repo_id, COALESCE(worktree_path,''), COALESCE(branch,''), agent, started_at, COALESCE(ended_at,0),
 COALESCE(head_before_oid,''), COALESCE(head_after_oid,''), '' FROM agent_sessions WHERE detection = 'hooked' AND ` + cond
	if repoID != "" {
		q += ` AND repo_id = ?`
		args = append(args, repoID)
	}
	q += ` ORDER BY started_at DESC, id LIMIT ?`
	args = append(args, limit)
	rs, err := d.files.Ledger().Readers().QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("daemon: activity: %w", err)
	}
	defer rs.Close()
	var out []sessionRow
	for rs.Next() {
		var r sessionRow
		var rc string
		if err := rs.Scan(&r.id, &r.repoID, &r.worktree, &r.branch, &r.agent, &r.started, &r.ended, &r.headBefore, &r.headAfter, &rc); err != nil {
			return nil, fmt.Errorf("daemon: activity: %w", err)
		}
		out = append(out, r)
	}
	return out, rs.Err()
}

// activitySession is the wire form of a row: documents touched are the distinct documents the session read or wrote;
// commits are counted for an ended session whose two HEADs are known (one git process, only when it ended).
func (d *Daemon) activitySession(ctx context.Context, r *sessionRow) gen.AgentSession {
	s := gen.AgentSession{
		SessionID: r.id, RepoID: r.repoID, Agent: r.agent, Branch: r.branch, Worktree: r.worktree,
		StartedAt: time.UnixMilli(r.started).UTC(), Live: r.ended == 0,
	}
	var n int64
	if err := d.files.Activity().Readers().QueryRowContext(ctx,
		`SELECT COUNT(DISTINCT path) FROM session_file_touches WHERE session_id = ? AND is_doc = 1`, r.id).Scan(&n); err == nil {
		s.DocsTouched = n
	}
	if r.ended > 0 {
		s.EndedAt = time.UnixMilli(r.ended).UTC()
		s.Commits = d.commitCount(ctx, r)
	}
	return s
}

func (d *Daemon) commitCount(ctx context.Context, r *sessionRow) int64 {
	if r.headBefore == "" || r.headAfter == "" || r.headBefore == r.headAfter {
		return 0
	}
	rt := d.runtimeOf(r.repoID)
	if rt == nil {
		return 0
	}
	dir := r.worktree
	if dir == "" {
		dir = rt.Record().RootPath
	}
	out, err := exec.CommandContext(ctx, "git", "-C", dir, "rev-list", "--count", r.headBefore+".."+r.headAfter).Output()
	if err != nil {
		return 0
	}
	n, _ := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
	return n
}
