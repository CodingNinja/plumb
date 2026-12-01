package derive_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/indexer/derive/derivetest"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
)

// The staged findings swap (b2-46): a reader sees the previous findings until the checks have finished, then the
// new ones all at once; an engine or a pass that fails leaves the previous rows.

func stagedFinding(fp string, sev engine.Severity, evidenceHash string) store.FindingRecord {
	return store.FindingRecord{
		Fingerprint: fp, Rule: engine.MustRuleID("links@1"), DefaultState: "confirmed", Category: engine.CategoryIntegrity,
		Severity: sev, Subject: engine.Subject{Kind: engine.NodeDoc, ID: "a", Path: "docs/a.md"}, Title: fp,
		Explanation: "{}", EvidenceHash: evidenceHash, Basis: engine.Observed, DetectedAt: storetest.Epoch,
		Evidence: []engine.Evidence{{Kind: engine.EvidenceLink, Path: "docs/a.md"}},
	}
}

func fingerprints(t *testing.T, fs store.FindingReader, key store.SnapshotKey) []string {
	t.Helper()
	got, _, err := fs.Findings(t.Context(), key, store.FindingFilter{}, store.Page{Limit: store.MaxLimit})
	storetest.NoErr(t, err, "Findings")
	var out []string
	for _, f := range got {
		out = append(out, f.Fingerprint)
	}
	slices.Sort(out)
	return out
}

func putPrevious(t *testing.T, h *derivetest.Harness, fs ...store.FindingRecord) {
	t.Helper()
	storetest.NoErr(t, h.Findings.Update(t.Context(), func(tx store.FindingTx) error {
		return tx.ReplaceFindings(h.Key, slices.Values(fs))
	}), "previous findings")
}

// stager is an L2 engine that stages findings (and optionally attention items) through the store handle the
// runner gives it.
func stager(log *[]string, fs []store.FindingRecord, items []store.AttentionItem, after func(*derive.Env)) *fake {
	return &fake{
		spec: spec("stager", engine.L2, cols("snapshot_documents.path"), cols("findings.fingerprint", "attention_items.item_key")), log: log,
		run: func(ctx context.Context, env *derive.Env) error {
			err := env.Findings.Update(ctx, func(tx store.FindingTx) error {
				if err := tx.ReplaceFindings(env.Key, slices.Values(fs)); err != nil {
					return err
				}
				if items == nil {
					return nil
				}
				return tx.ReplaceAttentionItems(env.Key, slices.Values(items))
			})
			if err == nil && after != nil {
				after(env)
			}
			return err
		},
	}
}

func TestStagedFindingsSwapReportsWhatChanged(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	h.Seed(derivetest.DocSpec{Path: "a.md"})
	putPrevious(t, h,
		stagedFinding("keep", engine.Low, "h1"), stagedFinding("sev", engine.Low, "h2"),
		stagedFinding("ev", engine.Low, "h3"), stagedFinding("gone", engine.Low, "h4"))

	var log []string
	r := newRunner(t, false, stager(&log, []store.FindingRecord{
		stagedFinding("keep", engine.Low, "h1"), stagedFinding("sev", engine.High, "h2"),
		stagedFinding("ev", engine.Low, "h3-new"), stagedFinding("new", engine.Low, "h5"),
	}, nil, nil))
	rep, err := r.Run(t.Context(), input(h, derive.Full, derive.Both, h.AsOf))
	storetest.NoErr(t, err, "Run")

	if want := (derive.FindingsSwap{Swapped: true, Added: 1, Removed: 1, Changed: 2}); rep.Findings != want {
		t.Errorf("Findings = %+v, want %+v", rep.Findings, want)
	}
	if got := fingerprints(t, h.Findings, h.Key); !slices.Equal(got, []string{"ev", "keep", "new", "sev"}) {
		t.Errorf("stored findings after the swap = %v", got)
	}
}

// During the pass the store still serves the previous findings (BeginL2 no longer empties them) and the engines
// read their own staged rows back; only the swap changes what a reader sees.
func TestStagedFindingsAreInvisibleToReadersUntilTheSwap(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	h.Seed(derivetest.DocSpec{Path: "a.md"})
	putPrevious(t, h, stagedFinding("old", engine.Low, "h1"))

	var inPass, staged []string
	var published bool
	r := newRunner(t, false, stager(nil, []store.FindingRecord{stagedFinding("fresh", engine.High, "h2")}, nil, func(env *derive.Env) {
		inPass = fingerprints(t, h.Findings, env.Key) // a reader of the store, mid-pass
		staged = fingerprints(t, env.Findings, env.Key)
	}))
	in := input(h, derive.Full, derive.Both, h.AsOf)
	in.Publishing = func() {
		published = true
		if got := fingerprints(t, h.Findings, h.Key); !slices.Equal(got, []string{"old"}) {
			t.Errorf("at Publishing the store holds %v: the swap must not have happened yet", got)
		}
	}
	_, err := r.Run(t.Context(), in)
	storetest.NoErr(t, err, "Run")

	if !slices.Equal(inPass, []string{"old"}) {
		t.Errorf("a reader during the pass saw %v, want the previous findings [old]", inPass)
	}
	if !slices.Equal(staged, []string{"fresh"}) {
		t.Errorf("the engine read back %v from the stage, want [fresh]", staged)
	}
	if !published {
		t.Error("Publishing was not called before the swap")
	}
	if got := fingerprints(t, h.Findings, h.Key); !slices.Equal(got, []string{"fresh"}) {
		t.Errorf("after the pass the store holds %v", got)
	}
}

// A pass that fails swaps nothing: the findings people were looking at stay, and Publishing is not called.
func TestFailedPassKeepsThePreviousFindings(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	h.Seed(derivetest.DocSpec{Path: "a.md"})
	putPrevious(t, h, stagedFinding("old", engine.Low, "h1"))
	boom := errors.New("boom")
	var called bool
	r := newRunner(t, false,
		stager(nil, []store.FindingRecord{stagedFinding("fresh", engine.High, "h2")}, nil, nil),
		&fake{spec: spec("later", engine.L2, cols("findings.fingerprint"), cols("doc_scores.validity")),
			run: func(context.Context, *derive.Env) error { return boom }},
	)
	in := input(h, derive.Full, derive.Both, h.AsOf)
	in.Publishing = func() { called = true }
	rep, err := r.Run(t.Context(), in)
	if !errors.Is(err, boom) {
		t.Fatalf("Run = %v, want boom", err)
	}
	if rep.Findings.Swapped || called {
		t.Errorf("a failed pass swapped (%+v) or announced publishing (%v)", rep.Findings, called)
	}
	if got := fingerprints(t, h.Findings, h.Key); !slices.Equal(got, []string{"old"}) {
		t.Errorf("findings after the failed pass = %v, want [old]", got)
	}
}

func TestCancelledPassKeepsThePreviousFindings(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	h.Seed(derivetest.DocSpec{Path: "a.md"})
	putPrevious(t, h, stagedFinding("old", engine.Low, "h1"))
	ctx, cancel := context.WithCancel(t.Context())
	r := newRunner(t, false,
		stager(nil, []store.FindingRecord{stagedFinding("fresh", engine.High, "h2")}, nil, func(*derive.Env) { cancel() }),
		&fake{spec: spec("later", engine.L2, cols("findings.fingerprint"), cols("doc_scores.validity"))},
	)
	if _, err := r.Run(ctx, input(h, derive.Full, derive.Both, h.AsOf)); !errors.Is(err, context.Canceled) {
		t.Fatalf("Run = %v, want context.Canceled", err)
	}
	if got := fingerprints(t, h.Findings, h.Key); !slices.Equal(got, []string{"old"}) {
		t.Errorf("findings after the cancelled pass = %v, want [old]", got)
	}
}

// With Isolate, an engine that fails leaves its table's previous rows while the others are published: the failed
// engine stages nothing, so the swap does not touch its table.
func TestIsolatedFailureKeepsOnlyThatEnginesPreviousRows(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	h.Seed(derivetest.DocSpec{Path: "a.md"})
	putPrevious(t, h, stagedFinding("old", engine.Low, "h1"))
	storetest.NoErr(t, h.Findings.Update(t.Context(), func(tx store.FindingTx) error {
		return tx.ReplaceAttentionItems(h.Key, slices.Values([]store.AttentionItem{{ItemKey: "old-item", Kind: "finding"}}))
	}), "previous attention")

	boom := errors.New("boom")
	findingsOnly := &fake{
		spec: spec("findings_only", engine.L2, cols("snapshot_documents.path"), cols("findings.fingerprint")),
		run: func(ctx context.Context, env *derive.Env) error {
			return env.Findings.Update(ctx, func(tx store.FindingTx) error {
				return tx.ReplaceFindings(env.Key, slices.Values([]store.FindingRecord{stagedFinding("fresh", engine.High, "h2")}))
			})
		},
	}
	attentionFails := &fake{
		spec: spec("attention_fails", engine.L2, cols("findings.fingerprint"), cols("attention_items.item_key")),
		run:  func(context.Context, *derive.Env) error { return boom },
	}
	r, err := derive.New(derive.Deps{Catalogue: []derive.Engine{findingsOnly, attentionFails}, Clock: &stepClock{now: storetest.Epoch}, Isolate: true})
	storetest.NoErr(t, err, "derive.New")
	rep, err := r.Run(t.Context(), input(h, derive.Full, derive.Both, h.AsOf))
	storetest.NoErr(t, err, "Run")
	if len(rep.Failed) != 1 || rep.Failed[0].Name != "attention_fails" || !rep.Findings.Swapped {
		t.Fatalf("report %+v", rep)
	}
	if got := fingerprints(t, h.Findings, h.Key); !slices.Equal(got, []string{"fresh"}) {
		t.Errorf("findings = %v, want the new ones", got)
	}
	items, _, err := h.Findings.AttentionItems(t.Context(), h.Key, store.Page{})
	storetest.NoErr(t, err, "AttentionItems")
	if len(items) != 1 || items[0].ItemKey != "old-item" {
		t.Errorf("attention items = %+v, want the previous one kept", items)
	}
}

// Nothing staged means no swap: the previous findings stay and nothing is announced.
func TestNothingStagedSwapsNothing(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	h.Seed(derivetest.DocSpec{Path: "a.md"})
	putPrevious(t, h, stagedFinding("old", engine.Low, "h1"))
	var called bool
	r := newRunner(t, false, &fake{spec: spec("quiet", engine.L2, cols("snapshot_documents.path"), cols("doc_scores.validity"))})
	in := input(h, derive.Full, derive.Both, h.AsOf)
	in.Publishing = func() { called = true }
	rep, err := r.Run(t.Context(), in)
	storetest.NoErr(t, err, "Run")
	if rep.Findings != (derive.FindingsSwap{}) || called {
		t.Errorf("swap %+v, published %v", rep.Findings, called)
	}
	if got := fingerprints(t, h.Findings, h.Key); !slices.Equal(got, []string{"old"}) {
		t.Errorf("findings = %v", got)
	}
}

// An engine that stages a finding without evidence fails itself (not the swap), as the store would.
func TestStagingRefusesFindingsWithoutEvidenceOrDuplicates(t *testing.T) {
	for name, fs := range map[string][]store.FindingRecord{
		"no evidence": {func() store.FindingRecord { f := stagedFinding("x", engine.Low, "h"); f.Evidence = nil; return f }()},
		"duplicate":   {stagedFinding("x", engine.Low, "h"), stagedFinding("x", engine.Low, "h")},
	} {
		t.Run(name, func(t *testing.T) {
			h := derivetest.New(t, derivetest.Options{})
			h.Seed(derivetest.DocSpec{Path: "a.md"})
			putPrevious(t, h, stagedFinding("old", engine.Low, "h1"))
			r := newRunner(t, false, stager(nil, fs, nil, nil))
			if _, err := r.Run(t.Context(), input(h, derive.Full, derive.Both, h.AsOf)); err == nil {
				t.Fatal("Run succeeded")
			}
			if got := fingerprints(t, h.Findings, h.Key); !slices.Equal(got, []string{"old"}) {
				t.Errorf("findings = %v, want [old]", got)
			}
		})
	}
}
