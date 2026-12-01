package derive

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/judged"
	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/engines/refs"
	"plumb.app/backend/internal/store"
)

func init() {
	Register(judgedEngine{})
	Register(lifecycleFinalEngine{})
}

// judgedEngine is the L2 lifecycle_judged engine (§8.6, engines/judged): the newest human doc override's lifecycle
// or supersession, else lifecycle_base. Humans at the Mac only (the human ledger view). The store writes the four
// lifecycle columns as one group, so this engine writes the judged value with a provisional final equal to it and
// lifecycle_final (below) overwrites the rest later in the pass.
type judgedEngine struct{}

// Spec implements Engine.
func (judgedEngine) Spec() engine.Spec {
	return engine.Spec{
		Name: "judged", Pack: engine.PackCore, Version: 1, Layer: engine.L2,
		Reads: []engine.Column{
			"snapshot_documents.doc_id", "snapshot_documents.lifecycle_base",
			"ledger.doc_overrides", "ledger.doc_aliases",
		},
		Writes: []engine.Column{"snapshot_documents.lifecycle_judged"},
	}
}

// Run implements Engine. L2 always derives the whole snapshot.
func (judgedEngine) Run(ctx context.Context, env *Env) error {
	if env.L2 == nil || env.L2.Ledger == nil {
		return fmt.Errorf("%w: judged is an L2 engine and needs the L2 context and ledger", ErrInput)
	}
	if env.Documents == nil || env.Scores == nil {
		return fmt.Errorf("%w: judged needs the Documents and Scores stores", ErrInput)
	}
	docs, err := pageAll(func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return env.Documents.SnapshotDocuments(ctx, env.Key, p)
	})
	if err != nil {
		return fmt.Errorf("judged: documents: %w", err)
	}
	overrides := humanOverrides(env.L2.Ledger.Human())
	out := make([]store.LifecycleL2, 0, len(docs))
	for i := range docs {
		d := &docs[i]
		j, overridden := judged.Judge(d.LifecycleBase, overrides[d.Doc.String()])
		basis := judged.BasisBase
		if overridden {
			basis = judged.BasisOverride
		}
		out = append(out, store.LifecycleL2{Doc: d.Doc, Judged: j, Final: store.LifecycleFinal(j), FinalBasis: basis})
	}
	if err := env.Scores.Update(ctx, func(tx store.ScoreTx) error { return tx.SetLifecycleL2(env.Key, slices.Values(out)) }); err != nil {
		return fmt.Errorf("judged: write: %w", err)
	}
	return nil
}

// humanOverrides groups the human ledger view's lifecycle overrides by canonical doc uid.
func humanOverrides(human *ledgerview.Snapshot) map[string][]judged.Override {
	rows := human.Rows()
	out := map[string][]judged.Override{}
	for i := range rows.DocOverrides {
		o := &rows.DocOverrides[i]
		if o.Lifecycle == "" && o.SupersededByDocID == "" {
			continue
		}
		uid := human.Canonical(o.DocID)
		out[uid] = append(out[uid], judged.Override{Lifecycle: o.Lifecycle, SupersededBy: o.SupersededByDocID, At: o.At})
	}
	return out
}

// lifecycleFinalEngine is the L2 lifecycle_final and is_session_artifact engine (§8.6, §10.7, engines/judged). It
// runs after freshness and validity (it reads their columns) and nothing reads its output but labels, findings and
// the clients: freshness and authority never read lifecycle_final. It passes lifecycle_judged through.
type lifecycleFinalEngine struct{}

// Spec implements Engine.
func (lifecycleFinalEngine) Spec() engine.Spec {
	return engine.Spec{
		Name: "lifecycle_final", Pack: engine.PackCore, Version: 1, Layer: engine.L2,
		Reads: []engine.Column{
			"snapshot_documents.doc_id", "snapshot_documents.path", "snapshot_documents.intent",
			"snapshot_documents.lifecycle_base", "snapshot_documents.lifecycle_judged",
			"doc_scores.freshness_band", "doc_scores.validity",
			"documents.created_time", "documents.created_by_agent", "documents.origin_commit_id",
			"revisions.doc_id", "revisions.commit_id", "revisions.burst_id",
			"commits.oid", "commits.agent_kind", "commits.committer_time",
			"doc_bursts.id",
			"relationships.src_kind", "relationships.src_id", "relationships.type", "relationships.dst_kind",
			"relationships.dst_id", "relationships.layer",
			"ledger.doc_overrides", "ledger.doc_aliases", "ledger.agent_sessions",
		},
		SharedReads: []engine.RuleID{refs.RuleLinks},
		Writes: []engine.Column{
			"snapshot_documents.lifecycle_final", "snapshot_documents.lifecycle_final_basis",
			"snapshot_documents.is_session_artifact",
		},
	}
}

// Run implements Engine.
func (lifecycleFinalEngine) Run(ctx context.Context, env *Env) error {
	if env.L2 == nil || env.L2.Ledger == nil {
		return fmt.Errorf("%w: lifecycle_final is an L2 engine and needs the L2 context and ledger", ErrInput)
	}
	if env.Documents == nil || env.Index == nil || env.Graph == nil || env.Scores == nil {
		return fmt.Errorf("%w: lifecycle_final needs the Documents, Index, Graph and Scores stores", ErrInput)
	}
	b, err := newFinalBuild(ctx, env)
	if err != nil {
		return err
	}
	out := make([]store.LifecycleL2, 0, len(b.docs))
	for i := range b.docs {
		d := &b.docs[i]
		uid := d.Doc.String()
		meta := b.meta[uid]
		in := judged.FinalInput{
			Base: d.LifecycleBase, Overrides: b.overrides[uid], AsOfMs: env.L2.Context.AsOf,
			HasInbound: b.inbound[uid], AgentCreated: meta.agent || b.windowed[uid], CreatedMs: meta.createdMs,
		}
		if sc, ok := b.scores[uid]; ok {
			in.Band, in.Validity = string(sc.Band), string(sc.Validity)
		}
		if judged.DraftCandidate(&in) {
			if in.HumanCommitSince, err = b.humanCommitSince(d.Doc); err != nil {
				return err
			}
		}
		res := judged.Resolve(&in)
		out = append(out, store.LifecycleL2{
			Doc: d.Doc, Judged: res.Judged, Final: store.LifecycleFinal(res.Final), FinalBasis: res.Basis,
			IsSessionArtifact: judged.SessionArtifact(&judged.SessionInput{
				Path: d.Path.String(), Intent: d.Intent, InSession: b.windowed[uid] || b.bursted[uid], HasInbound: b.inbound[uid],
			}),
		})
	}
	if err := env.Scores.Update(ctx, func(tx store.ScoreTx) error { return tx.SetLifecycleL2(env.Key, slices.Values(out)) }); err != nil {
		return fmt.Errorf("lifecycle_final: write: %w", err)
	}
	return nil
}

// docMeta is what the documents table says about one document's creation.
type docMeta struct {
	agent     bool
	createdMs int64 // 0 = unknown
	origin    string
}

// finalBuild is one run's view of the snapshot for lifecycle_final.
type finalBuild struct {
	ctx       context.Context // one run's build object: it never outlives Run
	env       *Env
	docs      []store.SnapshotDocumentRecord
	meta      map[string]docMeta
	scores    map[string]store.DocScoreRecord
	overrides map[string][]judged.Override
	inbound   map[string]bool
	// windowed: created inside a ledger agent-session window; bursted: a member of an L1 doc burst.
	windowed, bursted map[string]bool
	sessions          []ledgerview.AgentSession
	commitAgent       map[string]bool // commit oid -> an agent made it (by trailer or signature)
}

func newFinalBuild(ctx context.Context, env *Env) (*finalBuild, error) {
	b := &finalBuild{
		ctx: ctx, env: env, meta: map[string]docMeta{}, scores: map[string]store.DocScoreRecord{},
		inbound: map[string]bool{}, windowed: map[string]bool{}, bursted: map[string]bool{}, commitAgent: map[string]bool{},
		overrides: humanOverrides(env.L2.Ledger.Human()), sessions: env.L2.Ledger.AgentSessions(),
	}
	var err error
	if b.docs, err = pageAll(func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return env.Documents.SnapshotDocuments(ctx, env.Key, p)
	}); err != nil {
		return nil, fmt.Errorf("lifecycle_final: documents: %w", err)
	}
	recs, err := pageAll(func(p store.Page) ([]store.DocumentRecord, store.Cursor, error) {
		return env.Documents.Documents(ctx, p)
	})
	if err != nil {
		return nil, fmt.Errorf("lifecycle_final: document rows: %w", err)
	}
	for i := range recs {
		r := &recs[i]
		m := docMeta{agent: r.CreatedByAgent.Valid(), origin: r.Origin.String()}
		if !r.Created.IsZero() {
			m.createdMs = r.Created.UnixMilli()
		}
		b.meta[r.UID.String()] = m
		b.windowed[r.UID.String()] = m.createdMs != 0 && b.inWindow(m.createdMs)
	}
	bursts, err := pageAll(func(p store.Page) ([]store.BurstRecord, store.Cursor, error) { return env.Documents.Bursts(ctx, p) })
	if err != nil {
		return nil, fmt.Errorf("lifecycle_final: bursts: %w", err)
	}
	for i := range bursts {
		for _, m := range bursts[i].Members {
			b.bursted[m.Doc.String()] = true
		}
	}
	scores, err := pageAll(func(p store.Page) ([]store.DocScoreRecord, store.Cursor, error) {
		return env.Scores.DocScores(ctx, env.Key, p)
	})
	if err != nil {
		return nil, fmt.Errorf("lifecycle_final: scores: %w", err)
	}
	for i := range scores {
		b.scores[scores[i].Doc.String()] = scores[i]
	}
	edges, err := pageAll(func(p store.Page) ([]store.EdgeRecord, store.Cursor, error) {
		return env.Graph.Edges(ctx, env.Key, store.EdgeFilter{
			Types:  []engine.EdgeType{engine.EdgeReferences, engine.EdgeDocuments},
			Layers: []engine.Layer{engine.L1},
		}, p)
	})
	if err != nil {
		return nil, fmt.Errorf("lifecycle_final: edges: %w", err)
	}
	for i := range edges {
		e := &edges[i].Edge
		if e.Dst.Kind == engine.NodeDoc && (e.Src.Kind != engine.NodeDoc || e.Src.ID != e.Dst.ID) {
			b.inbound[e.Dst.ID] = true
		}
	}
	return b, nil
}

// inWindow reports whether ms lies inside a ledger agent-session window (an open session runs to the end of time).
func (b *finalBuild) inWindow(ms int64) bool {
	for i := range b.sessions {
		s := &b.sessions[i]
		end := s.EndedAt
		if end == 0 {
			end = math.MaxInt64
		}
		if ms >= s.StartedAt && ms <= end {
			return true
		}
	}
	return false
}

// humanCommitSince reports whether a commit made by a person, not an agent, changed the document after the commit
// that created it. A commit counts as an agent's when it carries agent evidence or falls in a session window.
func (b *finalBuild) humanCommitSince(doc core.DocUID) (bool, error) {
	uid := doc.String()
	revs, err := pageAll(func(p store.Page) ([]store.RevisionRecord, store.Cursor, error) {
		return b.env.Documents.Revisions(b.ctx, doc, p)
	})
	if err != nil {
		return false, fmt.Errorf("lifecycle_final: revisions of %s: %w", uid, err)
	}
	for i := range revs {
		r := &revs[i]
		if r.Commit.String() == b.meta[uid].origin || r.Change == store.RevisionDeleted {
			continue
		}
		agent, ok := b.commitAgent[r.Commit.String()]
		if !ok {
			c, err := b.env.Index.Commit(b.ctx, r.Commit)
			switch {
			case errors.Is(err, store.ErrNotFound):
				continue // a commit the index never walked: no evidence of a person
			case err != nil:
				return false, fmt.Errorf("lifecycle_final: commit %s: %w", r.Commit, err)
			}
			agent = c.Commit.AgentKind != ""
			b.commitAgent[r.Commit.String()] = agent
		}
		if !agent && !b.inWindow(r.CommitTime.UnixMilli()) {
			return true, nil
		}
	}
	return false, nil
}
