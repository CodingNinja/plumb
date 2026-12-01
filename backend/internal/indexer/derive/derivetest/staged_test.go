package derivetest_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/indexer/derive/derivetest"
	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
	"plumb.app/backend/internal/store/storetest"
)

// The staged L2 write (fp-31b, decisions/fp-31b-staged-l2-scores.md), against the in-memory score store and the
// SQLite one over the same harness.

type scoreBackend struct {
	name  string
	store func(t *testing.T, h *derivetest.Harness) store.ScoreStore
}

var scoreBackends = []scoreBackend{
	{"fake", func(_ *testing.T, h *derivetest.Harness) store.ScoreStore { return h.Scores }},
	{"sqlite", func(t *testing.T, h *derivetest.Harness) store.ScoreStore {
		idx, err := h.Files.Index(t.Context(), h.RepoID)
		storetest.NoErr(t, err, "Files.Index")
		s, err := recindex.NewScores(idx.DB(), h.RepoID.String())
		storetest.NoErr(t, err, "NewScores")
		return s
	}},
}

// stagedEngine is an L2 engine whose Run the test sets.
type stagedEngine struct {
	spec engine.Spec
	run  func(ctx context.Context, env *derive.Env) error
}

func (e *stagedEngine) Spec() engine.Spec { return e.spec }

func (e *stagedEngine) Run(ctx context.Context, env *derive.Env) error { return e.run(ctx, env) }

var stagedRule = engine.MustRuleID("integrity.broken_link@1")

func l2Spec(name string, writes ...engine.Column) engine.Spec {
	return engine.Spec{Name: name, Pack: engine.PackCore, Version: 1, Layer: engine.L2,
		Reads: []engine.Column{"snapshot_documents.path"}, Writes: writes}
}

var freshnessCols = []engine.Column{"doc_scores.age_days", "doc_scores.baseline_kind", "doc_scores.baseline_commit_oid",
	"doc_scores.freshness", "doc_scores.freshness_band"}

// stagedWorld is what the engines of one test write: which documents and values, and whether auth fails midway.
type stagedWorld struct {
	docs      []core.DocUID
	age       float64
	ageDocs   int // the first ageDocs documents get a freshness row
	authority int
	title     string
	fail      bool
	// seen is what auth read back from its own Scores while failing (the store's values, not its staged ones).
	seen []int
}

func stagedEngines(w *stagedWorld, decay bool) []derive.Engine {
	fresh := &stagedEngine{spec: l2Spec("fresh", freshnessCols...), run: func(ctx context.Context, env *derive.Env) error {
		var out []store.FreshnessScore
		for _, d := range w.docs[:w.ageDocs] {
			out = append(out, store.FreshnessScore{Doc: d, AgeDays: w.age, BaselineKind: store.BaselineLastChange, Freshness: new(60), Band: store.BandDrifting, Explanation: `{"run":1}`})
		}
		return env.Scores.Update(ctx, func(tx store.ScoreTx) error { return tx.SetFreshness(env.Key, slices.Values(out)) })
	}}
	authSpec := l2Spec("auth", "doc_scores.authority", "findings.fingerprint")
	authSpec.Rules = []engine.RuleID{stagedRule}
	auth := &stagedEngine{spec: authSpec, run: func(ctx context.Context, env *derive.Env) error {
		// Two writes, the second after the findings: a failure after both is "midway" through the snapshot.
		half := len(w.docs) / 2
		var recs []store.FindingRecord // a replace holds every finding so far
		for _, part := range [][]core.DocUID{w.docs[:half], w.docs[half:]} {
			var out []store.AuthorityScore
			for _, d := range part {
				out = append(out, store.AuthorityScore{Doc: d, Authority: w.authority})
			}
			if err := env.Scores.Update(ctx, func(tx store.ScoreTx) error { return tx.SetAuthority(env.Key, slices.Values(out)) }); err != nil {
				return err
			}
			for _, d := range part {
				recs = append(recs, store.FindingRecord{
					Fingerprint: engine.Fingerprint(stagedRule, d.String(), "x"), Rule: stagedRule, DefaultState: "confirmed",
					Category: engine.CategoryIntegrity, Severity: engine.Medium, Basis: engine.Observed, Title: w.title,
					Subject:    engine.Subject{Kind: engine.NodeDoc, ID: d.String(), Path: "a.md", Line: 1},
					Evidence:   []engine.Evidence{{Kind: engine.EvidenceLink, Path: "a.md", StartLine: 1, EndLine: 1}},
					DetectedAt: time.UnixMilli(env.L2.Context.AsOf).UTC(),
				})
			}
			if err := env.Findings.Update(ctx, func(tx store.FindingTx) error { return tx.ReplaceFindings(env.Key, slices.Values(recs)) }); err != nil {
				return err
			}
		}
		if !w.fail {
			return nil
		}
		for _, r := range readScores(ctx, env.Scores, env.Key) {
			w.seen = append(w.seen, r.Authority)
		}
		return errors.New("auth broke midway")
	}}
	out := []derive.Engine{fresh, auth}
	if decay {
		out = append(out, &stagedEngine{spec: l2Spec("decayer", "doc_scores.decay_risk"), run: func(ctx context.Context, env *derive.Env) error {
			var out []store.DecayScore
			for _, d := range w.docs {
				out = append(out, store.DecayScore{Doc: d, DecayRisk: new(0.5)})
			}
			return env.Scores.Update(ctx, func(tx store.ScoreTx) error { return tx.SetDecay(env.Key, slices.Values(out)) })
		}})
	}
	return out
}

func readScores(ctx context.Context, r store.ScoreReader, key store.SnapshotKey) []store.DocScoreRecord {
	rows, _, err := r.DocScores(ctx, key, store.Page{Limit: store.MaxLimit})
	if err != nil {
		panic(err)
	}
	return rows
}

func stagedRun(t *testing.T, h *derivetest.Harness, scores store.ScoreStore, isolate bool, engines []derive.Engine, asOf time.Time) (derive.Report, error) {
	t.Helper()
	r, err := derive.New(derive.Deps{Catalogue: engines, Clock: storetest.NewClock(storetest.Epoch), Isolate: isolate})
	storetest.NoErr(t, err, "derive.New")
	in := &derive.Input{Env: *h.Env(engine.L1), Mode: derive.Full, Layers: derive.OnlyL2, AsOf: asOf.UnixMilli(), Ledger: h.Ledger}
	in.Env.Scores = scores
	return r.Run(t.Context(), in)
}

func titles(t *testing.T, h *derivetest.Harness) []string {
	t.Helper()
	fs, _, err := h.Findings.Findings(t.Context(), h.Key, store.FindingFilter{}, store.Page{Limit: store.MaxLimit})
	storetest.NoErr(t, err, "Findings")
	var out []string
	for i := range fs {
		out = append(out, fs[i].Title)
	}
	return out
}

func authorities(rows []store.DocScoreRecord) []int {
	out := make([]int, len(rows))
	for i := range rows {
		out[i] = rows[i].Authority
	}
	return out
}

// An engine that fails midway through a snapshot leaves its previous scores and findings, the run reports it, and
// a later successful run replaces them, all at once.
func TestStagedL2EngineFailKeepsPreviousRows(t *testing.T) {
	for _, b := range scoreBackends {
		t.Run(b.name, func(t *testing.T) {
			h := derivetest.New(t, derivetest.Options{})
			h.Seed(derivetest.DocSpec{Path: "a.md"}, derivetest.DocSpec{Path: "b.md"}, derivetest.DocSpec{Path: "c.md"}, derivetest.DocSpec{Path: "d.md"})
			scores := b.store(t, h)
			w := &stagedWorld{docs: h.DocUIDs(), age: 1, ageDocs: 4, authority: 70, title: "run 1"}
			slices.SortFunc(w.docs, core.DocUID.Compare)

			// Run 1: everything succeeds.
			rep, err := stagedRun(t, h, scores, true, stagedEngines(w, true), storetest.Epoch.Add(time.Hour))
			storetest.NoErr(t, err, "run 1")
			if len(rep.Failed) != 0 {
				t.Fatalf("run 1 failed: %+v", rep.Failed)
			}
			rows := readScores(t.Context(), scores, h.Key)
			if got := authorities(rows); !slices.Equal(got, []int{70, 70, 70, 70}) || rows[0].AgeDays != 1 || rows[0].DecayRisk == nil {
				t.Fatalf("run 1 rows = %+v", rows)
			}

			// Run 2: auth stages new authorities and findings, then fails. Without the decay engine its column is
			// no one's any more and goes back to the default.
			w.age, w.authority, w.title, w.fail = 2, 10, "run 2", true
			asOf2 := storetest.Epoch.Add(25 * time.Hour)
			rep, err = stagedRun(t, h, scores, true, stagedEngines(w, false), asOf2)
			storetest.NoErr(t, err, "run 2 (isolated)")
			if len(rep.Failed) != 1 || rep.Failed[0].Name != "auth" || !strings.Contains(rep.Failed[0].Err.Error(), "midway") {
				t.Fatalf("run 2 Failed = %+v, want auth reported", rep.Failed)
			}
			if !slices.Equal(w.seen, []int{70, 70, 70, 70}) {
				t.Errorf("while failing, auth read %v from the store, want the previous run's values (its writes are staged)", w.seen)
			}
			rows = readScores(t.Context(), scores, h.Key)
			if got := authorities(rows); !slices.Equal(got, []int{70, 70, 70, 70}) {
				t.Errorf("after auth failed the authorities are %v, want the previous run's", got)
			}
			if rows[0].AgeDays != 2 || rows[3].AgeDays != 2 {
				t.Errorf("the engine that worked did not publish: %+v", rows)
			}
			if !rows[0].AsOf.Equal(asOf2) {
				t.Errorf("as_of = %v, want %v", rows[0].AsOf, asOf2)
			}
			if rows[0].DecayRisk != nil {
				t.Errorf("decay_risk = %v, want the default: no engine writes it now", *rows[0].DecayRisk)
			}
			if got := titles(t, h); len(got) != 4 || slices.ContainsFunc(got, func(s string) bool { return s != "run 1" }) {
				t.Errorf("after auth failed the findings are %v, want the 4 of run 1", got)
			}

			// A strict runner fails the run and keeps the same rows.
			if _, err := stagedRun(t, h, scores, false, stagedEngines(w, false), asOf2); err == nil || !strings.Contains(err.Error(), "midway") {
				t.Fatalf("strict run 2 = %v, want auth's error", err)
			}
			if got := authorities(readScores(t.Context(), scores, h.Key)); !slices.Equal(got, []int{70, 70, 70, 70}) {
				t.Errorf("after a strict failure the authorities are %v", got)
			}

			// Run 3: auth works again and replaces its rows; fresh now writes only the first document, so the
			// others return to the defaults, as a fresh BeginL2 would leave them.
			w.age, w.ageDocs, w.authority, w.title, w.fail = 3, 1, 90, "run 3", false
			rep, err = stagedRun(t, h, scores, true, stagedEngines(w, false), storetest.Epoch.Add(49*time.Hour))
			storetest.NoErr(t, err, "run 3")
			if len(rep.Failed) != 0 {
				t.Fatalf("run 3 failed: %+v", rep.Failed)
			}
			rows = readScores(t.Context(), scores, h.Key)
			if got := authorities(rows); !slices.Equal(got, []int{90, 90, 90, 90}) {
				t.Errorf("run 3 authorities = %v", got)
			}
			if rows[0].AgeDays != 3 || rows[1].AgeDays != 0 || rows[1].Freshness != nil || rows[1].Band != store.BandUnknown {
				t.Errorf("run 3 freshness rows = %+v / %+v", rows[0], rows[1])
			}
			if strings.Contains(rows[1].Explanation, "freshness") || !strings.Contains(rows[0].Explanation, "freshness") {
				t.Errorf("explanations = %s / %s", rows[0].Explanation, rows[1].Explanation)
			}
			if got := titles(t, h); len(got) != 4 || slices.ContainsFunc(got, func(s string) bool { return s != "run 3" }) {
				t.Errorf("run 3 findings = %v", got)
			}
		})
	}
}

// PrepareL2 keeps what the engines wrote; ResetL2Columns returns only the named columns to the defaults;
// UpdateAtomic writes all or nothing.
func TestStagedL2StorePrepareResetAndAtomic(t *testing.T) {
	for _, b := range scoreBackends {
		t.Run(b.name, func(t *testing.T) {
			h := derivetest.New(t, derivetest.Options{})
			h.Seed(derivetest.DocSpec{Path: "a.md"}, derivetest.DocSpec{Path: "b.md"})
			s := b.store(t, h)
			docs := h.DocUIDs()
			slices.SortFunc(docs, core.DocUID.Compare)
			upd := func(what string, fn func(store.ScoreTx) error) {
				t.Helper()
				storetest.NoErr(t, s.Update(t.Context(), fn), what)
			}
			if err := s.Update(t.Context(), func(tx store.ScoreTx) error {
				return tx.SetValidity(h.Key, slices.Values([]store.ValidityScore{{Doc: docs[0], Validity: store.ValidityDrifted}}))
			}); !errors.Is(err, store.ErrNotFound) {
				t.Fatalf("SetValidity before PrepareL2 = %v, want ErrNotFound", err)
			}
			upd("PrepareL2", func(tx store.ScoreTx) error { return tx.PrepareL2(h.Key, storetest.Epoch, "h1") })
			if rows := readScores(t.Context(), s, h.Key); len(rows) != 2 || rows[0].Authority != store.DefaultAuthority {
				t.Fatalf("PrepareL2 on a new snapshot = %+v, want the defaults", rows)
			}
			upd("setters", func(tx store.ScoreTx) error {
				return errors.Join(
					tx.SetValidity(h.Key, slices.Values([]store.ValidityScore{{Doc: docs[0], Validity: store.ValidityDrifted, Explanation: `{"v":1}`}})),
					tx.SetAuthority(h.Key, slices.Values([]store.AuthorityScore{{Doc: docs[0], Authority: 80, Explanation: `{"a":1}`}})),
					tx.SetDecay(h.Key, slices.Values([]store.DecayScore{{Doc: docs[1], DecayRisk: new(0.25)}})))
			})
			asOf := storetest.Epoch.Add(24 * time.Hour)
			upd("PrepareL2 again", func(tx store.ScoreTx) error { return tx.PrepareL2(h.Key, asOf, "h2") })
			rows := readScores(t.Context(), s, h.Key)
			if rows[0].Validity != store.ValidityDrifted || rows[0].Authority != 80 || rows[1].DecayRisk == nil || !rows[0].AsOf.Equal(asOf) {
				t.Fatalf("PrepareL2 did not keep the values or move as_of: %+v", rows)
			}
			if m, err := s.RunMeta(t.Context(), h.Key); err != nil || m.LedgerHash != "h2" || !m.AsOf.Equal(asOf) {
				t.Fatalf("RunMeta = %+v, %v", m, err)
			}
			upd("ResetL2Columns", func(tx store.ScoreTx) error {
				return tx.ResetL2Columns(h.Key, []engine.Column{"doc_scores.validity", "doc_scores.decay_risk"})
			})
			rows = readScores(t.Context(), s, h.Key)
			if rows[0].Validity != store.ValidityUnknown || rows[1].DecayRisk != nil || rows[0].Authority != 80 {
				t.Fatalf("ResetL2Columns rows = %+v", rows)
			}
			if e := strings.ReplaceAll(rows[0].Explanation, " ", ""); strings.Contains(e, "validity") || !strings.Contains(e, `"authority":{"a":1}`) {
				t.Fatalf("explanation after resetting validity = %s", rows[0].Explanation)
			}
			if err := s.Update(t.Context(), func(tx store.ScoreTx) error {
				return tx.ResetL2Columns(h.Key, []engine.Column{"doc_scores.completion"})
			}); err == nil {
				t.Fatal("ResetL2Columns accepted an L1 column")
			}
			absentPath, err := core.ParseRepoPath("docs/not-in-the-snapshot.md")
			storetest.NoErr(t, err, "ParseRepoPath")
			absent := core.CommittedDocUID(storetest.IdxOID(t, 1).String(), absentPath)
			atomic, ok := s.(store.AtomicScoreWriter)
			if !ok {
				t.Fatal("the score store is not an AtomicScoreWriter")
			}
			err = atomic.UpdateAtomic(t.Context(), func(tx store.ScoreTx) error {
				return errors.Join(
					tx.SetAuthority(h.Key, slices.Values([]store.AuthorityScore{{Doc: docs[0], Authority: 5}})),
					tx.SetValidity(h.Key, slices.Values([]store.ValidityScore{{Doc: absent, Validity: store.ValidityDrifted}})))
			})
			if !errors.Is(err, store.ErrNotFound) {
				t.Fatalf("UpdateAtomic with an unknown document = %v, want ErrNotFound", err)
			}
			if got := readScores(t.Context(), s, h.Key)[0].Authority; got != 80 {
				t.Fatalf("a failed UpdateAtomic wrote authority %d", got)
			}
		})
	}
}
