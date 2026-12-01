package integration

import (
	"regexp"
	"strings"
	"testing"

	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport/m4env"
)

// TestGreenfieldIdeas is row 10 of the greenfield table (design/plans/greenfield-detection-report.md, WP0 and WP5):
// a decision's options are read once. No idea title ends in "Chosen", "Rejected" or "Deferred", the chosen option
// (SQLite) is not an idea, and the deferred option Dagster is one idea with status deferred and a related decision.
func TestGreenfieldIdeas(t *testing.T) {
	t.Parallel()
	env := greenfield(t, m4env.Options{})
	x, err := env.Files.Index(t.Context(), env.ID)
	storetest.NoErr(t, err, "Files.Index")
	ds, err := recindex.NewDecisions(x.DB(), env.ID.String())
	storetest.NoErr(t, err, "NewDecisions")
	ideas := pageAll(t, "Ideas", func(p store.Page) ([]store.IdeaRecord, store.Cursor, error) {
		return ds.Ideas(t.Context(), env.Key(t), store.IdeaFilter{}, p)
	})
	if len(ideas) == 0 {
		t.Fatal("no ideas at all: the decisions' options should give some")
	}

	polluted := regexp.MustCompile(`(?i)\b(chosen|rejected|deferred|accepted)$`)
	dagster := 0
	for i := range ideas {
		id := &ideas[i]
		if polluted.MatchString(strings.TrimSpace(id.Title)) {
			t.Errorf("idea title %q ends in an outcome word (key %s)", id.Title, id.Key)
		}
		if strings.EqualFold(id.Title, "SQLite") {
			t.Errorf("SQLite is the chosen option, not an idea: %+v", *id)
		}
		if strings.EqualFold(id.Title, "Dagster") {
			dagster++
			if id.Status != store.IdeaDeferred || id.RelatedDecision == "" {
				t.Errorf("Dagster: status %q, related decision %q; want deferred and a decision key", id.Status, id.RelatedDecision)
			}
		}
	}
	if dagster != 1 {
		t.Errorf("%d ideas titled Dagster, want exactly 1", dagster)
	}
}
