package daemon

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"time"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/indexer/query"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
)

// Session receipts (ag-03, APP_DESIGN 12.8), served as agents.sessions. A receipt is the session's row in the ledger
// plus its touches in activity.sqlite; for an ended session it is computed once and kept in agent_sessions.receipt.

const (
	// listCap bounds the file and document lists of a receipt; the counts say the total.
	listCap = 50
	// updateCap bounds docs_to_update.
	updateCap = 10
	// defaultSessions and maxSessions are the op's page sizes (S10).
	defaultSessions, maxSessions = 20, 100
	// impactBudget is how many ended sessions one list call may work the impact out for; the rest show their files
	// with impact_checked false and are done by a later call.
	impactBudget = 5
)

// notUpdateIntents are document intents a code change does not oblige anyone to update: they record what was true then.
var notUpdateIntents = map[string]bool{"decision": true, "session_notes": true, "changelog": true, "meeting_notes": true}

// sessionRow is an agent_sessions row.
type sessionRow struct {
	id, repoID                   string
	worktree, branch             string
	started, ended               int64 // ms; ended 0 = live
	headBefore, headAfter, agent string
	receipt                      []byte
	detection                    string  // hooked | mcp
	confidence                   float64 // 1 for hooked
}

// AgentSessions answers agents.sessions: it reads the spool first, so the newest tool calls are in it.
func (d *Daemon) AgentSessions(ctx context.Context, p *gen.AgentsSessionsParams) (*gen.AgentsSessionsResult, error) {
	if _, err := d.IngestSpool(ctx); err != nil {
		d.log.WarnContext(ctx, "daemon: hook spool", "err", err) // answer with what is stored
	}
	d.settleMCPSessions(ctx)
	repoID := p.RepoID
	if p.RepoPath != "" {
		r, ok := rootOf(d.spoolRoots(ctx), filepath.Clean(p.RepoPath))
		if !ok {
			return d.sessionsResult(nil), nil
		}
		if repoID != "" && repoID != r.repo.String() {
			return d.sessionsResult(nil), nil
		}
		repoID = r.repo.String()
	}
	limit := int(p.Limit)
	switch {
	case limit <= 0:
		limit = defaultSessions
	case limit > maxSessions:
		limit = maxSessions
	}
	rows, err := d.sessionRows(ctx, repoID, p.SessionID, limit)
	if err != nil {
		return nil, err
	}
	out := make([]gen.AgentSessionReceipt, 0, len(rows))
	run := newReceiptRun()
	for i := range rows {
		r := &rows[i]
		forced := p.SessionID != ""
		rc, err := d.receipt(ctx, r, forced, run)
		if err != nil {
			return nil, err
		}
		out = append(out, rc)
	}
	return d.sessionsResult(out), nil
}

func (d *Daemon) sessionsResult(s []gen.AgentSessionReceipt) *gen.AgentsSessionsResult {
	if s == nil {
		s = []gen.AgentSessionReceipt{}
	}
	now := d.clk.Now().UTC()
	return &gen.AgentsSessionsResult{Sessions: s, Meta: gen.ResultMeta{SnapshotID: "sessions@" + now.Format(time.RFC3339), Generation: int64(len(s)), IndexedAt: now}}
}

// receipt is the session's receipt. forced works the impact out whatever the budget (the Stop hook asks for one
// session); a stored receipt of an ended session is returned as it is, with its ledger parts read again. A receipt
// stored by a daemon before as-02 (no detection) is worked out again from the touches, keeping its impact.
func (d *Daemon) receipt(ctx context.Context, r *sessionRow, forced bool, run *receiptRun) (gen.AgentSessionReceipt, error) {
	rc := gen.AgentSessionReceipt{
		SessionID: r.id, RepoID: r.repoID, Agent: r.agent, Branch: r.branch, Worktree: r.worktree,
		StartedAt: time.UnixMilli(r.started).UTC(), Live: r.ended == 0, HeadBefore: r.headBefore, HeadAfter: r.headAfter,
	}
	var old *gen.AgentSessionReceipt
	if r.ended > 0 {
		rc.EndedAt = time.UnixMilli(r.ended).UTC()
		var stored gen.AgentSessionReceipt
		if len(r.receipt) > 0 && json.Unmarshal(r.receipt, &stored) == nil {
			stored.StartedAt, stored.EndedAt, stored.Live, stored.HeadBefore, stored.HeadAfter = rc.StartedAt, rc.EndedAt, false, rc.HeadBefore, rc.HeadAfter
			if stored.Detection != "" {
				d.sessionParts(ctx, r, &stored)
				return stored, nil
			}
			old = &stored
		}
	}
	touches, err := d.touches(ctx, r.id)
	if err != nil {
		return rc, err
	}
	var src []string
	wrote := map[string]bool{}
	for _, t := range touches {
		switch t.change {
		case "read":
			rc.FilesReadCount++
			rc.FilesRead = capAppend(rc.FilesRead, t.path)
			if t.isDoc {
				rc.DocsRead = capAppend(rc.DocsRead, t.path)
			}
		default:
			if wrote[t.path] {
				continue // created then edited: one file
			}
			wrote[t.path] = true
			rc.FilesWrittenCount++
			rc.FilesWritten = capAppend(rc.FilesWritten, t.path)
			if t.isDoc {
				rc.DocsWritten = capAppend(rc.DocsWritten, t.path)
			} else {
				src = append(src, t.path)
			}
		}
	}
	rc.MCPTools = d.mcpTools(ctx, r.id)
	var diff map[string]byte
	if r.ended > 0 {
		var ok bool
		diff, ok = d.gitDiff(ctx, r)
		rc.GitCheck = gitCheck(r, diff, ok, wrote)
	}
	d.docChanges(ctx, r, touches, diff, &rc)
	rc.Artifacts = artifacts(rc.DocsCreated)
	rc.DocsReadWithFindings = d.readWithFindings(ctx, r, touches, run)
	rc.ConsultedContext = consulted(rc.MCPTools)
	rc.FilesRead, rc.FilesWritten, rc.DocsRead, rc.DocsWritten = nn(rc.FilesRead), nn(rc.FilesWritten), nn(rc.DocsRead), nn(rc.DocsWritten)
	rc.DocsToUpdate = []string{}
	switch {
	case len(src) == 0:
		rc.ImpactChecked = true // nothing but documents was written: nothing to update
	case old != nil && old.ImpactChecked:
		rc.DocsToUpdate, rc.ImpactChecked = nn(old.DocsToUpdate), true
	case forced || (r.ended > 0 && run.budget > 0):
		if !forced {
			run.budget--
		}
		if docs, ok := d.docsToUpdate(ctx, r, src, rc.DocsWritten); ok {
			rc.DocsToUpdate, rc.ImpactChecked = docs, true
		}
	}
	d.sessionParts(ctx, r, &rc)
	if r.ended > 0 && rc.ImpactChecked {
		if b, err := json.Marshal(&rc); err == nil {
			_ = d.files.Ledger().Update(ctx, func(tx *infra.Tx) error {
				_, err := tx.Exec(`UPDATE agent_sessions SET receipt = ? WHERE id = ? AND ended_at IS NOT NULL`, string(b), r.id)
				return err
			})
		}
	}
	return rc, nil
}

type touchRow struct {
	path, change string
	isDoc        bool
}

func (d *Daemon) touches(ctx context.Context, session string) ([]touchRow, error) {
	rs, err := d.files.Activity().Readers().QueryContext(ctx, `SELECT path, change, is_doc FROM session_file_touches WHERE session_id = ? ORDER BY first_at, path, change`, session)
	if err != nil {
		return nil, fmt.Errorf("daemon: session touches: %w", err)
	}
	defer rs.Close()
	var out []touchRow
	for rs.Next() {
		var t touchRow
		var isDoc int
		if err := rs.Scan(&t.path, &t.change, &isDoc); err != nil {
			return nil, fmt.Errorf("daemon: session touches: %w", err)
		}
		t.isDoc = isDoc != 0
		out = append(out, t)
	}
	return out, rs.Err()
}

// docsToUpdate works out the documents the written source files affect that the session did not write: the impact
// engine's direct hits on the session's snapshot (its worktree's, else the default's). ok is false when the index
// cannot say (not registered, no snapshot yet, a read failed).
func (d *Daemon) docsToUpdate(ctx context.Context, r *sessionRow, src, written []string) ([]string, bool) {
	rt := d.runtimeOf(r.repoID)
	if rt == nil {
		return nil, false
	}
	var snap store.Snapshot
	var err error
	for _, scope := range d.scopesFor(rt, r.worktree) {
		if snap, err = kit.ResolveScope(ctx, rt, scope); err == nil {
			break
		}
	}
	if err != nil {
		return nil, false
	}
	def, err := kit.ResolveScope(ctx, rt, gen.Scope{RepoID: r.repoID, Kind: gen.ScopeKindDefault})
	if err != nil {
		return nil, false
	}
	svc, err := query.New(query.Deps{RepoID: rt.id, Default: def.Key, Files: d.files, Source: rt.Source(), Clock: d.clk, Logger: d.log})
	if err != nil {
		return nil, false
	}
	res, err := svc.Impact(ctx, &query.ImpactRequest{Snapshot: snap.Key, Paths: src, Limit: 50})
	if err != nil {
		d.log.WarnContext(ctx, "daemon: session impact", "session", r.id, "err", err)
		return nil, false
	}
	var out []string
	for i := range res.Report.Direct {
		it := &res.Report.Direct[i]
		if it.Node.Kind != engine.NodeDoc || notUpdateIntents[it.Doc.Intent] || slices.Contains(written, it.Doc.Path) || slices.Contains(out, it.Doc.Path) {
			continue
		}
		if out = append(out, it.Doc.Path); len(out) == updateCap {
			break
		}
	}
	return out, true
}

// scopesFor lists the scopes to try for the session's worktree, best first.
func (d *Daemon) scopesFor(rt *RepoRuntime, worktree string) []gen.Scope {
	id := rt.id.String()
	var out []gen.Scope
	if worktree != "" {
		if sameDir(worktree, rt.Record().RootPath) {
			out = append(out, gen.Scope{RepoID: id, Kind: gen.ScopeKindWorkingTree})
		} else {
			out = append(out, gen.Scope{RepoID: id, Kind: gen.ScopeKindWorktree, Name: worktree})
		}
	}
	return append(out, gen.Scope{RepoID: id, Kind: gen.ScopeKindDefault})
}

func sameDir(a, b string) bool {
	if filepath.Clean(a) == filepath.Clean(b) {
		return true
	}
	ra, ea := filepath.EvalSymlinks(a)
	rb, eb := filepath.EvalSymlinks(b)
	return ea == nil && eb == nil && ra == rb
}

func capAppend(s []string, p string) []string {
	if len(s) < listCap {
		return append(s, p)
	}
	return s
}

func nn(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// mcpTools lists the MCP tools a session called, most used first (names only; the ingester never stores input).
func (d *Daemon) mcpTools(ctx context.Context, session string) []gen.AgentMcpToolUse {
	rs, err := d.files.Activity().Readers().QueryContext(ctx,
		`SELECT tool, COUNT(*) AS n FROM agent_events WHERE session_id = ? AND kind = 'mcp_call' AND tool IS NOT NULL GROUP BY tool ORDER BY n DESC, tool LIMIT 50`, session)
	if err != nil {
		return nil
	}
	defer rs.Close()
	var out []gen.AgentMcpToolUse
	for rs.Next() {
		var u gen.AgentMcpToolUse
		if rs.Scan(&u.Tool, &u.Calls) == nil && u.Calls > 0 {
			out = append(out, u)
		}
	}
	return out
}

// gitCheck compares the files the agent said it wrote with the files its commits changed (HEAD before to after,
// gitDiff): one git process per ended session, run once, because the receipt is stored. Nil when the two HEADs are
// not known; not checked when git could not compare them.
func gitCheck(r *sessionRow, changed map[string]byte, ok bool, said map[string]bool) *gen.AgentGitCheck {
	if r.headBefore == "" || r.headAfter == "" {
		return nil
	}
	gc := &gen.AgentGitCheck{SaidNotCommitted: []string{}, CommittedNotSaid: []string{}}
	if !ok {
		return gc // checked stays false: the repository or a commit is gone
	}
	gc.Checked = true
	for p := range said {
		if _, in := changed[p]; !in && len(gc.SaidNotCommitted) < listCap {
			gc.SaidNotCommitted = append(gc.SaidNotCommitted, p)
		}
	}
	for p := range changed {
		if !said[p] && len(gc.CommittedNotSaid) < listCap {
			gc.CommittedNotSaid = append(gc.CommittedNotSaid, p)
		}
	}
	sort.Strings(gc.SaidNotCommitted)
	sort.Strings(gc.CommittedNotSaid)
	return gc
}
