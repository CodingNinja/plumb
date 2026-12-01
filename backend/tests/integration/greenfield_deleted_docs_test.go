package integration

import (
	"strings"
	"testing"

	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport/m4env"
)

// TestGreenfieldDeletedDocs asserts rows 1 and 2 of the WP0 table (design/plans/greenfield-detection-report.md):
// a document deleted on the branch is not a document of the branch, and no finding, score, idea or attention item
// names it.
func TestGreenfieldDeletedDocs(t *testing.T) {
	t.Parallel()
	env := greenfield(t, m4env.Options{})
	deleted := []string{"PLAN.md", "docs/old/setup.md"}

	t.Run("row 1: no snapshot document has a deleted path", func(t *testing.T) {
		docs := snapshotDocs(t, env.Env, env.Key(t))
		for _, p := range deleted {
			if r, ok := docs[p]; ok {
				t.Errorf("the working copy still lists %s (%s, diverges %s)", p, r.Status, r.Diverges)
			}
		}
		for _, p := range gfPaths {
			if _, ok := docs[p]; !ok {
				t.Errorf("the working copy has no document %s", p)
			}
		}
	})

	t.Run("row 2: nothing names a deleted document", func(t *testing.T) {
		for _, f := range env.Findings(t, "") {
			if f.Path == "PLAN.md" || strings.Contains(f.Title, "PLAN.md") {
				t.Errorf("finding %s names PLAN.md: %q at %q", f.Rule, f.Title, f.Path)
			}
		}
		x, err := env.Files.Index(t.Context(), env.ID)
		storetest.NoErr(t, err, "Files.Index")
		key := env.Key(t)
		// Scores are by document: every scored document must be a document of the working copy.
		docs := snapshotDocs(t, env.Env, key)
		live := map[string]bool{}
		for _, r := range docs {
			live[r.Doc.String()] = true
		}
		scores, err := recindex.NewScores(x.DB(), env.ID.String())
		storetest.NoErr(t, err, "NewScores")
		for _, s := range pageAll(t, "DocScores", func(p store.Page) ([]store.DocScoreRecord, store.Cursor, error) {
			return scores.DocScores(t.Context(), key, p)
		}) {
			if !live[s.Doc.String()] {
				t.Errorf("a score exists for %s, which is not a document of the working copy", s.Doc)
			}
		}
		finds, err := recindex.NewFindings(x.DB(), env.ID.String())
		storetest.NoErr(t, err, "NewFindings")
		for _, a := range pageAll(t, "AttentionItems", func(p store.Page) ([]store.AttentionItem, store.Cursor, error) {
			return finds.AttentionItems(t.Context(), key, p)
		}) {
			if strings.Contains(a.Payload, "PLAN.md") || strings.Contains(a.ItemKey, "PLAN.md") {
				t.Errorf("attention item %s names PLAN.md: %s", a.ItemKey, a.Payload)
			}
		}
		decs, err := recindex.NewDecisions(x.DB(), env.ID.String())
		storetest.NoErr(t, err, "NewDecisions")
		for _, i := range pageAll(t, "Ideas", func(p store.Page) ([]store.IdeaRecord, store.Cursor, error) {
			return decs.Ideas(t.Context(), key, store.IdeaFilter{}, p)
		}) {
			if strings.Contains(i.Title+i.Summary+i.RelatedPaths+i.SourceDocID, "PLAN.md") {
				t.Errorf("idea %q names PLAN.md", i.Title)
			}
		}
	})
}
