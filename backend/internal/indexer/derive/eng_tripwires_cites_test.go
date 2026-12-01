package derive_test

import (
	"slices"
	"testing"

	"plumb.app/backend/internal/indexer/derive/derivetest"
)

// A sentence that names the decision it trips ("Use SQLite", or adr:0012) reports the decision and is not a hit; a
// sentence that uses the watched word without naming it still is. Through the whole engine, on invented documents.
func TestTripwiresSentenceNamingTheDecisionIsNotAHit(t *testing.T) {
	h := watchWorld(t, nil)
	h.Seed(
		derivetest.DocSpec{Path: "docs/report.md", Intent: "guide_setup",
			Body: "# Report\n\nCaches we compared, including 'Use SQLite' (it turned down ioredis, ADR-0012).\n"},
		derivetest.DocSpec{Path: "docs/ops.md", Intent: "guide_setup",
			Body: "# Ops\n\nOptions: ioredis is turned down in adr:0012.\nLater we may bring in ioredis for sessions.\n"},
	)
	runWatchEngine(t, h)
	got := hitPaths(h)
	if slices.Contains(got, "docs/report.md") {
		t.Errorf("a sentence naming the decision made a hit: %v", got)
	}
	if !slices.Contains(got, "docs/ops.md") {
		t.Errorf("a sentence using the word without naming the decision made no hit: %v", got)
	}
	for _, c := range h.Candidates() {
		for _, e := range c.Evidence {
			if e.Path == "docs/ops.md" && e.StartLine != 4 {
				t.Errorf("hit at line %d, want the sentence that does not name the decision (4)", e.StartLine)
			}
		}
	}
}
