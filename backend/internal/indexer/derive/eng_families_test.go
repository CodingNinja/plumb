package derive_test

import (
	"encoding/json/v2"
	"slices"
	"testing"
	"time"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/families"
	"plumb.app/backend/internal/engines/refs"
	"plumb.app/backend/internal/indexer/derive/derivetest"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
)

// putLinks stores links@1 edges (what the refs engine writes): from src to each target ("doc:<uid>", "file:<path>").
func putLinks(t *testing.T, src derivetest.SeededDoc, kind engine.NodeKind, ids ...string) []store.EdgeRecord {
	t.Helper()
	var out []store.EdgeRecord
	for _, id := range ids {
		out = append(out, store.EdgeRecord{Rule: refs.RuleLinks.String(), Layer: engine.L1, Edge: engine.Edge{
			Src: engine.Node{Kind: engine.NodeDoc, ID: src.UID.String()}, Type: engine.EdgeReferences,
			Dst:  engine.Node{Kind: kind, ID: id},
			Tier: engine.Direct, Confidence: 1,
			Evidence: &engine.Evidence{Kind: engine.EvidenceLink, Path: src.Path.String(), ContentOID: src.Content.String(), StartLine: 1, EndLine: 1, Excerpt: id},
		}})
	}
	return out
}

func storeLinks(t *testing.T, h *derivetest.Harness, rows ...[]store.EdgeRecord) {
	t.Helper()
	var all []store.EdgeRecord
	for _, r := range rows {
		all = append(all, r...)
	}
	storetest.NoErr(t, h.Graph.Update(t.Context(), func(tx store.GraphTx) error {
		return tx.ReplaceRuleRows(h.Key, refs.RuleLinks.String(), engine.L1, slices.Values(all))
	}), "store links")
}

func TestFamiliesSpecValidates(t *testing.T) {
	specs := []engine.Spec{
		namedEngine(t, "families").Spec(), refsEngine(t).Spec(), namedEngine(t, "subsystems").Spec(),
		writerOf("intent", engine.L1, "snapshot_documents.intent"),
	}
	ordered, err := engine.Validate(specs, engine.InputColumns())
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	pos := map[string]int{}
	for i, s := range ordered {
		pos[s.Name] = i
	}
	if pos["refs"] > pos["families"] || pos["intent"] > pos["families"] {
		t.Errorf("run order = %v", pos)
	}
	if s := namedEngine(t, "families").Spec(); s.Layer != engine.L1 || !slices.Equal(s.Rules, []engine.RuleID{families.RuleVersion, families.RuleSameTopic}) {
		t.Errorf("spec = %+v", s)
	}
}

// familyFixture seeds architectureFamily (docs/architecture.md, -new, -final, -final-v2; v2 has 7 inbound links and
// is the newest), a same-topic pair and a lonely document.
func familyFixture(t *testing.T) (*derivetest.Harness, map[string]derivetest.SeededDoc) {
	t.Helper()
	h := derivetest.New(t, derivetest.Options{})
	for n, at := range map[int]time.Duration{2: 1, 3: 2, 4: 3, 5: 4} {
		c := storetest.IdxCommit(t, n, 0)
		c.Commit.CommittedAt = storetest.Epoch.Add(at * 24 * time.Hour)
		h.SeedCommit(&c)
	}
	arch := func(p string, c int) derivetest.DocSpec {
		return derivetest.DocSpec{Path: p, Commit: c, Intent: "architecture"}
	}
	docs := h.Seed(
		arch("docs/architecture.md", 2), arch("docs/architecture-new.md", 3), arch("docs/architecture-final.md", 4),
		arch("docs/architecture-final-v2.md", 5),
		derivetest.DocSpec{Path: "docs/ingest-a.md", Commit: 2, Intent: "specification", Sections: []derivetest.SectionSpec{{Heading: "Sensor calibration", Level: 2}}},
		derivetest.DocSpec{Path: "docs/ingest-b.md", Commit: 2, Intent: "architecture", Sections: []derivetest.SectionSpec{{Heading: "Calibration of the sensor", Level: 2}}},
		derivetest.DocSpec{Path: "docs/ingest-c.md", Commit: 2, Intent: "plan", Sections: []derivetest.SectionSpec{{Heading: "Sensor calibration", Level: 2}}},
		derivetest.DocSpec{Path: "README.md", Commit: 2, Intent: "readme"},
		derivetest.DocSpec{Path: "docs/lonely.md", Commit: 2, Intent: "other"},
	)
	by := map[string]derivetest.SeededDoc{}
	for _, d := range docs {
		by[d.Path.String()] = d
	}
	return h, by
}

func TestFamiliesEdges(t *testing.T) {
	h, d := familyFixture(t)
	v2, base, fin := d["docs/architecture-final-v2.md"], d["docs/architecture.md"], d["docs/architecture-final.md"]
	readme := d["README.md"]
	var rows [][]store.EdgeRecord
	// v2 has seven inbound doc links, architecture.md three and -final one.
	srcs := []derivetest.SeededDoc{readme, d["docs/ingest-a.md"], d["docs/ingest-b.md"], d["docs/ingest-c.md"], d["docs/lonely.md"], base, fin}
	for _, s := range srcs {
		rows = append(rows, putLinks(t, s, engine.NodeDoc, v2.UID.String()))
	}
	for _, s := range srcs[:3] {
		rows = append(rows, putLinks(t, s, engine.NodeDoc, base.UID.String()))
	}
	// The same-topic pair references the same files; the plan references the same files but has another intent family.
	files := []string{"src/sensor.go", "src/offsets.go", "src/gain.go", "src/bus.go"}
	for _, n := range []string{"docs/ingest-a.md", "docs/ingest-b.md", "docs/ingest-c.md"} {
		rows = append(rows, putLinks(t, d[n], engine.NodeFile, files...))
	}
	storeLinks(t, h, rows...)
	runNamed(t, h, "families")

	version := graphEdges(t, h, families.RuleVersion)
	if len(version) != 3 {
		t.Fatalf("version edges = %d: %+v", len(version), version)
	}
	for i := range version {
		e := &version[i]
		det, err := families.ParseDetail(e.Edge.Evidence.Detail)
		storetest.NoErr(t, err, "ParseDetail")
		if e.Edge.Dst.ID != v2.UID.String() || e.Edge.Type != engine.EdgeDuplicates || e.Edge.Tier != engine.Structural ||
			e.Layer != engine.L1 || det.ClusterKind != "version_family" || det.Winner != v2.UID.String() ||
			len(det.Members) != 4 || det.Members[0].Path != "docs/architecture-final-v2.md" || det.Members[0].Inbound != 7 {
			t.Errorf("version edge = %+v detail = %+v", e, det)
		}
	}
	topic := graphEdges(t, h, families.RuleSameTopic)
	if len(topic) != 1 || topic[0].Edge.Src.ID != d["docs/ingest-b.md"].UID.String() || topic[0].Edge.Dst.ID != d["docs/ingest-a.md"].UID.String() {
		t.Fatalf("topic edges = %+v", topic)
	}
	det, err := families.ParseDetail(topic[0].Edge.Evidence.Detail)
	storetest.NoErr(t, err, "ParseDetail")
	if det.ClusterKind != "same_topic" || det.RefJaccard != 1 || det.HeadingCosine < 0.5 || det.IntentFamily != "design" {
		t.Errorf("topic detail = %+v", det)
	}

	// A second run gives the same rows.
	dump := func() string {
		b, err := json.Marshal(append(graphEdges(t, h, families.RuleVersion), graphEdges(t, h, families.RuleSameTopic)...), json.Deterministic(true))
		storetest.NoErr(t, err, "marshal")
		return string(b)
	}
	first := dump()
	runNamed(t, h, "families")
	if dump() != first {
		t.Error("a second run changed the edges")
	}
}

func TestFamiliesSkipsExemptAndLonelyDocuments(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	docs := h.Seed(
		derivetest.DocSpec{Path: "api/a.md", Intent: "generated_reference"},
		derivetest.DocSpec{Path: "api/a-new.md", Intent: "generated_reference"},
		derivetest.DocSpec{Path: "x/plan.md", Intent: "plan"},
		derivetest.DocSpec{Path: "x/plan-old.md", Intent: "plan"},
	)
	runNamed(t, h, "families")
	if e := graphEdges(t, h, families.RuleVersion); len(e) != 1 || e[0].Edge.Src.ID == docs[0].UID.String() || e[0].Edge.Src.ID == docs[1].UID.String() {
		t.Fatalf("exempt documents formed a family: %+v", e)
	}
	// A snapshot with no family has no edges.
	h2 := derivetest.New(t, derivetest.Options{})
	h2.Seed(derivetest.DocSpec{Path: "x/plan.md", Intent: "plan"})
	runNamed(t, h2, "families")
	if e := graphEdges(t, h2, families.RuleVersion); len(e) != 0 {
		t.Errorf("edges = %+v", e)
	}
}
