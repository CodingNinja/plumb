package derive

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"plumb.app/backend/internal/adapters/commitmsg"
	adapter "plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/decisions"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/sysgraph"
	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
)

func init() { Register(decisionsEngine{}) }

// Bounds of the decisions adapter (S10). A repository with millions of commits is windowed: only the newest
// MaxDecisionCommits commits are scanned for decisions, and the engine logs when the window cut something off.
const (
	// MaxDecisionCommits is how many commits one run scans (newest first).
	MaxDecisionCommits = 200_000
	// MaxDecisionSourceFiles is how many source files one run extracts comments from.
	MaxDecisionSourceFiles = 50_000
	// MaxDecisionBlames is how many decisions one run dates by blame.
	MaxDecisionBlames = 2_000
	// maxBlameLines is the longest range of quoted lines blamed for one decision.
	maxBlameLines = 40
	// decisionBatch is how many contents one write unit replaces.
	decisionBatch = 500
	// decisionWorkers is how many source files are scanned at the same time.
	decisionWorkers = 4
	// coldWarnFiles and coldWarnTime are the thresholds past which the cold source extraction is reported as a
	// warning (timing checks only warn).
	coldWarnFiles = 1_000
	coldWarnTime  = 30 * time.Second
)

// commentMarkers are the code-comment markers that can yield a decision; a source file without one of them has no
// decision to extract, so its bytes are all that is read.
var commentMarkers = [][]byte{[]byte("DECISION"), []byte("ADR"), []byte("WHY")}

// decisionsEngine is the L1 decisions engine (APP_DESIGN §10.10, engines/decisions): the decisions rows with their
// options and the per-snapshot visibility of the ones without source content. Decisions of documents (ADRs and
// decision sections) and of source comments are extracted per content (the adapters' output through
// Env.Extractor, bounded and cached per content oid), decisions of commits through the commit-messages adapter
// over the index's commits, merged deterministically with the content decisions. Dates come from blame (or the
// commit's git date); a status of a decision that another decision supersedes is superseded.
type decisionsEngine struct{}

// Spec implements Engine.
func (decisionsEngine) Spec() engine.Spec {
	return engine.Spec{
		Name: "decisions", Pack: engine.PackCore, Version: 4, Layer: engine.L1,
		Reads: []engine.Column{
			"snapshot_documents.doc_id", "snapshot_documents.path", "snapshot_documents.content_id",
			"snapshot_files.path", "snapshot_files.content_oid", "snapshot_files.status", "snapshot_files.file_kind",
			"snapshot_files.availability", "snapshots.tip_commit_id", "snapshots.kind", "snapshots.ref_name",
			"commits.oid", "commits.parent_oids", "commits.committer_time", "commits.subject", "commits.body",
			"commits.trailers", "commit_files.path",
			// the systems and their member documents attribute each decision to a system (version 2).
			"subsystems.key", "subsystems.root_paths", "subsystems.status", "entity_members.owner_kind",
			"entity_members.owner_id", "entity_members.member_kind", "entity_members.member_id", "entity_members.weight",
		},
		Writes: []engine.Column{
			"decisions.repo_id", "decisions.key", "decisions.title", "decisions.question", "decisions.status",
			"decisions.decided_time", "decisions.decided_commit_oid", "decisions.source_kind",
			"decisions.source_content_id", "decisions.source_doc_id", "decisions.source_anchor",
			"decisions.source_path", "decisions.source_line", "decisions.context", "decisions.decision_text",
			"decisions.consequences", "decisions.rationale_quote", "decisions.assumptions",
			"decisions.superseded_by_key", "decisions.subsystem_key", "decisions.basis", "decisions.ai_cache_key",
			"decision_options.decision_id", "decision_options.ordinal", "decision_options.title",
			"decision_options.outcome", "decision_options.pros", "decision_options.cons", "decision_options.reason",
			"decision_options.subject_tokens",
			"knowledge_visibility.snapshot_id", "knowledge_visibility.entity_kind", "knowledge_visibility.entity_id",
		},
	}
}

// Run implements Engine. A dirty run re-extracts the dirty documents and source files; the commit pass always
// covers the window (its replace is by source kind, whole).
func (decisionsEngine) Run(ctx context.Context, env *Env) error {
	if env.Documents == nil || env.Index == nil || env.Extractor == nil || env.IndexDB == nil {
		return fmt.Errorf("%w: decisions needs the Documents, Index, Extractor and IndexDB", ErrInput)
	}
	ds, err := recindex.NewDecisions(env.IndexDB, env.RepoID.String())
	if err != nil {
		return fmt.Errorf("decisions: store: %w", err)
	}
	r := &decisionRun{ctx: ctx, env: env, store: ds, commitTime: map[core.ObjectID]time.Time{}}
	if err := r.contentPass(); err != nil {
		return err
	}
	if err := r.commitPass(); err != nil {
		return err
	}
	return r.attribute()
}

// attribute writes decisions.subsystem_key for every decision visible in the snapshot (decisions/sys-map-backend.md):
// the strongest member system of the decision's source document, else the system whose root holds its source path.
// A decision with neither (a commit or agent decision without a path, or a path outside every system) is left
// without a system, and one that had a system the snapshot no longer has is cleared. It runs last, so the rows the
// passes above wrote are covered, and after the systems engine, so the systems are this snapshot's.
func (r *decisionRun) attribute() error {
	in, err := loadPlacement(r.ctx, r.env)
	if err != nil {
		return fmt.Errorf("decisions: systems: %w", err)
	}
	visible, err := pageAll(func(p store.Page) ([]store.DecisionRecord, store.Cursor, error) {
		return r.store.Visible(r.ctx, r.env.Key, store.DecisionFilter{}, p)
	})
	if err != nil {
		return fmt.Errorf("decisions: visible: %w", err)
	}
	for i := range visible {
		d := &visible[i]
		in.Decisions = append(in.Decisions, sysgraph.Decision{Key: d.Key, DocID: d.SourceDocID, Path: d.SourcePath})
	}
	of := sysgraph.Attribute(in)
	var rows []store.DecisionSystem
	seen := map[string]bool{}
	for i := range visible {
		k := visible[i].Key
		if seen[k] {
			continue
		}
		seen[k] = true
		if of[k] != visible[i].Subsystem {
			rows = append(rows, store.DecisionSystem{Key: k, System: of[k]})
		}
	}
	if len(rows) == 0 {
		return nil
	}
	if err := r.store.Update(r.ctx, func(tx store.DecisionTx) error { return tx.SetDecisionSystems(rows) }); err != nil {
		return fmt.Errorf("decisions: write systems: %w", err)
	}
	return nil
}

type decisionRun struct {
	ctx   context.Context
	env   *Env
	store *recindex.Decisions

	tip        core.ObjectID
	blames     int
	commitTime map[core.ObjectID]time.Time
}

// pendingWrite is one content's decisions waiting for the write unit and for the evidence of its assumptions.
type pendingWrite struct {
	oid  core.ContentOID
	recs []store.DecisionRecord
}

func (r *decisionRun) contentPass() error {
	snaps, err := pageAll(func(p store.Page) ([]store.Snapshot, store.Cursor, error) { return r.env.Index.Snapshots(r.ctx, p) })
	if err != nil {
		return fmt.Errorf("decisions: snapshots: %w", err)
	}
	for i := range snaps {
		if snaps[i].Key == r.env.Key {
			r.tip = snaps[i].Tip
		}
	}
	// Pass 1: documents, then source files (a bounded, parallel scan), collecting records and their checkable tokens.
	seen := map[core.ContentOID]bool{}
	docs, err := pageAll(func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return r.env.Documents.SnapshotDocuments(r.ctx, r.env.Key, p)
	})
	if err != nil {
		return fmt.Errorf("decisions: documents: %w", err)
	}
	var writes []pendingWrite
	for i := range docs {
		d := &docs[i]
		if d.Content.IsZero() || seen[d.Content] || !r.env.Dirty.HasDoc(d.Doc) {
			continue
		}
		seen[d.Content] = true
		out, avail, err := docOutput(r.ctx, r.env, d)
		if err != nil {
			return fmt.Errorf("decisions: extract %s: %w", d.Path, err)
		}
		if avail != repo.Present {
			continue
		}
		writes = append(writes, pendingWrite{d.Content, r.convert(out.Decisions, d.Content, d.Doc.String(), d.Path.String(), d.Status)})
	}
	srcWrites, err := r.sourcePass(seen)
	if err != nil {
		return err
	}
	writes = append(writes, srcWrites...)
	if err := r.attachAssumptions(writes); err != nil {
		return err
	}
	return r.write(writes)
}

// sourcePass extracts the decisions of the dirty source files' comments: bytes are checked for a marker first, and
// only a file with one is extracted. It reports the cold count and time as a warning past the thresholds.
func (r *decisionRun) sourcePass(seen map[core.ContentOID]bool) ([]pendingWrite, error) {
	type target struct {
		path   core.RepoPath
		oid    core.ContentOID
		status store.FileStatus
	}
	var (
		out       []pendingWrite
		batch     []target
		scanned   int
		truncated bool
		start     = time.Now()
	)
	flush := func() error {
		res := make([]pendingWrite, len(batch))
		errs := make([]error, len(batch))
		sem := make(chan struct{}, decisionWorkers)
		var wg sync.WaitGroup
		for i := range batch {
			sem <- struct{}{}
			wg.Go(func() {
				defer func() { <-sem }()
				t := batch[i]
				raw, avail, err := r.env.Extractor.Bytes(r.ctx, t.oid, t.path)
				if err != nil {
					errs[i] = err
					return
				}
				if avail != repo.Present || !hasMarker(raw) {
					return
				}
				if ok, err := r.stored(t.oid); err != nil {
					errs[i] = err
					return
				} else if !ok {
					return // its source tier has not been indexed yet: the tier's own derive takes it (lead-87)
				}
				o, avail, err := r.env.Extractor.Output(r.ctx, t.oid, t.path)
				if err != nil || avail != repo.Present {
					errs[i] = err
					return
				}
				res[i] = pendingWrite{oid: t.oid, recs: r.convert(o.Decisions, t.oid, "", t.path.String(), t.status)}
			})
		}
		wg.Wait()
		batch = batch[:0]
		for i := range res {
			if errs[i] != nil {
				return fmt.Errorf("decisions: source comments: %w", errs[i])
			}
			if !res[i].oid.IsZero() {
				out = append(out, res[i])
			}
		}
		return nil
	}
	page := store.Page{Limit: store.MaxLimit}
	for !truncated {
		files, next, err := r.env.Index.SnapshotFiles(r.ctx, r.env.Key, page)
		if err != nil {
			return nil, fmt.Errorf("decisions: snapshot files: %w", err)
		}
		for i := range files {
			f := &files[i]
			if (f.Kind != store.FileSource && f.Kind != store.FileTest) || f.Content.IsZero() ||
				f.Status == store.FileTombstone || seen[f.Content] || !r.env.Dirty.HasFile(f.Path) {
				continue
			}
			if scanned == MaxDecisionSourceFiles {
				truncated = true
				break
			}
			scanned++
			seen[f.Content] = true
			batch = append(batch, target{f.Path, f.Content, f.Status})
			if len(batch) == 256 {
				if err := r.ctx.Err(); err != nil {
					return nil, err
				}
				if err := flush(); err != nil {
					return nil, err
				}
			}
		}
		if next == "" {
			break
		}
		page.Cursor = next
	}
	if err := flush(); err != nil {
		return nil, err
	}
	if took := time.Since(start); truncated || scanned > coldWarnFiles || took > coldWarnTime {
		r.env.Logger.WarnContext(r.ctx, "PERF-WARN decisions.source_comment_extraction",
			"files", scanned, "took", took, "budget_files", coldWarnFiles, "budget", coldWarnTime, "truncated", truncated)
	}
	return out, nil
}

// stored reports whether the content has a row: a decision row of a content needs it (ReplaceDecisionsForContent),
// and a progressive first scan indexes the source files in tiers, so the contents of a later tier have none while
// the earlier derives run. Each tier derives L1 in full, so the file is read again once its tier has landed.
func (r *decisionRun) stored(oid core.ContentOID) (bool, error) {
	if r.env.Contents == nil {
		return true, nil
	}
	_, err := r.env.Contents.Content(r.ctx, oid)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, store.ErrNotFound):
		return false, nil
	}
	return false, fmt.Errorf("decisions: content %s: %w", oid, err)
}

func hasMarker(b []byte) bool {
	for _, m := range commentMarkers {
		if bytes.Contains(b, m) {
			return true
		}
	}
	return false
}

// convert maps the adapter's decisions of one content to store records, dating them by blame, and drops what the
// store would reject (an unknown status, a source kind that has no content, a repeated key).
func (r *decisionRun) convert(in []adapter.DecisionRecord, oid core.ContentOID, docID, path string, status store.FileStatus) []store.DecisionRecord {
	var out []store.DecisionRecord
	keys := map[string]bool{}
	for i := range in {
		d := &in[i]
		kind := store.DecisionSourceKind(d.SourceKind)
		if !kind.Valid() || kind.WithoutContent() || kind == store.SourceAIExtracted || d.Key == "" || keys[d.Key] {
			continue
		}
		st := store.DecisionStatus(d.Status)
		if !st.Valid() {
			continue
		}
		if d.SupersededByKey != "" && st != store.DecisionRejected && st != store.DecisionReverted {
			st = store.DecisionSuperseded // written in the source itself
		}
		keys[d.Key] = true
		rec := store.DecisionRecord{
			Key: d.Key, Title: d.Title, Question: d.Question, Status: st,
			DecidedAt: d.DecidedAt, DecidedCommit: d.DecidedCommit, SourceKind: kind, SourceContent: oid,
			SourceDocID: docID, SourceAnchor: d.SourceAnchor, SourcePath: path, SourceLine: d.SourceRange.StartLine,
			Context: d.Context, Decision: d.DecisionText, Consequences: d.Consequences, Rationale: d.RationaleQuote,
			SupersededBy: d.SupersededByKey, Basis: engine.Basis(d.Basis),
		}
		for j := range d.Options {
			if j == store.MaxDecisionOptions {
				break
			}
			o := &d.Options[j]
			opt := store.DecisionOption{
				Title: o.Title, Outcome: store.OptionOutcome(o.Outcome), Pros: o.Pros, Cons: o.Cons, Reason: o.Reason,
			}
			if len(o.SubjectTokens) > 0 {
				if b, err := json.Marshal(o.SubjectTokens); err == nil {
					opt.SubjectTokens = string(b)
				}
			}
			rec.Options = append(rec.Options, opt)
		}
		if status == store.FileClean {
			r.date(&rec, d)
		}
		out = append(out, rec)
	}
	return out
}

// date sets the decision time from git blame of the quoted lines: the newest commit that touched them (git dates,
// never a model). Without a blamer, a tip, or lines, the time stays as written in the source, or unknown.
func (r *decisionRun) date(rec *store.DecisionRecord, d *adapter.DecisionRecord) {
	rg := d.SourceRange
	if r.env.Blamer == nil || r.tip.IsZero() || rg.StartLine < 1 || r.blames >= MaxDecisionBlames {
		return
	}
	r.blames++
	path, err := core.ParseRepoPath(rec.SourcePath)
	if err != nil {
		return
	}
	lines := repo.LineRange{Start: rg.StartLine, End: max(rg.StartLine, min(rg.EndLine, rg.StartLine+maxBlameLines-1))}
	var newest time.Time
	var newestOID core.ObjectID
	for bl, err := range r.env.Blamer.Blame(r.ctx, r.tip, path, lines) {
		if err != nil {
			return // blame unavailable (partial clone, ...): keep what the source says
		}
		t, ok := r.timeOf(bl.Commit)
		if ok && t.After(newest) {
			newest, newestOID = t, bl.Commit
		}
	}
	if !newest.IsZero() {
		rec.DecidedAt, rec.DecidedCommit = newest, newestOID
	}
}

func (r *decisionRun) timeOf(oid core.ObjectID) (time.Time, bool) {
	if t, ok := r.commitTime[oid]; ok {
		return t, !t.IsZero()
	}
	c, err := r.env.Index.Commit(r.ctx, oid)
	t := time.Time{}
	if err == nil {
		t = c.Commit.CommittedAt
	}
	r.commitTime[oid] = t
	return t, !t.IsZero()
}

// attachAssumptions fills decisions.assumptions: the assumptions of each decision's context, with the content oid
// of every file they name in the snapshot as evidence. One scan of the snapshot's files resolves all tokens.
func (r *decisionRun) attachAssumptions(writes []pendingWrite) error {
	type slot struct{ w, d int }
	want := map[string]bool{}
	var found [][]decisions.Assumption
	var slots []slot
	for wi := range writes {
		for di := range writes[wi].recs {
			rec := &writes[wi].recs[di]
			as := decisions.ForRecord(rec.Context, rec.Rationale, rec.Consequences)
			if len(as) == 0 {
				continue
			}
			for _, a := range as {
				for _, ref := range a.CheckRefs {
					want[ref] = true
				}
			}
			found = append(found, as)
			slots = append(slots, slot{wi, di})
		}
	}
	if len(slots) == 0 {
		return nil
	}
	hashes := map[string]string{}
	files, err := shownFiles(r.ctx, r.env)
	if err != nil {
		return fmt.Errorf("decisions: evidence files: %w", err)
	}
	for i := range files {
		if f := &files[i]; want[f.Path.String()] && !f.Content.IsZero() {
			hashes[f.Path.String()] = f.Content.String()
		}
	}
	resolve := func(ref string) (string, bool) { h, ok := hashes[ref]; return h, ok }
	for i, s := range slots {
		rec := &writes[s.w].recs[s.d]
		as := found[i]
		decisions.Check(as, resolve)
		js, err := decisions.Marshal(as)
		if err != nil {
			return fmt.Errorf("decisions: assumptions of %s: %w", rec.Key, err)
		}
		rec.Assumptions = js
	}
	return nil
}

// write replaces the decisions of every extracted content, decisionBatch contents per write unit.
func (r *decisionRun) write(writes []pendingWrite) error {
	for batch := range slices.Chunk(writes, decisionBatch) {
		err := r.store.Update(r.ctx, func(tx store.DecisionTx) error {
			for i := range batch {
				if err := tx.ReplaceDecisionsForContent(batch[i].oid, slices.Values(batch[i].recs)); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return fmt.Errorf("decisions: write contents: %w", err)
		}
	}
	return nil
}

// commitPass derives the decisions of commits through the commit-messages adapter and writes them with the
// visibility of every snapshot (reachability from its tip over the scanned window of the commit graph).
func (r *decisionRun) commitPass() error {
	parents := map[core.ObjectID][]core.ObjectID{}
	var recs []store.DecisionRecord
	scanned := 0
	page := store.Page{Limit: store.MaxLimit}
	for scanned < MaxDecisionCommits {
		cs, next, err := r.env.Index.Commits(r.ctx, page)
		if err != nil {
			return fmt.Errorf("decisions: commits: %w", err)
		}
		for i := range cs {
			c := &cs[i].Commit
			scanned++
			parents[c.OID] = c.Parents
			ds, err := r.commitDecisions(c)
			if err != nil {
				return err
			}
			recs = append(recs, ds...)
		}
		if next == "" {
			break
		}
		page.Cursor = next
	}
	if scanned >= MaxDecisionCommits {
		r.env.Logger.WarnContext(r.ctx, "decisions: commit window reached; older commits are not scanned", "commits", scanned)
	}
	recs, err := r.mergeWithContent(recs)
	if err != nil {
		return err
	}
	vis, err := r.visibility(recs, parents)
	if err != nil {
		return err
	}
	kinds := []store.DecisionSourceKind{store.SourceCommitTrailer, store.SourceCommitPattern}
	if err := r.store.Update(r.ctx, func(tx store.DecisionTx) error {
		return tx.ReplaceRepoDecisions(kinds, slices.Values(recs), vis)
	}); err != nil {
		return fmt.Errorf("decisions: write commit decisions: %w", err)
	}
	return nil
}

// commitDecisions runs the commit-messages adapter over one stored commit.
func (r *decisionRun) commitDecisions(c *repo.Commit) ([]store.DecisionRecord, error) {
	if c.Subject == "" && c.Body == "" && len(c.Trailers) == 0 {
		return nil, nil
	}
	path, err := commitmsg.VirtualPath(c.OID)
	if err != nil {
		return nil, fmt.Errorf("decisions: commit path: %w", err)
	}
	msg := c.Subject
	if c.Body != "" {
		msg += "\n\n" + c.Body
	}
	meta := &adapter.CommitMeta{
		OID: c.OID, Parents: c.Parents, AuthoredAt: c.AuthoredAt, CommittedAt: c.CommittedAt,
	}
	// The adapter reads trailers from the message text; the index's parsed trailers are added to it when the stored
	// body does not already hold the line (git keeps them in the body, so this is normally a no-op).
	var extra []string
	for _, k := range slices.Sorted(maps.Keys(c.Trailers)) {
		for _, v := range c.Trailers[k] {
			meta.Trailers = append(meta.Trailers, adapter.Trailer{Key: k, Value: v})
			if line := k + ": " + v; !strings.Contains(msg, line) {
				extra = append(extra, line)
			}
		}
	}
	if len(extra) > 0 {
		msg += "\n\n" + strings.Join(extra, "\n")
	}
	meta.Message = msg
	out, err := commitmsg.Adapter{}.Extract(r.ctx, adapter.Input{Path: path, Context: &adapter.Context{Commit: meta}})
	if err != nil {
		return nil, fmt.Errorf("decisions: commit %s: %w", c.OID, err)
	}
	var recs []store.DecisionRecord
	for i := range out.Decisions {
		d := &out.Decisions[i]
		kind := store.DecisionSourceKind(d.SourceKind)
		st := store.DecisionStatus(d.Status)
		if !kind.WithoutContent() || kind == store.SourceAgent || !st.Valid() {
			continue
		}
		recs = append(recs, store.DecisionRecord{
			Key: d.Key, Title: d.Title, Question: d.Question, Status: st,
			DecidedAt: c.CommittedAt, DecidedCommit: c.OID, SourceKind: kind, SourceAnchor: d.SourceAnchor,
			Context: d.Context, Decision: d.DecisionText, Consequences: d.Consequences, Rationale: d.RationaleQuote,
			SupersededBy: d.SupersededByKey, Basis: engine.Basis(d.Basis),
		})
	}
	return recs, nil
}

// mergeWithContent merges the commit decisions with each other and with the decisions of the default snapshot's
// contents (deterministic Merge): a commit decision that folds into a content decision is dropped (the content row
// stays untouched), and in a group of commit decisions only the winner stays, dated with the earliest git date.
func (r *decisionRun) mergeWithContent(commits []store.DecisionRecord) ([]store.DecisionRecord, error) {
	if len(commits) == 0 {
		return nil, nil
	}
	touches, err := r.touches(commits)
	if err != nil {
		return nil, err
	}
	var visible []store.DecisionRecord
	page := store.Page{Limit: store.MaxLimit}
	for {
		rows, next, err := r.store.Visible(r.ctx, r.env.Key, store.DecisionFilter{}, page)
		if err != nil {
			return nil, fmt.Errorf("decisions: visible: %w", err)
		}
		visible = append(visible, rows...)
		if next == "" {
			break
		}
		page.Cursor = next
	}
	byKey := map[string]*store.DecisionRecord{}
	inContent := map[string]bool{}
	var cands []decisions.Candidate
	for i := range visible {
		v := &visible[i]
		if v.SourceKind.WithoutContent() {
			continue
		}
		inContent[v.Key] = true
		cands = append(cands, candidateOf(v, nil))
	}
	for i := range commits {
		c := &commits[i]
		if byKey[c.Key] == nil {
			byKey[c.Key] = c
			cands = append(cands, candidateOf(c, touches[c.DecidedCommit]))
		}
	}
	drop := map[string]bool{}
	dated := map[string]int64{}
	for _, m := range decisions.Merge(cands) {
		members := append([]string{m.Winner.Key}, m.Absorbed...)
		hasContent := slices.ContainsFunc(members, func(k string) bool { return inContent[k] })
		for _, k := range members {
			if byKey[k] == nil {
				continue
			}
			if hasContent || k != m.Winner.Key {
				drop[k] = true
			}
		}
		if !hasContent && byKey[m.Winner.Key] != nil && m.DecidedMs > 0 {
			dated[m.Winner.Key] = m.DecidedMs
		}
	}
	rows := make([]decisions.Row, 0, len(visible)+len(commits))
	for i := range visible {
		v := &visible[i]
		rows = append(rows, decisions.Row{Key: v.Key, Status: string(v.Status), Basis: string(v.Basis), SupersededBy: v.SupersededBy})
	}
	for k, c := range byKey {
		rows = append(rows, decisions.Row{Key: k, Status: string(c.Status), Basis: string(c.Basis), SupersededBy: c.SupersededBy})
	}
	status := map[string]string{}
	for _, row := range decisions.ApplySupersession(rows) {
		status[row.Key] = row.Status
	}
	var out []store.DecisionRecord
	seen := map[string]bool{}
	for i := range commits {
		c := commits[i]
		if drop[c.Key] || seen[c.Key] {
			continue
		}
		seen[c.Key] = true
		c.Status = store.DecisionStatus(status[c.Key])
		if ms := dated[c.Key]; ms > 0 {
			c.DecidedAt = time.UnixMilli(ms).UTC()
		}
		out = append(out, c)
	}
	return out, nil
}

func candidateOf(d *store.DecisionRecord, touches []string) decisions.Candidate {
	c := decisions.Candidate{
		Key: d.Key, Source: string(d.SourceKind), Observed: d.Basis == engine.Observed,
		Statement: d.Title + " " + d.Decision, Subsystem: d.Subsystem, Path: d.SourcePath, Touches: touches,
	}
	if d.SupersededBy != "" {
		c.Links = append(c.Links, d.SupersededBy)
	}
	if !d.DecidedAt.IsZero() {
		c.DecidedMs = d.DecidedAt.UnixMilli()
	}
	return c
}

// touches returns the paths each decision commit changed (one query per decision commit, never per commit).
func (r *decisionRun) touches(recs []store.DecisionRecord) (map[core.ObjectID][]string, error) {
	out := map[core.ObjectID][]string{}
	for i := range recs {
		oid := recs[i].DecidedCommit
		if _, ok := out[oid]; ok || oid.IsZero() {
			continue
		}
		files, err := pageAll(func(p store.Page) ([]store.CommitFile, store.Cursor, error) {
			return r.env.Index.CommitFiles(r.ctx, oid, p)
		})
		if err != nil {
			return nil, fmt.Errorf("decisions: files of %s: %w", oid, err)
		}
		paths := make([]string, 0, len(files))
		for j := range files {
			paths = append(paths, files[j].Path.String())
		}
		out[oid] = paths
	}
	return out, nil
}

// visibility computes, per snapshot, the commit decisions its tip reaches. The walk stops as soon as every decision
// commit was found, so it is bounded by the window and usually much shorter. A snapshot without a tip (the
// folder) sees what the default snapshot sees.
func (r *decisionRun) visibility(recs []store.DecisionRecord, parents map[core.ObjectID][]core.ObjectID) ([]store.Visibility, error) {
	if len(recs) == 0 {
		return nil, nil
	}
	snaps, err := pageAll(func(p store.Page) ([]store.Snapshot, store.Cursor, error) { return r.env.Index.Snapshots(r.ctx, p) })
	if err != nil {
		return nil, fmt.Errorf("decisions: snapshots: %w", err)
	}
	var def core.ObjectID
	for i := range snaps {
		if snaps[i].Default {
			def = snaps[i].Tip
		}
	}
	keysOf := map[core.ObjectID][]string{}
	for i := range recs {
		keysOf[recs[i].DecidedCommit] = append(keysOf[recs[i].DecidedCommit], recs[i].Key)
	}
	var out []store.Visibility
	for i := range snaps {
		tip := snaps[i].Tip
		if tip.IsZero() {
			tip = def
		}
		var keys []string
		seen := map[core.ObjectID]bool{}
		stack := []core.ObjectID{tip}
		for len(stack) > 0 && len(keys) < len(recs) {
			c := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if c.IsZero() || seen[c] {
				continue
			}
			seen[c] = true
			keys = append(keys, keysOf[c]...)
			stack = append(stack, parents[c]...)
		}
		if len(keys) > 0 {
			slices.Sort(keys)
			out = append(out, store.Visibility{Snapshot: snaps[i].Key, Keys: keys})
		}
	}
	return out, nil
}
