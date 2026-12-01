package derive_test

import (
	"slices"
	"testing"

	adapter "plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/indexer/derive/derivetest"
	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
	"plumb.app/backend/internal/store/storetest"
)

func engineNamed(t *testing.T, name string) derive.Engine {
	t.Helper()
	for _, e := range derive.Catalogue() {
		if e.Spec().Name == name {
			return e
		}
	}
	t.Fatalf("engine %s is not registered", name)
	return nil
}

func TestDecisionsSpecsValidate(t *testing.T) {
	// decisions reads subsystems and entity_members (pp-05 attribution), which the subsystems engine writes.
	specs := []engine.Spec{
		engineNamed(t, "decisions").Spec(), engineNamed(t, "decisions_effective").Spec(), engineNamed(t, "subsystems").Spec(),
		engineNamed(t, "refs").Spec(), engineNamed(t, "intent").Spec(),
	}
	if _, err := engine.Validate(specs, engine.InputColumns()); err != nil {
		t.Fatalf("Validate: %v", err)
	}
}

// TestDecisionsExtraction seeds an ADR whose adapter output holds one accepted decision with an assumption, and a
// commit with a Decision: trailer; the L1 engine stores both with visibility, the L2 engine writes the effective
// row.
func TestDecisionsExtraction(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{Extracted: map[string]adapter.Output{
		"docs/adr/0012.md": {Decisions: []adapter.DecisionRecord{{
			Key: "adr:0012", Title: "Use SQLite for the index", Status: adapter.DecisionAccepted,
			SourceKind: adapter.DecisionFromADR, Basis: adapter.Basis("observed"),
			Context: "We chose it because docs/ops.md says one file is enough.",
		}}},
	}})
	h.Seed(derivetest.DocSpec{Path: "docs/adr/0012.md", Intent: "decision"})
	c := storetest.IdxCommit(t, 1, 0)
	c.Commit.Trailers = map[string][]string{"Decision": {"Adopt websockets for the live feed"}}
	h.SeedCommit(&c)

	l1 := engineNamed(t, "decisions")
	if err := l1.Run(t.Context(), h.EnvFor(ptr(l1.Spec()))); err != nil {
		t.Fatalf("L1 run: %v", err)
	}
	x, err := h.Files.Index(t.Context(), h.RepoID)
	storetest.NoErr(t, err, "Files.Index")
	ds, err := recindex.NewDecisions(x.DB(), h.RepoID.String())
	storetest.NoErr(t, err, "NewDecisions")
	got, _, err := ds.Visible(t.Context(), h.Key, store.DecisionFilter{}, store.Page{})
	storetest.NoErr(t, err, "Visible")
	byKey := map[string]store.DecisionRecord{}
	for _, d := range got {
		byKey[d.Key] = d
	}
	adr, ok := byKey["adr:0012"]
	if !ok || adr.Status != store.DecisionAccepted || adr.Basis != engine.Observed {
		t.Fatalf("ADR decision missing or wrong: %+v", got)
	}
	if adr.Assumptions == "" {
		t.Errorf("the ADR's \"because\" sentence should be stored as an assumption")
	}
	var trailer *store.DecisionRecord
	for i := range got {
		if got[i].SourceKind == store.SourceCommitTrailer {
			trailer = &got[i]
		}
	}
	if trailer == nil || trailer.DecidedAt.IsZero() || trailer.DecidedCommit.IsZero() {
		t.Fatalf("the trailer decision must be visible in the default snapshot with its git date: %+v", got)
	}

	l2 := engineNamed(t, "decisions_effective")
	if err := l2.Run(t.Context(), h.EnvFor(ptr(l2.Spec()))); err != nil {
		t.Fatalf("L2 run: %v", err)
	}
	eff, _, err := ds.Effective(t.Context(), store.Page{})
	storetest.NoErr(t, err, "Effective")
	keys := make([]string, 0, len(eff))
	for _, e := range eff {
		keys = append(keys, e.Key)
		if e.EffectiveBasis == engine.Judged {
			t.Errorf("nothing was accepted, %s must not be judged", e.Key)
		}
	}
	if !slices.Contains(keys, "adr:0012") {
		t.Errorf("effective rows %v lack adr:0012", keys)
	}
}
