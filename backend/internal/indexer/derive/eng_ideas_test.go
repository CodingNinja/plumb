package derive_test

import (
	"testing"

	adapter "plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/indexer/derive/derivetest"
	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
	"plumb.app/backend/internal/store/storetest"
)

func ideasEngine(t *testing.T) derive.Engine {
	t.Helper()
	for _, e := range derive.Catalogue() {
		if e.Spec().Name == "ideas" {
			return e
		}
	}
	t.Fatal("the ideas engine is not registered")
	return nil
}

func TestIdeasSpecValidates(t *testing.T) {
	spec := ideasEngine(t).Spec()
	var specs []engine.Spec
	for _, e := range derive.Catalogue() {
		specs = append(specs, e.Spec())
	}
	if _, err := engine.Validate(specs, engine.InputColumns()); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if spec.Layer != engine.L1 {
		t.Errorf("layer = %s", spec.Layer)
	}
}

const ideasBody = "# Investigation\n\n## Alternatives considered\n\n" +
	"- Polling: chosen. Every five seconds.\n" +
	"- Subscriptions: deferred. Revisit once the BLE link supports notification batching.\n" +
	"- Hybrid of polling and push: rejected. Two code paths for one feed.\n"

func TestIdeasEngineWritesIdeas(t *testing.T) {
	path := "docs/investigations/live.md"
	h := derivetest.New(t, derivetest.Options{Extracted: map[string]adapter.Output{path: {
		Sections: []doc.Section{
			{Level: 1, Heading: "Investigation", Anchor: "investigation", Range: doc.SourceRange{StartLine: 1, EndLine: 7}, HeadingRange: doc.SourceRange{StartLine: 1, EndLine: 1}},
			{Level: 2, Heading: "Alternatives considered", Anchor: "alternatives-considered", Range: doc.SourceRange{StartLine: 3, EndLine: 7}, HeadingRange: doc.SourceRange{StartLine: 3, EndLine: 3}},
		},
	}}})
	h.Seed(derivetest.DocSpec{Path: path, Body: ideasBody})
	spec := ideasEngine(t).Spec()
	storetest.NoErr(t, ideasEngine(t).Run(t.Context(), h.EnvFor(&spec)), "Run")

	x, err := h.Files.Index(t.Context(), h.RepoID)
	storetest.NoErr(t, err, "Index")
	ds, err := recindex.NewDecisions(x.DB(), h.RepoID.String())
	storetest.NoErr(t, err, "NewDecisions")
	got, _, err := ds.Ideas(t.Context(), h.Key, store.IdeaFilter{}, store.Page{Limit: store.MaxLimit})
	storetest.NoErr(t, err, "Ideas")
	if len(got) != 2 {
		t.Fatalf("got %d ideas: %+v", len(got), got)
	}
	for _, i := range got {
		switch i.Title {
		case "Subscriptions":
			if i.Status != store.IdeaDeferred || i.RevisitWhen != "the BLE link supports notification batching" || i.SourceLine != 6 {
				t.Errorf("subscriptions: %+v", i)
			}
		case "Hybrid of polling and push":
			if i.Status != store.IdeaRejected || i.Basis != engine.Inferred {
				t.Errorf("hybrid: %+v", i)
			}
		default:
			t.Errorf("unexpected idea %q", i.Title)
		}
	}
}

func TestIdeasEngineRerunIsIdempotent(t *testing.T) {
	path := "docs/investigations/live.md"
	h := derivetest.New(t, derivetest.Options{Extracted: map[string]adapter.Output{path: {
		Sections: []doc.Section{
			{Level: 2, Heading: "Alternatives considered", Anchor: "alternatives-considered", Range: doc.SourceRange{StartLine: 3, EndLine: 7}, HeadingRange: doc.SourceRange{StartLine: 3, EndLine: 3}},
		},
	}}})
	h.Seed(derivetest.DocSpec{Path: path, Body: ideasBody})
	spec := ideasEngine(t).Spec()
	count := func() int {
		x, err := h.Files.Index(t.Context(), h.RepoID)
		storetest.NoErr(t, err, "Index")
		ds, err := recindex.NewDecisions(x.DB(), h.RepoID.String())
		storetest.NoErr(t, err, "NewDecisions")
		got, _, err := ds.Ideas(t.Context(), h.Key, store.IdeaFilter{}, store.Page{Limit: store.MaxLimit})
		storetest.NoErr(t, err, "Ideas")
		return len(got)
	}
	storetest.NoErr(t, ideasEngine(t).Run(t.Context(), h.EnvFor(&spec)), "Run 1")
	first := count()
	storetest.NoErr(t, ideasEngine(t).Run(t.Context(), h.EnvFor(&spec)), "Run 2")
	if first != 2 || count() != first {
		t.Errorf("ideas after run 1 = %d, after run 2 = %d, want 2 both times", first, count())
	}
}
