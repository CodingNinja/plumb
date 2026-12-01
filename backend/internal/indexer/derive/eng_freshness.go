package derive

import (
	"cmp"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/freshness"
	"plumb.app/backend/internal/engines/integrity"
	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/engines/refs"
	"plumb.app/backend/internal/store"
)

func init() { Register(freshnessEngine{}) }

// The adapter's bounds on index walks (S10): the first-parent chain from the tip that drift sums over, and the
// ancestry walk that decides whether a verification's commit is an ancestor of the tip. A baseline beyond the
// bound is treated as the bound's oldest commit (drift) or as not an ancestor (verification).
const (
	freshnessMaxChain     = 10_000
	freshnessMaxAncestors = 20_000
)

// The link_resolutions statuses and link kinds the adapter reads.
const (
	statusMissingFile   = "missing_file"
	statusMissingSymbol = "missing_symbol"
	statusMissingAnchor = "missing_anchor"
)

// docLikeExtensions are the targets of an explicit link that count as a broken link (P_links) when missing; any
// other missing target is a missing dependency (P_missing) (decisions/m4-15-freshness-inputs.md).
var docLikeExtensions = []string{".adoc", ".markdown", ".md", ".mdx", ".rst", ".txt"}

// freshnessEngine is the L2 freshness engine (score rule freshness@4, finding rule staleness.freshness@4,
// engines/freshness): it builds each document's baseline, dependencies, drift, broken links and related documents
// from the index and the human ledger view, scores them, writes doc_scores' freshness group and emits a staleness
// candidate per stale document.
type freshnessEngine struct{}

// Spec implements Engine.
func (freshnessEngine) Spec() engine.Spec {
	return engine.Spec{
		Name: "freshness", Pack: engine.PackCore, Version: 3, Layer: engine.L2,
		Reads: withGoneReads(
			"snapshots.kind", "snapshots.tip_commit_id", "repositories.is_partial_clone",
			"snapshot_documents.doc_id", "snapshot_documents.path", "snapshot_documents.content_id",
			"snapshot_documents.last_changed_commit_id", "snapshot_documents.intent", "snapshot_documents.lifecycle_base",
			"snapshot_files.path", "snapshot_files.content_oid", "documents.origin_commit_id", "documents.created_time",
			"revisions.commit_id", "revisions.content_oid",
			"commits.oid", "commits.parent_oids", "commits.committer_time",
			"commit_files.commit_id", "commit_files.path", "commit_files.blob_oid", "commit_files.old_blob_oid",
			"commit_files.lines_added", "commit_files.lines_deleted",
			"contents.line_count", "sections.section_path", "sections.body_sha256",
			"links.kind", "links.raw", "links.target_path", "links.line",
			"link_resolutions.status", "code_symbols.qualified_name", "code_symbols.signature_hash",
			"code_symbols.body_hash", "facts.key", "facts.value",
			"relationships.src_kind", "relationships.src_id", "relationships.type", "relationships.dst_kind",
			"relationships.dst_id", "relationships.tier", "relationships.rule_id",
			"evidence.kind", "evidence.path", "evidence.start_line", "evidence.excerpt",
			"doc_scores.validity", "cochange_stats.doc_id", "cochange_stats.scope_kind", "cochange_stats.scope_id",
			"cochange_stats.scope_changes", "cochange_stats.co_updates", "cochange_stats.missed_since_doc_change",
			"cochange_stats.p_update", "cochange_stats.lift", "subsystems.key", "subsystems.title",
			"ledger.verifications", "ledger.verification_dependencies", "ledger.finding_states",
			"ledger.doc_overrides", "ledger.doc_aliases",
		),
		SharedReads: []engine.RuleID{refs.RuleLinks},
		Writes: []engine.Column{
			"doc_scores.age_days", "doc_scores.baseline_kind", "doc_scores.baseline_commit_oid",
			"doc_scores.freshness", "doc_scores.freshness_band", engine.CandidatesColumn(freshness.RuleStale),
		},
		Rules: []engine.RuleID{freshness.RuleFreshness, freshness.RuleStale},
	}
}

// Run implements Engine. L2 always derives the whole snapshot.
func (freshnessEngine) Run(ctx context.Context, env *Env) error {
	if env.L2 == nil || env.L2.Ledger == nil {
		return fmt.Errorf("%w: freshness is an L2 engine and needs the L2 context and ledger", ErrInput)
	}
	if env.Index == nil || env.Documents == nil || env.Contents == nil || env.Links == nil || env.Overlays == nil ||
		env.Graph == nil || env.Scores == nil || env.Candidates == nil {
		return fmt.Errorf("%w: freshness needs the Index, Documents, Contents, Links, Overlays, Graph, Scores and Candidates", ErrInput)
	}
	b, err := newFreshnessBuild(ctx, env)
	if err != nil {
		return err
	}
	mon, err := newMonitoring(ctx, env)
	if err != nil {
		return err
	}
	out := make([]store.FreshnessScore, 0, len(b.docs))
	var cands []engine.Candidate
	for i := range b.docs {
		in, err := b.input(&b.docs[i])
		if err != nil {
			return fmt.Errorf("freshness: %s: %w", b.docs[i].Path, err)
		}
		res, err := freshness.Score(&in)
		if err != nil {
			return fmt.Errorf("freshness: %s: %w", b.docs[i].Path, err)
		}
		sentence, err := mon.sentence(ctx, b.docs[i].Doc.String())
		if err != nil {
			return fmt.Errorf("freshness: %s: %w", b.docs[i].Path, err)
		}
		if res.Explanation, err = withMonitoring(res.Explanation, sentence); err != nil {
			return fmt.Errorf("freshness: %s: monitoring: %w", b.docs[i].Path, err)
		}
		fs := store.FreshnessScore{
			Doc: b.docs[i].Doc, AgeDays: res.AgeDays, BaselineKind: store.BaselineKind(res.Baseline.Kind),
			Freshness: res.Score, Band: store.FreshnessBand(res.Band), Explanation: string(res.Explanation),
		}
		if res.Baseline.Commit != "" {
			if fs.BaselineCommit, err = core.ParseObjectID(res.Baseline.Commit); err != nil {
				return fmt.Errorf("freshness: %s: baseline: %w", b.docs[i].Path, err)
			}
		}
		out = append(out, fs)
		if res.Candidate != nil {
			cands = append(cands, *res.Candidate)
		}
	}
	if err := env.Scores.Update(ctx, func(tx store.ScoreTx) error { return tx.SetFreshness(env.Key, slices.Values(out)) }); err != nil {
		return fmt.Errorf("freshness: write: %w", err)
	}
	for i := range cands {
		if err := env.Candidates.Emit(cands[i]); err != nil {
			return fmt.Errorf("freshness: emit: %w", err)
		}
	}
	return nil
}

// freshnessBuild is one run's view of the index and the human ledger, with the caches the documents share.
type freshnessBuild struct {
	ctx     context.Context // one run's build object: it never outlives Run
	env     *Env
	asOf    int64
	partial bool
	past    bool
	tip     core.ObjectID
	docs    []store.SnapshotDocumentRecord
	byUID   map[string]*store.SnapshotDocumentRecord
	human   *ledgerview.Snapshot
	rows    ledgerview.Rows
	// edges are the links@1 edges by source doc uid; linked the doc -> doc neighbours either way.
	edges    map[string][]store.EdgeRecord
	linked   map[string][]string
	validity map[core.DocUID]*freshness.Validity
	facts    map[string]string
	// history is what the run's one history walk says is gone (gone.go).
	history *integrity.Tree

	chain     *firstParentChain
	ancestors map[core.ObjectID]bool
	commits   map[core.ObjectID]store.StoredCommit
	fileLines map[core.RepoPath]int
	tipFiles  map[core.RepoPath]store.SnapshotFile
	symbols   map[core.ContentOID][]store.SymbolRecord
	sections  map[core.ContentOID][]store.SectionRecord
	revisions map[core.DocUID][]store.RevisionRecord
}

func newFreshnessBuild(ctx context.Context, env *Env) (*freshnessBuild, error) {
	b := &freshnessBuild{
		ctx: ctx, env: env, asOf: env.L2.Context.AsOf, past: env.Key.Kind == store.SnapshotCommit,
		human: env.L2.Ledger.Human(), byUID: map[string]*store.SnapshotDocumentRecord{},
		edges: map[string][]store.EdgeRecord{}, linked: map[string][]string{}, validity: map[core.DocUID]*freshness.Validity{},
		facts: map[string]string{}, commits: map[core.ObjectID]store.StoredCommit{}, fileLines: map[core.RepoPath]int{},
		tipFiles: map[core.RepoPath]store.SnapshotFile{}, symbols: map[core.ContentOID][]store.SymbolRecord{},
		sections: map[core.ContentOID][]store.SectionRecord{}, revisions: map[core.DocUID][]store.RevisionRecord{},
	}
	b.rows = b.human.Rows()
	rec, err := env.Index.Repository(ctx)
	if err != nil {
		return nil, fmt.Errorf("freshness: repository: %w", err)
	}
	if b.history, err = goneHistory(ctx, env); err != nil {
		return nil, fmt.Errorf("freshness: %w", err)
	}
	b.partial = rec.Facts.PartialClone
	snaps, err := pageAll(func(p store.Page) ([]store.Snapshot, store.Cursor, error) { return env.Index.Snapshots(ctx, p) })
	if err != nil {
		return nil, fmt.Errorf("freshness: snapshots: %w", err)
	}
	for i := range snaps {
		if snaps[i].Key == env.Key {
			b.tip = snaps[i].Tip
		}
	}
	b.chain = &firstParentChain{b: b, next: b.tip, paths: map[core.RepoPath][]chainChange{}}
	if b.docs, err = pageAll(func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return env.Documents.SnapshotDocuments(ctx, env.Key, p)
	}); err != nil {
		return nil, fmt.Errorf("freshness: documents: %w", err)
	}
	for i := range b.docs {
		b.byUID[b.docs[i].Doc.String()] = &b.docs[i]
	}
	if err := b.loadEdges(); err != nil {
		return nil, err
	}
	if err := b.loadValidity(); err != nil {
		return nil, err
	}
	facts, err := pageAll(func(p store.Page) ([]store.FactRecord, store.Cursor, error) {
		return env.Contents.Facts(ctx, env.Key, p)
	})
	if err != nil {
		return nil, fmt.Errorf("freshness: facts: %w", err)
	}
	for _, f := range facts {
		if _, seen := b.facts[f.Key]; !seen {
			b.facts[f.Key] = f.Value
		}
	}
	return b, nil
}

// loadEdges reads the links@1 edges of the snapshot once.
func (b *freshnessBuild) loadEdges() error {
	f := store.EdgeFilter{Rules: []string{refs.RuleLinks.String()}}
	edges, err := pageAll(func(p store.Page) ([]store.EdgeRecord, store.Cursor, error) {
		return b.env.Graph.Edges(b.ctx, b.env.Key, f, p)
	})
	if err != nil {
		return fmt.Errorf("freshness: edges: %w", err)
	}
	for i := range edges {
		e := &edges[i].Edge
		if e.Src.Kind != engine.NodeDoc {
			continue
		}
		b.edges[e.Src.ID] = append(b.edges[e.Src.ID], edges[i])
		if e.Dst.Kind == engine.NodeDoc && e.Dst.ID != e.Src.ID {
			b.linked[e.Src.ID] = append(b.linked[e.Src.ID], e.Dst.ID)
			b.linked[e.Dst.ID] = append(b.linked[e.Dst.ID], e.Src.ID)
		}
	}
	return nil
}

// loadValidity reads the validity engine's column and reason, when it has written them.
func (b *freshnessBuild) loadValidity() error {
	scores, err := pageAll(func(p store.Page) ([]store.DocScoreRecord, store.Cursor, error) {
		return b.env.Scores.DocScores(b.ctx, b.env.Key, p)
	})
	if err != nil {
		return fmt.Errorf("freshness: doc scores: %w", err)
	}
	for i := range scores {
		var expl struct {
			Validity *struct {
				Reason string `json:"reason"`
			} `json:"validity"`
		}
		if s := scores[i].Explanation; s != "" {
			// The explanation is the store's own JSON; a part another engine wrote in another shape has no reason.
			_ = json.Unmarshal([]byte(s), &expl)
		}
		if scores[i].Validity == store.ValidityUnknown && expl.Validity == nil {
			continue
		}
		v := &freshness.Validity{State: string(scores[i].Validity)}
		if expl.Validity != nil {
			v.Reason = expl.Validity.Reason
		}
		b.validity[scores[i].Doc] = v
	}
	return nil
}

// input builds the freshness input of one document.
func (b *freshnessBuild) input(d *store.SnapshotDocumentRecord) (freshness.Input, error) {
	uid := d.Doc.String()
	in := freshness.Input{
		Doc: uid, Path: d.Path.String(), Intent: d.Intent, Lifecycle: b.judged(d), AsOf: b.asOf,
		PastSnapshot: b.past, HumanState: b.humanState(uid), Validity: b.validity[d.Doc],
	}
	base, verification, err := b.baseline(d)
	if err != nil {
		return in, err
	}
	in.Baseline = base
	if base.HasTime && base.AtMs > b.asOf+freshness.FutureCommitSlackMs {
		if in.EarlierChangesMs, err = b.earlierChanges(d.Doc, base.AtMs); err != nil {
			return in, err
		}
	}
	end, err := b.rangeEnd(base)
	if err != nil {
		return in, err
	}
	deps := newDepSet()
	if err := b.edgeDeps(uid, end, deps, &in); err != nil {
		return in, err
	}
	if verification != nil {
		if err := b.lockfileDeps(verification, end, deps, &in); err != nil {
			return in, err
		}
	}
	if err := b.linkDeps(d, deps, &in); err != nil {
		return in, err
	}
	in.Dependencies = deps.list()
	if in.Linked, err = b.linkedDocs(uid, base, &in); err != nil {
		return in, err
	}
	return in, nil
}

// judged is lifecycle_judged (§8.6): the newest human doc override's lifecycle or supersession, else
// lifecycle_base. Freshness never reads lifecycle_final.
func (b *freshnessBuild) judged(d *store.SnapshotDocumentRecord) string {
	var best *ledgerview.DocOverride
	for i := range b.rows.DocOverrides {
		o := &b.rows.DocOverrides[i]
		if b.human.Canonical(o.DocID) != d.Doc.String() || (o.Lifecycle == "" && o.SupersededByDocID == "") {
			continue
		}
		if best == nil || o.At > best.At {
			best = o
		}
	}
	switch {
	case best == nil:
		return d.LifecycleBase
	case best.Lifecycle != "":
		return best.Lifecycle
	default:
		return "superseded"
	}
}

func (b *freshnessBuild) judgedOf(uid string) string {
	d, ok := b.byUID[uid]
	if !ok {
		return ""
	}
	return b.judged(d)
}

// humanState returns the newest human triage state of the document's staleness finding.
func (b *freshnessBuild) humanState(uid string) string {
	fp := engine.Fingerprint(freshness.RuleStale, uid, freshness.StaleEvidenceKey)
	var state string
	var at int64
	for i := range b.rows.FindingStates {
		s := &b.rows.FindingStates[i]
		if s.Fingerprint == fp && (state == "" || s.At > at) {
			state, at = s.State, s.At
		}
	}
	return state
}

// baseline chooses b (§10.6): the newest human, judged, whole-document verification whose commit is an ancestor of
// the tip; else the last change; else creation. The chosen verification is returned for its lockfile.
func (b *freshnessBuild) baseline(d *store.SnapshotDocumentRecord) (freshness.Baseline, *ledgerview.Verification, error) {
	var vs []*ledgerview.Verification
	for i := range b.rows.Verifications {
		v := &b.rows.Verifications[i]
		if b.human.Canonical(v.DocID) == d.Doc.String() && v.Basis == "judged" && v.ClaimKey == "" && v.SectionAnchor == "" {
			vs = append(vs, v)
		}
	}
	slices.SortFunc(vs, func(x, y *ledgerview.Verification) int {
		return cmp.Or(cmp.Compare(y.At, x.At), cmp.Compare(y.ID, x.ID))
	})
	for _, v := range vs {
		oid, err := core.ParseObjectID(v.VerifiedCommitOID)
		if err != nil {
			continue
		}
		ok, err := b.isAncestor(oid)
		if err != nil {
			return freshness.Baseline{}, nil, err
		}
		if ok {
			return freshness.Baseline{Kind: freshness.BaselineVerification, Commit: oid.String(), AtMs: v.At, HasTime: true}, v, nil
		}
	}
	if !d.LastChanged.IsZero() {
		c, err := b.commit(d.LastChanged)
		if err != nil {
			return freshness.Baseline{}, nil, err
		}
		return freshness.Baseline{
			Kind: freshness.BaselineLastChange, Commit: d.LastChanged.String(),
			AtMs: c.Commit.CommittedAt.UnixMilli(), HasTime: true,
		}, nil, nil
	}
	base := freshness.Baseline{Kind: freshness.BaselineCreation}
	doc, err := b.env.Documents.Document(b.ctx, d.Doc)
	switch {
	case errors.Is(err, store.ErrNotFound):
	case err != nil:
		return base, nil, fmt.Errorf("document: %w", err)
	default:
		if !doc.Origin.IsZero() {
			base.Commit = doc.Origin.String()
		}
		if !doc.Created.IsZero() {
			base.AtMs, base.HasTime = doc.Created.UnixMilli(), true
		}
	}
	if !base.HasTime {
		at, ok, err := b.env.Documents.FirstSeen(b.ctx, d.Path)
		if err != nil {
			return base, nil, fmt.Errorf("first seen: %w", err)
		}
		if ok {
			base.AtMs, base.HasTime = at.UnixMilli(), true
		}
	}
	return base, nil, nil
}

// earlierChanges returns the commit times of the document's changes older than the baseline, newest first.
func (b *freshnessBuild) earlierChanges(doc core.DocUID, baseMs int64) ([]int64, error) {
	revs, err := b.docRevisions(doc)
	if err != nil {
		return nil, err
	}
	var out []int64
	for i := range revs {
		if at := revs[i].CommitTime.UnixMilli(); at < baseMs {
			out = append(out, at)
		}
	}
	return out, nil
}

func (b *freshnessBuild) docRevisions(doc core.DocUID) ([]store.RevisionRecord, error) {
	if revs, ok := b.revisions[doc]; ok {
		return revs, nil
	}
	revs, err := pageAll(func(p store.Page) ([]store.RevisionRecord, store.Cursor, error) {
		return b.env.Documents.Revisions(b.ctx, doc, p)
	})
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return nil, fmt.Errorf("revisions: %w", err)
	}
	b.revisions[doc] = revs
	return revs, nil
}

func (b *freshnessBuild) commit(oid core.ObjectID) (store.StoredCommit, error) {
	if c, ok := b.commits[oid]; ok {
		return c, nil
	}
	c, err := b.env.Index.Commit(b.ctx, oid)
	if err != nil {
		return c, fmt.Errorf("commit %s: %w", oid, err)
	}
	b.commits[oid] = c
	return c, nil
}

// isAncestor reports whether oid is the tip or one of its ancestors, from the index's commit graph (never git),
// within freshnessMaxAncestors commits.
func (b *freshnessBuild) isAncestor(oid core.ObjectID) (bool, error) {
	if b.ancestors == nil {
		b.ancestors = map[core.ObjectID]bool{}
		queue := []core.ObjectID{b.tip}
		for len(queue) > 0 && len(b.ancestors) < freshnessMaxAncestors {
			o := queue[0]
			queue = queue[1:]
			if o.IsZero() || b.ancestors[o] {
				continue
			}
			c, err := b.commit(o)
			if errors.Is(err, store.ErrNotFound) {
				continue // history the index has not walked (a shallow clone's boundary)
			}
			if err != nil {
				return false, err
			}
			b.ancestors[o] = true
			queue = append(queue, c.Commit.Parents...)
		}
	}
	return b.ancestors[oid], nil
}

// chainChange is one first-parent change to a path: the chain index of its commit and its numstat.
type chainChange struct {
	index            int
	added, deleted   *int
	blob, oldBlob    core.ContentOID
	deletedOrRenamed bool
}

// firstParentChain is the tip's first-parent history, walked lazily and at most freshnessMaxChain commits deep,
// with each commit's file changes by path.
type firstParentChain struct {
	b     *freshnessBuild
	oids  []core.ObjectID
	times []int64
	next  core.ObjectID
	paths map[core.RepoPath][]chainChange
}

// extend walks one more commit; it reports false at the root or the bound.
func (c *firstParentChain) extend() (bool, error) {
	if c.next.IsZero() || len(c.oids) >= freshnessMaxChain {
		return false, nil
	}
	commit, err := c.b.commit(c.next)
	if errors.Is(err, store.ErrNotFound) {
		c.next = core.ObjectID{}
		return false, nil
	}
	if err != nil {
		return false, err
	}
	files, err := pageAll(func(p store.Page) ([]store.CommitFile, store.Cursor, error) {
		return c.b.env.Index.CommitFiles(c.b.ctx, c.next, p)
	})
	if err != nil {
		return false, fmt.Errorf("commit files %s: %w", c.next, err)
	}
	i := len(c.oids)
	c.oids = append(c.oids, c.next)
	c.times = append(c.times, commit.Commit.CommittedAt.UnixMilli())
	for j := range files {
		f := &files[j]
		ch := chainChange{
			index: i, added: f.LinesAdded, deleted: f.LinesDeleted, blob: f.Blob, oldBlob: f.OldBlob,
			deletedOrRenamed: f.Status == 'D' || f.Status == 'R',
		}
		c.paths[f.Path] = append(c.paths[f.Path], ch)
	}
	c.next = core.ObjectID{}
	if len(commit.Commit.Parents) > 0 {
		c.next = commit.Commit.Parents[0]
	}
	return true, nil
}

// rangeEnd returns the chain index that ends the drift range of baseline base: the range is chain[0:end], the
// first-parent commits after b. It is the baseline commit's index when that commit is on the chain, else the index
// of the first commit older than the baseline commit (a verification of a commit merged from a side branch). A
// creation without a commit uses its time; with neither the range is empty.
func (b *freshnessBuild) rangeEnd(base freshness.Baseline) (int, error) {
	var oid core.ObjectID
	cutoff, hasCutoff := base.AtMs, base.HasTime
	if base.Commit != "" {
		var err error
		if oid, err = core.ParseObjectID(base.Commit); err != nil {
			return 0, err
		}
		c, err := b.commit(oid)
		switch {
		case errors.Is(err, store.ErrNotFound):
			// A commit the index has not walked: the baseline's own time bounds the range.
		case err != nil:
			return 0, err
		default:
			cutoff, hasCutoff = c.Commit.CommittedAt.UnixMilli(), true
		}
	}
	if !hasCutoff {
		return 0, nil
	}
	c := b.chain
	for i := 0; ; i++ {
		for i >= len(c.oids) {
			more, err := c.extend()
			if err != nil {
				return 0, err
			}
			if !more {
				return len(c.oids), nil
			}
		}
		if c.oids[i] == oid || c.times[i] < cutoff {
			return i, nil
		}
	}
}

// fileChange sums path's first-parent numstat over chain[0:end]; oldest is the change nearest the baseline (its
// old blob is the file at b), ok false when nothing changed.
func (b *freshnessBuild) fileChange(path core.RepoPath, end int) (fc freshness.FileChange, oldest chainChange, ok bool, err error) {
	for _, ch := range b.chain.paths[path] {
		if ch.index >= end {
			continue
		}
		if !ok || ch.index > oldest.index {
			oldest = ch
		}
		ok = true
		if ch.added == nil || ch.deleted == nil {
			fc.Unsized = true
			continue
		}
		fc.Added += *ch.added
		fc.Deleted += *ch.deleted
	}
	if !ok {
		return fc, oldest, false, nil
	}
	fc.PartialClone = fc.Unsized && b.partial
	lines, err := b.tipLines(path)
	if err != nil {
		return fc, oldest, true, err
	}
	fc.BaselineLines = max(0, lines-fc.Added+fc.Deleted)
	return fc, oldest, true, nil
}

// tipFile returns the snapshot's file at path; ok is false when it is absent.
func (b *freshnessBuild) tipFile(path core.RepoPath) (store.SnapshotFile, bool, error) {
	if f, ok := b.tipFiles[path]; ok {
		return f, !f.Content.IsZero(), nil
	}
	f, err := b.env.Overlays.EffectiveFile(b.ctx, b.env.Key, path)
	if errors.Is(err, store.ErrNotFound) {
		b.tipFiles[path] = store.SnapshotFile{Path: path}
		return store.SnapshotFile{}, false, nil
	}
	if err != nil {
		return f, false, fmt.Errorf("file %s: %w", path, err)
	}
	b.tipFiles[path] = f
	return f, !f.Content.IsZero(), nil
}

func (b *freshnessBuild) tipLines(path core.RepoPath) (int, error) {
	if n, ok := b.fileLines[path]; ok {
		return n, nil
	}
	f, ok, err := b.tipFile(path)
	if err != nil || !ok {
		return 0, err
	}
	n := 0
	c, err := b.env.Contents.Content(b.ctx, f.Content)
	switch {
	case errors.Is(err, store.ErrNotFound):
	case err != nil:
		return 0, fmt.Errorf("content of %s: %w", path, err)
	default:
		n = c.LineCount
	}
	b.fileLines[path] = n
	return n, nil
}

// contentSymbols returns the symbols of oid; extracted is false when the content was never parsed as source.
func (b *freshnessBuild) contentSymbols(oid core.ContentOID) (syms []store.SymbolRecord, extracted bool, err error) {
	if s, ok := b.symbols[oid]; ok {
		return s, s != nil, nil
	}
	c, err := b.env.Contents.Content(b.ctx, oid)
	if errors.Is(err, store.ErrNotFound) || (err == nil && c.SourceParse == nil) {
		b.symbols[oid] = nil
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("content %s: %w", oid, err)
	}
	syms, err = pageAll(func(p store.Page) ([]store.SymbolRecord, store.Cursor, error) {
		return b.env.Contents.Symbols(b.ctx, oid, p)
	})
	if err != nil {
		return nil, false, fmt.Errorf("symbols of %s: %w", oid, err)
	}
	if syms == nil {
		syms = []store.SymbolRecord{}
	}
	b.symbols[oid] = syms
	return syms, true, nil
}

// depSet collects a document's dependencies, one per (kind, id); a lockfile entry replaces an edge's.
type depSet struct {
	byKey map[string]*freshness.Dependency
	order []string
}

func newDepSet() *depSet { return &depSet{byKey: map[string]*freshness.Dependency{}} }

func (s *depSet) put(d *freshness.Dependency, replace bool) {
	k := string(d.Kind) + "\x00" + d.ID
	if old, ok := s.byKey[k]; ok {
		if replace {
			*old = *d
		}
		return
	}
	s.byKey[k] = d
	s.order = append(s.order, k)
}

func (s *depSet) list() []freshness.Dependency {
	keys := slices.Clone(s.order)
	slices.Sort(keys)
	out := make([]freshness.Dependency, 0, len(keys))
	for _, k := range keys {
		out = append(out, *s.byKey[k])
	}
	return out
}

// edgeDeps adds the document's outbound file, symbol, config key and fact edges (direct 1.0, structural 0.5).
func (b *freshnessBuild) edgeDeps(uid string, end int, deps *depSet, in *freshness.Input) error {
	unvalued := 0
	for i := range b.edges[uid] {
		e := &b.edges[uid][i].Edge
		if e.Tier == engine.Semantic {
			continue // listed under not_considered
		}
		d := freshness.Dependency{ID: e.Dst.ID, Label: e.Dst.ID, Tier: e.Tier, Ref: e.Evidence}
		switch e.Dst.Kind {
		case engine.NodeFile:
			if directoryRef(e) {
				continue // a folder the resolver found: it exists, and it is not a file with drift of its own
			}
			d.Kind = freshness.DepFile
			if err := b.fileDep(&d, end); err != nil {
				return err
			}
			if d.Missing {
				// A folder that holds files is there: it is no file of the tree, so the lookup above cannot find
				// it. It has no drift of its own to charge either (the files under it that the document names are
				// dependencies in their own right), so it is not a dependency.
				if dir, err := folderShown(b.ctx, b.env, d.ID); err != nil {
					return err
				} else if dir {
					continue
				}
			}
		case engine.NodeSymbol:
			d.Kind = freshness.DepSymbol
			d.Label = symbolLabel(e.Dst.ID)
			if err := b.symbolDep(&d, end, nil); err != nil {
				return err
			}
		case engine.NodeConfigKey:
			// No value at the baseline is stored outside a lockfile: only a verification can say it changed.
			unvalued++
			continue
		default:
			continue
		}
		deps.put(&d, false)
	}
	if unvalued > 0 {
		in.NotConsidered = append(in.NotConsidered, fmt.Sprintf("%d config keys with no value recorded at the baseline", unvalued))
	}
	return nil
}

// fileDep fills a file dependency's drift; a file the snapshot no longer has is missing.
func (b *freshnessBuild) fileDep(d *freshness.Dependency, end int) error {
	p, err := core.ParseRepoPath(d.ID)
	if err != nil {
		d.Missing = true
		return nil
	}
	_, ok, err := b.tipFile(p)
	if err != nil {
		return err
	}
	if !ok {
		d.Missing = true
		return nil
	}
	fc, _, _, err := b.fileChange(p, end)
	d.File = fc
	return err
}

// symbolDep fills a symbol dependency's drift (§10.6): from the code symbols at the baseline and the tip; when the
// baseline blob's symbols were never extracted it falls back to the file's drift. want, when set, holds the
// lockfile's recorded hashes, which replace the baseline lookup.
func (b *freshnessBuild) symbolDep(d *freshness.Dependency, end int, want *ledgerview.VerificationDependency) error {
	path, qname, hashPrefix := splitSymbolKey(d.ID)
	p, err := core.ParseRepoPath(path)
	if err != nil {
		d.Missing = true
		return nil
	}
	f, ok, err := b.tipFile(p)
	if err != nil {
		return err
	}
	if !ok {
		d.Missing = true
		return nil
	}
	tipSyms, _, err := b.contentSymbols(f.Content)
	if err != nil {
		return err
	}
	tip, found := findSymbol(tipSyms, qname, hashPrefix)
	if !found {
		d.Missing = true
		return nil
	}
	if want != nil {
		d.Symbol = compareSymbol(want.SymbolSignatureHash, want.SymbolBodyHash, &tip)
		return nil
	}
	fc, oldest, changed, err := b.fileChange(p, end)
	if err != nil || !changed {
		return err
	}
	if oldest.oldBlob.IsZero() {
		d.Symbol = freshness.SymbolSignature // the file did not exist at b
		return nil
	}
	baseSyms, extracted, err := b.contentSymbols(oldest.oldBlob)
	if err != nil {
		return err
	}
	if !extracted {
		d.Symbol, d.File = freshness.SymbolUnextracted, fc
		return nil
	}
	base, found := findSymbol(baseSyms, qname, hashPrefix)
	if !found {
		d.Symbol = freshness.SymbolSignature
		return nil
	}
	d.Symbol = compareSymbol(base.SignatureHash, base.BodyHash, &tip)
	return nil
}

func compareSymbol(sig, body string, tip *store.SymbolRecord) freshness.SymbolChange {
	switch {
	case sig != tip.SignatureHash:
		return freshness.SymbolSignature
	case body != tip.BodyHash:
		return freshness.SymbolBody
	default:
		return freshness.SymbolSame
	}
}

// splitSymbolKey splits "<path>::<qualified_name>[#<hash prefix>]" (source/contract.SymbolKey).
func splitSymbolKey(key string) (path, qname, hashPrefix string) {
	path, rest, _ := strings.Cut(key, "::")
	qname, hashPrefix, _ = strings.Cut(rest, "#")
	return path, qname, hashPrefix
}

func symbolLabel(key string) string {
	_, qname, _ := splitSymbolKey(key)
	if qname == "" {
		return key
	}
	return qname + "()"
}

func findSymbol(syms []store.SymbolRecord, qname, hashPrefix string) (store.SymbolRecord, bool) {
	for i := range syms {
		if syms[i].QualifiedName == qname && strings.HasPrefix(syms[i].SignatureHash, hashPrefix) {
			return syms[i], true
		}
	}
	return store.SymbolRecord{}, false
}

// lockfileDeps adds the baseline verification's lockfile entries at weight 1.0, compared with the tip by their
// recorded hashes and values (§10.6). Kinds freshness does not score are listed under not_considered.
func (b *freshnessBuild) lockfileDeps(v *ledgerview.Verification, end int, deps *depSet, in *freshness.Input) error {
	other := map[string]int{}
	for i := range b.rows.VerificationDependencies {
		e := &b.rows.VerificationDependencies[i]
		if e.VerificationID != v.ID {
			continue
		}
		tier, err := engine.ParseTier(e.Tier)
		if err != nil {
			tier = engine.Direct
		}
		d := freshness.Dependency{Lockfile: true, Tier: tier, Ref: &engine.Evidence{
			Kind: engine.EvidenceVerification, Path: in.Path, CommitOID: v.VerifiedCommitOID,
			Detail: jsontext.Value(`{"verification":` + jsonString(v.ID) + `,"ordinal":` + strconv.Itoa(e.Ordinal) + `}`),
		}}
		switch e.DepKind {
		case "file":
			d.Kind, d.ID, d.Label = freshness.DepFile, e.Path, e.Path
			if err := b.lockedFile(&d, e, end); err != nil {
				return err
			}
		case "symbol":
			d.Kind, d.ID, d.Label = freshness.DepSymbol, e.SymbolKey, symbolLabel(e.SymbolKey)
			if err := b.symbolDep(&d, end, e); err != nil {
				return err
			}
		case "fact", "config_key":
			d.Kind, d.ID, d.Label = freshness.DepFact, e.FactKey, e.FactKey
			if e.DepKind == "config_key" {
				d.Kind = freshness.DepConfigKey
			}
			val, ok := b.facts[e.FactKey]
			d.Missing, d.ValueChanged = !ok, ok && val != e.FactValue
		default:
			other[e.DepKind]++
			continue
		}
		deps.put(&d, true)
	}
	for _, k := range slices.Sorted(maps.Keys(other)) {
		what := fmt.Sprintf("%d lockfile %s entries (validity checks them)", other[k], k)
		if other[k] == 1 {
			what = "1 lockfile " + k + " entry (validity checks it)"
		}
		in.NotConsidered = append(in.NotConsidered, what)
	}
	return nil
}

// lockedFile compares a lockfile file entry: the recorded blob equal to the tip's is no drift; otherwise the
// first-parent numstat since b, or DriftUnsized when no first-parent change explains the different blob.
func (b *freshnessBuild) lockedFile(d *freshness.Dependency, e *ledgerview.VerificationDependency, end int) error {
	p, err := core.ParseRepoPath(e.Path)
	if err != nil {
		d.Missing = true
		return nil
	}
	f, ok, err := b.tipFile(p)
	if err != nil {
		return err
	}
	if !ok {
		d.Missing = true
		return nil
	}
	if e.ContentOID == f.Content.String() {
		return nil
	}
	fc, _, changed, err := b.fileChange(p, end)
	if err != nil {
		return err
	}
	if !changed || (fc.Added+fc.Deleted == 0 && !fc.Unsized) {
		fc.Unsized, fc.PartialClone = true, b.partial
	}
	d.File = fc
	return nil
}

// linkDeps reads the document's link resolutions: missing path and symbol mentions and missing non-document link
// targets are missing dependencies; missing document targets are broken links and missing anchors broken anchors.
func (b *freshnessBuild) linkDeps(d *store.SnapshotDocumentRecord, deps *depSet, in *freshness.Input) error {
	res, err := pageAll(func(p store.Page) ([]store.LinkResolution, store.Cursor, error) {
		return b.env.Links.ResolutionsFor(b.ctx, b.env.Key, d.Content, p)
	})
	if err != nil {
		return fmt.Errorf("resolutions: %w", err)
	}
	if len(res) == 0 {
		return nil
	}
	recs, err := pageAll(func(p store.Page) ([]store.LinkRecord, store.Cursor, error) {
		return b.env.Contents.Links(b.ctx, d.Content, p)
	})
	if err != nil {
		return fmt.Errorf("links: %w", err)
	}
	byOrdinal := make(map[int]*store.LinkRecord, len(recs))
	for i := range recs {
		byOrdinal[recs[i].Key.Ordinal] = &recs[i]
	}
	for i := range res {
		r := &res[i]
		rec, ok := byOrdinal[r.Link.Ordinal]
		if !ok || rec.IsExternal || rec.Kind == refs.KindURLMention || rec.Kind == refs.KindCommandMention ||
			strings.HasPrefix(string(r.Status), "external_") {
			continue
		}
		in.Links++
		ev := linkEvidence(d, rec)
		// A path or symbol mention that resolves to nothing is a missing dependency only when history shows its target
		// was deleted or renamed away (greenfield D2): one that never existed is not built yet, which validity lists
		// under not_built. It still counts as a link, so the document keeps its band. A real link is unchanged.
		if (rec.Kind == refs.KindPathMention || rec.Kind == refs.KindSymbolMention) &&
			(string(r.Status) == statusMissingSymbol || string(r.Status) == statusMissingFile) {
			l := goneLink(rec, r)
			if l.Kind == integrity.KindPathMention {
				l.Sentence = mentionSentence(b.ctx, b.env, d, rec)
			}
			// Not gone as far as history knows, or a sentence that itself records the removal: no dependency.
			if !isGone(&l, b.history) || integrity.Narrated(&l) {
				continue
			}
		}
		switch string(r.Status) {
		case statusMissingSymbol:
			label := rec.TargetPath
			if label == "" {
				label = strings.Trim(rec.Raw, "`")
			}
			deps.put(&freshness.Dependency{
				Kind: freshness.DepSymbol, ID: "?" + label, Label: label, Tier: engine.Direct,
				Missing: true, Ref: ev,
			}, false)
		case statusMissingFile:
			target := rec.TargetPath
			if b.history.KeptOutOfGit(cmp.Or(r.TargetFile.String(), strings.TrimSuffix(target, "/"))) {
				continue // in the working copy, or covered by an ignore rule: the link works here
			}
			if rec.Kind != refs.KindPathMention && docLike(target) {
				in.BrokenLinks++
				in.BrokenRefs = append(in.BrokenRefs, *ev)
				continue
			}
			deps.put(&freshness.Dependency{
				Kind: freshness.DepFile, ID: "?" + target, Label: strings.TrimPrefix(target, "/"),
				Tier: engine.Direct, Missing: true, Ref: ev,
			}, false)
		case statusMissingAnchor:
			in.BrokenAnchors++
			in.BrokenRefs = append(in.BrokenRefs, *ev)
		}
	}
	return nil
}

func linkEvidence(d *store.SnapshotDocumentRecord, rec *store.LinkRecord) *engine.Evidence {
	kind := engine.EvidenceLink
	switch rec.Kind {
	case refs.KindPathMention:
		kind = engine.EvidencePathMention
	case refs.KindSymbolMention:
		kind = engine.EvidenceSymbolMatch
	}
	ex := rec.Raw
	if r := []rune(ex); len(r) > engine.MaxExcerpt {
		ex = string(r[:engine.MaxExcerpt])
	}
	return &engine.Evidence{
		Kind: kind, Path: d.Path.String(), ContentOID: d.Content.String(), StartLine: rec.Line,
		EndLine: rec.Line, Excerpt: ex,
	}
}

func docLike(target string) bool {
	t := strings.ToLower(target)
	if i := strings.IndexAny(t, "?#"); i >= 0 {
		t = t[:i]
	}
	for _, ext := range docLikeExtensions {
		if strings.HasSuffix(t, ext) {
			return true
		}
	}
	return false
}

// linkedDocs returns the documents linked to uid either way, with how many of their sections changed since b
// (section body hashes) and whether they are superseded (lifecycle_judged, never lifecycle_final).
func (b *freshnessBuild) linkedDocs(uid string, base freshness.Baseline, in *freshness.Input) ([]freshness.LinkedDoc, error) {
	ids := slices.Clone(b.linked[uid])
	slices.Sort(ids)
	ids = slices.Compact(ids)
	var out []freshness.LinkedDoc
	unknown := 0
	for _, id := range ids {
		other, ok := b.byUID[id]
		if !ok {
			continue
		}
		l := freshness.LinkedDoc{Path: other.Path.String(), Superseded: b.judgedOf(id) == "superseded"}
		if !l.Superseded && base.HasTime {
			changed, total, known, err := b.sectionsChanged(other, base.AtMs)
			if err != nil {
				return nil, err
			}
			if !known {
				unknown++
			}
			l.SectionsChanged, l.SectionsTotal = changed, total
		}
		out = append(out, l)
	}
	if unknown > 0 {
		in.NotConsidered = append(in.NotConsidered, fmt.Sprintf("%d linked documents with no sections stored at the baseline", unknown))
	}
	return out, nil
}

// sectionsChanged compares the sections of a linked document at time atMs with its current ones by section path
// and body hash. known is false when its content at b was never extracted; a document created after b counts as
// unchanged (it is new, not modified).
func (b *freshnessBuild) sectionsChanged(d *store.SnapshotDocumentRecord, atMs int64) (changed, total int, known bool, err error) {
	revs, err := b.docRevisions(d.Doc)
	if err != nil {
		return 0, 0, false, err
	}
	var then core.ContentOID
	for i := range revs {
		if revs[i].CommitTime.UnixMilli() <= atMs {
			then = revs[i].Content
			break
		}
	}
	if then.IsZero() || then == d.Content {
		return 0, 0, true, nil
	}
	old, err := b.contentSections(then)
	if err != nil || len(old) == 0 {
		return 0, 0, false, err
	}
	cur, err := b.contentSections(d.Content)
	if err != nil {
		return 0, 0, false, err
	}
	a, c := sectionHashes(old), sectionHashes(cur)
	for k, h := range c {
		total++
		if a[k] != h {
			changed++
		}
	}
	for k := range a {
		if _, ok := c[k]; !ok {
			total++
			changed++
		}
	}
	return changed, total, true, nil
}

func (b *freshnessBuild) contentSections(oid core.ContentOID) ([]store.SectionRecord, error) {
	if s, ok := b.sections[oid]; ok {
		return s, nil
	}
	s, err := pageAll(func(p store.Page) ([]store.SectionRecord, store.Cursor, error) {
		return b.env.Contents.Sections(b.ctx, oid, p)
	})
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return nil, fmt.Errorf("sections of %s: %w", oid, err)
	}
	b.sections[oid] = s
	return s, nil
}

// sectionHashes keys a content's sections by section path (a repeated path gets its occurrence number); the
// whole-document section 0 counts only when there is no other.
func sectionHashes(secs []store.SectionRecord) map[string]string {
	out := map[string]string{}
	seen := map[string]int{}
	for i := range secs {
		s := &secs[i]
		if s.Ordinal == 0 && len(secs) > 1 {
			continue
		}
		k := s.Path
		seen[k]++
		if n := seen[k]; n > 1 {
			k += fmt.Sprintf("\x00%d", n)
		}
		out[k] = s.BodySHA256
	}
	return out
}

func jsonString(s string) string {
	b, err := json.Marshal(s)
	if err != nil {
		return `""`
	}
	return string(b)
}
