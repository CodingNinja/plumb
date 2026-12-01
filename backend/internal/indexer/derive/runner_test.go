package derive_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/indexer/derive/derivetest"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
)

// fake is an engine whose Spec and Run the test chooses; it appends its name to *log when it runs.
type fake struct {
	spec engine.Spec
	log  *[]string
	run  func(ctx context.Context, env *derive.Env) error
}

func (f *fake) Spec() engine.Spec { return f.spec }

func (f *fake) Run(ctx context.Context, env *derive.Env) error {
	if f.log != nil {
		*f.log = append(*f.log, f.spec.Name)
	}
	if f.run == nil {
		return nil
	}
	return f.run(ctx, env)
}

func cols(names ...string) []engine.Column {
	out := make([]engine.Column, len(names))
	for i, n := range names {
		out[i] = engine.Column(n)
	}
	return out
}

func spec(name string, layer engine.Layer, reads, writes []engine.Column, rules ...engine.RuleID) engine.Spec {
	return engine.Spec{Name: name, Pack: engine.PackCore, Version: 1, Layer: layer, Reads: reads, Writes: writes, Rules: rules}
}

// stepClock advances one millisecond on every reading, so each engine's duration is exactly 1 ms.
type stepClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *stepClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(time.Millisecond)
	return c.now
}

func newRunner(t *testing.T, check bool, engines ...derive.Engine) *derive.Runner {
	t.Helper()
	r, err := derive.New(derive.Deps{Catalogue: engines, Clock: &stepClock{now: storetest.Epoch}, CheckEvidence: check})
	storetest.NoErr(t, err, "derive.New")
	return r
}

func input(h *derivetest.Harness, mode derive.Mode, layers derive.Layers, asOf time.Time) *derive.Input {
	return &derive.Input{Env: *h.Env(engine.L1), Mode: mode, Layers: layers, AsOf: asOf.UnixMilli(), Ledger: h.Ledger}
}

func names(rep derive.Report) []string {
	out := make([]string, len(rep.Engines))
	for i, e := range rep.Engines {
		out[i] = e.Name
	}
	return out
}

func TestRunnerRunsTheDAGOrderWhateverTheRegistrationOrder(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	h.Seed(derivetest.DocSpec{Path: "a.md"})
	var log []string
	engines := []derive.Engine{
		&fake{spec: spec("zeta", engine.L1, cols("documents.id"), cols("snapshot_documents.intent")), log: &log},
		&fake{spec: spec("alpha", engine.L1, cols("snapshot_documents.intent"), cols("snapshot_documents.stance")), log: &log},
		&fake{spec: spec("mid", engine.L1, cols("snapshot_documents.path"), cols("snapshot_documents.lifecycle_base")), log: &log},
		&fake{spec: spec("beta", engine.L2, cols("snapshot_documents.stance"), cols("doc_scores.validity")), log: &log},
		&fake{spec: spec("aaa", engine.L2, cols("doc_scores.validity"), cols("doc_scores.authority")), log: &log},
	}
	want := []string{"mid", "zeta", "alpha", "beta", "aaa"}
	for i := range engines {
		perm := append(slices.Clone(engines[i:]), engines[:i]...)
		for _, order := range [][]derive.Engine{perm, reversed(perm)} {
			log = nil
			r := newRunner(t, true, order...)
			rep, err := r.Run(t.Context(), input(h, derive.Full, derive.Both, h.AsOf))
			storetest.NoErr(t, err, "Run")
			if !slices.Equal(log, want) || !slices.Equal(names(rep), want) {
				t.Fatalf("registration %v: ran %v, reported %v, want %v", specNames(order), log, names(rep), want)
			}
		}
	}
}

func reversed(es []derive.Engine) []derive.Engine {
	out := slices.Clone(es)
	slices.Reverse(out)
	return out
}

func specNames(es []derive.Engine) []string {
	out := make([]string, len(es))
	for i, e := range es {
		out[i] = e.Spec().Name
	}
	return out
}

func TestRunnerRefusesAnInvalidCatalogueAtNewAndOnEveryRun(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	cases := []struct {
		name    string
		engines []derive.Engine
		want    error
		names   []string
	}{
		{"cycle", []derive.Engine{
			&fake{spec: spec("cyc_one", engine.L1, cols("fake_l1.b"), cols("fake_l1.a"))},
			&fake{spec: spec("cyc_two", engine.L1, cols("fake_l1.a"), cols("fake_l1.b"))},
		}, engine.ErrCycle, []string{"cyc_one", "cyc_two"}},
		{"two writers", []derive.Engine{
			&fake{spec: spec("writer_one", engine.L1, cols("documents.id"), cols("fake_l1.x"))},
			&fake{spec: spec("writer_two", engine.L1, cols("documents.id"), cols("fake_l1.x"))},
		}, engine.ErrTwoWriters, []string{"writer_one", "writer_two"}},
		{"freshness reads lifecycle_final (invariant #15)", []derive.Engine{
			&fake{spec: spec("freshness", engine.L2, cols("snapshot_documents.lifecycle_final"), cols("doc_scores.freshness"))},
			&fake{spec: spec("lifecycle_final", engine.L2, cols("doc_scores.freshness"), cols("snapshot_documents.lifecycle_final"))},
		}, engine.ErrCycle, []string{"freshness", "lifecycle_final"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var ran []string
			for _, e := range c.engines {
				e.(*fake).log = &ran
			}
			r, err := derive.New(derive.Deps{Catalogue: c.engines, Clock: &stepClock{}})
			if !errors.Is(err, c.want) {
				t.Fatalf("New error = %v, want %v", err, c.want)
			}
			for _, n := range c.names {
				if !strings.Contains(err.Error(), n) {
					t.Errorf("New error %q does not name %s", err, n)
				}
			}
			for range 2 {
				if _, runErr := r.Run(t.Context(), input(h, derive.Full, derive.Both, h.AsOf)); !errors.Is(runErr, c.want) {
					t.Fatalf("Run error = %v, want the New error", runErr)
				}
			}
			if len(ran) != 0 || r.Specs() != nil {
				t.Errorf("a refused catalogue ran %v and has specs %v", ran, r.Specs())
			}
		})
	}
}

func TestL1EnginesNeverSeeAsOfOrTheLedger(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	docs := h.Seed(derivetest.DocSpec{Path: "a.md"}, derivetest.DocSpec{Path: "b.md"})
	var l1Env, l2Env derive.Env
	r := newRunner(t, true,
		&fake{
			spec: spec("l1", engine.L1, cols("documents.id"), cols("snapshot_documents.intent")),
			run:  func(_ context.Context, env *derive.Env) error { l1Env = *env; return nil },
		},
		&fake{
			spec: spec("l2", engine.L2, cols("snapshot_documents.intent"), cols("doc_scores.validity")),
			run:  func(_ context.Context, env *derive.Env) error { l2Env = *env; return nil },
		},
	)
	asOf := h.AsOf.Add(48 * time.Hour)
	in := input(h, derive.Dirty, derive.Both, asOf)
	in.Batch = derive.NewDirtySet([]core.DocUID{docs[0].UID}, nil)
	_, err := r.Run(t.Context(), in)
	storetest.NoErr(t, err, "Run")
	if l1Env.L2 != nil {
		t.Errorf("the L1 engine got an L2 env %+v", l1Env.L2)
	}
	if l1Env.Dirty == nil || l1Env.Dirty.HasDoc(docs[1].UID) {
		t.Errorf("the L1 engine's dirty set = %v, want just a.md", l1Env.Dirty.Docs())
	}
	switch {
	case l2Env.L2 == nil:
		t.Fatal("the L2 engine got no L2 env")
	case l2Env.L2.Context.AsOf != asOf.UnixMilli() || l2Env.L2.Context.LedgerHash != h.Ledger.Hash() || l2Env.L2.Ledger != h.Ledger:
		t.Errorf("L2 context = %+v, want as_of %d and the ledger %s", l2Env.L2.Context, asOf.UnixMilli(), h.Ledger.Hash())
	case l2Env.Dirty != nil:
		t.Errorf("the L2 pass is incremental (%v); it must run over the whole snapshot", l2Env.Dirty.Docs())
	}
	meta, err := h.Scores.RunMeta(t.Context(), h.Key)
	storetest.NoErr(t, err, "RunMeta")
	if !meta.AsOf.Equal(asOf) || meta.LedgerHash != h.Ledger.Hash() {
		t.Errorf("meta = %+v, want BeginL2 with as_of %v and ledger %s", meta, asOf, h.Ledger.Hash())
	}
}

// classify is the L1 fake "intent": it classifies the dirty docs with intent.
func classify(intent string, log *[]string) *fake {
	return &fake{
		spec: spec("intent", engine.L1, cols("snapshot_documents.path"), cols("snapshot_documents.intent")), log: log,
		run: func(ctx context.Context, env *derive.Env) error {
			snap, _, err := env.Documents.SnapshotDocuments(ctx, env.Key, store.Page{Limit: store.MaxLimit})
			if err != nil {
				return err
			}
			var out []store.DocClassification
			for i := range snap {
				if env.Dirty.HasDoc(snap[i].Doc) {
					out = append(out, store.DocClassification{Doc: snap[i].Doc, Intent: intent, IntentConfidence: 1, IntentBasis: "path"})
				}
			}
			return env.Scores.Update(ctx, func(tx store.ScoreTx) error {
				return tx.SetL1Classification(env.Key, slices.Values(out))
			})
		},
	}
}

func intents(t *testing.T, h *derivetest.Harness) map[core.DocUID]string {
	t.Helper()
	got, _, err := h.Scores.Classifications(t.Context(), h.Key, store.Page{Limit: store.MaxLimit})
	storetest.NoErr(t, err, "Classifications")
	out := map[core.DocUID]string{}
	for _, c := range got {
		out[c.Doc] = c.Intent
	}
	return out
}

func TestDirtyRunTouchesOnlyTheBatchAndItsOneHopNeighbours(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	d := h.Seed(
		derivetest.DocSpec{Path: "a.md", Links: []derivetest.LinkSpec{{Target: "b.md"}, {Target: "src/main.go"}}},
		derivetest.DocSpec{Path: "b.md", Links: []derivetest.LinkSpec{{Target: "e.md"}}},
		derivetest.DocSpec{Path: "c.md", Links: []derivetest.LinkSpec{{Target: "a.md"}}},
		derivetest.DocSpec{Path: "d.md"},
		derivetest.DocSpec{Path: "e.md"},
		derivetest.DocSpec{Path: "f.md"},
		derivetest.DocSpec{Path: "g.md"},
		derivetest.DocSpec{Path: "h.md"},
	)
	a, b, c, dd, e, f, g, hh := d[0], d[1], d[2], d[3], d[4], d[5], d[6], d[7]
	main := mustPath(t, "src/main.go")
	ok := func(ord int, doc *derivetest.SeededDoc) store.LinkResolution {
		return store.LinkResolution{Link: store.LinkKey{Ordinal: ord}, Status: store.LinkOK, TargetDoc: doc.UID, TargetFile: doc.Path}
	}
	h.SeedResolutions(a.Content, ok(0, &b), store.LinkResolution{Link: store.LinkKey{Ordinal: 1}, Status: store.LinkOK, TargetFile: main})
	h.SeedResolutions(b.Content, ok(0, &e)) // e is two hops from a
	h.SeedResolutions(c.Content, ok(0, &a)) // c links in to a
	// d reaches a only through a stored edge of an earlier run.
	docNode := func(s *derivetest.SeededDoc) engine.Node {
		return engine.Node{Kind: engine.NodeDoc, ID: s.UID.String()}
	}
	// a -> g is an outbound edge of the seed whose link the batch removed (no resolution from a names g), and
	// a -> file h.md is an edge whose end is a file node: the file and the doc at it are added.
	edge := func(src, dst engine.Node) store.EdgeRecord {
		return store.EdgeRecord{
			Rule: "links@1", Layer: engine.L1,
			Edge: engine.Edge{Src: src, Type: engine.EdgeReferences, Dst: dst, Tier: engine.Direct, Confidence: 1},
		}
	}
	storetest.NoErr(t, h.Graph.Update(t.Context(), func(tx store.GraphTx) error {
		return tx.ReplaceRuleRows(h.Key, "links@1", engine.L1, slices.Values([]store.EdgeRecord{
			edge(docNode(&dd), docNode(&a)),
			edge(docNode(&a), docNode(&g)),
			edge(docNode(&a), engine.Node{Kind: engine.NodeFile, ID: hh.Path.String()}),
		}))
	}), "seed edge")

	full := newRunner(t, true, classify("plan", nil))
	_, err := full.Run(t.Context(), input(h, derive.Full, derive.OnlyL1, h.AsOf))
	storetest.NoErr(t, err, "full Run")

	dirty := newRunner(t, true, classify("reference", nil))
	in := input(h, derive.Dirty, derive.OnlyL1, h.AsOf)
	in.Batch = derive.NewDirtySet([]core.DocUID{a.UID}, nil)
	rep, err := dirty.Run(t.Context(), in)
	storetest.NoErr(t, err, "dirty Run")

	wantDocs := []core.DocUID{a.UID, b.UID, c.UID, dd.UID, g.UID, hh.UID}
	slices.SortFunc(wantDocs, core.DocUID.Compare)
	wantFiles := []core.RepoPath{a.Path, b.Path, c.Path, dd.Path, g.Path, hh.Path, main}
	slices.SortFunc(wantFiles, core.RepoPath.Compare)
	if !slices.Equal(rep.Dirty.Docs(), wantDocs) || !slices.Equal(rep.Dirty.Files(), wantFiles) {
		t.Errorf("dirty set = %v %v, want %v %v", rep.Dirty.Docs(), rep.Dirty.Files(), wantDocs, wantFiles)
	}
	got := intents(t, h)
	for _, s := range []derivetest.SeededDoc{a, b, c, dd, g, hh} {
		if got[s.UID] != "reference" {
			t.Errorf("%s intent = %q, want it re-derived", s.Path, got[s.UID])
		}
	}
	for _, s := range []derivetest.SeededDoc{e, f} {
		if got[s.UID] != "plan" {
			t.Errorf("%s intent = %q, want it untouched", s.Path, got[s.UID])
		}
	}
	if len(rep.Engines) != 1 || rep.Engines[0].Rows != 6 || rep.Engines[0].Duration != time.Millisecond {
		t.Errorf("report = %+v, want intent with 6 rows in 1 ms", rep.Engines)
	}

	// A batch of a file finds the doc at it.
	in.Batch = derive.NewDirtySet(nil, []core.RepoPath{f.Path})
	rep, err = dirty.Run(t.Context(), in)
	storetest.NoErr(t, err, "dirty Run by file")
	if !slices.Equal(rep.Dirty.Docs(), []core.DocUID{f.UID}) {
		t.Errorf("dirty docs of a file batch = %v, want f.md", rep.Dirty.Docs())
	}
}

func mustPath(t *testing.T, s string) core.RepoPath {
	t.Helper()
	p, err := core.ParseRepoPath(s)
	storetest.NoErr(t, err, "ParseRepoPath")
	return p
}

var brokenLink = engine.MustRuleID("integrity.broken_link@1")

// pipelineFakes is a small catalogue covering L1 scores, L1 edges, an as_of-dependent L2 score, a rule engine that
// emits candidates, an L2 engine that must not see them, and a findings engine that turns them into findings.
func pipelineFakes(t *testing.T, log *[]string) []derive.Engine {
	t.Helper()
	links := engine.MustRuleID("links@1")
	candCol := string(engine.CandidatesColumn(brokenLink))
	ruleSpec := spec("rule", engine.L2, cols("relationships.type"), cols(candCol), brokenLink)
	ruleSpec.SharedReads = []engine.RuleID{links}
	return []derive.Engine{
		classify("plan", log),
		&fake{
			spec: spec("links", engine.L1, cols("snapshot_documents.path"), cols("relationships.type"), links), log: log,
			run: func(ctx context.Context, env *derive.Env) error {
				snap, _, err := env.Documents.SnapshotDocuments(ctx, env.Key, store.Page{Limit: store.MaxLimit})
				if err != nil {
					return err
				}
				var edges []store.EdgeRecord
				for i := 1; i < len(snap); i++ {
					edges = append(edges, store.EdgeRecord{Rule: links.String(), Layer: engine.L1, Edge: engine.Edge{
						Src:  engine.Node{Kind: engine.NodeDoc, ID: snap[i-1].Doc.String()},
						Type: engine.EdgeReferences, Tier: engine.Direct, Confidence: 1,
						Dst: engine.Node{Kind: engine.NodeDoc, ID: snap[i].Doc.String()},
					}})
				}
				return env.Graph.Update(ctx, func(tx store.GraphTx) error {
					return tx.ReplaceRuleRows(env.Key, links.String(), engine.L1, slices.Values(edges))
				})
			},
		},
		&fake{
			spec: spec("freshness", engine.L2, cols("snapshot_documents.intent"), cols("doc_scores.freshness")), log: log,
			run: func(ctx context.Context, env *derive.Env) error {
				snap, _, err := env.Documents.SnapshotDocuments(ctx, env.Key, store.Page{Limit: store.MaxLimit})
				if err != nil {
					return err
				}
				age := float64(env.L2.Context.AsOf-storetest.Epoch.UnixMilli()) / float64(24*time.Hour/time.Millisecond)
				var out []store.FreshnessScore
				for i := range snap {
					out = append(out, store.FreshnessScore{Doc: snap[i].Doc, AgeDays: age, BaselineKind: store.BaselineLastChange, Band: store.BandFresh})
				}
				return env.Scores.Update(ctx, func(tx store.ScoreTx) error { return tx.SetFreshness(env.Key, slices.Values(out)) })
			},
		},
		&fake{
			spec: ruleSpec, log: log,
			run: func(ctx context.Context, env *derive.Env) error {
				snap, _, err := env.Documents.SnapshotDocuments(ctx, env.Key, store.Page{Limit: store.MaxLimit})
				if err != nil {
					return err
				}
				for i := range snap {
					if err := env.Candidates.Emit(candidate(&snap[i])); err != nil {
						return err
					}
				}
				other := candidate(&snap[0])
				other.Rule = engine.MustRuleID("integrity.broken_anchor@1")
				if env.Candidates.Emit(other) == nil {
					return errors.New("the sink accepted a candidate of a rule the engine does not own")
				}
				return nil
			},
		},
		&fake{
			spec: spec("peeker", engine.L2, cols("doc_scores.freshness"), cols("doc_scores.validity")), log: log,
			run: func(context.Context, *derive.Env) error { return nil },
		},
		&fake{
			spec: spec("findings", engine.L2, cols(candCol, "doc_scores.freshness"), cols("findings.fingerprint")), log: log,
			run: func(ctx context.Context, env *derive.Env) error {
				var recs []store.FindingRecord
				cands := env.Candidates.All()
				for i := range cands {
					c := &cands[i]
					recs = append(recs, store.FindingRecord{
						Fingerprint: engine.Fingerprint(c.Rule, c.SubjectKey, c.EvidenceKey), Rule: c.Rule,
						DefaultState: "confirmed", Category: engine.CategoryIntegrity, Severity: c.Severity,
						Subject: c.Subject, Title: c.Title, Basis: c.Basis, Evidence: c.Evidence,
						DetectedAt: time.UnixMilli(env.L2.Context.AsOf).UTC(),
					})
				}
				if len(recs) == 0 {
					return errors.New("the findings engine saw no candidates")
				}
				return env.Findings.Update(ctx, func(tx store.FindingTx) error {
					return tx.ReplaceFindings(env.Key, slices.Values(recs))
				})
			},
		},
	}
}

func candidate(d *store.SnapshotDocumentRecord) engine.Candidate {
	return engine.Candidate{
		Rule: brokenLink, Subject: engine.Subject{Kind: engine.NodeDoc, ID: d.Doc.String(), Path: d.Path.String(), Line: 1},
		SubjectKey: d.Doc.String(), EvidenceKey: "missing.md", Severity: engine.Medium, Basis: engine.Observed,
		Title:    "Broken link in " + d.Path.String(),
		Evidence: []engine.Evidence{{Kind: engine.EvidenceLink, Path: d.Path.String(), StartLine: 1, EndLine: 1}},
	}
}

// l1State is the L1 rows the fakes write; findingsSummary is what L2 determinism compares (PO 2026-11-26: ids,
// states, severities, evidence).
func l1State(t *testing.T, h *derivetest.Harness) string {
	t.Helper()
	cls, _, err := h.Scores.Classifications(t.Context(), h.Key, store.Page{Limit: store.MaxLimit})
	storetest.NoErr(t, err, "Classifications")
	edges, _, err := h.Graph.Edges(t.Context(), h.Key, store.EdgeFilter{Layers: []engine.Layer{engine.L1}}, store.Page{Limit: store.MaxLimit})
	storetest.NoErr(t, err, "Edges")
	return fmt.Sprintf("%+v\n%+v", cls, edges)
}

func findingsSummary(t *testing.T, h *derivetest.Harness) string {
	t.Helper()
	fs, _, err := h.Findings.Findings(t.Context(), h.Key, store.FindingFilter{}, store.Page{Limit: store.MaxLimit})
	storetest.NoErr(t, err, "Findings")
	var b strings.Builder
	for i := range fs {
		fmt.Fprintf(&b, "%s %s %s %s %+v\n", fs[i].Fingerprint, fs[i].Rule, fs[i].DefaultState, fs[i].Severity, fs[i].Evidence)
	}
	return b.String()
}

func ages(t *testing.T, h *derivetest.Harness) []float64 {
	t.Helper()
	rows, _, err := h.Scores.DocScores(t.Context(), h.Key, store.Page{Limit: store.MaxLimit})
	storetest.NoErr(t, err, "DocScores")
	out := make([]float64, len(rows))
	for i := range rows {
		out[i] = rows[i].AgeDays
	}
	return out
}

func TestSameInputsGiveTheSameStoreAndAsOfMovesOnlyL2(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	h.Seed(derivetest.DocSpec{Path: "a.md"}, derivetest.DocSpec{Path: "b.md"}, derivetest.DocSpec{Path: "c.md"})
	var log []string
	r := newRunner(t, true, pipelineFakes(t, &log)...)
	day := 24 * time.Hour

	run := func(asOf time.Time) derive.Report {
		t.Helper()
		rep, err := r.Run(t.Context(), input(h, derive.Full, derive.Both, asOf))
		storetest.NoErr(t, err, "Run")
		return rep
	}
	rep := run(h.AsOf.Add(day))
	l1, findings, age := l1State(t, h), findingsSummary(t, h), ages(t, h)
	if findings == "" || len(age) != 3 || age[0] != 1 {
		t.Fatalf("first run: findings %q, ages %v", findings, age)
	}
	want := []string{"intent", "links", "freshness", "peeker", "rule", "findings"}
	if !slices.Equal(names(rep), want) {
		t.Fatalf("ran %v, want %v", names(rep), want)
	}
	for i := range rep.Engines {
		e := &rep.Engines[i]
		wantRows := map[string]int{"intent": 3, "links": 2, "freshness": 3, "rule": 3, "peeker": 0, "findings": 3}[e.Name]
		if e.Rows != wantRows || e.Duration != time.Millisecond {
			t.Errorf("report %s = %d rows in %v, want %d in 1ms", e.Name, e.Rows, e.Duration, wantRows)
		}
	}

	run(h.AsOf.Add(day))
	if got := l1State(t, h); got != l1 {
		t.Errorf("same inputs, L1 differs:\n%s\nwant\n%s", got, l1)
	}
	if got := findingsSummary(t, h); got != findings {
		t.Errorf("same inputs, findings differ:\n%s\nwant\n%s", got, findings)
	}

	run(h.AsOf.Add(3 * day))
	if got := l1State(t, h); got != l1 {
		t.Errorf("a later as_of changed L1:\n%s\nwant\n%s", got, l1)
	}
	if got := ages(t, h); got[0] != 3 {
		t.Errorf("a later as_of left L2 ages at %v", got)
	}
}

func TestCandidatesAreSeenOnlyByEnginesThatReadThem(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	h.Seed(derivetest.DocSpec{Path: "a.md"})
	engines := pipelineFakes(t, nil)
	var peeked []engine.Candidate
	for _, e := range engines {
		if f := e.(*fake); f.spec.Name == "peeker" {
			f.run = func(_ context.Context, env *derive.Env) error { peeked = env.Candidates.All(); return nil }
		}
	}
	r := newRunner(t, true, engines...)
	_, err := r.Run(t.Context(), input(h, derive.Full, derive.Both, h.AsOf))
	storetest.NoErr(t, err, "Run")
	if len(peeked) != 0 {
		t.Errorf("an engine that does not read candidates saw %d", len(peeked))
	}
	if findingsSummary(t, h) == "" {
		t.Error("the findings engine wrote no findings")
	}
}

func TestCancellationStopsBetweenEnginesAndARerunCompletes(t *testing.T) {
	ref := derivetest.New(t, derivetest.Options{})
	ref.Seed(derivetest.DocSpec{Path: "a.md"}, derivetest.DocSpec{Path: "b.md"})
	_, err := newRunner(t, true, pipelineFakes(t, nil)...).Run(t.Context(), input(ref, derive.Full, derive.Both, ref.AsOf))
	storetest.NoErr(t, err, "reference Run")

	h := derivetest.New(t, derivetest.Options{})
	h.Seed(derivetest.DocSpec{Path: "a.md"}, derivetest.DocSpec{Path: "b.md"})
	var log []string
	engines := pipelineFakes(t, &log)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	for _, e := range engines {
		if f := e.(*fake); f.spec.Name == "freshness" {
			inner := f.run
			f.run = func(c context.Context, env *derive.Env) error {
				if err := inner(c, env); err != nil {
					return err
				}
				cancel()
				return nil
			}
		}
	}
	r := newRunner(t, true, engines...)
	rep, err := r.Run(ctx, input(h, derive.Full, derive.Both, h.AsOf))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Run after cancel = %v, want context.Canceled", err)
	}
	if want := []string{"intent", "links", "freshness"}; !slices.Equal(log, want) || !slices.Equal(names(rep), want) {
		t.Fatalf("ran %v, reported %v, want %v", log, names(rep), want)
	}
	if findingsSummary(t, h) != "" {
		t.Error("a cancelled run wrote findings after the cancel")
	}

	_, err = r.Run(t.Context(), input(h, derive.Full, derive.Both, h.AsOf))
	storetest.NoErr(t, err, "re-run")
	// Doc uids depend on the seeded commits and paths only, so the two harnesses' rows compare equal.
	if l1State(t, h) != l1State(t, ref) || findingsSummary(t, h) != findingsSummary(t, ref) {
		t.Errorf("the re-run differs from an uninterrupted run:\n%s\n%s\nwant\n%s\n%s",
			l1State(t, h), findingsSummary(t, h), l1State(t, ref), findingsSummary(t, ref))
	}
}

// fakeFindings names the harness's store so that embedding it does not hide its Findings method.
type fakeFindings = derivetest.Findings

// rawFindings is the harness's finding store with a raw path that writes a finding without evidence, past the
// store's own refusal, as a buggy backend could.
type rawFindings struct {
	*fakeFindings
	mu  sync.Mutex
	raw int
}

func (f *rawFindings) writeRaw() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.raw++
}

func (f *rawFindings) WithoutEvidence(ctx context.Context, key store.SnapshotKey) (int, error) {
	n, err := f.fakeFindings.WithoutEvidence(ctx, key)
	f.mu.Lock()
	defer f.mu.Unlock()
	return n + f.raw, err
}

func TestTheEvidenceHookCatchesAFindingWithoutEvidence(t *testing.T) {
	for _, check := range []bool{true, false} {
		t.Run(fmt.Sprintf("CheckEvidence=%v", check), func(t *testing.T) {
			h := derivetest.New(t, derivetest.Options{})
			h.Seed(derivetest.DocSpec{Path: "a.md"})
			raw := &rawFindings{fakeFindings: h.Findings}
			var log []string
			r := newRunner(t, check,
				classify("plan", &log),
				&fake{
					spec: spec("sneaky", engine.L2, cols("snapshot_documents.intent"), cols("findings.fingerprint")), log: &log,
					run: func(context.Context, *derive.Env) error { raw.writeRaw(); return nil },
				},
				&fake{spec: spec("later", engine.L2, cols("findings.fingerprint"), cols("doc_scores.validity")), log: &log},
			)
			in := input(h, derive.Full, derive.Both, h.AsOf)
			in.Env.Findings = raw
			_, err := r.Run(t.Context(), in)
			if !check {
				storetest.NoErr(t, err, "Run without the hook")
				return
			}
			if !errors.Is(err, derive.ErrEvidence) || !strings.Contains(err.Error(), "sneaky") {
				t.Fatalf("Run = %v, want ErrEvidence naming sneaky", err)
			}
			if slices.Contains(log, "later") {
				t.Error("the run went on after the evidence check failed")
			}
		})
	}
}

func TestRunRefusesAMalformedInput(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	r := newRunner(t, true, classify("plan", nil))
	cases := map[string]func(in *derive.Input){
		"no layers":           func(in *derive.Input) { in.Layers = 0 },
		"unknown mode":        func(in *derive.Input) { in.Mode = 0 },
		"dirty without batch": func(in *derive.Input) { in.Mode = derive.Dirty },
		"L2 without a ledger": func(in *derive.Input) { in.Ledger = nil },
		"L2 without as_of":    func(in *derive.Input) { in.AsOf = 0 },
		"L2 negative as_of":   func(in *derive.Input) { in.AsOf = -1 },
	}
	for name, mutate := range cases {
		in := input(h, derive.Full, derive.Both, h.AsOf)
		mutate(in)
		if _, err := r.Run(t.Context(), in); !errors.Is(err, derive.ErrInput) {
			t.Errorf("%s: Run = %v, want ErrInput", name, err)
		}
	}
	if _, err := derive.New(derive.Deps{}); err == nil {
		t.Error("New without a clock succeeded")
	}
}

// With Isolate a failing engine is reported, the engines that read what it writes are skipped (in the same run and,
// through Input.NotComputed, in a later one), and the engines that do not are run.
func TestIsolatedRunnerPublishesTheRestAroundAFailedEngine(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	h.Seed(derivetest.DocSpec{Path: "a.md"})
	boom := errors.New("boom")
	var log []string
	engines := []derive.Engine{
		&fake{spec: spec("bad", engine.L1, cols("snapshot_documents.path"), cols("snapshot_documents.intent")), log: &log,
			run: func(context.Context, *derive.Env) error { return boom }},
		&fake{spec: spec("after_bad", engine.L1, cols("snapshot_documents.intent"), cols("snapshot_documents.stance")), log: &log},
		&fake{spec: spec("other", engine.L1, cols("snapshot_documents.path"), cols("snapshot_documents.lifecycle_base")), log: &log},
		&fake{spec: spec("l2_after", engine.L2, cols("snapshot_documents.stance"), cols("doc_scores.validity")), log: &log},
		&fake{spec: spec("l2_free", engine.L2, cols("snapshot_documents.lifecycle_base"), cols("doc_scores.authority")), log: &log},
	}
	r, err := derive.New(derive.Deps{Catalogue: engines, Clock: &stepClock{now: storetest.Epoch}, Isolate: true})
	storetest.NoErr(t, err, "derive.New")
	rep, err := r.Run(t.Context(), input(h, derive.Full, derive.Both, h.AsOf))
	storetest.NoErr(t, err, "Run")
	if len(rep.Failed) != 1 || rep.Failed[0].Name != "bad" || !errors.Is(rep.Failed[0].Err, boom) {
		t.Fatalf("Failed = %+v", rep.Failed)
	}
	if got := slices.Sorted(slices.Values(rep.Skipped)); !slices.Equal(got, []string{"after_bad", "l2_after"}) {
		t.Fatalf("Skipped = %v", got)
	}
	if got := names(rep); !slices.Equal(got, []string{"other", "l2_free"}) {
		t.Fatalf("ran %v, want only the engines that do not read the failed engine's output", got)
	}
	// A later L2 run of the same publish skips what reads the lost columns.
	log = nil
	in := input(h, derive.Full, derive.OnlyL2, h.AsOf)
	in.NotComputed = rep.NotComputed
	rep2, err := r.Run(t.Context(), in)
	storetest.NoErr(t, err, "Run L2")
	if got := names(rep2); !slices.Equal(got, []string{"l2_free"}) {
		t.Fatalf("L2 run with NotComputed ran %v", got)
	}
	// Without Isolate the same engine fails the run.
	strict := newRunner(t, false, engines...)
	if _, err := strict.Run(t.Context(), input(h, derive.Full, derive.Both, h.AsOf)); !errors.Is(err, boom) {
		t.Fatalf("a strict runner returned %v, want %v", err, boom)
	}
}
