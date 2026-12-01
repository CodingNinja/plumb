package derive_test

import (
	"testing"

	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/engines/tripwires"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/indexer/derive/derivetest"
	"plumb.app/backend/internal/store/storetest"
)

func tripwiresEngineOf(t *testing.T) derive.Engine {
	t.Helper()
	for _, e := range derive.Catalogue() {
		if e.Spec().Name == "tripwires" {
			return e
		}
	}
	t.Fatal("the tripwires engine is not registered")
	return nil
}

func TestTripwiresHitInDoc(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{Ledger: &ledgerview.Rows{DecisionTripwires: []ledgerview.DecisionTripwire{
		{ID: "t1", DecisionKey: "adr:0007", Kind: "package", Pattern: "ioredis", Enabled: true, ActorID: "a", At: 1},
		{ID: "t2", DecisionKey: "adr:0007", Kind: "keyword", Pattern: "memcached", Enabled: false, ActorID: "a", At: 1},
	}}})
	h.Seed(
		derivetest.DocSpec{Path: "docs/cache.md", Intent: "architecture", Body: "# C\n\nLet us use ioredis for rate limiting.\n"},
		derivetest.DocSpec{Path: "docs/other.md", Intent: "guide_setup", Body: "# O\n\nmemcached is fine.\n"},
	)
	spec := tripwiresEngineOf(t).Spec()
	storetest.NoErr(t, tripwiresEngineOf(t).Run(t.Context(), h.EnvFor(&spec)), "Run")
	cs := h.Candidates()
	if len(cs) != 1 || cs[0].Rule != tripwires.RuleTripwireHit || cs[0].Evidence[0].Path != "docs/cache.md" {
		t.Fatalf("candidates %+v", cs)
	}
}

func runTripwires(t *testing.T, rows []ledgerview.DecisionTripwire, docs ...derivetest.DocSpec) *derivetest.Harness {
	t.Helper()
	h := derivetest.New(t, derivetest.Options{Ledger: &ledgerview.Rows{DecisionTripwires: rows}})
	h.Seed(docs...)
	spec := tripwiresEngineOf(t).Spec()
	storetest.NoErr(t, tripwiresEngineOf(t).Run(t.Context(), h.EnvFor(&spec)), "Run")
	return h
}

func TestTripwiresNoneEnabledEmitsNothing(t *testing.T) {
	h := runTripwires(t, []ledgerview.DecisionTripwire{
		{ID: "t1", DecisionKey: "adr:0007", Kind: "package", Pattern: "ioredis", Enabled: false, ActorID: "a", At: 1},
	}, derivetest.DocSpec{Path: "docs/cache.md", Intent: "architecture", Body: "# C\n\nioredis\n"})
	if cs := h.Candidates(); len(cs) != 0 {
		t.Fatalf("candidates %+v", cs)
	}
	h = runTripwires(t, nil)
	if cs := h.Candidates(); len(cs) != 0 {
		t.Fatalf("candidates %+v", cs)
	}
}

func TestTripwiresPathGlobAndEvidence(t *testing.T) {
	h := runTripwires(t, []ledgerview.DecisionTripwire{
		{ID: "t1", DecisionKey: "adr:0007", Kind: "package", Pattern: "binnacle", Enabled: true, ActorID: "a", At: 1},
		{ID: "t2", DecisionKey: "adr:0009", Kind: "path_glob", Pattern: "docs/legacy/**", Enabled: true, ActorID: "a", At: 1},
	},
		derivetest.DocSpec{Path: "docs/a.md", Intent: "architecture", Body: "# A\n\nline\nbinnacle here\n"},
		derivetest.DocSpec{Path: "docs/legacy/b.md", Intent: "guide_setup", Body: "# B\n\nnothing\n"},
		derivetest.DocSpec{Path: "docs/c.md", Intent: "guide_setup", Body: "# C\n\nnothing\n"},
	)
	cs := h.Candidates()
	if len(cs) != 2 {
		t.Fatalf("candidates %+v", cs)
	}
	byPath := map[string]string{}
	for _, c := range cs {
		if c.Rule != tripwires.RuleTripwireHit || len(c.Evidence) != 1 {
			t.Fatalf("%+v", c)
		}
		byPath[c.Evidence[0].Path] = c.SubjectKey
	}
	if byPath["docs/a.md"] != "adr:0007" || byPath["docs/legacy/b.md"] != "adr:0009" {
		t.Fatalf("%+v", byPath)
	}
}

func TestTripwiresDeterministicAcrossRuns(t *testing.T) {
	rows := []ledgerview.DecisionTripwire{
		{ID: "t1", DecisionKey: "adr:0007", Kind: "package", Pattern: "binnacle", Enabled: true, ActorID: "a", At: 1},
	}
	docs := []derivetest.DocSpec{
		{Path: "docs/b.md", Intent: "architecture", Body: "# B\n\nbinnacle\n"},
		{Path: "docs/a.md", Intent: "architecture", Body: "# A\n\nbinnacle\n"},
	}
	a := runTripwires(t, rows, docs...).Candidates()
	b := runTripwires(t, rows, docs...).Candidates()
	if len(a) != 2 || len(a) != len(b) {
		t.Fatalf("%d %d", len(a), len(b))
	}
	for i := range a {
		if a[i].EvidenceKey != b[i].EvidenceKey || a[i].SubjectKey != b[i].SubjectKey {
			t.Fatalf("differs at %d", i)
		}
	}
}
