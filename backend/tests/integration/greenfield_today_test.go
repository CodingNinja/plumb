package integration

import (
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/engines/attention"
	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport/m4env"
)

// gfNewDocItems are the "new document" attention items of the working copy of an indexed greenfield repository.
func gfNewDocItems(t *testing.T, env *m4env.Env) []store.AttentionItem {
	t.Helper()
	x, err := env.Files.Index(t.Context(), env.ID)
	storetest.NoErr(t, err, "Files.Index")
	finds, err := recindex.NewFindings(x.DB(), env.ID.String())
	storetest.NoErr(t, err, "NewFindings")
	var out []store.AttentionItem
	for _, it := range pageAll(t, "AttentionItems", func(p store.Page) ([]store.AttentionItem, store.Cursor, error) {
		return finds.AttentionItems(t.Context(), env.Key(t), p)
	}) {
		if it.Kind == attention.KindNewDoc {
			out = append(out, it)
		}
	}
	return out
}

// TestGreenfieldToday asserts row 13 of the WP0 table (design/plans/greenfield-detection-report.md): with the
// repository's added-time after the last commit, no document is a "new document" item, because every document was
// already there when the repository was added. The other repository (added before the commits) shows the items are
// still raised for documents that arrive after the repository was added.
func TestGreenfieldToday(t *testing.T) {
	t.Parallel()

	t.Run("row 13: added after the last commit, no new document item", func(t *testing.T) {
		env := greenfield(t, m4env.Options{}) // as_of (and so the added-time) 2026-11-01, after the commits of 1-8 October
		if got := gfNewDocItems(t, env); len(got) != 0 {
			var paths []string
			for _, it := range got {
				paths = append(paths, it.ItemKey)
			}
			t.Errorf("%d new document items for documents that were already there: %s", len(got), strings.Join(paths, ", "))
		}
	})

	t.Run("added before the commits, the documents that arrive after are still new", func(t *testing.T) {
		env := greenfield(t, m4env.Options{AsOf: time.Date(2026, time.September, 15, 0, 0, 0, 0, time.UTC)})
		if len(gfNewDocItems(t, env)) == 0 {
			t.Error("no new document item for documents committed after the repository was added")
		}
	})
}
