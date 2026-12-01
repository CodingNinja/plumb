package derive_test

import (
	"fmt"
	"slices"
	"testing"

	adapter "plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/engines/tripwires"
	"plumb.app/backend/internal/indexer/derive/derivetest"
	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
	"plumb.app/backend/internal/store/storetest"
)

const watchRepoDecision = "adr:0012"

// watchWorld seeds an accepted ADR that rejected ioredis, runs the decisions engine, and returns the harness. The
// ADR's own document, a design note and a setup guide all say "ioredis".
func watchWorld(t *testing.T, mine func(repoID string) []ledgerview.DecisionTripwire, opts ...adapter.DecisionOption) *derivetest.Harness {
	t.Helper()
	if opts == nil {
		opts = []adapter.DecisionOption{
			{Ordinal: 1, Title: "SQLite", Outcome: adapter.OptionChosen},
			{Ordinal: 2, Title: "ioredis cache", Outcome: adapter.OptionRejected},
		}
	}
	h := derivetest.New(t, derivetest.Options{Extracted: map[string]adapter.Output{
		"docs/adr/0012.md": {Decisions: []adapter.DecisionRecord{{
			Key: watchRepoDecision, Title: "Use SQLite", Status: adapter.DecisionAccepted,
			SourceKind: adapter.DecisionFromADR, Basis: adapter.Basis("observed"), Options: opts,
		}}},
	}})
	if mine != nil { // the watch ids hold the repository id, which exists only now
		h.Ledger = derivetest.NewLedger(t, h.RepoID, &ledgerview.Rows{DecisionTripwires: mine(h.RepoID.String())})
	}
	h.Seed(
		derivetest.DocSpec{Path: "docs/adr/0012.md", Intent: "decision", Body: "# Use SQLite\n\nWe rejected ioredis.\n"},
		derivetest.DocSpec{Path: "docs/design/cache.md", Intent: "design_proposal", Body: "# Cache\n\nWe once looked at ioredis.\n"},
		derivetest.DocSpec{Path: "docs/setup.md", Intent: "guide_setup", Body: "# Setup\n\nnpm install ioredis\n"},
	)
	l1 := engineNamed(t, "decisions")
	storetest.NoErr(t, l1.Run(t.Context(), h.EnvFor(ptr(l1.Spec()))), "decisions run")
	return h
}

func runWatchEngine(t *testing.T, h *derivetest.Harness) {
	t.Helper()
	e := tripwiresEngineOf(t)
	storetest.NoErr(t, e.Run(t.Context(), h.EnvFor(ptr(e.Spec()))), "tripwires run")
}

func storedWatches(t *testing.T, h *derivetest.Harness) []store.DecisionWatchRecord {
	t.Helper()
	x, err := h.Files.Index(t.Context(), h.RepoID)
	storetest.NoErr(t, err, "Files.Index")
	v, err := recindex.NewViews(x.DB(), h.RepoID.String())
	storetest.NoErr(t, err, "NewViews")
	rows, _, err := v.AllDecisionWatches(t.Context(), h.Key, store.Page{})
	storetest.NoErr(t, err, "AllDecisionWatches")
	return rows
}

func hitPaths(h *derivetest.Harness) []string {
	var out []string
	for _, c := range h.Candidates() {
		for _, e := range c.Evidence {
			out = append(out, e.Path)
		}
	}
	slices.Sort(out)
	return out
}

// A rejected option becomes a suggested watch that is stored, found in another document, never in the decision's
// own document, and not in a design note (rule A of dw-02).
func TestTripwiresSuggestsWatchFromRejectedOption(t *testing.T) {
	h := watchWorld(t, nil)
	runWatchEngine(t, h)

	rows := storedWatches(t, h)
	var kinds []string
	for _, r := range rows {
		if r.DecisionKey != watchRepoDecision || r.ID == "" || r.Text == "" {
			t.Errorf("row %+v", r)
		}
		kinds = append(kinds, r.Kind+":"+r.Pattern)
	}
	if !slices.Contains(kinds, "package:ioredis") {
		t.Fatalf("watches %v: want package:ioredis", kinds)
	}
	if got := hitPaths(h); !slices.Equal(got, []string{"docs/setup.md"}) {
		t.Errorf("hits in %v, want only docs/setup.md (not the ADR itself, not the design note)", got)
	}
	cs := h.Candidates()
	if len(cs) != 1 || cs[0].Rule != tripwires.RuleTripwireHit || cs[0].SubjectKey != watchRepoDecision {
		t.Errorf("candidates %+v", cs)
	}
}

// A person switching a suggested watch off removes its check but the row stays on the page (the stored suggestion
// is not the person's switch).
func TestTripwiresOverrideOffRemovesCheck(t *testing.T) {
	var id string
	h := watchWorld(t, func(repoID string) []ledgerview.DecisionTripwire {
		id = tripwires.WatchID(repoID, watchRepoDecision, tripwires.KindPackage, "ioredis")
		return []ledgerview.DecisionTripwire{
			{ID: id, DecisionKey: watchRepoDecision, Kind: "package", Pattern: "ioredis", Enabled: false, ActorID: "me", At: 5},
		}
	})
	runWatchEngine(t, h)
	if got := hitPaths(h); len(got) != 0 {
		t.Errorf("a switched-off watch still hit: %v", got)
	}
	var stored bool
	for _, r := range storedWatches(t, h) {
		stored = stored || r.ID == id
	}
	if !stored {
		t.Error("the suggestion row should still be stored: the person can switch it back on")
	}
}

// A person's own watch counts everywhere except the decision's own document, design notes included.
func TestTripwiresPersonWatchCountsInDesignNotes(t *testing.T) {
	h := watchWorld(t, func(string) []ledgerview.DecisionTripwire {
		return []ledgerview.DecisionTripwire{
			{ID: "w_mine", DecisionKey: watchRepoDecision, Kind: "package", Pattern: "looked", Enabled: true, ActorID: "me", At: 5},
		}
	})
	runWatchEngine(t, h)
	var inDesign bool
	for _, p := range hitPaths(h) {
		inDesign = inDesign || p == "docs/design/cache.md"
		if p == "docs/adr/0012.md" {
			t.Errorf("hit in the decision's own document")
		}
	}
	if !inDesign {
		t.Errorf("the person's own watch should hit the design note: %v", hitPaths(h))
	}
}

// Only accepted decisions with rejected or deferred options get suggestions; a chosen-only decision has none, and
// nothing is hit.
func TestTripwiresNoSuggestionsWithoutRejectedOptions(t *testing.T) {
	h := watchWorld(t, nil, adapter.DecisionOption{Ordinal: 1, Title: "ioredis", Outcome: adapter.OptionChosen})
	runWatchEngine(t, h)
	if rows := storedWatches(t, h); len(rows) != 0 {
		t.Errorf("rows %+v", rows)
	}
	if got := hitPaths(h); len(got) != 0 {
		t.Errorf("hits %v", got)
	}
}

// Running again replaces the snapshot's rows instead of piling them up.
func TestTripwiresRerunReplacesWatchRows(t *testing.T) {
	h := watchWorld(t, nil)
	runWatchEngine(t, h)
	first := storedWatches(t, h)
	runWatchEngine(t, h)
	if again := storedWatches(t, h); len(again) != len(first) || len(first) == 0 {
		t.Errorf("rows %d then %d", len(first), len(again))
	}
}

// At most MaxHitsPerDecision hits come from one decision, however many watches and documents match (each watch
// alone stops at MaxHitsPerTripwire, so three watches are needed to reach it). The watches are on paths, which need
// no judge (fq-05: a keyword hit is a finding only when a judge confirms it).
func TestTripwiresCapsHitsPerDecision(t *testing.T) {
	var docsMatching []derivetest.DocSpec
	for i := range tripwires.MaxHitsPerDecision + 20 {
		docsMatching = append(docsMatching, derivetest.DocSpec{
			Path: fmt.Sprintf("docs/g%03d.md", i), Intent: "guide_setup", Body: "# G\n\nuse binnacle here\n",
		})
	}
	h := derivetest.New(t, derivetest.Options{Ledger: &ledgerview.Rows{DecisionTripwires: []ledgerview.DecisionTripwire{
		{ID: "w1", DecisionKey: "adr:1", Kind: "path_glob", Pattern: "docs/g*.md", Enabled: true, ActorID: "me", At: 1},
		{ID: "w2", DecisionKey: "adr:1", Kind: "path_glob", Pattern: "docs/g0*.md", Enabled: true, ActorID: "me", At: 1},
		{ID: "w3", DecisionKey: "adr:1", Kind: "path_glob", Pattern: "docs/*.md", Enabled: true, ActorID: "me", At: 1},
	}}})
	h.Seed(docsMatching...)
	runWatchEngine(t, h)
	if n := len(h.Candidates()); n != tripwires.MaxHitsPerDecision {
		t.Errorf("%d candidates, want the cap %d", n, tripwires.MaxHitsPerDecision)
	}
}

// What the running app does today: no judge is wired to the engine, so a keyword watch matches a document and makes
// no finding (fq-05). With a judge that confirms the line, the same hit becomes a finding.
func TestTripwiresKeywordWatchMakesNoFindingWithoutAJudge(t *testing.T) {
	h := watchWorld(t, func(repoID string) []ledgerview.DecisionTripwire {
		return []ledgerview.DecisionTripwire{{
			ID: "w1", DecisionKey: watchRepoDecision, Kind: "keyword", Pattern: "looked", Enabled: true, ActorID: "me", At: 1,
		}}
	})
	runWatchEngine(t, h)
	// The design note says "looked"; the package watch on ioredis still hits docs/setup.md, which needs no judge.
	if got := hitPaths(h); slices.Contains(got, "docs/design/cache.md") {
		t.Errorf("a keyword watch with no judge made a finding in %v, want none", got)
	}
}

func TestTripwiresSpecDeclaresWatchTable(t *testing.T) {
	spec := tripwiresEngineOf(t).Spec()
	if !slices.Contains(spec.Writes, "decision_watches.watch_id") || spec.Layer != engine.L2 {
		t.Errorf("spec %+v", spec)
	}
	if !engine.IsL2("decision_watches.watch_id") {
		t.Error("decision_watches must be an L2 table")
	}
}
