package storetest

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"testing"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/store"
)

// GraphFixture is one backend's graph store over one repository's index.
type GraphFixture struct {
	Writer store.GraphWriter
	Reader store.GraphReader
	// Index is the index store of the same repository and database: the suite creates snapshots through it, and
	// reads the shared change feed.
	Index IndexFixture
}

// RunGraphStore runs the store.GraphWriter and store.GraphReader contract against fresh fixtures from open.
func RunGraphStore(t *testing.T, open func(t *testing.T) GraphFixture) {
	cases := []struct {
		name string
		run  func(*testing.T, *GraphFixture)
	}{
		{"RoundTrip", gtRoundTrip},
		{"ReplaceIsolationBetweenRules", gtRuleIsolation},
		{"ReplaceIsolationBetweenLayers", gtLayerIsolation},
		{"ReplaceIsolationBetweenSnapshots", gtSnapshotIsolation},
		{"ReplacePerSource", gtPerSource},
		{"EdgesPagedWithTies", gtPaged},
		{"Filters", gtFilters},
		{"Traversals", gtTraversals},
		{"OneFeedRowPerReplace", gtFeedRows},
		{"RolledBackUnitLeavesNoFeedRow", gtRollback},
		{"InvalidInput", gtInvalid},
		{"SemanticEdgeRefused", gtSemantic},
		{"NoRowIDsInExportedTypes", gtNoRowIDs},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			fx := open(t)
			GraphSetup(t, &fx)
			c.run(t, &fx)
		})
	}
}

var (
	gtDefault = store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/main"}
	gtFeature = store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/feature"}
)

// GraphSetup creates the snapshots the suite uses (the default and a feature branch); exported for backend tests that
// need the same fixture. It creates the default snapshot (view primary) and the feature snapshot.
func GraphSetup(t *testing.T, f *GraphFixture) {
	t.Helper()
	def, branch, _, _ := idxSnapshotSetup(t, f.Index)
	idxUpdate(t, f.Index, "snapshots", func(tx store.IndexTx) error {
		return errors.Join(tx.UpsertSnapshot(def), tx.UpsertSnapshot(branch))
	})
}

func gtDoc(n int) engine.Node {
	return engine.Node{Kind: engine.NodeDoc, ID: fmt.Sprintf("doc-%04d", n)}
}

func gtFile(n int) engine.Node {
	return engine.Node{Kind: engine.NodeFile, ID: fmt.Sprintf("src/f%04d.go", n)}
}

// gtEdge is a direct edge of rule and layer L1 without evidence.
func gtEdge(rule string, src engine.Node, typ engine.EdgeType, dst engine.Node) store.EdgeRecord {
	return store.EdgeRecord{
		Edge: engine.Edge{Src: src, Type: typ, Dst: dst, Tier: engine.Direct, Confidence: 0.9},
		Rule: rule, Layer: engine.L1,
	}
}

func gtEvidence(e store.EdgeRecord, line int) store.EdgeRecord { //nolint:gocritic // hugeParam: a test builder.
	e.Edge.Evidence = &engine.Evidence{
		Kind: engine.EvidenceLink, Path: "docs/a.md", ContentOID: "c0", StartLine: line, EndLine: line + 1,
		Excerpt: "see [x](y)", Detail: []byte(`{"k":1}`),
	}
	return e
}

func gtReplace(t *testing.T, f *GraphFixture, key store.SnapshotKey, rule string, layer engine.Layer, edges ...store.EdgeRecord) {
	t.Helper()
	NoErr(t, gtReplaceErr(t, f, key, rule, layer, edges...), "ReplaceRuleRows")
}

func gtReplaceErr(t *testing.T, f *GraphFixture, key store.SnapshotKey, rule string, layer engine.Layer, edges ...store.EdgeRecord) error {
	return f.Writer.Update(t.Context(), func(tx store.GraphTx) error {
		return tx.ReplaceRuleRows(key, rule, layer, slices.Values(edges))
	})
}

//nolint:gocritic // hugeParam: a test helper called with literals.
func gtAll(t *testing.T, f *GraphFixture, key store.SnapshotKey, flt store.EdgeFilter, limit int) []store.EdgeRecord {
	t.Helper()
	return idxAll(t, limit, func(p store.Page) ([]store.EdgeRecord, store.Cursor, error) {
		return f.Reader.Edges(t.Context(), key, flt, p)
	})
}

//nolint:gocritic // hugeParam: a test helper called with literals.
func gtCount(t *testing.T, f *GraphFixture, key store.SnapshotKey, flt store.EdgeFilter) int {
	t.Helper()
	return len(gtAll(t, f, key, flt, 500))
}

func gtRoundTrip(t *testing.T, f *GraphFixture) {
	a := gtEvidence(gtEdge("links@1", gtDoc(1), engine.EdgeReferences, gtFile(1)), 7)
	b := gtEdge("links@1", gtDoc(1), engine.EdgeMentions, gtDoc(2))
	b.Edge.Tier, b.Edge.Confidence = engine.Structural, 0.5
	gtReplace(t, f, gtDefault, "links@1", engine.L1, b, a)
	got := gtAll(t, f, gtDefault, store.EdgeFilter{}, 10)
	if len(got) != 2 {
		t.Fatalf("Edges returned %d, want 2", len(got))
	}
	// Order: source, type, destination: MENTIONS before REFERENCES.
	if !reflect.DeepEqual(got[0], b) || !reflect.DeepEqual(got[1], a) {
		t.Fatalf("round trip differs:\n got %+v\nwant %+v and %+v", got, b, a)
	}
	src := gtDoc(1)
	out, _, err := f.Reader.Outbound(t.Context(), gtDefault, src, store.Page{})
	NoErr(t, err, "Outbound")
	in, _, err := f.Reader.Inbound(t.Context(), gtDefault, gtFile(1), store.Page{})
	NoErr(t, err, "Inbound")
	if len(out) != 2 || len(in) != 1 || !reflect.DeepEqual(in[0], a) {
		t.Fatalf("Outbound %d, Inbound %d (%+v)", len(out), len(in), in)
	}
	// Replacing with the same rows again changes nothing.
	gtReplace(t, f, gtDefault, "links@1", engine.L1, a, b)
	if again := gtAll(t, f, gtDefault, store.EdgeFilter{}, 10); !reflect.DeepEqual(again, got) {
		t.Fatalf("an idempotent replace changed the rows: %+v", again)
	}
	// An empty replace removes the rule's rows.
	gtReplace(t, f, gtDefault, "links@1", engine.L1)
	if n := gtCount(t, f, gtDefault, store.EdgeFilter{}); n != 0 {
		t.Fatalf("%d edges after an empty replace", n)
	}
}

func gtRuleIsolation(t *testing.T, f *GraphFixture) {
	gtReplace(t, f, gtDefault, "links@1", engine.L1,
		gtEvidence(gtEdge("links@1", gtDoc(1), engine.EdgeReferences, gtFile(1)), 1),
		gtEdge("links@1", gtDoc(2), engine.EdgeReferences, gtFile(1)))
	gtReplace(t, f, gtDefault, "implements@1", engine.L1,
		gtEvidence(gtEdge("implements@1", gtFile(1), engine.EdgeImplements, gtDoc(1)), 3))
	gtReplace(t, f, gtDefault, "links@1", engine.L1, gtEdge("links@1", gtDoc(3), engine.EdgeReferences, gtFile(2)))
	if got := gtAll(t, f, gtDefault, store.EdgeFilter{Rules: []string{"links@1"}}, 10); len(got) != 1 || got[0].Edge.Src != gtDoc(3) {
		t.Fatalf("links@1 after its replace = %+v", got)
	}
	other := gtAll(t, f, gtDefault, store.EdgeFilter{Rules: []string{"implements@1"}}, 10)
	if len(other) != 1 || other[0].Edge.Evidence == nil || other[0].Edge.Evidence.StartLine != 3 {
		t.Fatalf("implements@1 was disturbed by another rule's replace: %+v", other)
	}
	// The same natural key under two rules is two edges.
	gtReplace(t, f, gtDefault, "links@1", engine.L1, gtEdge("links@1", gtFile(1), engine.EdgeImplements, gtDoc(1)))
	if n := gtCount(t, f, gtDefault, store.EdgeFilter{Src: &engine.Node{Kind: engine.NodeFile, ID: gtFile(1).ID}}); n != 2 {
		t.Fatalf("two rules with one natural key gave %d edges, want 2", n)
	}
}

func gtLayerIsolation(t *testing.T, f *GraphFixture) {
	l2 := gtEdge("verify@1", gtDoc(1), engine.EdgeVerifiedAgainst, gtFile(1))
	l2.Layer = engine.L2
	gtReplace(t, f, gtDefault, "verify@1", engine.L2, l2)
	gtReplace(t, f, gtDefault, "links@1", engine.L1, gtEdge("links@1", gtDoc(2), engine.EdgeReferences, gtFile(1)))
	gtReplace(t, f, gtDefault, "links@1", engine.L1) // L1 pass empties its rows
	got := gtAll(t, f, gtDefault, store.EdgeFilter{}, 10)
	if len(got) != 1 || got[0].Layer != engine.L2 || !reflect.DeepEqual(got[0], l2) {
		t.Fatalf("after an L1 replace the L2 rows are %+v, want %+v", got, l2)
	}
	// One rule id in two layers keeps each layer's rows apart.
	gtReplace(t, f, gtDefault, "verify@1", engine.L1, gtEdge("verify@1", gtDoc(5), engine.EdgeReferences, gtFile(5)))
	gtReplace(t, f, gtDefault, "verify@1", engine.L2)
	got = gtAll(t, f, gtDefault, store.EdgeFilter{}, 10)
	if len(got) != 1 || got[0].Layer != engine.L1 || got[0].Edge.Src != gtDoc(5) {
		t.Fatalf("an L2 replace of a rule left %+v, want its L1 row", got)
	}
	// The layer on the record, when set, must match the call.
	err := gtReplaceErr(t, f, gtDefault, "verify@1", engine.L2, gtEdge("verify@1", gtDoc(1), engine.EdgeVerifiedAgainst, gtFile(1)))
	if err == nil {
		t.Fatal("an L1 record in an L2 replace was accepted")
	}
}

func gtSnapshotIsolation(t *testing.T, f *GraphFixture) {
	gtReplace(t, f, gtDefault, "links@1", engine.L1, gtEdge("links@1", gtDoc(1), engine.EdgeReferences, gtFile(1)))
	gtReplace(t, f, gtFeature, "links@1", engine.L1, gtEdge("links@1", gtDoc(2), engine.EdgeReferences, gtFile(2)), gtEdge("links@1", gtDoc(3), engine.EdgeReferences, gtFile(3)))
	gtReplace(t, f, gtFeature, "links@1", engine.L1)
	if gtCount(t, f, gtDefault, store.EdgeFilter{}) != 1 || gtCount(t, f, gtFeature, store.EdgeFilter{}) != 0 {
		t.Fatal("a replace in one snapshot touched another")
	}
	unknown := store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/none"}
	_, _, err := f.Reader.Edges(t.Context(), unknown, store.EdgeFilter{}, store.Page{})
	IsErr(t, err, store.ErrNotFound, "Edges of an unknown snapshot")
	IsErr(t, gtReplaceErr(t, f, unknown, "links@1", engine.L1), store.ErrNotFound, "replace in an unknown snapshot")
}

func gtPerSource(t *testing.T, f *GraphFixture) {
	var all []store.EdgeRecord
	for d := range 4 {
		for k := range 3 {
			all = append(all, gtEvidence(gtEdge("links@1", gtDoc(d), engine.EdgeReferences, gtFile(k)), d*10+k))
		}
	}
	gtReplace(t, f, gtDefault, "links@1", engine.L1, all...)
	gtReplace(t, f, gtDefault, "mentions@1", engine.L1, gtEdge("mentions@1", gtDoc(1), engine.EdgeMentions, gtDoc(2)))
	// Doc 1 now links one file; doc 2 loses all its links; docs 0 and 3 stay.
	fresh := gtEvidence(gtEdge("links@1", gtDoc(1), engine.EdgeReferences, gtFile(9)), 99)
	NoErr(t, f.Writer.Update(t.Context(), func(tx store.GraphTx) error {
		return tx.ReplaceRuleRowsFrom(gtDefault, "links@1", engine.L1, []engine.Node{gtDoc(1), gtDoc(2)}, slices.Values([]store.EdgeRecord{fresh}))
	}), "ReplaceRuleRowsFrom")
	got := gtAll(t, f, gtDefault, store.EdgeFilter{Rules: []string{"links@1"}}, 100)
	perSrc := map[string]int{}
	for i := range got {
		perSrc[got[i].Edge.Src.ID]++
	}
	want := map[string]int{gtDoc(0).ID: 3, gtDoc(1).ID: 1, gtDoc(3).ID: 3}
	if !maps.Equal(perSrc, want) {
		t.Fatalf("edges per source = %v, want %v", perSrc, want)
	}
	if !slices.ContainsFunc(got, func(e store.EdgeRecord) bool { return reflect.DeepEqual(e, fresh) }) {
		t.Fatal("the new edge of the replaced source is missing")
	}
	if gtCount(t, f, gtDefault, store.EdgeFilter{Rules: []string{"mentions@1"}}) != 1 {
		t.Fatal("a per-source replace touched another rule")
	}
	// An edge outside the replaced sources is rejected and nothing changes.
	err := f.Writer.Update(t.Context(), func(tx store.GraphTx) error {
		return tx.ReplaceRuleRowsFrom(gtDefault, "links@1", engine.L1, []engine.Node{gtDoc(1)},
			slices.Values([]store.EdgeRecord{gtEdge("links@1", gtDoc(0), engine.EdgeReferences, gtFile(9))}))
	})
	if err == nil {
		t.Fatal("an edge outside the replaced sources was accepted")
	}
	if n := gtCount(t, f, gtDefault, store.EdgeFilter{Rules: []string{"links@1"}}); n != len(got) {
		t.Fatalf("a rejected per-source replace left %d edges, want %d", n, len(got))
	}
}

func gtPaged(t *testing.T, f *GraphFixture) {
	var a, b []store.EdgeRecord
	for i := range 2500 {
		// Five sources share every other column, so the order ties down to the destination and rule.
		a = append(a, gtEvidence(gtEdge("links@1", gtDoc(i%5), engine.EdgeReferences, gtFile(i)), i+1))
		if i < 100 {
			b = append(b, gtEdge("zlinks@1", gtDoc(i%5), engine.EdgeReferences, gtFile(i)))
		}
	}
	gtReplace(t, f, gtDefault, "links@1", engine.L1, a...)
	gtReplace(t, f, gtDefault, "zlinks@1", engine.L1, b...)
	got := gtAll(t, f, gtDefault, store.EdgeFilter{}, 700)
	if len(got) != 2600 {
		t.Fatalf("Edges returned %d, want 2600", len(got))
	}
	for i := 1; i < len(got); i++ {
		p, c := got[i-1], got[i]
		pk := []string{string(p.Edge.Src.Kind), p.Edge.Src.ID, string(p.Edge.Type), string(p.Edge.Dst.Kind), p.Edge.Dst.ID, p.Rule}
		ck := []string{string(c.Edge.Src.Kind), c.Edge.Src.ID, string(c.Edge.Type), string(c.Edge.Dst.Kind), c.Edge.Dst.ID, c.Rule}
		if slices.Compare(pk, ck) >= 0 {
			t.Fatalf("edge %d is out of order or repeated: %v then %v", i, pk, ck)
		}
	}
	if n := gtCount(t, f, gtDefault, store.EdgeFilter{Src: &engine.Node{Kind: engine.NodeDoc, ID: gtDoc(2).ID}}); n != 520 {
		t.Fatalf("edges of one source = %d, want 520", n)
	}
	_, _, err := f.Reader.Edges(t.Context(), gtDefault, store.EdgeFilter{}, store.Page{Cursor: "bogus"})
	IsErr(t, err, store.ErrInvalidCursor, "Edges with a bad cursor")
	_, c, err := f.Reader.Edges(t.Context(), gtDefault, store.EdgeFilter{}, store.Page{Limit: 5})
	NoErr(t, err, "Edges")
	_, _, err = f.Reader.Neighbours(t.Context(), gtDefault, gtDoc(0), store.Traversal{}, store.Page{Cursor: c})
	IsErr(t, err, store.ErrInvalidCursor, "an edges cursor given to Neighbours")
}

func gtFilters(t *testing.T, f *GraphFixture) {
	l2 := gtEdge("verify@1", gtDoc(1), engine.EdgeVerifiedAgainst, gtFile(1))
	l2.Layer = engine.L2
	weak := gtEdge("implements@1", gtFile(1), engine.EdgeImplements, gtDoc(1))
	weak.Edge.Tier = engine.Structural
	gtReplace(t, f, gtDefault, "links@1", engine.L1,
		gtEdge("links@1", gtDoc(1), engine.EdgeReferences, gtFile(1)), gtEdge("links@1", gtDoc(1), engine.EdgeMentions, gtDoc(2)),
		gtEdge("links@1", gtDoc(2), engine.EdgeReferences, gtFile(2)))
	gtReplace(t, f, gtDefault, "implements@1", engine.L1, weak)
	gtReplace(t, f, gtDefault, "verify@1", engine.L2, l2)
	d1, f1 := gtDoc(1), gtFile(1)
	for _, c := range []struct { //nolint:gocritic // rangeValCopy: a small test table.
		name string
		flt  store.EdgeFilter
		want int
	}{
		{"all", store.EdgeFilter{}, 5},
		{"src", store.EdgeFilter{Src: &d1}, 3},
		{"dst", store.EdgeFilter{Dst: &f1}, 2},
		{"src and dst", store.EdgeFilter{Src: &d1, Dst: &f1}, 2},
		{"type", store.EdgeFilter{Types: []engine.EdgeType{engine.EdgeReferences}}, 2},
		{"two types", store.EdgeFilter{Types: []engine.EdgeType{engine.EdgeReferences, engine.EdgeMentions}}, 3},
		{"tier", store.EdgeFilter{Tiers: []engine.Tier{engine.Structural}}, 1},
		{"layer", store.EdgeFilter{Layers: []engine.Layer{engine.L2}}, 1},
		{"rule", store.EdgeFilter{Rules: []string{"links@1", "verify@1"}}, 4},
		{"all fields", store.EdgeFilter{Src: &d1, Types: []engine.EdgeType{engine.EdgeReferences}, Tiers: []engine.Tier{engine.Direct}, Layers: []engine.Layer{engine.L1}, Rules: []string{"links@1"}}, 1},
	} {
		if n := gtCount(t, f, gtDefault, c.flt); n != c.want {
			t.Errorf("filter %s matched %d, want %d", c.name, n, c.want)
		}
	}
	_, _, err := f.Reader.Edges(t.Context(), gtDefault, store.EdgeFilter{Types: []engine.EdgeType{"BOGUS"}}, store.Page{})
	if err == nil {
		t.Error("an unknown edge type in a filter was accepted")
	}
}

func gtTraversals(t *testing.T, f *GraphFixture) {
	// doc1 -> doc2 -> doc3 -> doc4, doc1 -> file1 <- doc3, and a separate pair doc8 - doc9.
	gtReplace(t, f, gtDefault, "links@1", engine.L1,
		gtEdge("links@1", gtDoc(1), engine.EdgeReferences, gtDoc(2)), gtEdge("links@1", gtDoc(2), engine.EdgeReferences, gtDoc(3)),
		gtEdge("links@1", gtDoc(3), engine.EdgeReferences, gtDoc(4)), gtEdge("links@1", gtDoc(1), engine.EdgeReferences, gtFile(1)),
		gtEdge("links@1", gtDoc(3), engine.EdgeReferences, gtFile(1)), gtEdge("links@1", gtDoc(8), engine.EdgeReferences, gtDoc(9)),
		gtEdge("links@1", gtDoc(8), engine.EdgeReferences, gtDoc(8)))
	ids := func(rs []store.Reach) (out []string) {
		for i := range rs {
			out = append(out, fmt.Sprintf("%d:%s", rs[i].Depth, rs[i].Node.ID))
		}
		return out
	}
	reach := func(tr store.Traversal) []store.Reach {
		return idxAll(t, 2, func(p store.Page) ([]store.Reach, store.Cursor, error) {
			return f.Reader.Neighbours(t.Context(), gtDefault, gtDoc(1), tr, p)
		})
	}
	both := reach(store.Traversal{})
	want := []string{"1:doc-0002", "1:src/f0001.go", "2:doc-0003", "3:doc-0004"}
	if !slices.Equal(ids(both), want) {
		t.Fatalf("Neighbours both = %v, want %v", ids(both), want)
	}
	if both[1].Via.Edge.Dst != gtFile(1) || both[2].Via.Rule != "links@1" {
		t.Fatalf("Reach.Via = %+v, %+v", both[1].Via, both[2].Via)
	}
	if got := ids(reach(store.Traversal{Direction: store.DirOut, MaxDepth: 2})); !slices.Equal(got, []string{"1:doc-0002", "1:src/f0001.go", "2:doc-0003"}) {
		t.Fatalf("Neighbours out depth 2 = %v", got)
	}
	if got := ids(reach(store.Traversal{Direction: store.DirIn})); len(got) != 0 {
		t.Fatalf("Neighbours in of a source = %v", got)
	}
	if got := ids(reach(store.Traversal{Types: []engine.EdgeType{engine.EdgeMentions}})); len(got) != 0 {
		t.Fatalf("Neighbours over an unused type = %v", got)
	}
	path, ok, err := f.Reader.Path(t.Context(), gtDefault, gtDoc(1), gtDoc(4), store.Traversal{})
	NoErr(t, err, "Path")
	if !ok || len(path) != 3 || path[0].Edge.Src != gtDoc(1) || path[2].Edge.Dst != gtDoc(4) {
		// Shortest is doc1 -> file1 <- doc3 -> doc4 or doc1 -> doc2 -> doc3 -> doc4: three hops either way.
		t.Fatalf("Path = %v %+v", ok, path)
	}
	if _, ok, _ := f.Reader.Path(t.Context(), gtDefault, gtDoc(1), gtDoc(9), store.Traversal{}); ok {
		t.Fatal("Path found a way between two components")
	}
	if _, ok, _ := f.Reader.Path(t.Context(), gtDefault, gtDoc(4), gtDoc(1), store.Traversal{Direction: store.DirOut}); ok {
		t.Fatal("Path followed an edge backwards")
	}
	if _, ok, _ := f.Reader.Path(t.Context(), gtDefault, gtDoc(1), gtDoc(4), store.Traversal{MaxDepth: 2}); ok {
		t.Fatal("Path ignored MaxDepth")
	}
	if p, ok, _ := f.Reader.Path(t.Context(), gtDefault, gtDoc(1), gtDoc(1), store.Traversal{}); !ok || len(p) != 0 {
		t.Fatal("Path from a node to itself must be empty and found")
	}
	comps := idxAll(t, 3, func(p store.Page) ([]store.ComponentNode, store.Cursor, error) {
		return f.Reader.ComponentNodes(t.Context(), gtDefault, store.Traversal{}, p)
	})
	byNode := map[string]int{}
	for _, c := range comps {
		byNode[c.Node.ID] = c.Component
	}
	if len(comps) != 7 || byNode[gtDoc(1).ID] != byNode[gtFile(1).ID] || byNode[gtDoc(1).ID] != byNode[gtDoc(4).ID] ||
		byNode[gtDoc(8).ID] != byNode[gtDoc(9).ID] || byNode[gtDoc(1).ID] == byNode[gtDoc(8).ID] {
		t.Fatalf("ComponentNodes = %+v", comps)
	}
	// Numbered by smallest node (kind, then id): the doc component holds doc-0001 and the file one holds none smaller.
	if byNode[gtDoc(1).ID] != 0 || byNode[gtDoc(8).ID] != 1 {
		t.Fatalf("component ordinals = %v, want doc-0001's component 0 and doc-0008's 1", byNode)
	}
	_, _, err = f.Reader.Neighbours(t.Context(), store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/none"}, gtDoc(1), store.Traversal{}, store.Page{})
	IsErr(t, err, store.ErrNotFound, "Neighbours in an unknown snapshot")
	_, _, err = f.Reader.Neighbours(t.Context(), gtDefault, gtDoc(1), store.Traversal{Direction: "sideways"}, store.Page{})
	if err == nil {
		t.Fatal("an unknown direction was accepted")
	}
}

func gtFeedRows(t *testing.T, f *GraphFixture) {
	mark := idxFeed(t, f.Index)
	gtReplace(t, f, gtDefault, "links@1", engine.L1, gtEdge("links@1", gtDoc(1), engine.EdgeReferences, gtFile(1)), gtEdge("links@1", gtDoc(2), engine.EdgeReferences, gtFile(1)))
	gtReplace(t, f, gtFeature, "links@1", engine.L1, gtEdge("links@1", gtDoc(1), engine.EdgeReferences, gtFile(1)))
	rows := mark()
	if len(rows) != 2 {
		t.Fatalf("two replaces wrote %d feed rows, want 2", len(rows))
	}
	idxWantFeed(t, f.Index, rows, "graph", "links@1/L1", "primary", store.OpUpsert)
	idxWantFeed(t, f.Index, rows, "graph", "links@1/L1", gtFeature.ViewID(), store.OpUpsert)
	for i := range rows {
		if rows[i].ContentHash == "" {
			t.Fatalf("feed row %d has no content hash", i)
		}
	}
	first := rows[0].ContentHash
	gtReplace(t, f, gtDefault, "links@1", engine.L1, gtEdge("links@1", gtDoc(1), engine.EdgeReferences, gtFile(1)))
	got := mark()
	if len(got) != 3 || got[2].ContentHash == first {
		t.Fatalf("a changed replace must write one row with a new hash: %+v", got)
	}
	gtReplace(t, f, gtDefault, "links@1", engine.L1)
	if got := mark(); len(got) != 4 || got[3].Op != store.OpDelete {
		t.Fatalf("an empty replace must write one delete row: %+v", got)
	}
}

func gtRollback(t *testing.T, f *GraphFixture) {
	mark := idxFeed(t, f.Index)
	gtReplace(t, f, gtDefault, "links@1", engine.L1, gtEdge("links@1", gtDoc(1), engine.EdgeReferences, gtFile(1)))
	before := len(mark())
	// The replace fails after its first edge: its delete and insert are undone, and so is its feed row.
	bad := gtEdge("links@1", gtDoc(9), engine.EdgeReferences, gtFile(9))
	bad.Edge.Confidence = 2
	err := gtReplaceErr(t, f, gtDefault, "links@1", engine.L1, gtEdge("links@1", gtDoc(2), engine.EdgeReferences, gtFile(2)), bad)
	if err == nil {
		t.Fatal("a replace with an invalid edge succeeded")
	}
	if rows := mark(); len(rows) != before {
		t.Fatalf("a rolled-back replace left %d feed rows", len(rows)-before)
	}
	if got := gtAll(t, f, gtDefault, store.EdgeFilter{}, 10); len(got) != 1 || got[0].Edge.Src != gtDoc(1) {
		t.Fatalf("a rolled-back replace changed the rows: %+v", got)
	}
	boom := errors.New("boom")
	err = f.Writer.Update(t.Context(), func(tx store.GraphTx) error {
		NoErr(t, tx.ReplaceRuleRows(gtDefault, "links@1", engine.L1, slices.Values([]store.EdgeRecord{})), "ReplaceRuleRows")
		return boom
	})
	IsErr(t, err, boom, "Update")
	if rows := mark(); len(rows) != before || gtCount(t, f, gtDefault, store.EdgeFilter{}) != 1 {
		t.Fatal("a failed function wrote something")
	}
}

func gtInvalid(t *testing.T, f *GraphFixture) {
	ok := gtEdge("links@1", gtDoc(1), engine.EdgeReferences, gtFile(1))
	mut := func(fn func(*store.EdgeRecord)) store.EdgeRecord { e := ok; fn(&e); return e }
	for name, e := range map[string]store.EdgeRecord{ //nolint:gocritic // rangeValCopy: a small test table.
		"other rule":          mut(func(e *store.EdgeRecord) { e.Rule = "other@1" }),
		"unknown type":        mut(func(e *store.EdgeRecord) { e.Edge.Type = "BOGUS" }),
		"unknown node kind":   mut(func(e *store.EdgeRecord) { e.Edge.Src.Kind = "bogus" }),
		"empty node id":       mut(func(e *store.EdgeRecord) { e.Edge.Dst.ID = "" }),
		"zero tier":           mut(func(e *store.EdgeRecord) { e.Edge.Tier = 0 }),
		"confidence over one": mut(func(e *store.EdgeRecord) { e.Edge.Confidence = 1.1 }),
		"negative confidence": mut(func(e *store.EdgeRecord) { e.Edge.Confidence = -0.1 }),
		"unknown evidence":    mut(func(e *store.EdgeRecord) { e.Edge.Evidence = &engine.Evidence{Kind: "bogus"} }),
		"cache key on direct": mut(func(e *store.EdgeRecord) { e.Edge.AICacheKey = "k" }),
	} {
		if err := gtReplaceErr(t, f, gtDefault, "links@1", engine.L1, e); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if err := gtReplaceErr(t, f, gtDefault, "links@1", engine.L1, ok, ok); err == nil {
		t.Error("a duplicate natural key was accepted")
	}
	for name, err := range map[string]error{
		"empty rule":    gtReplaceErr(t, f, gtDefault, "", engine.L1),
		"unknown layer": gtReplaceErr(t, f, gtDefault, "links@1", "L3"),
		"unknown kind":  gtReplaceErr(t, f, store.SnapshotKey{Kind: "bogus", Name: "x"}, "links@1", engine.L1),
	} {
		if err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if n := gtCount(t, f, gtDefault, store.EdgeFilter{}); n != 0 {
		t.Fatalf("invalid input left %d edges", n)
	}
}

func gtSemantic(t *testing.T, f *GraphFixture) {
	e := gtEdge("links@1", gtDoc(1), engine.EdgeReferences, gtFile(1))
	e.Edge.Tier = engine.Semantic
	if err := gtReplaceErr(t, f, gtDefault, "links@1", engine.L1, e); err == nil {
		t.Fatal("a semantic edge without a cache key was accepted")
	}
	e.Edge.AICacheKey = "key"
	if err := gtReplaceErr(t, f, gtDefault, "links@1", engine.L1, e); err == nil {
		t.Fatal("a semantic edge was accepted before the AI layer exists")
	}
	if n := gtCount(t, f, gtDefault, store.EdgeFilter{}); n != 0 {
		t.Fatalf("a refused semantic edge left %d edges", n)
	}
}

func gtNoRowIDs(t *testing.T, _ *GraphFixture) {
	for _, v := range []any{
		store.EdgeRecord{},
		store.EdgeFilter{},
		store.Traversal{},
		store.Reach{},
		store.ComponentNode{},
		engine.Edge{},
		engine.Evidence{},
	} {
		ty := reflect.TypeOf(v)
		for fld := range ty.Fields() {
			switch name := fld.Name; name {
			case "ID", "Id", "RowID", "Rowid", "EdgeID", "EvidenceID", "SnapshotID", "RelationshipID":
				t.Errorf("%s has the row id field %s", ty.Name(), name)
			}
		}
	}
}
