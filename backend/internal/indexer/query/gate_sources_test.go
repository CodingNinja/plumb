package query

import (
	"context"
	"slices"
	"testing"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/gate"
	"plumb.app/backend/internal/store"
)

// Outbound lists the fake's edges leaving src (the gate reads a document's links to name every changed file).
func (g fakeGraph) Outbound(_ context.Context, _ store.SnapshotKey, src engine.Node, _ store.Page) ([]store.EdgeRecord, store.Cursor, error) {
	var out []store.EdgeRecord
	for _, e := range g.edges {
		if e.Src == src {
			out = append(out, store.EdgeRecord{Edge: e})
		}
	}
	return out, "", nil
}

func TestGateImpactedNamesEveryLinkedChangedFile(t *testing.T) {
	readme := mustDoc(t, "README.md", "readme")
	readme.LifecycleBase = "active"
	doc := engine.Node{Kind: engine.NodeDoc, ID: readme.Doc.String()}
	var edges []engine.Edge
	for _, f := range []string{"src/a.go", "src/b.go", "src/c.go", "src/untouched.go"} {
		edges = append(edges, engine.Edge{Src: doc, Type: engine.EdgeReferences, Dst: engine.Node{Kind: engine.NodeFile, ID: f}, Tier: engine.Direct, Confidence: 1})
	}
	v := &graphView{graph: fakeGraph{edges: edges}, docs: fakeDocs{recs: []store.SnapshotDocumentRecord{readme}}, score: fakeScores{}}
	got, err := v.gateImpacted(context.Background(), store.SnapshotKey{}, []string{"src/a.go", "src/b.go", "src/c.go", "src/d.go"})
	if err != nil || len(got) != 1 {
		t.Fatalf("%+v %v", got, err)
	}
	if want := []string{"src/a.go", "src/b.go", "src/c.go"}; !slices.Equal(got[0].Sources, want) {
		t.Fatalf("sources = %v, want %v (every changed file the README links, nothing it links that did not change)", got[0].Sources, want)
	}
	res := gate.Evaluate(&gate.Input{Source: []string{"src/a.go", "src/b.go", "src/c.go", "src/d.go", "src/e.go"}, Impacted: got})
	if res.Outcome != gate.Warn || res.Waived() {
		t.Fatalf("%+v", res)
	}
	res = gate.Evaluate(&gate.Input{Source: []string{"src/a.go", "src/b.go", "src/c.go", "src/d.go", "src/e.go"}, Impacted: got, Acknowledged: true, Reason: "r"})
	if res.Outcome != gate.Pass || !res.Waived() {
		t.Fatalf("acknowledged: %+v", res)
	}
}
