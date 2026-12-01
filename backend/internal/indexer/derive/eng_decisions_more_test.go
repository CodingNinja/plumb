package derive_test

import (
	"testing"

	adapter "plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/indexer/derive/derivetest"
	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
	"plumb.app/backend/internal/store/storetest"
)

func decisionKeys(t *testing.T, h *derivetest.Harness) map[string]store.DecisionRecord {
	t.Helper()
	x, err := h.Files.Index(t.Context(), h.RepoID)
	storetest.NoErr(t, err, "Files.Index")
	ds, err := recindex.NewDecisions(x.DB(), h.RepoID.String())
	storetest.NoErr(t, err, "NewDecisions")
	got, _, err := ds.Visible(t.Context(), h.Key, store.DecisionFilter{}, store.Page{})
	storetest.NoErr(t, err, "Visible")
	m := map[string]store.DecisionRecord{}
	for _, d := range got {
		m[d.Key] = d
	}
	return m
}

// TestDecisionsSupersededRejectedAndRerun checks the spec's ADR cases (superseded_by, rejected with reason and
// options), that unknown statuses and duplicate keys are skipped, and that a second run changes nothing.
func TestDecisionsSupersededRejectedAndRerun(t *testing.T) {
	mk := func(key string, st adapter.DecisionStatus, by string, opts ...adapter.DecisionOption) adapter.DecisionRecord {
		return adapter.DecisionRecord{Key: key, Title: key, Status: st, SourceKind: adapter.DecisionFromADR,
			Basis: adapter.Basis("observed"), SupersededByKey: by, Options: opts}
	}
	h := derivetest.New(t, derivetest.Options{Extracted: map[string]adapter.Output{
		"docs/adr/0001.md": {Decisions: []adapter.DecisionRecord{mk("adr:0001", adapter.DecisionAccepted, "adr:0004")}},
		"docs/adr/0004.md": {Decisions: []adapter.DecisionRecord{mk("adr:0004", adapter.DecisionAccepted, "")}},
		"docs/adr/0007.md": {Decisions: []adapter.DecisionRecord{mk("adr:0007", adapter.DecisionRejected, "",
			adapter.DecisionOption{Title: "Use Redis", Outcome: adapter.OptionRejected, Reason: "extra moving part"},
			adapter.DecisionOption{Title: "Use files", Outcome: adapter.OptionChosen})}},
		"docs/adr/0012.md": {Decisions: []adapter.DecisionRecord{
			mk("adr:0012", adapter.DecisionAccepted, ""),
			mk("adr:0012", adapter.DecisionRejected, ""), // duplicate key: first wins
			mk("adr:bad", adapter.DecisionStatus("nonsense"), ""),
		}},
	}})
	for _, p := range []string{"0001", "0004", "0007", "0012"} {
		h.Seed(derivetest.DocSpec{Path: "docs/adr/" + p + ".md", Intent: "decision"})
	}
	l1 := engineNamed(t, "decisions")
	run := func() {
		if err := l1.Run(t.Context(), h.EnvFor(ptr(l1.Spec()))); err != nil {
			t.Fatalf("run: %v", err)
		}
	}
	run()
	first := decisionKeys(t, h)
	if first["adr:0001"].Status != store.DecisionSuperseded || first["adr:0001"].SupersededBy != "adr:0004" {
		t.Errorf("adr:0001: %+v", first["adr:0001"])
	}
	if first["adr:0004"].Status != store.DecisionAccepted {
		t.Errorf("adr:0004: %+v", first["adr:0004"])
	}
	if first["adr:0007"].Status != store.DecisionRejected {
		t.Errorf("adr:0007: %+v", first["adr:0007"])
	}
	if first["adr:0012"].Status != store.DecisionAccepted {
		t.Errorf("adr:0012: %+v", first["adr:0012"])
	}
	if _, bad := first["adr:bad"]; bad {
		t.Error("a decision with an invalid status must be skipped")
	}
	x, _ := h.Files.Index(t.Context(), h.RepoID)
	ds, _ := recindex.NewDecisions(x.DB(), h.RepoID.String())
	opts, err := ds.Options(t.Context(), h.Key, "adr:0007")
	storetest.NoErr(t, err, "Options")
	if len(opts) != 2 || opts[0].Outcome != store.OptionRejected || opts[0].Reason != "extra moving part" {
		t.Errorf("options: %+v", opts)
	}
	run()
	second := decisionKeys(t, h)
	if len(second) != len(first) {
		t.Fatalf("rerun changed the row count: %d vs %d", len(second), len(first))
	}
	for k, v := range first {
		if second[k].Status != v.Status || second[k].Basis != v.Basis {
			t.Errorf("rerun changed %s", k)
		}
	}
}

// TestDecisionsEffectiveObservedBasisKept checks the L2 engine keeps observed decisions observed.
func TestDecisionsEffectiveObservedBasisKept(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{Extracted: map[string]adapter.Output{
		"docs/adr/0003.md": {Decisions: []adapter.DecisionRecord{{Key: "adr:0003", Title: "t", Status: adapter.DecisionAccepted,
			SourceKind: adapter.DecisionFromADR, Basis: adapter.Basis("observed")}}},
	}})
	h.Seed(derivetest.DocSpec{Path: "docs/adr/0003.md", Intent: "decision"})
	for _, n := range []string{"decisions", "decisions_effective"} {
		e := engineNamed(t, n)
		if err := e.Run(t.Context(), h.EnvFor(ptr(e.Spec()))); err != nil {
			t.Fatal(err)
		}
	}
	x, _ := h.Files.Index(t.Context(), h.RepoID)
	ds, _ := recindex.NewDecisions(x.DB(), h.RepoID.String())
	eff, _, err := ds.Effective(t.Context(), store.Page{})
	storetest.NoErr(t, err, "Effective")
	if len(eff) != 1 || eff[0].EffectiveBasis != engine.Observed {
		t.Fatalf("%+v", eff)
	}

}
