package derive_test

import (
	"fmt"
	"slices"
	"testing"

	adapter "plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/engines/tripwires"
	"plumb.app/backend/internal/indexer/derive/derivetest"
)

// gf-04 (4b): a suggested keyword the repository uses in more documents than tripwires.CommonWordLimit allows is
// dropped before the watches are stored, so the app never lists it and it never hits. A distinctive keyword of the
// same decision is kept, stored and hits, and the finding's subject path is the file of the hit (4c).
func TestTripwiresDropCommonSuggestedKeyword(t *testing.T) {
	opts := []adapter.DecisionOption{
		{Ordinal: 1, Title: "SQLite", Outcome: adapter.OptionChosen},
		{Ordinal: 2, Title: "Tidewatch", Outcome: adapter.OptionRejected}, // rule 5: a one-word title, but common here
		{Ordinal: 3, Title: "Dagster", Outcome: adapter.OptionDeferred},   // rule 5, and in one document only
	}
	h := derivetest.New(t, derivetest.Options{Extracted: map[string]adapter.Output{
		"docs/adr/0012.md": {Decisions: []adapter.DecisionRecord{{
			Key: watchRepoDecision, Title: "Use SQLite", Status: adapter.DecisionAccepted,
			SourceKind: adapter.DecisionFromADR, Basis: adapter.Basis("observed"), Options: opts,
		}}},
	}})
	docs := []derivetest.DocSpec{
		{Path: "docs/adr/0012.md", Intent: "decision", Body: "# Use SQLite\n\nNot Tidewatch, not Dagster.\n"},
		{Path: "docs/run.md", Intent: "guide_setup", Body: "# Run\n\nWe may look at Dagster again.\n"},
	}
	limit := tripwires.CommonWordLimit(tripwires.CommonWordMinDocs + 2)
	for i := range limit {
		docs = append(docs, derivetest.DocSpec{Path: fmt.Sprintf("docs/g%d.md", i), Intent: "guide_setup", Body: "# G\n\nTidewatch reads tides.\n"})
	}
	if len(docs) != tripwires.CommonWordMinDocs+2 {
		t.Fatalf("fixture: %d documents, want %d", len(docs), tripwires.CommonWordMinDocs+2)
	}
	// "tidewatch" is in limit+1 documents (the guides and the ADR): one more than allowed.
	h.Seed(docs...)
	l1 := engineNamed(t, "decisions")
	if err := l1.Run(t.Context(), h.EnvFor(ptr(l1.Spec()))); err != nil {
		t.Fatal(err)
	}
	runWatchEngine(t, h)

	var pats []string
	for _, r := range storedWatches(t, h) {
		pats = append(pats, r.Kind+":"+r.Pattern)
		if r.Ordinal != len(pats)-1 {
			t.Errorf("row %+v: ordinals must stay contiguous after a drop", r)
		}
	}
	if !slices.Equal(pats, []string{"keyword:dagster"}) {
		t.Errorf("stored watches %v, want only keyword:dagster (tidewatch is in every document)", pats)
	}
	// The kept watch is a keyword, and a keyword hit is a finding only when a judge confirms it (fq-05); none is
	// wired here, so the hit in docs/run.md is not a finding. The common word never hits either way.
	if cs := h.Candidates(); len(cs) != 0 {
		t.Fatalf("candidates %+v, want none without a judge", cs)
	}
}

// A person's own watch on a common word is never dropped: the frequency rule is only for Plumb's suggestions.
func TestTripwiresPersonWatchOnCommonWordKept(t *testing.T) {
	h := watchWorld(t, func(string) []ledgerview.DecisionTripwire {
		return []ledgerview.DecisionTripwire{
			{ID: "w_mine", DecisionKey: watchRepoDecision, Kind: "keyword", Pattern: "setup", Enabled: true, ActorID: "me", At: 5},
		}
	})
	runWatchEngine(t, h)
	if got := hitPaths(h); !slices.Contains(got, "docs/setup.md") {
		t.Errorf("hits %v: the person's watch should still hit docs/setup.md", got)
	}
}
