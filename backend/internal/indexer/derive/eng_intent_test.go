package derive_test

import (
	"maps"
	"slices"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/indexer/derive/derivetest"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
)

func intentEngine(t *testing.T) derive.Engine {
	t.Helper()
	for _, e := range derive.Catalogue() {
		if e.Spec().Name == "intent" {
			return e
		}
	}
	t.Fatal("the intent engine is not registered")
	return nil
}

func TestIntentSpecValidates(t *testing.T) {
	spec := intentEngine(t).Spec()
	if _, err := engine.Validate([]engine.Spec{spec}, engine.InputColumns()); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	for _, w := range spec.Writes {
		if w == "snapshot_documents.stance" || w == "snapshot_documents.lifecycle_base" {
			t.Errorf("intent writes %s, which the lifecycle engine owns", w)
		}
	}
	if spec.Layer != engine.L1 || len(spec.Rules) != 0 {
		t.Errorf("spec = %+v", spec)
	}
}

// amend rewrites the stored content of a seeded document (PutContent replaces by oid).
func amend(t *testing.T, h *derivetest.Harness, d derivetest.SeededDoc, fn func(*store.ContentRecord)) {
	t.Helper()
	c, err := h.Contents.Content(t.Context(), d.Content)
	storetest.NoErr(t, err, "Content")
	fn(&c)
	storetest.NoErr(t, h.Contents.Update(t.Context(), func(tx store.ContentTx) error { return tx.PutContent(&c) }), "PutContent")
}

func runIntent(t *testing.T, h *derivetest.Harness, dirty *derive.DirtySet) {
	t.Helper()
	spec := intentEngine(t).Spec()
	env := h.EnvFor(&spec)
	env.Dirty = dirty
	storetest.NoErr(t, intentEngine(t).Run(t.Context(), env), "Run")
}

func classes(t *testing.T, h *derivetest.Harness) map[core.DocUID]store.DocClassification {
	t.Helper()
	rows, _, err := h.Scores.Classifications(t.Context(), h.Key, store.Page{Limit: store.MaxLimit})
	storetest.NoErr(t, err, "Classifications")
	m := map[core.DocUID]store.DocClassification{}
	for _, r := range rows {
		m[r.Doc] = r
	}
	return m
}

func features(m map[string]float64) []store.ContentFeature {
	var fs []store.ContentFeature
	for _, name := range slices.Sorted(maps.Keys(m)) {
		fs = append(fs, store.ContentFeature{Name: name, Value: m[name]})
	}
	return fs
}

func TestIntentEngineClassifiesTheTelltaleDocuments(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	docs := h.Seed(
		derivetest.DocSpec{Path: "IMPLEMENTATION_PLAN.md", Stance: "future", LifecycleBase: "completed"},
		derivetest.DocSpec{Path: "CLAUDE.md"},
		derivetest.DocSpec{Path: "AGENTS.md"},
		derivetest.DocSpec{Path: "docs/decisions/0001-wal.md"},
		derivetest.DocSpec{Path: "docs/investigations/startup.md"},
		derivetest.DocSpec{Path: "docs/notes.md", Title: "Frontmatter doc"},
		derivetest.DocSpec{Path: "docs/random.md"},
	)
	amend(t, h, docs[5], func(c *store.ContentRecord) { c.Frontmatter = `{"type":"adr","title":"x"}` })
	runIntent(t, h, nil)
	got := classes(t, h)
	want := []struct {
		i      int
		intent string
		basis  string
	}{
		{0, "plan", "path"},
		{1, "agent_instructions", "path"},
		{2, "agent_instructions", "path"},
		{3, "decision", "path"},
		{4, "investigation", "path"},
		{5, "decision", "frontmatter"},
		{6, "other", "structure"},
	}
	for _, w := range want {
		c := got[docs[w.i].UID]
		if c.Intent != w.intent || c.IntentBasis != w.basis {
			t.Errorf("%s = %s/%s, want %s/%s", docs[w.i].Path, c.Intent, c.IntentBasis, w.intent, w.basis)
		}
	}
	if c := got[docs[0].UID]; c.IntentConfidence < 0.66 || c.IntentConfidence > 0.67 {
		t.Errorf("plan confidence = %v, want 2/3", c.IntentConfidence)
	}
	// Stance and lifecycle are the lifecycle engine's: the row's values pass through.
	if c := got[docs[0].UID]; c.Stance != "future" || c.LifecycleBase != "completed" {
		t.Errorf("stance/lifecycle not preserved: %+v", c)
	}
	if c := got[docs[1].UID]; c.Stance != store.DefaultStance || c.LifecycleBase != store.DefaultLifecycleBase || c.LifecycleBaseBasis != store.DefaultLifecycleBasis {
		t.Errorf("defaults not kept: %+v", c)
	}
}

func TestIntentEngineStructureAndOverrides(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	docs := h.Seed(
		derivetest.DocSpec{Path: "docs/a.md"}, derivetest.DocSpec{Path: "docs/gen.md"}, derivetest.DocSpec{Path: "docs/lfs.md"},
		derivetest.DocSpec{Path: "docs/de.md"}, derivetest.DocSpec{Path: "docs/en.md"}, derivetest.DocSpec{Path: "docs/bad.md"},
	)
	adr := features(map[string]float64{"adr_headings": 3.0, "task_density": 0.5, "version_headings": 1.0})
	amend(t, h, docs[0], func(c *store.ContentRecord) {
		c.StructureFeatures = features(map[string]float64{"version_headings": 4.0})
	})
	amend(t, h, docs[1], func(c *store.ContentRecord) { c.StructureFeatures = adr; c.GeneratedReason = "marker" })
	amend(t, h, docs[2], func(c *store.ContentRecord) {
		c.StructureFeatures = adr
		c.IsLFSPointer = true
		c.GeneratedReason = "marker"
	})
	amend(t, h, docs[3], func(c *store.ContentRecord) { c.StructureFeatures = adr; c.Language = "de" })
	amend(t, h, docs[4], func(c *store.ContentRecord) { c.StructureFeatures = adr; c.Language = "en" })
	amend(t, h, docs[5], func(c *store.ContentRecord) { c.Frontmatter = `{"type":` })
	// Malformed stored front matter counts as no front matter (m89-09 e: the adapter reports the parse error, not
	// intent): the run goes on and the document is classified by its structure alone.
	if err := intentEngine(t).Run(t.Context(), func() *derive.Env { s := intentEngine(t).Spec(); return h.EnvFor(&s) }()); err != nil {
		t.Fatalf("malformed frontmatter JSON must not fail the run: %v", err)
	}
	if c := classes(t, h)[docs[5].UID]; c.Intent != "other" || c.IntentBasis != "structure" {
		t.Errorf("bad front matter doc = %s/%s, want other/structure", c.Intent, c.IntentBasis)
	}
	amend(t, h, docs[5], func(c *store.ContentRecord) { c.Frontmatter = "" })
	runIntent(t, h, nil)
	got := classes(t, h)
	for _, w := range []struct {
		i      int
		intent string
		basis  string
		conf   float64
	}{
		{0, "changelog", "structure", 3.0 / 4},
		{1, "generated_reference", "structure", 1},
		{2, "lfs_pointer", "structure", 1},
		{3, "plan", "structure", 2.0 / 3},
		{4, "decision", "structure", 3.0 / 6},
	} {
		c := got[docs[w.i].UID]
		if c.Intent != w.intent || c.IntentBasis != w.basis || c.IntentConfidence != w.conf {
			t.Errorf("%s = %s/%s/%v, want %s/%s/%v", docs[w.i].Path, c.Intent, c.IntentBasis, c.IntentConfidence, w.intent, w.basis, w.conf)
		}
	}
}

func TestIntentEngineDirtyRunTouchesOnlyDirtyDocuments(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	docs := h.Seed(derivetest.DocSpec{Path: "README.md"}, derivetest.DocSpec{Path: "plans/p.md"})
	runIntent(t, h, derive.NewDirtySet([]core.DocUID{docs[1].UID}, nil))
	got := classes(t, h)
	if c, ok := got[docs[0].UID]; ok && c.Intent != store.DefaultIntent {
		t.Errorf("clean doc classified: %+v", c)
	}
	if got[docs[1].UID].Intent != "plan" {
		t.Errorf("dirty doc = %+v", got[docs[1].UID])
	}
	runIntent(t, h, nil)
	runIntent(t, h, nil) // idempotent
	got2 := classes(t, h)
	if got2[docs[0].UID].Intent != "readme" {
		t.Errorf("full run: %+v", got2[docs[0].UID])
	}
}
