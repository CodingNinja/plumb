package derive_test

import (
	"encoding/json/v2"
	"errors"
	"slices"
	"testing"

	adapter "plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/sysgraph"
	"plumb.app/backend/internal/indexer/derive/derivetest"
	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
	"plumb.app/backend/internal/store/storetest"
)

// sysWorld: two systems (auth, billing), an ADR that belongs to billing by its folder, one link from auth's
// README to billing's README, and a decision recorded in the ADR.
//
//	services/auth/README.md -> ../billing/README.md
//	services/billing/adr/0001.md  (accepted decision adr:0001)
//	docs/adr/0002.md              (accepted decision adr:0002, in no system, member of auth)
type sysWorld struct {
	h    *derivetest.Harness
	docs []derivetest.SeededDoc
}

func newSysWorld(t *testing.T, withSystems bool) *sysWorld {
	t.Helper()
	dec := func(key string) adapter.Output {
		return adapter.Output{Decisions: []adapter.DecisionRecord{{
			Key: key, Title: key, Status: adapter.DecisionAccepted, SourceKind: adapter.DecisionFromADR,
			Basis: adapter.Basis("observed"),
		}}}
	}
	h := derivetest.New(t, derivetest.Options{Extracted: map[string]adapter.Output{
		"services/billing/adr/0001.md": dec("adr:0001"),
		"docs/adr/0002.md":             dec("adr:0002"),
	}})
	docs := h.Seed(
		derivetest.DocSpec{Path: "services/auth/README.md", Body: "# Sign-in\n\nsee billing\n", Links: []derivetest.LinkSpec{{Target: "../billing/README.md"}}},
		derivetest.DocSpec{Path: "services/billing/README.md", Body: "# Billing\n"},
		derivetest.DocSpec{Path: "services/billing/adr/0001.md", Body: "# ADR one\n", Intent: "decision"},
		derivetest.DocSpec{Path: "docs/adr/0002.md", Body: "# ADR two\n", Intent: "decision"},
	)
	w := &sysWorld{h: h, docs: docs}
	h.SeedResolutions(docs[0].Content, store.LinkResolution{
		Link: store.LinkKey{Ordinal: 0}, Status: store.LinkOK, TargetDoc: docs[1].UID, TargetFile: docs[1].Path,
	})
	storetest.NoErr(t, refsEngine(t).Run(t.Context(), h.EnvFor(ptr(refsEngine(t).Spec()))), "refs")
	if withSystems {
		w.putSystems(t)
	}
	return w
}

func (w *sysWorld) putSystems(t *testing.T) {
	t.Helper()
	x, err := w.h.Files.Index(t.Context(), w.h.RepoID)
	storetest.NoErr(t, err, "Files.Index")
	sw, err := recindex.NewSubsystems(x.DB(), w.h.RepoID.String())
	storetest.NoErr(t, err, "NewSubsystems")
	sys := func(key, title, root string) store.SubsystemRecord {
		return store.SubsystemRecord{
			Key: key, Title: title, TitleBasis: store.TitlePath, Kind: store.SubsystemDirectory,
			Status: store.SubsystemImplemented, Coverage: store.CoverageDocumented, RootPaths: []string{root},
			Derivation: store.Derivation{Rule: "test", Reasons: []string{"test"}},
		}
	}
	member := func(owner string, d derivetest.SeededDoc) store.MemberRecord {
		return store.MemberRecord{
			Owner: store.OwnerRef{Kind: store.OwnerSubsystem, Key: owner}, MemberKind: store.MemberDoc,
			MemberID: d.UID.String(), Weight: 1, Tier: engine.Direct.String(), Reason: "test",
		}
	}
	storetest.NoErr(t, sw.Update(t.Context(), func(tx store.SubsystemTx) error {
		return tx.ReplaceSubsystems(w.h.Key,
			slices.Values([]store.SubsystemRecord{sys("auth", "Sign-in", "services/auth"), sys("billing", "Billing", "services/billing")}),
			slices.Values([]store.MemberRecord{member("auth", w.docs[3])}))
	}), "ReplaceSubsystems")
}

func (w *sysWorld) run(t *testing.T, name string) {
	t.Helper()
	e := engineNamed(t, name)
	storetest.NoErr(t, e.Run(t.Context(), w.h.EnvFor(ptr(e.Spec()))), name)
}

func (w *sysWorld) decisionSystems(t *testing.T) map[string]string {
	t.Helper()
	x, err := w.h.Files.Index(t.Context(), w.h.RepoID)
	storetest.NoErr(t, err, "Files.Index")
	ds, err := recindex.NewDecisions(x.DB(), w.h.RepoID.String())
	storetest.NoErr(t, err, "NewDecisions")
	got, _, err := ds.Visible(t.Context(), w.h.Key, store.DecisionFilter{}, store.Page{})
	storetest.NoErr(t, err, "Visible")
	out := map[string]string{}
	for _, d := range got {
		out[d.Key] = d.Subsystem
	}
	return out
}

func (w *sysWorld) views(t *testing.T) *recindex.Views {
	t.Helper()
	x, err := w.h.Files.Index(t.Context(), w.h.RepoID)
	storetest.NoErr(t, err, "Files.Index")
	v, err := recindex.NewViews(x.DB(), w.h.RepoID.String())
	storetest.NoErr(t, err, "NewViews")
	return v
}

func TestSystemGraphSpecValidatesAndWritesL2Table(t *testing.T) {
	spec := engineNamed(t, "system_graph").Spec()
	if spec.Layer != engine.L2 || !engine.IsL2("system_graphs.graph") {
		t.Fatalf("spec %+v", spec)
	}
}

// pp-05: decisions.subsystem_key is written: a decision whose document is a member of a system belongs to it, else
// the system holding its folder; a decision in neither has none.
func TestDecisionsEngineWritesSubsystemKey(t *testing.T) {
	w := newSysWorld(t, true)
	w.run(t, "decisions")
	got := w.decisionSystems(t)
	if got["adr:0001"] != "billing" {
		t.Errorf("adr:0001 system = %q, want billing (by folder)", got["adr:0001"])
	}
	if got["adr:0002"] != "auth" {
		t.Errorf("adr:0002 system = %q, want auth (by membership, beats the missing folder)", got["adr:0002"])
	}
}

// A system that goes away clears the attribution on the next run.
func TestDecisionsEngineClearsRemovedSystem(t *testing.T) {
	w := newSysWorld(t, true)
	w.run(t, "decisions")
	x, _ := w.h.Files.Index(t.Context(), w.h.RepoID)
	sw, err := recindex.NewSubsystems(x.DB(), w.h.RepoID.String())
	storetest.NoErr(t, err, "NewSubsystems")
	storetest.NoErr(t, sw.Update(t.Context(), func(tx store.SubsystemTx) error {
		return tx.ReplaceSubsystems(w.h.Key, slices.Values([]store.SubsystemRecord(nil)), slices.Values([]store.MemberRecord(nil)))
	}), "empty systems")
	w.run(t, "decisions")
	for k, s := range w.decisionSystems(t) {
		if s != "" {
			t.Errorf("%s still in system %q after the systems went away", k, s)
		}
	}
}

func TestSystemGraphEngineStoresConnectionsAndDecisionCounts(t *testing.T) {
	w := newSysWorld(t, true)
	w.run(t, "decisions")
	w.run(t, "system_graph")
	rec, err := w.views(t).SystemGraph(t.Context(), w.h.Key)
	storetest.NoErr(t, err, "SystemGraph")
	var g struct {
		Edges []sysgraph.Edge `json:"edges"`
		More  int             `json:"more"`
	}
	storetest.NoErr(t, json.Unmarshal(rec.Graph, &g), "graph json")
	if len(g.Edges) != 1 || g.Edges[0].From != "auth" || g.Edges[0].To != "billing" || g.Edges[0].Count != 1 || g.More != 0 {
		t.Fatalf("graph %+v", g)
	}
	ev := g.Edges[0].Evidence
	if len(ev) != 1 || ev[0].DocPath != "services/auth/README.md" || ev[0].TargetPath != "services/billing/README.md" {
		t.Errorf("evidence %+v", ev)
	}
	var counts map[string]int
	storetest.NoErr(t, json.Unmarshal(rec.DecisionCounts, &counts), "counts json")
	if counts["billing"] != 1 || counts["auth"] != 1 {
		t.Errorf("decision counts %v", counts)
	}
	raw, err := w.views(t).SystemDecisionCounts(t.Context(), w.h.Key)
	storetest.NoErr(t, err, "SystemDecisionCounts")
	if string(raw) != string(rec.DecisionCounts) {
		t.Errorf("SystemDecisionCounts %s differs from the record's %s", raw, rec.DecisionCounts)
	}
	if rec.BuiltAt.IsZero() {
		t.Error("BuiltAt is empty")
	}
}

// Without systems the engine still writes a record, so the page can say "no connections" rather than "not
// computed": an empty graph and no counts. Running twice leaves one record.
func TestSystemGraphEngineWithoutSystemsWritesEmptyGraph(t *testing.T) {
	w := newSysWorld(t, false)
	if _, err := w.views(t).SystemGraph(t.Context(), w.h.Key); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("before the engine ran: %v, want ErrNotFound", err)
	}
	w.run(t, "system_graph")
	w.run(t, "system_graph")
	rec, err := w.views(t).SystemGraph(t.Context(), w.h.Key)
	storetest.NoErr(t, err, "SystemGraph")
	if string(rec.DecisionCounts) != "{}" {
		t.Errorf("counts %s", rec.DecisionCounts)
	}
	var g struct {
		Edges []sysgraph.Edge `json:"edges"`
	}
	storetest.NoErr(t, json.Unmarshal(rec.Graph, &g), "graph json")
	if g.Edges == nil || len(g.Edges) != 0 {
		t.Errorf("edges %v: want an empty list", g.Edges)
	}
}
