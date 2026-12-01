package knowledgesearch_test

import (
	"slices"
	"testing"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/knowledge"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/files"
	recindex "plumb.app/backend/internal/store/records/index"
)

// docsOf reads what the index holds of the scratch repository: each document's path, intent and authority label.
func docsOf(t *testing.T, h *harness, root string) (intents, labels map[string]string) {
	t.Helper()
	tg, err := knowledge.Resolve(t.Context(), h.env.Daemon, root)
	if err != nil {
		t.Fatal(err)
	}
	f, ok := tg.Repo.(interface{ IndexFile() *files.IndexFile })
	if !ok {
		t.Fatal("repository has no index file")
	}
	scores, err := recindex.NewScores(f.IndexFile().DB(), tg.Repo.ID().String())
	if err != nil {
		t.Fatal(err)
	}
	rows, _, err := tg.Repo.Readers().Documents.SnapshotDocuments(t.Context(), tg.Snapshot.Key, store.Page{}.Normalize())
	if err != nil {
		t.Fatal(err)
	}
	intents, labels = map[string]string{}, map[string]string{}
	for i := range rows {
		p := rows[i].Path.String()
		intents[p] = rows[i].Intent
		if l, ok, err := scores.AuthorityLabelOf(t.Context(), tg.Snapshot.Key, rows[i].Doc); err != nil {
			t.Fatal(err)
		} else if ok {
			labels[p] = string(l.Label)
		}
	}
	return intents, labels
}

func TestSearchIntentFilterKeepsOnlyThatIntent(t *testing.T) {
	h := newHarness(t)
	root := h.scratchRepo()
	intents, _ := docsOf(t, h, root)
	all := h.must(map[string]any{"repo_path": root, "query": "zebracorn"})
	if len(all.Results) < 2 {
		t.Fatalf("unfiltered results = %v", paths(&all))
	}
	want := intents[all.Results[0].Doc.Path]
	res := h.must(map[string]any{"repo_path": root, "query": "zebracorn", "intent": []string{want}})
	if len(res.Results) == 0 {
		t.Fatalf("intent %q found nothing", want)
	}
	for _, p := range paths(&res) {
		if intents[p] != want {
			t.Errorf("%s has intent %q, asked for %q", p, intents[p], want)
		}
	}
	none := h.must(map[string]any{"repo_path": root, "query": "zebracorn", "intent": []string{string(gen.IntentLfsPointer)}})
	if len(none.Results) != 0 {
		t.Errorf("an intent no document has returned %v", paths(&none))
	}
}

func TestSearchMinAuthorityDropsHitsBelow(t *testing.T) {
	h := newHarness(t)
	root := h.scratchRepo()
	_, labels := docsOf(t, h, root)
	order := []string{"source_of_truth", "current", "proposal", "working_notes", "historical", "superseded"}
	for min := range order {
		res := h.must(map[string]any{"repo_path": root, "query": "marmalade zebracorn", "min_authority": order[min]})
		for _, p := range paths(&res) {
			if r := slices.Index(order, labels[p]); r < 0 || r > min {
				t.Errorf("min_authority %s returned %s labelled %q", order[min], p, labels[p])
			}
		}
	}
	all := h.must(map[string]any{"repo_path": root, "query": "marmalade zebracorn"})
	if len(all.Results) == 0 {
		t.Fatal("absent parameters found nothing")
	}
}
