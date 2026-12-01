package derive_test

import (
	"encoding/json/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/islands"
	"plumb.app/backend/internal/indexer/derive/derivetest"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
)

// islandsFixture is orphansAndIsland (APP_DESIGN §16): README -> docs/guide.md; three orphans; a four-document
// "legacy telemetry" island that links only among itself, last touched seven months before the as_of day.
func islandsFixture(t *testing.T) (*derivetest.Harness, map[string]derivetest.SeededDoc) {
	t.Helper()
	asOf := storetest.Epoch.Add(215 * 24 * time.Hour)
	h := derivetest.New(t, derivetest.Options{AsOf: asOf})
	old := storetest.IdxCommit(t, 2, 0)
	old.Commit.CommittedAt = storetest.Epoch
	h.SeedCommit(&old)
	recent := storetest.IdxCommit(t, 3, 0)
	recent.Commit.CommittedAt = asOf.Add(-24 * time.Hour)
	h.SeedCommit(&recent)
	telemetry := func(name string, c int) derivetest.DocSpec {
		return derivetest.DocSpec{
			Path: "docs/legacy-telemetry/" + name + ".md", Commit: c, Intent: "other",
			Sections: []derivetest.SectionSpec{{Heading: "Legacy telemetry " + name, Level: 2}},
		}
	}
	docs := h.Seed(
		derivetest.DocSpec{Path: "README.md", Commit: 3, Intent: "readme"},
		derivetest.DocSpec{Path: "docs/guide.md", Commit: 3, Intent: "guide_setup"},
		derivetest.DocSpec{Path: "docs/orphan-1.md", Commit: 3, Intent: "other"},
		derivetest.DocSpec{Path: "docs/orphan-2.md", Commit: 3, Intent: "other"},
		derivetest.DocSpec{Path: "docs/orphan-3.md", Commit: 3, Intent: "other"},
		telemetry("overview", 2), telemetry("collector", 2), telemetry("schema", 2), telemetry("retention", 3),
	)
	by := map[string]derivetest.SeededDoc{}
	for _, d := range docs {
		by[strings.TrimSuffix(strings.TrimPrefix(d.Path.String(), "docs/"), ".md")] = d
	}
	n := func(k string) string { return by["legacy-telemetry/"+k].UID.String() }
	storeLinks(t, h,
		putLinks(t, by["README"], engine.NodeDoc, by["guide"].UID.String()),
		putLinks(t, by["guide"], engine.NodeFile, "src/main.go"),
		putLinks(t, by["legacy-telemetry/overview"], engine.NodeDoc, n("collector"), n("schema")),
		putLinks(t, by["legacy-telemetry/schema"], engine.NodeDoc, n("retention")),
		putLinks(t, by["legacy-telemetry/retention"], engine.NodeFile, "src/telemetry.go"),
	)
	return h, by
}

func TestIslandsSpecNamesItsWrites(t *testing.T) {
	s := namedEngine(t, "islands").Spec()
	if s.Layer != engine.L2 || !slices.Equal(s.Rules, []engine.RuleID{islands.RuleIsland}) ||
		!slices.Contains(s.Writes, engine.CandidatesColumn(islands.RuleIsland)) || !slices.Contains(s.Writes, "islands.label") {
		t.Fatalf("spec = %+v", s)
	}
}

func TestIslandsSpecValidates(t *testing.T) {
	specs := []engine.Spec{
		namedEngine(t, "islands").Spec(), refsEngine(t).Spec(), namedEngine(t, "subsystems").Spec(), namedEngine(t, "subsystem_coverage").Spec(),
		writerOf("intent", engine.L1, "snapshot_documents.intent"),
		writerOf("freshness_scores", engine.L2, "doc_scores.freshness", "doc_scores.freshness_band"),
	}
	if _, err := engine.Validate(specs, engine.InputColumns()); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if _, err := engine.NewRuleSet(islands.Rules()); err != nil {
		t.Fatal(err)
	}
}

func TestIslandsOrphansAndIsland(t *testing.T) {
	h, by := islandsFixture(t)
	runNamed(t, h, "islands")

	rows, _, err := h.Scores.Islands(t.Context(), h.Key, store.Page{Limit: store.MaxLimit})
	storetest.NoErr(t, err, "Islands")
	if len(rows) != 1 {
		t.Fatalf("islands = %+v", rows)
	}
	isl := rows[0]
	asOf := storetest.Epoch.Add(215 * 24 * time.Hour)
	if isl.DocCount != 4 || !strings.Contains(isl.Label, "legacy telemetry") ||
		!isl.Oldest.Equal(storetest.Epoch) || !isl.Newest.Equal(asOf.Add(-24*time.Hour)) {
		t.Errorf("island = %+v", isl)
	}
	var expl struct {
		Rank    int `json:"rank"`
		Members []struct {
			Path string `json:"path"`
		} `json:"members"`
	}
	storetest.NoErr(t, json.Unmarshal([]byte(isl.Explanation), &expl), "explanation")
	if expl.Rank != 1 || len(expl.Members) != 4 {
		t.Errorf("explanation = %s", isl.Explanation)
	}

	// graph_components holds the two components with edges: README-guide and the island.
	var sizes []int
	for _, c := range []int{1, 2, 3} {
		nodes, _, err := h.Scores.Components(t.Context(), h.Key, c, store.Page{Limit: store.MaxLimit})
		storetest.NoErr(t, err, "Components")
		if len(nodes) > 0 {
			sizes = append(sizes, len(nodes))
		}
	}
	slices.Sort(sizes)
	if !slices.Equal(sizes, []int{2, 4}) {
		t.Errorf("component sizes = %v", sizes)
	}

	cands := h.Candidates()
	if len(cands) != 1 {
		t.Fatalf("candidates = %+v", cands)
	}
	c := cands[0]
	var members []string
	for _, k := range []string{"overview", "collector", "schema", "retention"} {
		members = append(members, by["legacy-telemetry/"+k].UID.String())
	}
	slices.Sort(members)
	var ev []string
	for i := range c.Evidence {
		ev = append(ev, c.Evidence[i].Path)
	}
	if c.Rule != islands.RuleIsland || c.Severity != engine.Info || c.Basis != engine.Observed || c.Subject.ID != members[0] ||
		len(ev) != 4 || !strings.Contains(c.Title, "legacy telemetry") {
		t.Errorf("candidate = %+v", c)
	}
	for _, p := range ev {
		if !strings.HasPrefix(p, "docs/legacy-telemetry/") {
			t.Errorf("evidence path %q", p)
		}
	}
}

func TestIslandsRunsAreIdentical(t *testing.T) {
	h, _ := islandsFixture(t)
	dump := func() string {
		rows, _, err := h.Scores.Islands(t.Context(), h.Key, store.Page{Limit: store.MaxLimit})
		storetest.NoErr(t, err, "Islands")
		b, err := json.Marshal(rows, json.Deterministic(true))
		storetest.NoErr(t, err, "marshal")
		return string(b)
	}
	runNamed(t, h, "islands")
	first := dump()
	runNamed(t, h, "islands")
	if dump() != first || len(h.Candidates()) == 0 {
		t.Error("a second run changed the islands")
	}
}

func TestIslandsEmptySnapshotClearsRows(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	h.Seed(derivetest.DocSpec{Path: "README.md", Intent: "readme"}, derivetest.DocSpec{Path: "docs/a.md", Intent: "other"})
	runNamed(t, h, "islands")
	rows, _, err := h.Scores.Islands(t.Context(), h.Key, store.Page{Limit: store.MaxLimit})
	storetest.NoErr(t, err, "Islands")
	if len(rows) != 0 || len(h.Candidates()) != 0 {
		t.Errorf("islands = %+v candidates = %+v", rows, h.Candidates())
	}
}

// A duplicates edge says two documents say the same thing, not that one leads to the other: duplicates are not an
// island (m4-32).
func TestIslandsIgnoreDuplicatesEdges(t *testing.T) {
	h, by := islandsFixture(t)
	dup := store.EdgeRecord{Rule: "duplication.near@2", Layer: engine.L1, Edge: engine.Edge{
		Src: engine.Node{Kind: engine.NodeDoc, ID: by["orphan-1"].UID.String()}, Type: engine.EdgeDuplicates,
		Dst:  engine.Node{Kind: engine.NodeDoc, ID: by["orphan-2"].UID.String()},
		Tier: engine.Direct, Confidence: 1,
	}}
	storetest.NoErr(t, h.Graph.Update(t.Context(), func(tx store.GraphTx) error {
		return tx.ReplaceRuleRows(h.Key, dup.Rule, engine.L1, slices.Values([]store.EdgeRecord{dup}))
	}), "store duplicates edge")
	runNamed(t, h, "islands")
	rows, _, err := h.Scores.Islands(t.Context(), h.Key, store.Page{Limit: store.MaxLimit})
	storetest.NoErr(t, err, "Islands")
	if len(rows) != 1 || rows[0].DocCount != 4 {
		t.Fatalf("two duplicates must not form an island: %+v", rows)
	}
}
