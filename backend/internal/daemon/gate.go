package daemon

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/engines/gate"
	"plumb.app/backend/internal/indexer/query"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
	recledger "plumb.app/backend/internal/store/records/ledger"
)

// The documentation gate (as-03, APP_DESIGN §10.11, §12.8): agent.source_without_docs@1 over an agent session's
// changes. It runs when a session ends (SessionEnd or a quiet end, picked up by the spool loop), when
// impact_of_changes names a session_id and when report_session is called. Every run writes one ledger.gate_results
// row, whose change-feed row (entity gate_result) lets the notifications react. The gate only ever informs: it never
// blocks anything.

const (
	// gateWindow is how far back the spool loop looks for ended sessions without a verdict.
	gateWindow = 24 * time.Hour
	// gateBudget is how many sessions one spool pass judges; the rest wait for the next pass (S10).
	gateBudget = 5
	// gateScan is how many unjudged sessions one pass looks at, so sessions that cannot be judged (their repository
	// is not indexed or registered) do not hide the judgeable ones behind them.
	gateScan = 200
	// gateNamesCap bounds the source files one document's reason names.
	gateNamesCap = 3
)

// errGateNotReady says the repository cannot be judged now (not registered here, or no snapshot yet).
var errGateNotReady = errors.New("daemon: the repository is not indexed yet")

// GateEndedSessions judges the sessions that ended in the last day and have no verdict written since their end,
// oldest end first, skipping sessions it cannot judge, at most gateBudget judged. It returns how many it judged. The spool loop calls it after every
// pass; a session that cannot be judged yet (its repository is still indexing) is tried again on a later pass.
func (d *Daemon) GateEndedSessions(ctx context.Context) (int, error) {
	gr, err := recledger.NewGateResults(d.ledger)
	if err != nil {
		return 0, err
	}
	ids, err := gr.EndedUnjudged(ctx, d.clk.Now().Add(-gateWindow), gateScan)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, id := range ids {
		if n >= gateBudget {
			break
		}
		r, ok, err := d.gateSessionRow(ctx, "", id)
		if err != nil {
			return n, err
		}
		if !ok {
			continue
		}
		reason, err := gr.SessionReason(ctx, id)
		if err != nil {
			return n, err
		}
		if _, err := d.judgeSession(ctx, gr, &r, reason, ""); err != nil {
			if !errors.Is(err, errGateNotReady) {
				d.log.WarnContext(ctx, "daemon: documentation gate", "session", id, "err", err)
			}
			continue
		}
		n++
	}
	return n, nil
}

// DocGate answers the documentation gate for a call (impact_of_changes with a session_id, report_session): for a
// session Plumb recorded, its files and commits; otherwise the uncommitted changes of worktree. reason is
// report_session's no_doc_change_reason, which acknowledges the change; who is the caller's subject id. An ended
// session whose verdict is already written gets that same verdict. It writes a gate_results row whenever it judges,
// and answers not_checked, with the reason, when it cannot judge.
func (d *Daemon) DocGate(ctx context.Context, repoID, worktree, sessionID, reason, who string) gen.DocGate {
	g, err := d.docGate(ctx, repoID, worktree, sessionID, reason, who)
	if err != nil {
		if !errors.Is(err, errGateNotReady) {
			d.log.WarnContext(ctx, "daemon: documentation gate", "repo", repoID, "session", sessionID, "err", err)
			return notChecked("Plumb could not check the documents for these changes: reading the repository failed. Try again in a moment.")
		}
		return notChecked("Plumb could not check the documents yet: this repository is still being indexed. Try again when indexing finishes.")
	}
	return g
}

func (d *Daemon) docGate(ctx context.Context, repoID, worktree, sessionID, reason, who string) (gen.DocGate, error) {
	gr, err := recledger.NewGateResults(d.ledger)
	if err != nil {
		return gen.DocGate{}, err
	}
	if sessionID != "" {
		r, ok, err := d.gateSessionRow(ctx, repoID, sessionID)
		if err != nil {
			return gen.DocGate{}, err
		}
		if ok {
			if r.ended > 0 && reason == "" {
				if rec, found, err := gr.LatestForSession(ctx, sessionID); err != nil {
					return gen.DocGate{}, err
				} else if found && rec.At.UnixMilli() >= r.ended {
					return GateOf(&rec, true), nil
				}
			}
			if reason == "" {
				if reason, err = gr.SessionReason(ctx, sessionID); err != nil {
					return gen.DocGate{}, err
				}
			}
			rec, err := d.judgeSession(ctx, gr, &r, reason, who)
			if err != nil {
				return gen.DocGate{}, err
			}
			return GateOf(&rec, true), nil
		}
	}
	rt := d.runtimeOf(repoID)
	if rt == nil || worktree == "" {
		return gen.DocGate{}, errGateNotReady
	}
	snap, def, err := d.gateSnapshots(ctx, rt, worktree)
	if err != nil {
		return gen.DocGate{}, err
	}
	req := &query.GateRequest{Snapshot: snap, WorkingTree: worktree, SessionReason: reason}
	rec, err := d.runGate(ctx, gr, rt, def, req, sessionID, "worktree", who)
	if err != nil {
		return gen.DocGate{}, err
	}
	return GateOf(&rec, sessionID != ""), nil
}

// gateSessionRow reads one agent_sessions row of any detection; repoID may be empty.
func (d *Daemon) gateSessionRow(ctx context.Context, repoID, id string) (sessionRow, bool, error) {
	q := `SELECT id, repo_id, COALESCE(worktree_path,''), COALESCE(branch,''), agent, started_at, COALESCE(ended_at,0),
 COALESCE(head_before_oid,''), COALESCE(head_after_oid,'') FROM agent_sessions WHERE id = ?`
	args := []any{id}
	if repoID != "" {
		q += ` AND repo_id = ?`
		args = append(args, repoID)
	}
	var r sessionRow
	err := d.files.Ledger().Readers().QueryRowContext(ctx, q, args...).Scan(&r.id, &r.repoID, &r.worktree, &r.branch, &r.agent,
		&r.started, &r.ended, &r.headBefore, &r.headAfter)
	if errors.Is(err, sql.ErrNoRows) {
		return sessionRow{}, false, nil
	}
	if err != nil {
		return sessionRow{}, false, fmt.Errorf("daemon: session %s: %w", id, err)
	}
	return r, true, nil
}

// judgeSession runs the gate over a session's written files and, when both heads are known commits, its commits
// (their changed files and Docs-Not-Needed trailers), and writes the verdict.
func (d *Daemon) judgeSession(ctx context.Context, gr *recledger.GateResults, r *sessionRow, reason, who string) (recledger.GateRecord, error) {
	rt := d.runtimeOf(r.repoID)
	if rt == nil {
		return recledger.GateRecord{}, errGateNotReady
	}
	snap, def, err := d.gateSnapshots(ctx, rt, r.worktree)
	if err != nil {
		return recledger.GateRecord{}, err
	}
	touches, err := d.touches(ctx, r.id)
	if err != nil {
		return recledger.GateRecord{}, err
	}
	var written []string
	for _, t := range touches {
		if t.change != "read" {
			written = append(written, t.path)
		}
	}
	root := r.worktree
	if root == "" {
		root = rt.Record().RootPath
	}
	req := &query.GateRequest{Snapshot: snap, Paths: written, Root: root, SessionReason: reason}
	spec := "session"
	before, eb := core.ParseObjectID(r.headBefore)
	after, ea := core.ParseObjectID(r.headAfter)
	if eb == nil && ea == nil && !before.IsZero() && !after.IsZero() && before != after {
		withRange := *req
		withRange.UseRange, withRange.RangeBase, withRange.RangeTip = true, before, after
		rec, err := d.runGate(ctx, gr, rt, def, &withRange, r.id, spec+" "+before.String()+".."+after.String(), who)
		if err == nil {
			return rec, nil
		}
		// The heads are not commits of this repository (rewritten, or never fetched): judge the files alone.
		d.log.DebugContext(ctx, "daemon: documentation gate without the session's commits", "session", r.id, "err", err)
	}
	return d.runGate(ctx, gr, rt, def, req, r.id, spec, who)
}

// gateSnapshots resolves the snapshot of worktree (else the default) and the default snapshot's key.
func (d *Daemon) gateSnapshots(ctx context.Context, rt *RepoRuntime, worktree string) (store.SnapshotKey, store.SnapshotKey, error) {
	var snap store.Snapshot
	var err error
	for _, scope := range d.scopesFor(rt, worktree) {
		if snap, err = kit.ResolveScope(ctx, rt, scope); err == nil {
			break
		}
	}
	if err != nil {
		return store.SnapshotKey{}, store.SnapshotKey{}, errGateNotReady
	}
	def, err := kit.ResolveScope(ctx, rt, gen.Scope{RepoID: rt.id.String(), Kind: gen.ScopeKindDefault})
	if err != nil {
		return store.SnapshotKey{}, store.SnapshotKey{}, errGateNotReady
	}
	return snap.Key, def.Key, nil
}

// runGate evaluates req and writes the verdict.
func (d *Daemon) runGate(ctx context.Context, gr *recledger.GateResults, rt *RepoRuntime, def store.SnapshotKey, req *query.GateRequest,
	sessionID, spec, who string) (recledger.GateRecord, error) {
	svc, err := query.New(query.Deps{RepoID: rt.id, Default: def, Files: d.files, Source: rt.Source(), Clock: d.clk, Logger: d.log})
	if err != nil {
		return recledger.GateRecord{}, err
	}
	res, err := svc.Gate(ctx, req)
	if err != nil {
		return recledger.GateRecord{}, err
	}
	rec := RecordOf(&res.Result)
	rec.RepoID, rec.SessionID, rec.RangeSpec, rec.At = rt.id.String(), sessionID, spec, d.clk.Now()
	org := rt.Record().OrgID
	if org == "" {
		org = actor.LocalOrg
	}
	if _, err := gr.Write(ctx, org, who, &rec); err != nil {
		return recledger.GateRecord{}, err
	}
	return rec, nil
}

// RecordOf is the gate_results row of a verdict (without repository, session, scope and time).
func RecordOf(res *gate.Result) recledger.GateRecord {
	rec := recledger.GateRecord{SourceChanged: res.SourceCount, DocsChanged: res.DocCount, AckReason: res.Reason}
	switch {
	case res.Outcome == gate.Warn:
		rec.Status = recledger.GateWarn
	case res.Waived():
		rec.Status = recledger.GateAcknowledged
	case res.Outcome == gate.Info:
		rec.Status = recledger.GateInfo
	default:
		rec.Status = recledger.GatePass
	}
	if !res.Acknowledged {
		rec.AckReason = ""
	}
	missing := map[string]bool{}
	for _, m := range res.Missing {
		missing[m.Path] = true
	}
	for _, doc := range res.Impacted {
		rec.Impacted = append(rec.Impacted, recledger.GateDoc{DocID: doc.ID, Path: doc.Path, ViaPaths: doc.Sources, Updated: !missing[doc.Path]})
	}
	return rec
}

// GateOf is the plumb.v1 DocGate of a stored verdict, in plain words. session says whether the verdict is about an
// agent session ("this session") or a set of changes ("these changes").
func GateOf(rec *recledger.GateRecord, session bool) gen.DocGate {
	who := "These changes"
	if session {
		who = "This session"
	}
	out := gen.DocGate{Status: gen.DocGateStatusPass, Docs: []gen.DocGateDoc{}}
	var left []recledger.GateDoc
	for _, doc := range rec.Impacted {
		if !doc.Updated {
			left = append(left, doc)
		}
	}
	switch rec.Status {
	case recledger.GateWarn, recledger.GateBlockedOnce:
		out.Status = gen.DocGateStatusWarn
		out.Message = fmt.Sprintf("%s changed %s that %s, and left %s as %s. Update %s, or say why no change is needed.",
			who, gatePlural(rec.SourceChanged, "code file"), gateDescribe(len(left)), gateThem(len(left), "it", "them"), gateThem(len(left), "it was", "they were"),
			gateThem(len(left), "the document", "the documents"))
		for _, doc := range left {
			out.Docs = append(out.Docs, gen.DocGateDoc{Path: doc.Path, Reason: gateDocReason(doc.ViaPaths, session)})
		}
	case recledger.GateAcknowledged:
		out.Message = fmt.Sprintf("%s changed code that %s, without updating %s. That was marked as fine: %s",
			who, gateDescribe(len(left)), gateThem(len(left), "it", "them"), gateQuote(rec.AckReason))
	case recledger.GateInfo:
		out.Message = fmt.Sprintf("%s changed %s and no documents. None of the main documents describe those files.", who, gatePlural(rec.SourceChanged, "code file"))
	default:
		switch {
		case rec.SourceChanged == 0:
			out.Message = who + " changed no code, so no document needed updating."
		case len(rec.Impacted) == 0:
			out.Message = fmt.Sprintf("%s changed %s. None of the main documents describe them, so none needed updating.", who, gatePlural(rec.SourceChanged, "code file"))
		case len(left) == 0:
			out.Message = fmt.Sprintf("%s changed code that %s, and updated %s.", who, gateDescribe(len(rec.Impacted)), gateThem(len(rec.Impacted), "it", "them"))
		case len(left) < len(rec.Impacted):
			out.Message = fmt.Sprintf("%s changed code that %s, and updated %d of them.", who, gateDescribe(len(rec.Impacted)), len(rec.Impacted)-len(left))
		default:
			out.Message = fmt.Sprintf("%s changed %s that %s. Plumb asks for a document update from %d changed code files, so nothing is needed.",
				who, gatePlural(rec.SourceChanged, "code file"), gateDescribe(len(rec.Impacted)), gate.WarnMinSource)
		}
	}
	return out
}

// notChecked is the DocGate of a gate that could not run.
func notChecked(msg string) gen.DocGate {
	return gen.DocGate{Status: gen.DocGateStatusNotChecked, Message: msg, Docs: []gen.DocGateDoc{}}
}

func gateDescribe(n int) string {
	if n == 1 {
		return "1 main document describes"
	}
	return fmt.Sprintf("%d main documents describe", n)
}

func gateThem(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func gatePlural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

func gateQuote(r string) string {
	r = strings.TrimSpace(r)
	if r == "" {
		return "no reason was given."
	}
	if !strings.HasSuffix(r, ".") {
		r += "."
	}
	return "“" + r[:len(r)-1] + "”."
}

// gateDocReason says why a document needs a look: the changed files it describes, a few by name.
func gateDocReason(src []string, session bool) string {
	what := "these changes"
	if session {
		what = "this session"
	}
	switch {
	case len(src) == 0:
		return "describes code " + what + " changed"
	case len(src) <= gateNamesCap:
		return "describes " + strings.Join(src, ", ") + ", which " + what + " changed"
	}
	return fmt.Sprintf("describes %s and %d more files %s changed", strings.Join(src[:gateNamesCap], ", "), len(src)-gateNamesCap, what)
}
