package query

import (
	"context"
	"testing"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/store"
)

func TestImpactOverStores(t *testing.T) {
	spec := mustDoc(t, "docs/spec.md", "specification")
	node := engine.Node{Kind: engine.NodeDoc, ID: spec.Doc.String()}
	file := engine.Node{Kind: engine.NodeFile, ID: "src/x.go"}
	st := &ImpactStores{
		Graph:  fakeGraph{edges: []engine.Edge{{Src: node, Type: engine.EdgeReferences, Dst: file, Tier: engine.Direct, Confidence: 1}}},
		Docs:   fakeDocs{recs: []store.SnapshotDocumentRecord{spec}},
		Scores: fakeScores{recs: []store.DocScoreRecord{{Doc: spec.Doc, Authority: 90}}},
	}
	res, err := ImpactOver(context.Background(), st, &ImpactRequest{Paths: []string{"src/x.go"}, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Report.Direct) != 1 || res.Report.Direct[0].Doc.Path != "docs/spec.md" {
		t.Fatalf("direct %+v", res.Report.Direct)
	}
	if _, err := ImpactOver(context.Background(), st, &ImpactRequest{WorkingTree: "/x"}); err == nil {
		t.Fatal("working tree without a source accepted")
	}
	if _, err := ImpactOver(context.Background(), &ImpactStores{}, &ImpactRequest{}); err == nil {
		t.Fatal("empty stores accepted")
	}
}

func TestCheckPriorOver(t *testing.T) {
	r := fakeDecisions{c: store.PriorCorpus{Decisions: []store.DecisionRecord{{
		Key: "adr:0001", Title: "Use Redis for rate limiting", Status: store.DecisionRejected, Rationale: "no ops budget",
	}}}}
	got, truncated, err := CheckPriorOver(context.Background(), r, store.SnapshotKey{}, "use Redis for rate limiting", nil)
	if err != nil || len(got) != 1 || got[0].Key != "adr:0001" || truncated {
		t.Fatalf("got %+v %v", got, err)
	}
}
