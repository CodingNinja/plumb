package derivetest_test

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/indexer/derive/derivetest"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
)

func doc(id string) engine.Node  { return engine.Node{Kind: engine.NodeDoc, ID: id} }
func file(id string) engine.Node { return engine.Node{Kind: engine.NodeFile, ID: id} }

func edge(rule string, src, dst engine.Node, typ engine.EdgeType) store.EdgeRecord {
	return store.EdgeRecord{
		Rule: rule, Layer: engine.L1,
		Edge: engine.Edge{Src: src, Dst: dst, Type: typ, Tier: engine.Direct, Confidence: 1, Evidence: &engine.Evidence{Kind: engine.EvidenceLink, Path: "x.md"}},
	}
}

func putEdges(t *testing.T, h *derivetest.Harness, rule string, layer engine.Layer, es ...store.EdgeRecord) error {
	t.Helper()
	return h.Graph.Update(t.Context(), func(tx store.GraphTx) error {
		return tx.ReplaceRuleRows(h.Key, rule, layer, slices.Values(es))
	})
}

func allEdges(t *testing.T, h *derivetest.Harness, f *store.EdgeFilter) []store.EdgeRecord {
	t.Helper()
	es, _, err := h.Graph.Edges(t.Context(), h.Key, *f, store.Page{})
	storetest.NoErr(t, err, "Edges")
	return es
}

func TestGraphReplaceIsPerRuleAndLayer(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	storetest.NoErr(t, putEdges(t, h, "links@1", engine.L1, edge("links@1", doc("a"), doc("b"), engine.EdgeReferences), edge("links@1", doc("a"), doc("c"), engine.EdgeReferences)), "put links")
	storetest.NoErr(t, putEdges(t, h, "dups@1", engine.L1, edge("dups@1", doc("a"), doc("b"), engine.EdgeDuplicates)), "put dups")
	storetest.NoErr(t, putEdges(t, h, "links@1", engine.L1, edge("links@1", doc("b"), doc("c"), engine.EdgeReferences)), "replace links")
	got := allEdges(t, h, &store.EdgeFilter{})
	if len(got) != 2 {
		t.Fatalf("edges = %+v, want the dups edge and the one new links edge", got)
	}
	if len(allEdges(t, h, &store.EdgeFilter{Rules: []string{"dups@1"}})) != 1 {
		t.Error("another rule's rows were touched")
	}
	// The same rule in another layer is another owner.
	storetest.NoErr(t, putEdges(t, h, "links@1", engine.L2), "empty L2 replace")
	if len(allEdges(t, h, &store.EdgeFilter{})) != 2 {
		t.Error("replacing the L2 rows removed L1 rows")
	}
}

func TestGraphReplaceFromTouchesOnlyDirtySources(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	storetest.NoErr(t, putEdges(t, h, "links@1", engine.L1, edge("links@1", doc("a"), doc("x"), engine.EdgeReferences), edge("links@1", doc("b"), doc("x"), engine.EdgeReferences)), "put")
	err := h.Graph.Update(t.Context(), func(tx store.GraphTx) error {
		return tx.ReplaceRuleRowsFrom(h.Key, "links@1", engine.L1, []engine.Node{doc("a")}, slices.Values([]store.EdgeRecord{edge("links@1", doc("a"), doc("y"), engine.EdgeReferences)}))
	})
	storetest.NoErr(t, err, "ReplaceRuleRowsFrom")
	got := allEdges(t, h, &store.EdgeFilter{})
	if len(got) != 2 || got[0].Edge.Dst != doc("y") || got[1].Edge.Src != doc("b") {
		t.Errorf("edges = %+v, want a->y and the untouched b->x", got)
	}
	err = h.Graph.Update(t.Context(), func(tx store.GraphTx) error {
		return tx.ReplaceRuleRowsFrom(h.Key, "links@1", engine.L1, []engine.Node{doc("a")}, slices.Values([]store.EdgeRecord{edge("links@1", doc("b"), doc("y"), engine.EdgeReferences)}))
	})
	if err == nil {
		t.Error("an edge outside the dirty sources was accepted")
	}
}

func TestGraphRejectsBadWritesAndWritesNothing(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	good := edge("links@1", doc("a"), doc("b"), engine.EdgeReferences)
	semantic := edge("links@1", doc("a"), doc("c"), engine.EdgeMentions)
	semantic.Edge.Tier = engine.Semantic
	badConf := edge("links@1", doc("a"), doc("d"), engine.EdgeMentions)
	badConf.Edge.Confidence = 1.5
	badType := edge("links@1", doc("a"), doc("e"), "NOPE")
	badKind := edge("links@1", engine.Node{Kind: "bogus", ID: "z"}, doc("e"), engine.EdgeMentions)
	cases := map[string][]store.EdgeRecord{
		"other rule":        {good, edge("dups@1", doc("a"), doc("z"), engine.EdgeReferences)},
		"duplicate key":     {good, good},
		"semantic no cache": {good, semantic},
		"confidence":        {good, badConf},
		"edge type":         {good, badType},
		"node kind":         {good, badKind},
	}
	for name, es := range cases {
		if err := putEdges(t, h, "links@1", engine.L1, es...); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if err := putEdges(t, h, "nonsense", engine.L1); err == nil {
		t.Error("unknown rule accepted")
	}
	if err := putEdges(t, h, "links@1", "L9"); err == nil {
		t.Error("unknown layer accepted")
	}
	if n := len(allEdges(t, h, &store.EdgeFilter{})); n != 0 {
		t.Errorf("%d edges written by rejected calls", n)
	}
	// A failing fn writes nothing either, even for calls before it.
	err := h.Graph.Update(t.Context(), func(tx store.GraphTx) error {
		storetest.NoErr(t, tx.ReplaceRuleRows(h.Key, "links@1", engine.L1, slices.Values([]store.EdgeRecord{good})), "first call")
		return store.ErrNotFound
	})
	if err == nil || len(allEdges(t, h, &store.EdgeFilter{})) != 0 {
		t.Errorf("fn error: err = %v, edges written", err)
	}
}

func TestGraphUnknownSnapshotIsNotFound(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	nope := store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/none"}
	err := h.Graph.Update(t.Context(), func(tx store.GraphTx) error {
		return tx.ReplaceRuleRows(nope, "links@1", engine.L1, slices.Values([]store.EdgeRecord{}))
	})
	if !isNotFound(err) {
		t.Errorf("write to an unknown snapshot = %v, want ErrNotFound", err)
	}
	if _, _, err := h.Graph.Edges(t.Context(), nope, store.EdgeFilter{}, store.Page{}); !isNotFound(err) {
		t.Errorf("read of an unknown snapshot = %v, want ErrNotFound", err)
	}
}

func TestGraphReadsAreSortedFilteredAndPaged(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	a, b, c := doc("a"), doc("b"), file("c")
	storetest.NoErr(t, putEdges(t, h, "links@1", engine.L1,
		edge("links@1", b, c, engine.EdgeReferences), edge("links@1", a, c, engine.EdgeReferences), edge("links@1", a, b, engine.EdgeReferences)), "put")
	storetest.NoErr(t, putEdges(t, h, "dups@1", engine.L1, edge("dups@1", a, b, engine.EdgeReferences)), "put dups")
	got := allEdges(t, h, &store.EdgeFilter{})
	var order []string
	for _, e := range got {
		order = append(order, e.Edge.Src.ID+">"+e.Edge.Dst.ID+" "+e.Rule)
	}
	if want := []string{"a>b dups@1", "a>b links@1", "a>c links@1", "b>c links@1"}; !slices.Equal(order, want) {
		t.Errorf("order = %v, want %v", order, want)
	}
	if got := allEdges(t, h, &store.EdgeFilter{Dst: &c}); len(got) != 2 {
		t.Errorf("Dst filter = %d edges, want 2", len(got))
	}
	// Paging with a limit of 1 walks every edge exactly once.
	var n int
	var cur store.Cursor
	for {
		es, next, err := h.Graph.Edges(t.Context(), h.Key, store.EdgeFilter{}, store.Page{Cursor: cur, Limit: 1})
		storetest.NoErr(t, err, "page")
		n += len(es)
		if next == "" {
			break
		}
		cur = next
	}
	if n != 4 {
		t.Errorf("paged %d edges, want 4", n)
	}
	if _, _, err := h.Graph.Edges(t.Context(), h.Key, store.EdgeFilter{}, store.Page{Cursor: "junk"}); err == nil {
		t.Error("a cursor the fake never issued was accepted")
	}
	out, _, _ := h.Graph.Outbound(t.Context(), h.Key, a, store.Page{})
	in, _, _ := h.Graph.Inbound(t.Context(), h.Key, c, store.Page{})
	if len(out) != 3 || len(in) != 2 {
		t.Errorf("Outbound(a) = %d, Inbound(c) = %d; want 3, 2", len(out), len(in))
	}
}

// chain builds a -> b -> c -> d with a shortcut a -> d of another type, and an island x - y.
func chain(t *testing.T, h *derivetest.Harness) {
	t.Helper()
	storetest.NoErr(t, putEdges(t, h, "links@1", engine.L1,
		edge("links@1", doc("a"), doc("b"), engine.EdgeReferences), edge("links@1", doc("b"), doc("c"), engine.EdgeReferences),
		edge("links@1", doc("c"), doc("d"), engine.EdgeReferences), edge("links@1", doc("a"), doc("d"), engine.EdgeMentions),
		edge("links@1", doc("x"), doc("y"), engine.EdgeReferences)), "put")
}

func TestGraphNeighbours(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	chain(t, h)
	reach, _, err := h.Graph.Neighbours(t.Context(), h.Key, doc("a"), store.Traversal{Direction: store.DirOut}, store.Page{})
	storetest.NoErr(t, err, "Neighbours")
	var got []string
	for _, r := range reach {
		got = append(got, fmt.Sprintf("%s%d", r.Node.ID, r.Depth))
	}
	// d is reached at depth 1 through the shortcut, not at depth 3.
	if want := []string{"b1", "d1", "c2"}; !slices.Equal(got, want) {
		t.Errorf("out reach = %v, want %v", got, want)
	}
	if reach[1].Via.Edge.Type != engine.EdgeMentions {
		t.Errorf("d reached via %s, want MENTIONS", reach[1].Via.Edge.Type)
	}
	in, _, _ := h.Graph.Neighbours(t.Context(), h.Key, doc("d"), store.Traversal{Direction: store.DirIn, MaxDepth: 1}, store.Page{})
	if len(in) != 2 {
		t.Errorf("in reach depth 1 = %d, want c and a", len(in))
	}
	typed, _, _ := h.Graph.Neighbours(t.Context(), h.Key, doc("a"), store.Traversal{Types: []engine.EdgeType{engine.EdgeReferences}}, store.Page{})
	if len(typed) != 3 {
		t.Errorf("REFERENCES-only reach = %d nodes, want b, c, d", len(typed))
	}
	if _, _, err := h.Graph.Neighbours(t.Context(), h.Key, doc("a"), store.Traversal{Direction: "sideways"}, store.Page{}); err == nil {
		t.Error("an invalid direction was accepted")
	}
}

func TestGraphPath(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	chain(t, h)
	p, ok, err := h.Graph.Path(t.Context(), h.Key, doc("a"), doc("d"), store.Traversal{})
	storetest.NoErr(t, err, "Path")
	if !ok || len(p) != 1 || p[0].Edge.Type != engine.EdgeMentions {
		t.Errorf("shortest path = %+v, %v; want the one-hop shortcut", p, ok)
	}
	p, ok, _ = h.Graph.Path(t.Context(), h.Key, doc("a"), doc("d"), store.Traversal{Types: []engine.EdgeType{engine.EdgeReferences}})
	if !ok || len(p) != 3 || p[0].Edge.Dst != doc("b") || p[2].Edge.Dst != doc("d") {
		t.Errorf("REFERENCES path = %+v, want a>b, b>c, c>d oldest hop first", p)
	}
	if _, ok, _ = h.Graph.Path(t.Context(), h.Key, doc("a"), doc("y"), store.Traversal{}); ok {
		t.Error("a path between components was found")
	}
	if _, ok, _ = h.Graph.Path(t.Context(), h.Key, doc("a"), doc("d"), store.Traversal{Types: []engine.EdgeType{engine.EdgeReferences}, MaxDepth: 2}); ok {
		t.Error("a path beyond MaxDepth was found")
	}
	if _, ok, _ = h.Graph.Path(t.Context(), h.Key, doc("d"), doc("a"), store.Traversal{Direction: store.DirOut}); ok {
		t.Error("an out-only path against the edge direction was found")
	}
}

func TestGraphComponentsAreNumberedBySmallestNode(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	chain(t, h)
	// Added in a different order than they sort: the numbering must not depend on it.
	storetest.NoErr(t, putEdges(t, h, "dups@1", engine.L1, edge("dups@1", file("f2"), file("f1"), engine.EdgeDuplicates)), "put")
	cn, _, err := h.Graph.ComponentNodes(t.Context(), h.Key, store.Traversal{}, store.Page{})
	storetest.NoErr(t, err, "ComponentNodes")
	var got []string
	for _, c := range cn {
		got = append(got, fmt.Sprintf("%d%s", c.Component, c.Node.ID))
	}
	want := []string{"0a", "0b", "0c", "0d", "1x", "1y", "2f1", "2f2"}
	if !slices.Equal(got, want) {
		t.Errorf("components = %v, want %v", got, want)
	}
}

func isNotFound(err error) bool { return err != nil && errors.Is(err, store.ErrNotFound) }
