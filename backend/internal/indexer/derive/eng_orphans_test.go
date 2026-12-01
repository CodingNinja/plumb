package derive_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/orphans"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/indexer/derive/derivetest"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
)

func orphansEngineOf(t *testing.T) derive.Engine {
	t.Helper()
	for _, e := range derive.Catalogue() {
		if e.Spec().Name == "orphans" {
			return e
		}
	}
	t.Fatal("the orphans engine is not registered")
	return nil
}

func TestOrphansSpecValidates(t *testing.T) {
	spec := orphansEngineOf(t).Spec()
	specs := []engine.Spec{
		spec, refsEngine(t).Spec(),
		writerOf("intent", engine.L1, "snapshot_documents.intent", "snapshot_documents.lifecycle_base"),
	}
	if _, err := engine.Validate(specs, engine.InputColumns()); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if spec.Layer != engine.L2 || len(spec.Rules) != 3 {
		t.Errorf("spec = %+v", spec)
	}
	for _, r := range spec.Rules {
		if !slices.Contains(spec.Writes, engine.CandidatesColumn(r)) {
			t.Errorf("%s: no candidates column in Writes", r)
		}
	}
}

// TestOrphansFindings seeds a README linking docs/guide.md, an island of two documents, a lonely document, a
// changelog, two session notes (one 40 days old at as_of, one 20) and an investigation that nothing links to, a
// superseded and an archived document, and two exact copies, with the links@1 edges written by hand. Session notes and
// investigations get only lifecycle.temporary_never_finalised@1; superseded, archived and copied documents get no
// orphan finding (decisions/m4-32-orphan-exemptions.md).
func TestOrphansFindings(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	for n, age := range map[int]time.Duration{5: 40 * 24 * time.Hour, 6: 20 * 24 * time.Hour} {
		c := storetest.IdxCommit(t, n, 0)
		c.Commit.CommittedAt = h.AsOf.Add(-age)
		h.SeedCommit(&c)
	}
	docs := h.Seed(
		derivetest.DocSpec{Path: "README.md", Intent: "readme"},
		derivetest.DocSpec{Path: "docs/guide.md", Intent: "guide_setup"},
		derivetest.DocSpec{Path: "docs/lonely.md", Intent: "guide_setup"},
		derivetest.DocSpec{Path: "island/x.md", Intent: "guide_setup"},
		derivetest.DocSpec{Path: "island/y.md", Intent: "guide_setup"},
		derivetest.DocSpec{Path: "CHANGELOG.md", Intent: "changelog"},
		derivetest.DocSpec{Path: "notes/old.md", Intent: "session_notes", Commit: 5},
		derivetest.DocSpec{Path: "notes/fresh.md", Intent: "session_notes", Commit: 6},
		derivetest.DocSpec{Path: "notes/probe.md", Intent: "investigation", Commit: 6},
		derivetest.DocSpec{Path: "docs/old-design.md", Intent: "guide_setup", LifecycleBase: "superseded"},
		derivetest.DocSpec{Path: "docs/attic.md", Intent: "guide_setup", LifecycleBase: "archived"},
		derivetest.DocSpec{Path: "copies/a.md", Intent: "guide_setup", Body: "# Same\n\nThe same words.\n"},
		derivetest.DocSpec{Path: "copies/b.md", Intent: "guide_setup", Body: "# Same\n\nThe same words.\n"},
	)
	uid := map[string]string{}
	for _, d := range docs {
		uid[d.Path.String()] = d.UID.String()
	}
	edge := func(from, to string) store.EdgeRecord {
		return store.EdgeRecord{Rule: "links@1", Layer: engine.L1, Edge: engine.Edge{
			Src: engine.Node{Kind: engine.NodeDoc, ID: uid[from]}, Type: engine.EdgeReferences,
			Dst:  engine.Node{Kind: engine.NodeDoc, ID: uid[to]},
			Tier: engine.Direct, Confidence: 1,
		}}
	}
	storetest.NoErr(t, h.Graph.Update(t.Context(), func(tx store.GraphTx) error {
		return tx.ReplaceRuleRows(h.Key, "links@1", engine.L1, slices.Values([]store.EdgeRecord{
			edge("README.md", "docs/guide.md"), edge("island/x.md", "island/y.md"), edge("island/y.md", "island/x.md"),
		}))
	}), "edges")

	spec := orphansEngineOf(t).Spec()
	storetest.NoErr(t, orphansEngineOf(t).Run(t.Context(), h.EnvFor(&spec)), "Run")
	var got []string
	for _, c := range h.Candidates() {
		if c.Subject.ID != uid[c.Subject.Path] || c.SubjectKey != c.Subject.ID || c.Basis != engine.Observed {
			t.Errorf("candidate %+v", c)
		}
		got = append(got, c.Rule.String()+" "+c.Subject.Path+" "+string(c.Severity))
	}
	slices.Sort(got)
	want := []string{
		"lifecycle.temporary_never_finalised@1 notes/old.md info",
		"orphan.no_inbound@1 docs/lonely.md low",
		"orphan.unreachable@1 docs/lonely.md info",
		"orphan.unreachable@1 island/x.md info",
		"orphan.unreachable@1 island/y.md info",
	}
	if !slices.Equal(got, want) {
		t.Errorf("findings\n got  %s\n want %s", strings.Join(got, "\n      "), strings.Join(want, "\n      "))
	}
	if orphans.TemporaryMaxAgeDays != 30 {
		t.Errorf("threshold changed: %d", orphans.TemporaryMaxAgeDays)
	}
}

func TestOrphansNeedsL2(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	spec := orphansEngineOf(t).Spec()
	env := h.EnvFor(&spec)
	env.L2 = nil
	if err := orphansEngineOf(t).Run(t.Context(), env); err == nil {
		t.Error("an L1 env must be refused")
	}
}
