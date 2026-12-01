package daemon

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/datadir"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
)

// The hook spool (ag-03, APP_DESIGN 8.3, 12.7): plumb-hook appends one JSON line per Claude Code event to
// <data>/spool/<UTC date>.jsonl. The daemon reads each file from the offset it stored last time, in batches: on
// start, then every spoolInterval, and when an op needs the newest lines (agents.sessions). No process runs per event.
//
// Idempotent by construction: the offset moves in the same unit as the touches, and every row is an upsert that takes
// the earliest first time and the latest last time, so a replay after a crash between the two writes changes nothing.

const (
	// spoolInterval is the time between two ingest passes.
	spoolInterval = 5 * time.Second
	// spoolChunk bounds what one pass reads from one file (S10); the rest comes on the next pass.
	spoolChunk = 4 << 20
	// quietEnd is how long a session with no event stays live: Claude Code that was killed sends no SessionEnd.
	quietEnd = time.Hour
	// spoolKeep is how long a fully read spool file stays on disk.
	spoolKeep = 14 * 24 * time.Hour
	// offsetPrefix prefixes the activity_meta key that holds a spool file's offset.
	offsetPrefix = "spool_offset:"
	// agentClaudeCode is the agent kind of hooked sessions (agentkind.ClaudeCode's value).
	agentClaudeCode = "claude-code"
)

// docExt are the extensions that make a touched file a document (the gate's list).
var docExt = map[string]bool{".md": true, ".mdx": true, ".markdown": true, ".rst": true, ".adoc": true, ".txt": true}

// spoolLine is one spool line: {"v":1,"t":<ms>,"event":{...}}.
type spoolLine struct {
	T     int64      `json:"t"`
	Event spoolEvent `json:"event"`
}

// spoolEvent is the part of a hook event the daemon reads. plumb-hook writes Path, Change, OID, Head and the line
// window already worked out; other events keep Claude Code's own field names.
type spoolEvent struct {
	Session string `json:"session_id"`
	Name    string `json:"hook_event_name"`
	Cwd     string `json:"cwd"`
	Path    string `json:"path"`
	Change  string `json:"change"`
	OID     string `json:"oid"`
	Offset  int64  `json:"offset"`
	Limit   int64  `json:"limit"`
	Head    string `json:"head"`
	Reason  string `json:"reason"`
	Tool    string `json:"tool_name"`
}

// spoolState is the ingester's state on the Daemon.
type spoolState struct {
	mu     sync.Mutex // one pass at a time
	cancel context.CancelFunc
	done   chan struct{}
}

// startSpool writes the hook's repository list and ingests, once and then every spoolInterval until Close.
func (d *Daemon) startSpool() {
	ctx, cancel := context.WithCancel(context.Background())
	d.spool.cancel, d.spool.done = cancel, make(chan struct{})
	// The hook's list of folders it may record is written before Open returns, so it is current from the start.
	d.refreshReposFile(ctx)
	go func() {
		defer close(d.spool.done)
		t := time.NewTicker(spoolInterval)
		defer t.Stop()
		var inferredAt, prunedAt time.Time
		for first := true; ; first = false {
			if !first {
				d.refreshReposFile(ctx)
			}
			// Activity older than the retention (90 days unless changed) goes once at start and then once a day.
			if now := d.clk.Now(); first || now.Sub(prunedAt) >= 24*time.Hour {
				prunedAt = now
				if l := d.TranscriptLog(); l != nil {
					if _, err := l.Prune(ctx); err != nil && ctx.Err() == nil {
						d.log.WarnContext(ctx, "daemon: activity prune", "err", err)
					}
				}
			}
			if _, err := d.IngestSpool(ctx); err != nil && ctx.Err() == nil {
				d.log.WarnContext(ctx, "daemon: hook spool", "err", err)
			}
			// Sessions no hook or MCP client reported are inferred about once a minute (as-05), before the gate, so
			// an inferred session that ended gets its gate too.
			if now := d.clk.Now(); first || now.Sub(inferredAt) >= inferEvery {
				inferredAt = now
				if _, err := d.InferSessions(ctx); err != nil && ctx.Err() == nil {
					d.log.WarnContext(ctx, "daemon: inferred sessions", "err", err)
				}
			}
			// Ended sessions get their documentation gate here, outside IngestSpool, so the Stop hook's call stays fast.
			if _, err := d.GateEndedSessions(ctx); err != nil && ctx.Err() == nil {
				d.log.WarnContext(ctx, "daemon: documentation gate", "err", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
}

// stopSpool stops the loop and waits for it.
func (d *Daemon) stopSpool() {
	if d.spool.cancel != nil {
		d.spool.cancel()
		<-d.spool.done
	}
}

// root is a directory a session can run in: a repository's main checkout or one of its worktrees.
type spoolRoot struct {
	repo   repo.RepoID
	path   string
	real   string
	branch string
}

// roots lists every root of every registered repository, from the index (no git).
func (d *Daemon) spoolRoots(ctx context.Context) []spoolRoot {
	d.mu.Lock()
	rts := make([]*RepoRuntime, 0, len(d.repos))
	for _, id := range slices.SortedFunc(maps.Keys(d.repos), ids.ID.Compare) {
		rts = append(rts, d.repos[id])
	}
	d.mu.Unlock()
	var out []spoolRoot
	add := func(id repo.RepoID, p, branch string) {
		if p == "" {
			return
		}
		r := spoolRoot{repo: id, path: filepath.Clean(p), real: filepath.Clean(p), branch: strings.TrimPrefix(branch, "refs/heads/")}
		if e, err := filepath.EvalSymlinks(p); err == nil {
			r.real = e
		}
		out = append(out, r)
	}
	for _, rt := range rts {
		add(rt.id, rt.Record().RootPath, "")
		idx := rt.Index()
		if idx == nil {
			continue
		}
		for page := (store.Page{}).Normalize(); ; {
			wts, next, err := idx.Worktrees(ctx, page)
			if err != nil {
				break
			}
			for i := range wts {
				add(rt.id, wts[i].Path, wts[i].Branch)
			}
			if next == "" {
				break
			}
			page.Cursor = next
		}
	}
	return out
}

// rootOf returns the longest root that contains p, or false.
func rootOf(roots []spoolRoot, p string) (spoolRoot, bool) {
	var best spoolRoot
	bestLen := -1
	for _, r := range roots {
		for _, root := range []string{r.path, r.real} {
			if under(p, root) && len(root) > bestLen {
				best, bestLen = r, len(root)
			}
		}
	}
	return best, bestLen >= 0
}

func under(p, root string) bool {
	p = filepath.Clean(p)
	return p == root || strings.HasPrefix(p, strings.TrimSuffix(root, "/")+"/")
}

// relIn is p relative to root (slash form), or false when p is outside it.
func (r spoolRoot) relIn(p string) (string, bool) {
	for _, root := range []string{r.path, r.real} {
		if under(p, root) {
			rel, err := filepath.Rel(root, p)
			if err == nil && rel != "." && !strings.HasPrefix(rel, "..") {
				return filepath.ToSlash(rel), true
			}
		}
	}
	return "", false
}

// agg is what a pass learned about one session.
type agg struct {
	root                  spoolRoot
	started, ended, alive int64 // first event time; end time (0 none); latest non-end event time
	headBefore, headAfter string
	reason                string
	touches               map[touchKey]*touch
	mcp                   []mcpCall // MCP tool calls, stored once each (the id is the session, tool and time)
}

type mcpCall struct {
	tool string
	t    int64
}

type touchKey struct{ path, change string }

type touch struct {
	isDoc              bool
	first, last        int64
	oidFirst, oidLast  string
	lineStart, lineEnd int64
	hasLines           bool
}

// IngestSpool reads the new lines of the spool files and records them. It returns the number of events it applied.
func (d *Daemon) IngestSpool(ctx context.Context) (int, error) {
	d.spool.mu.Lock()
	defer d.spool.mu.Unlock()
	dir := filepath.Join(d.dataDir, "spool")
	ents, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("daemon: spool: %w", err)
	}
	var names []string
	for _, e := range ents {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".jsonl") {
			names = append(names, e.Name())
		}
	}
	slices.Sort(names)
	offsets, err := d.spoolOffsets(ctx)
	if err != nil {
		return 0, err
	}
	var roots []spoolRoot
	total := 0
	for _, name := range names {
		path := filepath.Join(dir, name)
		fi, err := os.Stat(path)
		if err != nil {
			continue
		}
		off := offsets[name]
		if off > fi.Size() {
			off = 0 // truncated or replaced: start again; the upserts make that harmless
		}
		if off == fi.Size() {
			if time.Since(fi.ModTime()) > spoolKeep {
				_ = datadir.RemoveSpool(d.dataDir, name)
			}
			continue
		}
		chunk, err := readChunk(path, off)
		if err != nil {
			return total, err
		}
		if roots == nil {
			roots = d.spoolRoots(ctx)
		}
		n, err := d.applySpool(ctx, roots, name, off, chunk)
		total += n
		if err != nil {
			return total, err
		}
	}
	if total > 0 {
		if err := d.endQuietSessions(ctx); err != nil {
			return total, err
		}
	}
	return total, nil
}

// readChunk reads up to spoolChunk bytes from off and returns the complete lines among them.
func readChunk(path string, off int64) ([]byte, error) {
	f, err := os.Open(path) //nolint:gosec // G304: a dated name under the data directory
	if err != nil {
		return nil, fmt.Errorf("daemon: spool: %w", err)
	}
	defer f.Close()
	if _, err := f.Seek(off, io.SeekStart); err != nil {
		return nil, fmt.Errorf("daemon: spool: %w", err)
	}
	buf, err := io.ReadAll(io.LimitReader(f, spoolChunk))
	if err != nil {
		return nil, fmt.Errorf("daemon: spool: %w", err)
	}
	if i := bytes.LastIndexByte(buf, '\n'); i >= 0 {
		return buf[:i+1], nil
	}
	if len(buf) >= spoolChunk {
		return buf, nil // one line longer than a chunk can never complete; it is skipped below
	}
	return nil, nil
}

func (d *Daemon) spoolOffsets(ctx context.Context) (map[string]int64, error) {
	rows, err := d.files.Activity().Readers().QueryContext(ctx, `SELECT key, value FROM activity_meta WHERE key LIKE ?`, offsetPrefix+"%")
	if err != nil {
		return nil, fmt.Errorf("daemon: spool offsets: %w", err)
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, fmt.Errorf("daemon: spool offsets: %w", err)
		}
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			out[strings.TrimPrefix(k, offsetPrefix)] = n
		}
	}
	return out, rows.Err()
}

// applySpool records one chunk (whole lines starting at off of file name) and moves the file's offset past it.
func (d *Daemon) applySpool(ctx context.Context, roots []spoolRoot, name string, off int64, chunk []byte) (int, error) {
	sessions := map[string]*agg{}
	n := 0
	for line := range bytes.SplitSeq(chunk, []byte{'\n'}) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var sl spoolLine
		if json.Unmarshal(line, &sl) != nil || sl.Event.Session == "" || sl.T <= 0 {
			continue // a damaged or foreign line is skipped, never retried
		}
		if foldEvent(sessions, roots, &sl) {
			n++
		}
	}
	next := off + int64(len(chunk))
	if err := d.writeSessions(ctx, sessions); err != nil {
		return 0, err
	}
	err := d.files.Activity().Update(ctx, func(tx *infra.Tx) error {
		for id, a := range sessions {
			for k, t := range a.touches {
				if _, err := tx.Exec(touchSQL, id, k.path, k.change, boolInt(t.isDoc), t.first, t.last, nullStr(t.oidFirst), nullStr(t.oidLast),
					nullInt(t.hasLines, t.lineStart), nullInt(t.hasLines, t.lineEnd)); err != nil {
					return err
				}
			}
		}
		for id, a := range sessions {
			for _, c := range a.mcp {
				if _, err := tx.Exec(mcpSQL, id+"|"+c.tool+"|"+strconv.FormatInt(c.t, 10), id, c.t, c.tool); err != nil {
					return err
				}
			}
		}
		_, err := tx.Exec(`INSERT INTO activity_meta(key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
			offsetPrefix+name, strconv.FormatInt(next, 10))
		return err
	})
	if err != nil {
		return 0, fmt.Errorf("daemon: spool touches: %w", err)
	}
	return n, nil
}

// foldEvent adds one event to its session's aggregate; false when the event is of no interest or no registered
// repository holds its directory.
func foldEvent(sessions map[string]*agg, roots []spoolRoot, sl *spoolLine) bool {
	ev := &sl.Event
	a := sessions[ev.Session]
	if a == nil {
		r, ok := rootOf(roots, ev.Cwd)
		if !ok {
			return false
		}
		a = &agg{root: r, started: sl.T, touches: map[touchKey]*touch{}}
		sessions[ev.Session] = a
	}
	a.started = min(a.started, sl.T)
	switch ev.Name {
	case "SessionStart":
		a.alive = max(a.alive, sl.T)
		if a.headBefore == "" || sl.T <= a.started {
			a.headBefore = ev.Head
		}
	case "SessionEnd":
		a.ended = max(a.ended, sl.T)
		a.headAfter, a.reason = ev.Head, ev.Reason
	case "PostToolUse":
		a.alive = max(a.alive, sl.T)
		if ev.Change == "mcp" && strings.HasPrefix(ev.Tool, "mcp__") {
			a.mcp = append(a.mcp, mcpCall{ev.Tool, sl.T})
			return true
		}
		rel, ok := a.root.relIn(ev.Path)
		if !ok || (ev.Change != "read" && ev.Change != "created" && ev.Change != "modified") {
			return false
		}
		k := touchKey{rel, ev.Change}
		t := a.touches[k]
		if t == nil {
			t = &touch{isDoc: docExt[strings.ToLower(filepath.Ext(rel))], first: sl.T, last: sl.T, oidFirst: ev.OID, oidLast: ev.OID}
			a.touches[k] = t
		}
		if sl.T < t.first {
			t.first, t.oidFirst = sl.T, ev.OID
		}
		if sl.T >= t.last {
			t.last = sl.T
			if ev.OID != "" {
				t.oidLast = ev.OID
			}
			if ev.Change == "read" && ev.Offset > 0 && ev.Limit > 0 {
				t.hasLines, t.lineStart, t.lineEnd = true, ev.Offset, ev.Offset+ev.Limit-1
			}
		}
	default:
		return false
	}
	return true
}

const mcpSQL = `INSERT OR IGNORE INTO agent_events(id, session_id, at, kind, tool) VALUES (?, ?, ?, 'mcp_call', ?)`

const touchSQL = `INSERT INTO session_file_touches(session_id, path, change, is_doc, first_at, last_at, content_oid_at_first,
 content_oid_at_last, line_start, line_end) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(session_id, path, change) DO UPDATE SET
 first_at = MIN(first_at, excluded.first_at),
 content_oid_at_first = CASE WHEN excluded.first_at < first_at THEN COALESCE(excluded.content_oid_at_first, content_oid_at_first) ELSE content_oid_at_first END,
 last_at = MAX(last_at, excluded.last_at),
 content_oid_at_last = CASE WHEN excluded.last_at >= last_at THEN COALESCE(excluded.content_oid_at_last, content_oid_at_last) ELSE content_oid_at_last END,
 line_start = CASE WHEN excluded.last_at >= last_at THEN COALESCE(excluded.line_start, line_start) ELSE line_start END,
 line_end = CASE WHEN excluded.last_at >= last_at THEN COALESCE(excluded.line_end, line_end) ELSE line_end END`

const sessionSQL = `INSERT INTO agent_sessions(id, repo_id, worktree_path, branch, agent, detection, confidence, detection_rule,
 started_at, ended_at, head_before_oid, head_after_oid, end_reason) VALUES (?, ?, ?, ?, ?, 'hooked', 1.0, 'claude-code hooks', ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
 started_at = MIN(started_at, excluded.started_at),
 worktree_path = COALESCE(worktree_path, excluded.worktree_path),
 branch = COALESCE(branch, excluded.branch),
 ended_at = COALESCE(excluded.ended_at, ended_at),
 head_before_oid = COALESCE(head_before_oid, excluded.head_before_oid),
 head_after_oid = COALESCE(excluded.head_after_oid, head_after_oid),
 end_reason = COALESCE(excluded.end_reason, end_reason),
 receipt = CASE WHEN excluded.ended_at IS NOT NULL THEN NULL ELSE receipt END`

// reopenSQL: an event newer than a recorded end (a quiet end, or a resumed session) makes the session live again.
const reopenSQL = `UPDATE agent_sessions SET ended_at = NULL, end_reason = NULL, receipt = NULL WHERE id = ? AND ended_at IS NOT NULL AND ended_at < ?`

func (d *Daemon) writeSessions(ctx context.Context, sessions map[string]*agg) error {
	if len(sessions) == 0 {
		return nil
	}
	err := d.files.Ledger().Update(ctx, func(tx *infra.Tx) error {
		for id, a := range sessions {
			if _, err := tx.Exec(sessionSQL, id, a.root.repo.String(), nullStr(a.root.path), nullStr(a.root.branch), agentClaudeCode,
				a.started, nullInt(a.ended > 0, a.ended), nullStr(a.headBefore), nullStr(a.headAfter), nullStr(a.reason)); err != nil {
				return err
			}
			if a.alive > a.ended {
				if _, err := tx.Exec(reopenSQL, id, a.alive); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("daemon: sessions: %w", err)
	}
	return nil
}

// endQuietSessions ends hooked sessions that have sent nothing for quietEnd, at the time of their last event.
func (d *Daemon) endQuietSessions(ctx context.Context) error {
	rows, err := d.files.Ledger().Readers().QueryContext(ctx, `SELECT id, started_at FROM agent_sessions WHERE detection = 'hooked' AND ended_at IS NULL`)
	if err != nil {
		return fmt.Errorf("daemon: quiet sessions: %w", err)
	}
	type open struct {
		id      string
		started int64
	}
	var live []open
	for rows.Next() {
		var o open
		if err := rows.Scan(&o.id, &o.started); err != nil {
			_ = rows.Close()
			return fmt.Errorf("daemon: quiet sessions: %w", err)
		}
		live = append(live, o)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return fmt.Errorf("daemon: quiet sessions: %w", err)
	}
	now := d.clk.Now().UnixMilli()
	for _, o := range live {
		last := o.started
		var l sql.NullInt64
		if err := d.files.Activity().Readers().QueryRowContext(ctx, `SELECT MAX(last_at) FROM session_file_touches WHERE session_id = ?`, o.id).Scan(&l); err == nil && l.Valid {
			last = max(last, l.Int64)
		}
		if now-last < quietEnd.Milliseconds() {
			continue
		}
		err := d.files.Ledger().Update(ctx, func(tx *infra.Tx) error {
			_, err := tx.Exec(`UPDATE agent_sessions SET ended_at = ?, end_reason = 'quiet' WHERE id = ? AND ended_at IS NULL`, last, o.id)
			return err
		})
		if err != nil {
			return fmt.Errorf("daemon: quiet sessions: %w", err)
		}
	}
	return nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nullInt(ok bool, n int64) any {
	if !ok {
		return nil
	}
	return n
}
