package daemon

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"plumb.app/backend/internal/core/agentkind"
	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/sessioninfer"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
)

// Inferred agent sessions (as-05, APP_DESIGN 12.8): sessions no hook reported and no MCP client announced, worked out
// by engines/sessioninfer from the repository's recent commits and the save times of the files they and the working
// copies changed. They are written as agent_sessions rows with detection 'inferred', an 'inf_' id, the confidence
// and, in detection_rule, the reason in plain words (decisions/as-05-inferred-sessions.md).

const (
	// inferLookback is how far back inference looks.
	inferLookback = 7 * 24 * time.Hour
	// inferMaxCommits bounds the commits one pass reads (newest first), so a busy repository stays cheap.
	inferMaxCommits = 2000
	// inferMaxStats bounds the files one pass asks the file system about.
	inferMaxStats = 20000
	// inferEvery is how often the spool loop runs a pass.
	inferEvery = time.Minute
)

var inferMu sync.Mutex

// InferSessions runs one inference pass over every registered repository and returns how many inferred sessions it
// created or changed. A repository that cannot be read is skipped and logged.
func (d *Daemon) InferSessions(ctx context.Context) (int, error) {
	inferMu.Lock() // one pass at a time: two would both insert the same new session
	defer inferMu.Unlock()
	d.mu.Lock()
	rts := make([]*RepoRuntime, 0, len(d.repos))
	for _, id := range slices.SortedFunc(maps.Keys(d.repos), ids.ID.Compare) {
		rts = append(rts, d.repos[id])
	}
	d.mu.Unlock()
	n := 0
	var errs []error
	for _, rt := range rts {
		k, err := d.inferRepo(ctx, rt)
		n += k
		if err != nil {
			if ctx.Err() != nil {
				return n, ctx.Err()
			}
			errs = append(errs, err)
		}
	}
	return n, errors.Join(errs...)
}

func (d *Daemon) inferRepo(ctx context.Context, rt *RepoRuntime) (int, error) {
	if rt.IndexFile() == nil || rt.Index() == nil {
		return 0, nil
	}
	now := d.clk.Now()
	since := now.Add(-inferLookback).UnixMilli()
	in := sessioninfer.Input{Now: now.UnixMilli()}
	wts := d.inferWorktrees(ctx, rt)
	commits, err := d.inferCommits(ctx, rt, since, wts)
	if err != nil {
		return 0, err
	}
	in.Commits = commits
	in.Writes = d.inferWrites(ctx, rt, since, in.Now, commits, wts)
	if in.Known, err = d.knownWindows(ctx, rt.id.String(), since); err != nil {
		return 0, err
	}
	return d.writeInferred(ctx, rt.id.String(), since, sessioninfer.Infer(&in), in.Known)
}

// inferTree is one working copy: its path, short branch name and head.
type inferTree struct {
	path, branch, head string
	main               bool
}

func (d *Daemon) inferWorktrees(ctx context.Context, rt *RepoRuntime) []inferTree {
	var out []inferTree
	for page := (store.Page{}).Normalize(); ; {
		wts, next, err := rt.Index().Worktrees(ctx, page)
		if err != nil {
			break
		}
		for i := range wts {
			w := &wts[i]
			if w.Bare || w.Path == "" {
				continue
			}
			t := inferTree{path: w.Path, branch: shortBranch(w.Branch), main: w.Main}
			if !w.Head.IsZero() {
				t.head = w.Head.String()
			}
			out = append(out, t)
		}
		if next == "" {
			break
		}
		page.Cursor = next
	}
	if len(out) == 0 {
		out = append(out, inferTree{path: rt.Record().RootPath, main: true})
	}
	return out
}

func shortBranch(ref string) string { return strings.TrimPrefix(ref, "refs/heads/") }

// inferCommits reads the reachable commits since the lookback (newest inferMaxCommits) with their files, and puts
// each on a branch: the default branch for what it holds, an agent-named branch (claude/…) for what only that branch
// holds, else the branch of a working copy whose head reaches it.
func (d *Daemon) inferCommits(ctx context.Context, rt *RepoRuntime, since int64, wts []inferTree) ([]sessioninfer.Commit, error) {
	db := rt.IndexFile().DB().Readers()
	repoID := rt.id.String()
	rows, err := db.QueryContext(ctx, `SELECT id, oid, parent_oids, committer_time, COALESCE(agent_kind,'') FROM commits
 WHERE repo_id = ? AND is_reachable = 1 AND committer_time >= ? ORDER BY committer_time DESC, oid LIMIT ?`, repoID, since/1000, inferMaxCommits)
	if err != nil {
		return nil, fmt.Errorf("daemon: inferred sessions: commits: %w", err)
	}
	type row struct {
		c       sessioninfer.Commit
		parents []string
	}
	byID := map[int64]*row{}
	byOID := map[string]*row{}
	var order []*row
	for rows.Next() {
		var id, at int64
		var oid, parents, kind string
		if err := rows.Scan(&id, &oid, &parents, &at, &kind); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("daemon: inferred sessions: commits: %w", err)
		}
		r := &row{c: sessioninfer.Commit{OID: oid, At: at * 1000}, parents: strings.Fields(parents)}
		if len(r.parents) > 0 {
			r.c.Parent = r.parents[0]
		}
		if k, ok := agentkind.Parse(kind); ok {
			r.c.Agent = k
		}
		byID[id], byOID[oid] = r, r
		order = append(order, r)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, fmt.Errorf("daemon: inferred sessions: commits: %w", err)
	}
	if len(order) == 0 {
		return nil, nil
	}
	files, err := db.QueryContext(ctx, `SELECT f.commit_id, f.path, f.status, f.file_kind FROM commit_files f
 JOIN commits c ON c.id = f.commit_id WHERE c.repo_id = ? AND c.is_reachable = 1 AND c.committer_time >= ? ORDER BY f.commit_id, f.path`, repoID, since/1000)
	if err != nil {
		return nil, fmt.Errorf("daemon: inferred sessions: commit files: %w", err)
	}
	for files.Next() {
		var id int64
		var p, status, kind string
		if err := files.Scan(&id, &p, &status, &kind); err != nil {
			_ = files.Close()
			return nil, fmt.Errorf("daemon: inferred sessions: commit files: %w", err)
		}
		if r := byID[id]; r != nil && status != "D" {
			r.c.Files = append(r.c.Files, sessioninfer.File{Path: p, New: status == "A", Doc: kind == "knowledge"})
		}
	}
	if err := errors.Join(files.Err(), files.Close()); err != nil {
		return nil, fmt.Errorf("daemon: inferred sessions: commit files: %w", err)
	}
	// walk marks the commits a tip reaches inside the range; stop skips commits (and what lies behind them).
	walk := func(tip string, stop map[string]bool, visit func(*row)) {
		seen := map[string]bool{}
		stack := []string{tip}
		for len(stack) > 0 {
			oid := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			r := byOID[oid]
			if r == nil || seen[oid] || stop[oid] {
				continue
			}
			seen[oid] = true
			visit(r)
			stack = append(stack, r.parents...)
		}
	}
	branches := d.branchTips(ctx, rt)
	def, defTip := "", ""
	if err := db.QueryRowContext(ctx, `SELECT COALESCE(ref_name,'') FROM snapshots WHERE repo_id = ? AND is_default = 1`, repoID).Scan(&def); err == nil {
		def = shortBranch(def)
		defTip = branches[def]
	}
	if defTip == "" {
		for _, w := range wts {
			if w.main {
				def, defTip = w.branch, w.head
			}
		}
	}
	onDefault := map[string]bool{}
	if defTip != "" {
		walk(defTip, nil, func(r *row) { onDefault[r.c.OID], r.c.Branch = true, def })
	}
	for _, name := range slices.Sorted(maps.Keys(branches)) {
		if sessioninfer.BranchAgent(name) != "" {
			walk(branches[name], onDefault, func(r *row) {
				if sessioninfer.BranchAgent(r.c.Branch) == "" {
					r.c.Branch = name
				}
			})
		}
	}
	for _, w := range wts {
		if w.head != "" {
			walk(w.head, onDefault, func(r *row) {
				if r.c.Branch == "" {
					r.c.Branch = w.branch
				}
			})
		}
	}
	out := make([]sessioninfer.Commit, 0, len(order))
	for _, r := range slices.Backward(order) {
		out = append(out, r.c)
	}
	return out, nil
}

// branchTips maps each local branch's short name to its tip.
func (d *Daemon) branchTips(ctx context.Context, rt *RepoRuntime) map[string]string {
	out := map[string]string{}
	rows, err := rt.IndexFile().DB().Readers().QueryContext(ctx, `SELECT name, oid FROM refs WHERE repo_id = ? AND kind = 'branch'`, rt.id.String())
	if err != nil {
		d.log.DebugContext(ctx, "daemon: inferred sessions: refs", "err", err)
		return out
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var name, oid string
		if rows.Scan(&name, &oid) == nil {
			out[shortBranch(name)] = oid
		}
	}
	return out
}

// inferWrites are the save times of the files the range's commits changed (when the file was saved before its last
// commit, so a later checkout does not look like a burst of writing) and of each working copy's changed and new
// files.
func (d *Daemon) inferWrites(ctx context.Context, rt *RepoRuntime, since, now int64, commits []sessioninfer.Commit, wts []inferTree) []sessioninfer.Write {
	byBranch := map[string]inferTree{}
	var main inferTree
	for _, w := range wts {
		if _, ok := byBranch[w.branch]; !ok && w.branch != "" {
			byBranch[w.branch] = w
		}
		if w.main {
			main = w
		}
	}
	stats := 0
	saved := func(root, p string) (int64, bool) {
		if stats >= inferMaxStats || ctx.Err() != nil {
			return 0, false
		}
		stats++
		fi, err := os.Lstat(filepath.Join(root, filepath.FromSlash(p)))
		if err != nil || !fi.Mode().IsRegular() {
			return 0, false
		}
		at := fi.ModTime().UnixMilli()
		return at, at >= since && at <= now+inferEvery.Milliseconds() // a clock set wrong is not a burst
	}
	var out []sessioninfer.Write
	dirty := map[string]bool{} // worktree\x00path
	for _, w := range wts {
		for e, err := range rt.Source().Status(ctx, w.path) {
			if err != nil {
				d.log.DebugContext(ctx, "daemon: inferred sessions: status", "worktree", w.path, "err", err)
				break
			}
			if e.Kind == repo.StatusUnmerged || e.Unstaged == repo.Deleted || e.Staged == repo.Deleted {
				continue
			}
			p := e.Path.String()
			dirty[w.path+"\x00"+p] = true
			if at, ok := saved(w.path, p); ok {
				out = append(out, sessioninfer.Write{
					At: at, Path: p, New: e.Kind == repo.StatusUntracked || e.Staged == repo.Added,
					Doc: isDocPath(p), Branch: w.branch, Worktree: w.path,
				})
			}
		}
	}
	// Newest commit first: a file's last commit decides.
	done := map[string]bool{}
	for i := len(commits) - 1; i >= 0; i-- {
		c := &commits[i]
		w, ok := byBranch[c.Branch]
		if !ok {
			w = main
		}
		for _, f := range c.Files {
			key := w.path + "\x00" + f.Path
			if done[key] || dirty[key] {
				continue
			}
			done[key] = true
			if at, ok := saved(w.path, f.Path); ok && at <= c.At+999 {
				out = append(out, sessioninfer.Write{At: at, Path: f.Path, New: f.New, Doc: f.Doc, Branch: c.Branch, Worktree: w.path})
			}
		}
	}
	return out
}

// isDocPath reports whether a working-copy file is a document, by extension (the index decides for committed ones).
func isDocPath(p string) bool {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".md", ".markdown", ".mdx", ".txt", ".rst", ".adoc":
		return true
	}
	return false
}

// knownWindows are the repository's hooked and MCP sessions that may overlap the range.
func (d *Daemon) knownWindows(ctx context.Context, repoID string, since int64) ([]sessioninfer.Window, error) {
	rows, err := d.files.Ledger().Readers().QueryContext(ctx, `SELECT id, started_at, COALESCE(ended_at, 0) FROM agent_sessions
 WHERE repo_id = ? AND detection IN ('hooked','mcp') AND (ended_at IS NULL OR ended_at >= ?) ORDER BY started_at, id`, repoID, since)
	if err != nil {
		return nil, fmt.Errorf("daemon: inferred sessions: known sessions: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []sessioninfer.Window
	for rows.Next() {
		var w sessioninfer.Window
		if err := rows.Scan(&w.ID, &w.Start, &w.End); err != nil {
			return nil, fmt.Errorf("daemon: inferred sessions: known sessions: %w", err)
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// inferredRow is a stored inferred session.
type inferredRow struct {
	id                  string
	started, ended      int64 // ended 0 = live
	agent, branch, rule string
	conf                float64
	headAfter           string
	used                bool
}

// writeInferred stores the sessions: one that overlaps a stored inferred session (within the idle gap) updates it,
// keeping its id; others get a new inf_ id. A stored inferred session that a hooked or MCP session now covers is
// removed (the hooked session wins); others are kept, so a pass that sees less (an index being rebuilt) loses nothing.
func (d *Daemon) writeInferred(ctx context.Context, repoID string, since int64, found []sessioninfer.Session, known []sessioninfer.Window) (int, error) {
	stored, err := d.storedInferred(ctx, repoID, since)
	if err != nil {
		return 0, err
	}
	type write struct {
		id  string
		s   *sessioninfer.Session
		new bool
	}
	var writes []write
	for i := range found {
		s := &found[i]
		var match *inferredRow
		for j := range stored {
			r := &stored[j]
			end := r.ended
			if end == 0 {
				end = s.End
			}
			if !r.used && r.started <= s.End+sessioninfer.IdleGapMS && end >= s.Start-sessioninfer.IdleGapMS {
				match = r
				break
			}
		}
		if match == nil {
			writes = append(writes, write{id: "inf_" + d.ids.New().String(), s: s, new: true})
			continue
		}
		match.used = true
		if match.started == min(match.started, s.Start) && match.ended == endedOf(s) && match.agent == string(s.Agent) &&
			match.branch == s.Branch && match.rule == s.Reason && match.conf == s.Confidence && match.headAfter == s.HeadAfter {
			continue // unchanged: keep its stored receipt
		}
		writes = append(writes, write{id: match.id, s: s})
	}
	var gone []string
	for i := range stored {
		if r := &stored[i]; !r.used && covered(r, known) {
			gone = append(gone, r.id)
		}
	}
	// A stored live row no pass finds any more (commits rewritten, branch deleted, index rebuilt) is not deleted but
	// ended once its work has been quiet longer than the idle gap, at its last event.
	type closing struct {
		id string
		at int64
	}
	var closes []closing
	nowMS := d.clk.Now().UnixMilli()
	for i := range stored {
		r := &stored[i]
		if r.used || r.ended != 0 || covered(r, known) {
			continue
		}
		last := r.started
		var touched sql.NullInt64
		if err := d.files.Activity().Readers().QueryRowContext(ctx, `SELECT MAX(last_at) FROM session_file_touches WHERE session_id = ?`, r.id).Scan(&touched); err == nil && touched.Valid {
			last = max(last, touched.Int64)
		}
		if nowMS-last > sessioninfer.IdleGapMS {
			closes = append(closes, closing{r.id, last})
		}
	}
	if len(writes) == 0 && len(gone) == 0 && len(closes) == 0 {
		return 0, nil
	}
	err = d.files.Ledger().Update(ctx, func(tx *infra.Tx) error {
		for _, w := range writes {
			s := w.s
			endReason := "quiet" // an inferred session ends when the work goes quiet
			if s.Live {
				endReason = ""
			}
			args := []any{
				nullStr(s.Worktree), nullStr(s.Branch), string(s.Agent), s.Confidence, s.Reason, s.Start,
				nullInt(!s.Live, s.End), nullStr(s.HeadBefore), nullStr(s.HeadAfter), nullStr(endReason),
			}
			if w.new {
				if _, err := tx.Exec(`INSERT INTO agent_sessions(id, repo_id, worktree_path, branch, agent, detection, confidence,
 detection_rule, started_at, ended_at, head_before_oid, head_after_oid, end_reason) VALUES (?, ?, ?, ?, ?, 'inferred', ?, ?, ?, ?, ?, ?, ?)`,
					append([]any{w.id, repoID}, args...)...); err != nil {
					return err
				}
				continue
			}
			if _, err := tx.Exec(`UPDATE agent_sessions SET worktree_path = ?, branch = ?, agent = ?, confidence = ?, detection_rule = ?,
 started_at = MIN(started_at, ?), ended_at = ?, head_before_oid = COALESCE(head_before_oid, ?), head_after_oid = ?, end_reason = ?,
 receipt = NULL WHERE id = ? AND detection = 'inferred'`, append(args, w.id)...); err != nil {
				return err
			}
		}
		for _, c := range closes {
			if _, err := tx.Exec(`UPDATE agent_sessions SET ended_at = ?, end_reason = 'quiet', receipt = NULL WHERE id = ? AND detection = 'inferred' AND ended_at IS NULL`, c.at, c.id); err != nil {
				return err
			}
		}
		for _, id := range gone {
			if _, err := tx.Exec(`DELETE FROM agent_sessions WHERE id = ? AND detection = 'inferred'`, id); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("daemon: inferred sessions: %w", err)
	}
	// The files each session changed, for its receipt (activity.sqlite: rebuilt for every session written).
	err = d.files.Activity().Update(ctx, func(tx *infra.Tx) error {
		for _, id := range gone {
			if _, err := tx.Exec(`DELETE FROM session_file_touches WHERE session_id = ?`, id); err != nil {
				return err
			}
		}
		for _, w := range writes {
			if _, err := tx.Exec(`DELETE FROM session_file_touches WHERE session_id = ?`, w.id); err != nil {
				return err
			}
			for _, t := range w.s.Touches {
				change := "modified"
				if t.New {
					change = "created"
				}
				if _, err := tx.Exec(`INSERT INTO session_file_touches(session_id, path, change, is_doc, first_at, last_at) VALUES (?, ?, ?, ?, ?, ?)`,
					w.id, t.Path, change, boolInt(t.Doc), t.At, t.At); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("daemon: inferred sessions: files: %w", err)
	}
	return len(writes) + len(closes), nil
}

func endedOf(s *sessioninfer.Session) int64 {
	if s.Live {
		return 0
	}
	return s.End
}

// covered reports whether a hooked or MCP session's window holds the stored inferred session's start.
func covered(r *inferredRow, known []sessioninfer.Window) bool {
	for _, w := range known {
		if r.started >= w.Start && (w.End == 0 || r.started <= w.End) {
			return true
		}
	}
	return false
}

func (d *Daemon) storedInferred(ctx context.Context, repoID string, since int64) ([]inferredRow, error) {
	rows, err := d.files.Ledger().Readers().QueryContext(ctx, `SELECT id, started_at, COALESCE(ended_at, 0), agent, COALESCE(branch,''),
 COALESCE(detection_rule,''), confidence, COALESCE(head_after_oid,'') FROM agent_sessions
 WHERE repo_id = ? AND detection = 'inferred' AND (ended_at IS NULL OR ended_at >= ?) ORDER BY started_at, id`, repoID, since)
	if err != nil {
		return nil, fmt.Errorf("daemon: inferred sessions: stored: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []inferredRow
	for rows.Next() {
		var r inferredRow
		if err := rows.Scan(&r.id, &r.started, &r.ended, &r.agent, &r.branch, &r.rule, &r.conf, &r.headAfter); err != nil {
			return nil, fmt.Errorf("daemon: inferred sessions: stored: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// inferredParts sets how an inferred session was seen: detection inferred, its confidence and the reason stored in
// detection_rule, and says what Plumb could not see. It does nothing for other sessions.
func (d *Daemon) inferredParts(ctx context.Context, r *sessionRow, rc *gen.AgentSessionReceipt) {
	if r.detection != "inferred" {
		return
	}
	var why string
	if err := d.files.Ledger().Readers().QueryRowContext(ctx, `SELECT COALESCE(detection_rule,'') FROM agent_sessions WHERE id = ?`, r.id).Scan(&why); err != nil {
		d.log.DebugContext(ctx, "daemon: inferred session reason", "session", r.id, "err", err)
	}
	rc.Detection, rc.Confidence = gen.AgentDetectionInferred, r.confidence
	rc.DetectionReason = cmp.Or(why, "No agent reported this session to Plumb; it is a best guess from the commits and saved files.")
	const unseen = "Plumb saw only the commits and saved files, so it can't tell what the agent read or whether it checked Plumb first."
	if !slices.Contains(rc.CouldNotVerify, unseen) {
		rc.CouldNotVerify = append(rc.CouldNotVerify, unseen)
	}
}
