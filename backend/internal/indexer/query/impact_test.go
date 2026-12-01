package query

import (
	"context"
	"strings"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/store"
)

type fakeGraph struct {
	store.GraphReader
	edges []engine.Edge
}

func (g fakeGraph) Inbound(_ context.Context, _ store.SnapshotKey, dst engine.Node, _ store.Page) ([]store.EdgeRecord, store.Cursor, error) {
	var out []store.EdgeRecord
	for _, e := range g.edges {
		if e.Dst == dst {
			out = append(out, store.EdgeRecord{Edge: e})
		}
	}
	return out, "", nil
}

type fakeDocs struct {
	store.DocumentReader
	recs []store.SnapshotDocumentRecord
}

func (d fakeDocs) SnapshotDocuments(context.Context, store.SnapshotKey, store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
	return d.recs, "", nil
}

func (d fakeDocs) DocumentAt(_ context.Context, _ store.SnapshotKey, p core.RepoPath) (store.SnapshotDocumentRecord, error) {
	for _, r := range d.recs {
		if r.Path == p {
			return r, nil
		}
	}
	return store.SnapshotDocumentRecord{}, store.ErrNotFound
}

type fakeScores struct {
	store.ScoreReader
	recs []store.DocScoreRecord
}

func (s fakeScores) DocScores(context.Context, store.SnapshotKey, store.Page) ([]store.DocScoreRecord, store.Cursor, error) {
	return s.recs, "", nil
}

func mustDoc(t *testing.T, path, intent string) store.SnapshotDocumentRecord {
	t.Helper()
	p, err := core.ParseRepoPath(path)
	if err != nil {
		t.Fatal(err)
	}
	uid := core.BranchOnlyDocUID("r", p, "0123456789abcdef0123456789abcdef01234567")
	return store.SnapshotDocumentRecord{Doc: uid, Path: p, Intent: intent}
}

func TestImpactOverGraphView(t *testing.T) {
	spec := mustDoc(t, "docs/spec.md", "specification")
	plan := mustDoc(t, "docs/plan.md", "plan")
	node := func(r store.SnapshotDocumentRecord) engine.Node {
		return engine.Node{Kind: engine.NodeDoc, ID: r.Doc.String()}
	}
	file := engine.Node{Kind: engine.NodeFile, ID: "src/x.go"}
	v := &graphView{
		graph: fakeGraph{edges: []engine.Edge{
			{Src: node(spec), Type: engine.EdgeReferences, Dst: file, Tier: engine.Direct, Confidence: 1},
			{Src: node(plan), Type: engine.EdgeMentions, Dst: file, Tier: engine.Structural, Confidence: 0.8},
		}},
		docs: fakeDocs{recs: []store.SnapshotDocumentRecord{spec, plan}},
		score: fakeScores{recs: []store.DocScoreRecord{
			{Doc: spec.Doc, Authority: 90}, {Doc: plan.Doc, Authority: 40},
		}},
	}
	res, err := v.impact(context.Background(), store.SnapshotKey{}, nil, []string{"src/x.go"}, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Report.Direct) != 1 || res.Report.Direct[0].Doc.Path != "docs/spec.md" {
		t.Fatalf("direct %+v", res.Report.Direct)
	}
	if len(res.Report.Structural) != 1 || res.Report.Structural[0].Doc.Authority != 40 {
		t.Fatalf("structural %+v", res.Report.Structural)
	}
	if len(res.Seeds) != 1 {
		t.Fatalf("seeds %v", res.Seeds)
	}
}

func TestSimulateNeedsInputs(t *testing.T) {
	v := &graphView{}
	if _, err := v.simulate(context.Background(), store.SnapshotKey{}, &SimulateRequest{Path: "a"}); err == nil || !strings.Contains(err.Error(), "simulate needs") {
		t.Fatalf("got %v", err)
	}
}
