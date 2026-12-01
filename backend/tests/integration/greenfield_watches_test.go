package integration

import (
	"context"
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/engines/tripwires"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport/m4env"
)

// TestGreenfieldWatches asserts rows 8 and 9 of the WP0 table (design/plans/greenfield-detection-report.md, WP4):
// Plumb suggests a watch only for a distinctive term of a rejected or deferred option, never for an ordinary word the
// project's documents use everywhere, and the one hit says which document it is in.
func TestGreenfieldWatches(t *testing.T) {
	t.Parallel()
	// fq-05: a keyword hit is a finding only when a judge says the changed line contradicts the decision. The judge
	// here is a fake that confirms the lines that really reopen a rejected option (the Dagster one), by their text.
	env := greenfield(t, m4env.Options{Catalogue: withWatchJudge(dagsterJudge{})})
	key := env.Key(t)

	t.Run("row 8: suggested watches are distinctive terms", func(t *testing.T) {
		x, err := env.Files.Index(t.Context(), env.ID)
		storetest.NoErr(t, err, "Files.Index")
		views, err := recindex.NewViews(x.DB(), env.ID.String())
		storetest.NoErr(t, err, "NewViews")
		rows := pageAll(t, "AllDecisionWatches", func(p store.Page) ([]store.DecisionWatchRecord, store.Cursor, error) {
			return views.AllDecisionWatches(t.Context(), key, p)
		})
		var pats []string
		for _, r := range rows {
			pats = append(pats, r.Pattern)
		}
		for _, want := range []string{"timescaledb", "dagster", "rust"} {
			if !slices.Contains(pats, want) {
				t.Errorf("suggested watches %v: want %q", pats, want)
			}
		}
		for _, never := range []string{"files", "order", "another", "language", "storing"} {
			if slices.Contains(pats, never) {
				t.Errorf("suggested watches %v: %q is an ordinary word and must not be watched", pats, never)
			}
		}
	})

	t.Run("row 9: exactly one hit, the Dagster line, in its spec", func(t *testing.T) {
		hits := env.Findings(t, "decision.tripwire_hit@1")
		if len(hits) != 1 {
			for _, h := range hits {
				t.Logf("hit %q at %q", h.Title, h.Path)
			}
			t.Fatalf("%d decision.tripwire_hit findings, want exactly 1", len(hits))
		}
		h := hits[0]
		if h.Path != gfSpecWithDeletedPath {
			t.Errorf("subject_path %q, want %q", h.Path, gfSpecWithDeletedPath)
		}
		if !strings.Contains(strings.ToLower(h.Title), "dagster") {
			t.Errorf("hit %q is not the Dagster watch", h.Title)
		}
	})
}

// withWatchJudge is the registered engines with the tripwires engine given a judge for keyword hits.
func withWatchJudge(j tripwires.Judge) []derive.Engine {
	cat := derive.Catalogue()
	for i, e := range cat {
		if e.Spec().Name == "tripwires" {
			cat[i] = derive.NewTripwiresEngine(j)
		}
	}
	return cat
}

// dagsterJudge confirms only a changed line that names Dagster, quoting the decision's first sentence.
type dagsterJudge struct{}

func (dagsterJudge) Contradicts(_ context.Context, d tripwires.Decision, h tripwires.Hit, change string) (tripwires.Contradiction, bool, error) {
	if len(d.Sentences) == 0 || !strings.Contains(strings.ToLower(h.Excerpt+change), "dagster") {
		return tripwires.Contradiction{}, false, nil
	}
	return tripwires.Contradiction{Sentence: d.Sentences[0], Why: "the spec brings back Dagster, which this decision rejected"}, true, nil
}
