package m4env

import (
	"context"
	"slices"
	"sync"
	"time"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/store"
)

// The rules the fake catalogue owns.
var (
	FakeLinksRule  = engine.MustRuleID("links@1")
	FakeBrokenRule = engine.MustRuleID("integrity.broken_link@1")
)

// fakeEpoch is the instant the fake freshness engine counts ages from, so a later as_of gives older documents.
var fakeEpoch = time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)

// L1Run is one run of the fake L1 engine: the snapshot it derived and the dirty set it was given (nil: full).
type L1Run struct {
	Key   store.SnapshotKey
	Dirty *derive.DirtySet
}

// Fakes is a small engine catalogue over the real M4 stores for tests that run before the real engines land: an L1
// links engine (one edge from each document to the next by path), an L2 freshness engine (age in days from
// 2026-01-01 to as_of), an L2 rule engine (one broken-link candidate per document) and an L2 findings engine that
// writes the candidates as findings. It records the dirty set of every L1 run.
type Fakes struct {
	mu   sync.Mutex
	runs []L1Run
}

// NewFakes returns an empty recorder.
func NewFakes() *Fakes { return &Fakes{} }

// L1Runs returns the L1 runs so far, in run order.
func (f *Fakes) L1Runs() []L1Run {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.runs)
}

// Catalogue returns the four fake engines.
func (f *Fakes) Catalogue() []derive.Engine {
	candCol := engine.CandidatesColumn(FakeBrokenRule)
	return []derive.Engine{
		&FakeEngine{
			EngineSpec: fakeSpec("fake_links", engine.L1, cols("snapshot_documents.path"), cols("relationships.type"), FakeLinksRule),
			RunFunc:    f.links,
		},
		&FakeEngine{
			EngineSpec: fakeSpec("fake_freshness", engine.L2, cols("snapshot_documents.path"), cols("doc_scores.freshness")),
			RunFunc:    freshness,
		},
		&FakeEngine{
			EngineSpec: func() engine.Spec {
				s := fakeSpec("fake_rule", engine.L2, cols("relationships.type"), []engine.Column{candCol}, FakeBrokenRule)
				s.SharedReads = []engine.RuleID{FakeLinksRule}
				return s
			}(),
			RunFunc: rule,
		},
		&FakeEngine{
			EngineSpec: fakeSpec("fake_findings", engine.L2, []engine.Column{candCol, "doc_scores.freshness"}, cols("findings.fingerprint")),
			RunFunc:    findings,
		},
	}
}

// FakeEngine is an engine whose Spec and Run a test chooses.
type FakeEngine struct {
	EngineSpec engine.Spec
	RunFunc    func(ctx context.Context, env *derive.Env) error
}

// Spec implements derive.Engine.
func (e *FakeEngine) Spec() engine.Spec { return e.EngineSpec }

// Run implements derive.Engine.
func (e *FakeEngine) Run(ctx context.Context, env *derive.Env) error {
	if e.RunFunc == nil {
		return nil
	}
	return e.RunFunc(ctx, env)
}

func fakeSpec(name string, layer engine.Layer, reads, writes []engine.Column, rules ...engine.RuleID) engine.Spec {
	return engine.Spec{Name: name, Pack: engine.PackCore, Version: 1, Layer: layer, Reads: reads, Writes: writes, Rules: rules}
}

func cols(names ...string) []engine.Column {
	out := make([]engine.Column, len(names))
	for i, n := range names {
		out[i] = engine.Column(n)
	}
	return out
}

func snapshotDocs(ctx context.Context, env *derive.Env) ([]store.SnapshotDocumentRecord, error) {
	var out []store.SnapshotDocumentRecord
	page := store.Page{Limit: store.MaxLimit}
	for {
		rows, next, err := env.Documents.SnapshotDocuments(ctx, env.Key, page)
		if err != nil {
			return nil, err
		}
		out = append(out, rows...)
		if next == "" {
			slices.SortFunc(out, func(a, b store.SnapshotDocumentRecord) int { return a.Path.Compare(b.Path) })
			return out, nil
		}
		page.Cursor = next
	}
}

func (f *Fakes) links(ctx context.Context, env *derive.Env) error {
	f.mu.Lock()
	f.runs = append(f.runs, L1Run{Key: env.Key, Dirty: env.Dirty})
	f.mu.Unlock()
	docs, err := snapshotDocs(ctx, env)
	if err != nil {
		return err
	}
	var edges []store.EdgeRecord
	for i := 1; i < len(docs); i++ {
		edges = append(edges, store.EdgeRecord{Rule: FakeLinksRule.String(), Layer: engine.L1, Edge: engine.Edge{
			Src:  engine.Node{Kind: engine.NodeDoc, ID: docs[i-1].Doc.String()},
			Type: engine.EdgeReferences, Tier: engine.Direct, Confidence: 1,
			Dst: engine.Node{Kind: engine.NodeDoc, ID: docs[i].Doc.String()},
		}})
	}
	return env.Graph.Update(ctx, func(tx store.GraphTx) error {
		return tx.ReplaceRuleRows(env.Key, FakeLinksRule.String(), engine.L1, slices.Values(edges))
	})
}

func freshness(ctx context.Context, env *derive.Env) error {
	docs, err := snapshotDocs(ctx, env)
	if err != nil {
		return err
	}
	age := float64(env.L2.Context.AsOf-fakeEpoch.UnixMilli()) / float64(24*time.Hour/time.Millisecond)
	out := make([]store.FreshnessScore, len(docs))
	for i := range docs {
		out[i] = store.FreshnessScore{Doc: docs[i].Doc, AgeDays: age, BaselineKind: store.BaselineLastChange, Band: store.BandFresh}
	}
	return env.Scores.Update(ctx, func(tx store.ScoreTx) error { return tx.SetFreshness(env.Key, slices.Values(out)) })
}

func rule(ctx context.Context, env *derive.Env) error {
	docs, err := snapshotDocs(ctx, env)
	if err != nil {
		return err
	}
	for i := range docs {
		d := &docs[i]
		if err := env.Candidates.Emit(engine.Candidate{
			Rule: FakeBrokenRule, Subject: engine.Subject{Kind: engine.NodeDoc, ID: d.Doc.String(), Path: d.Path.String(), Line: 1},
			SubjectKey: d.Doc.String(), EvidenceKey: "missing.md", Severity: engine.Medium, Basis: engine.Observed,
			Title:    "Broken link in " + d.Path.String(),
			Evidence: []engine.Evidence{{Kind: engine.EvidenceLink, Path: d.Path.String(), StartLine: 1, EndLine: 1}},
		}); err != nil {
			return err
		}
	}
	return nil
}

func findings(ctx context.Context, env *derive.Env) error {
	cands := env.Candidates.All()
	recs := make([]store.FindingRecord, len(cands))
	for i := range cands {
		c := &cands[i]
		hash, err := engine.EvidenceHash(c.Evidence)
		if err != nil {
			return err
		}
		recs[i] = store.FindingRecord{
			EvidenceHash: hash,
			Fingerprint:  engine.Fingerprint(c.Rule, c.SubjectKey, c.EvidenceKey), Rule: c.Rule,
			DefaultState: "confirmed", Category: engine.CategoryIntegrity, Severity: c.Severity,
			Subject: c.Subject, Title: c.Title, Explanation: "{}", Basis: c.Basis, Evidence: c.Evidence,
			DetectedAt: time.UnixMilli(env.L2.Context.AsOf).UTC(),
		}
	}
	return env.Findings.Update(ctx, func(tx store.FindingTx) error {
		return tx.ReplaceFindings(env.Key, slices.Values(recs))
	})
}
