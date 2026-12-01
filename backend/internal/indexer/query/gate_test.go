package query

import (
	"context"
	"testing"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/gate"
	"plumb.app/backend/internal/store"
)

func TestGateImpactedNamesSources(t *testing.T) {
	spec := mustDoc(t, "docs/spec.md", "specification")
	spec.LifecycleBase = "active"
	file := engine.Node{Kind: engine.NodeFile, ID: "src/x.go"}
	v := &graphView{
		graph: fakeGraph{edges: []engine.Edge{{
			Src: engine.Node{Kind: engine.NodeDoc, ID: spec.Doc.String()}, Type: engine.EdgeReferences, Dst: file, Tier: engine.Direct, Confidence: 1,
		}}},
		docs:  fakeDocs{recs: []store.SnapshotDocumentRecord{spec}},
		score: fakeScores{},
	}
	got, err := v.gateImpacted(context.Background(), store.SnapshotKey{}, []string{"src/x.go"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Path != "docs/spec.md" || got[0].Lifecycle != "active" || len(got[0].Sources) != 1 || got[0].Sources[0] != "src/x.go" {
		t.Fatalf("%+v", got)
	}
	res := gate.Evaluate(&gate.Input{Source: []string{"a.go", "b.go", "c.go", "d.go", "src/x.go"}, Impacted: got})
	if res.Outcome != gate.Warn {
		t.Fatalf("%+v", res)
	}
	c, err := gateCandidate(&res, &GateRequest{})
	if err != nil || len(c.Evidence) != 1 || c.Basis != engine.Inferred || c.Severity != engine.Medium {
		t.Fatalf("%+v %v", c, err)
	}
}

func TestSourcePathAndGenerated(t *testing.T) {
	if !isSourcePath("src/a.go") || isSourcePath("src/a_test.go") || isSourcePath("README.md") || isSourcePath("go.sum") {
		t.Fatal("classification")
	}
	g := generatedFromAttributes([]byte("# c\n*.pb.go linguist-generated\ngen/** linguist-generated=true\n"))
	if g == nil || !g("api/x.pb.go") || !g("gen/a/b.go") || g("src/a.go") {
		t.Fatal("generated")
	}
}
