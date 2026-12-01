package query

import (
	"context"
	"errors"
	"strconv"
	"testing"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/impact"
	"plumb.app/backend/internal/engines/linkres"
	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/store"
)

func docNode(r store.SnapshotDocumentRecord) engine.Node {
	return engine.Node{Kind: engine.NodeDoc, ID: r.Doc.String()}
}

// pagedGraph serves inbound edges in pages of size n, so paging and the per-node cap are exercised.
type pagedGraph struct {
	store.GraphReader
	edges []engine.Edge
	size  int
	calls int
	err   error
}

func (g *pagedGraph) Inbound(_ context.Context, _ store.SnapshotKey, dst engine.Node, p store.Page) ([]store.EdgeRecord, store.Cursor, error) {
	g.calls++
	if g.err != nil {
		return nil, "", g.err
	}
	var all []store.EdgeRecord
	for _, e := range g.edges {
		if e.Dst == dst {
			all = append(all, store.EdgeRecord{Edge: e})
		}
	}
	start := 0
	if p.Cursor != "" {
		start, _ = strconv.Atoi(string(p.Cursor))
	}
	end := min(start+g.size, len(all))
	var next store.Cursor
	if end < len(all) {
		next = store.Cursor(strconv.Itoa(end))
	}
	return all[start:end], next, nil
}

func TestImpactPathSeedsIncludeDocumentAtPath(t *testing.T) {
	spec := mustDoc(t, "docs/spec.md", "specification")
	other := mustDoc(t, "docs/other.md", "guide")
	v := &graphView{
		graph: fakeGraph{edges: []engine.Edge{
			{Src: docNode(other), Type: engine.EdgeReferences, Dst: docNode(spec), Tier: engine.Direct, Confidence: 1},
		}},
		docs:  fakeDocs{recs: []store.SnapshotDocumentRecord{spec, other}},
		score: fakeScores{},
	}
	res, err := v.impact(context.Background(), store.SnapshotKey{}, nil, []string{"docs/spec.md", "docs/spec.md", "not a valid\x00path"}, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	// file node and doc node for the path, deduped; the invalid path still seeds a file node only.
	if len(res.Seeds) != 3 {
		t.Fatalf("seeds %v", res.Seeds)
	}
	got := map[string]impact.Item{}
	for _, it := range res.Report.All() {
		got[it.Doc.Path] = it
	}
	if got["docs/spec.md"].Score != 1 {
		t.Fatalf("seed doc missing: %+v", got)
	}
	o := got["docs/other.md"]
	if o.Score < 0.599 || o.Score > 0.601 || o.Doc.Authority != store.DefaultAuthority {
		t.Fatalf("other %+v", o)
	}
}

func TestImpactLimitIsBounded(t *testing.T) {
	var recs []store.SnapshotDocumentRecord
	var edges []engine.Edge
	file := engine.Node{Kind: engine.NodeFile, ID: "src/x.go"}
	for i := range 5 {
		r := mustDoc(t, "docs/d"+strconv.Itoa(i)+".md", "guide")
		recs = append(recs, r)
		edges = append(edges, engine.Edge{Src: docNode(r), Type: engine.EdgeReferences, Dst: file, Tier: engine.Direct, Confidence: 1})
	}
	v := &graphView{graph: fakeGraph{edges: edges}, docs: fakeDocs{recs: recs}, score: fakeScores{}}
	res, err := v.impact(context.Background(), store.SnapshotKey{}, nil, []string{"src/x.go"}, 0, 3)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(res.Report.All()); n != 3 {
		t.Fatalf("limit 3 gave %d", n)
	}
	// Deterministic across runs.
	first := res.Report.All()
	for range 5 {
		again, _ := v.impact(context.Background(), store.SnapshotKey{}, nil, []string{"src/x.go"}, 0, 3)
		for i, it := range again.Report.All() {
			if it.Doc.Path != first[i].Doc.Path {
				t.Fatalf("run differs at %d", i)
			}
		}
	}
}

func TestImpactReadsInboundPages(t *testing.T) {
	var recs []store.SnapshotDocumentRecord
	var edges []engine.Edge
	file := engine.Node{Kind: engine.NodeFile, ID: "src/x.go"}
	for i := range 7 {
		r := mustDoc(t, "docs/p"+strconv.Itoa(i)+".md", "guide")
		recs = append(recs, r)
		edges = append(edges, engine.Edge{Src: docNode(r), Type: engine.EdgeReferences, Dst: file, Tier: engine.Direct, Confidence: 1})
	}
	g := &pagedGraph{edges: edges, size: 2}
	v := &graphView{graph: g, docs: fakeDocs{recs: recs}, score: fakeScores{}}
	res, err := v.impact(context.Background(), store.SnapshotKey{}, nil, []string{"src/x.go"}, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(res.Report.All()); n != 7 {
		t.Fatalf("paging lost edges: %d", n)
	}
}

func TestImpactGraphErrorPropagates(t *testing.T) {
	boom := errors.New("boom")
	v := &graphView{graph: &pagedGraph{err: boom, size: 1}, docs: fakeDocs{}, score: fakeScores{}}
	if _, err := v.impact(context.Background(), store.SnapshotKey{}, nil, []string{"src/x.go"}, 0, 0); !errors.Is(err, boom) {
		t.Fatalf("got %v", err)
	}
}

type fakeLinks map[string][]impact.Ref

func (f fakeLinks) Links(_ context.Context, p string) ([]impact.Ref, error) { return f[p], nil }

type errLinks struct{}

func (errLinks) Links(context.Context, string) ([]impact.Ref, error) { return nil, errors.New("links down") }

type treeOracle struct {
	linkres.Oracle
	files map[string]bool
}

func (o treeOracle) InTree(p string) (linkres.Availability, bool) { return linkres.OnDisk, o.files[p] }
func (o treeOracle) IsDir(string) bool                            { return false }
func (o treeOracle) CaseFold(string) []string                     { return nil }
func (o treeOracle) DefaultTreeHasExact(p string) bool            { return o.files[p] }
func (o treeOracle) IgnoredOnDisk(string) bool                    { return false }
func (o treeOracle) Anchors(string) (map[string]struct{}, bool)   { return nil, false }
func (o treeOracle) DocAt(string) string                          { return "" }
func (o treeOracle) Stems(string) []string                        { return nil }
func (o treeOracle) RenameSuccessor(string) (string, bool)        { return "", false }
func (o treeOracle) SymbolsNamed(string) []string                 { return nil }
func (o treeOracle) Commands() linkres.Commands                   { return linkres.Commands{} }
func (o treeOracle) PathsEndingWith(string) []string              { return nil }

func simFixture(t *testing.T) (*graphView, *SimulateRequest) {
	t.Helper()
	spec := mustDoc(t, "docs/spec.md", "specification")
	file := engine.Node{Kind: engine.NodeFile, ID: "src/x.go"}
	v := &graphView{
		graph: fakeGraph{edges: []engine.Edge{
			{Src: docNode(spec), Type: engine.EdgeReferences, Dst: file, Tier: engine.Direct, Confidence: 1},
		}},
		docs:  fakeDocs{recs: []store.SnapshotDocumentRecord{spec}},
		score: fakeScores{},
	}
	link := linkres.Link{Kind: doc.LinkInline, Raw: "[x](../src/x.go)", TargetPath: "../src/x.go", FromDocPath: "docs/spec.md"}
	return v, &SimulateRequest{
		Path:   "src/x.go",
		Oracle: treeOracle{files: map[string]bool{"src/x.go": true, "docs/spec.md": true}},
		Links:  fakeLinks{"docs/spec.md": {{Link: link, Line: 12}}},
	}
}

func TestSimulateRemoveBreaksReferrer(t *testing.T) {
	v, req := simFixture(t)
	r, err := v.simulate(context.Background(), store.SnapshotKey{}, req)
	if err != nil {
		t.Fatal(err)
	}
	if r.Rule != impact.RuleID || len(r.Broken) != 1 || r.Broken[0].DocPath != "docs/spec.md" || r.Broken[0].Line != 12 {
		t.Fatalf("%+v", r)
	}
	if len(r.Impact.Direct) != 1 || r.Impact.Direct[0].Doc.Path != "docs/spec.md" {
		t.Fatalf("impact %+v", r.Impact)
	}
}

func TestSimulateRenameCandidate(t *testing.T) {
	v, req := simFixture(t)
	req.RenameTo = "src/y.go"
	r, err := v.simulate(context.Background(), store.SnapshotKey{}, req)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Broken) != 1 || r.Broken[0].Candidate != "src/y.go" {
		t.Fatalf("%+v", r.Broken)
	}
}

func TestSimulateErrorsAndMissingInputs(t *testing.T) {
	v, req := simFixture(t)
	req.Links = errLinks{}
	if _, err := v.simulate(context.Background(), store.SnapshotKey{}, req); err == nil {
		t.Fatal("link source error swallowed")
	}
	for _, mod := range []func(*SimulateRequest){
		func(r *SimulateRequest) { r.Path = "" },
		func(r *SimulateRequest) { r.Oracle = nil },
		func(r *SimulateRequest) { r.Links = nil },
	} {
		_, r := simFixture(t)
		mod(r)
		if _, err := v.simulate(context.Background(), store.SnapshotKey{}, r); !errors.Is(err, ErrDeps) {
			t.Fatalf("got %v", err)
		}
	}
}

func TestSimulateNoReferrers(t *testing.T) {
	v, req := simFixture(t)
	req.Path = "src/lonely.go"
	r, err := v.simulate(context.Background(), store.SnapshotKey{}, req)
	if err != nil || len(r.Broken) != 0 || len(r.Impact.All()) != 0 {
		t.Fatalf("%+v %v", r, err)
	}
}
