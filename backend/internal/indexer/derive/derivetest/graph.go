package derivetest

import (
	"cmp"
	"context"
	"fmt"
	"iter"
	"slices"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/store"
)

// Graph is the in-memory store.GraphStore. It keeps the semantics of store/graph.go: rows are owned per (snapshot,
// rule, layer) and replaced whole, reads are sorted, and the traversals are the one traversal API.
type Graph struct{ w *world }

var _ store.GraphStore = (*Graph)(nil)

// Update implements store.GraphWriter.
func (g *Graph) Update(ctx context.Context, fn func(store.GraphTx) error) error {
	tx := &graphTx{}
	if err := fn(tx); err != nil {
		return err
	}
	if tx.err != nil {
		return tx.err
	}
	return g.w.apply(ctx, tx.ops)
}

type graphTx struct {
	ops []op
	err error
}

func (t *graphTx) reject(err error) error {
	if t.err == nil {
		t.err = err
	}
	return err
}

// checkEdges validates one write: the rule and layer, and each edge against the documented rejections.
func checkEdges(rule string, layer engine.Layer, edges []store.EdgeRecord) error {
	if _, err := engine.ParseRuleID(rule); err != nil {
		return fmt.Errorf("derivetest: unknown rule %q: %w", rule, err)
	}
	if !layer.Valid() {
		return fmt.Errorf("derivetest: unknown layer %q", layer)
	}
	type nat struct {
		src, dst engine.Node
		typ      engine.EdgeType
	}
	seen := map[nat]bool{}
	for i := range edges {
		e := &edges[i]
		switch {
		case e.Rule != rule:
			return fmt.Errorf("derivetest: edge %d has rule %q, the call is for %q", i, e.Rule, rule)
		case !e.Edge.Src.Kind.Valid() || !e.Edge.Dst.Kind.Valid() || !e.Edge.Type.Valid() || !e.Edge.Tier.Valid():
			return fmt.Errorf("derivetest: edge %d has an invalid enum value", i)
		case e.Edge.Tier == engine.Semantic && e.Edge.AICacheKey == "":
			return fmt.Errorf("derivetest: edge %d is Semantic without an AICacheKey", i)
		case e.Edge.Confidence < 0 || e.Edge.Confidence > 1:
			return fmt.Errorf("derivetest: edge %d has confidence %v outside [0, 1]", i, e.Edge.Confidence)
		}
		if e.Edge.Evidence != nil && !e.Edge.Evidence.Kind.Valid() {
			return fmt.Errorf("derivetest: edge %d has invalid evidence kind %q", i, e.Edge.Evidence.Kind)
		}
		k := nat{e.Edge.Src, e.Edge.Dst, e.Edge.Type}
		if seen[k] {
			return fmt.Errorf("derivetest: duplicate edge %v %s %v", k.src, k.typ, k.dst)
		}
		seen[k] = true
	}
	return nil
}

func (t *graphTx) ReplaceRuleRows(key store.SnapshotKey, rule string, layer engine.Layer, edges iter.Seq[store.EdgeRecord]) error {
	return t.replace(key, rule, layer, nil, edges)
}

func (t *graphTx) ReplaceRuleRowsFrom(key store.SnapshotKey, rule string, layer engine.Layer, srcs []engine.Node, edges iter.Seq[store.EdgeRecord]) error {
	if srcs == nil {
		srcs = []engine.Node{}
	}
	return t.replace(key, rule, layer, srcs, edges)
}

// replace is both Replace calls: a nil srcs replaces the whole rule, a non-nil one only the rows of those sources.
func (t *graphTx) replace(key store.SnapshotKey, rule string, layer engine.Layer, srcs []engine.Node, edges iter.Seq[store.EdgeRecord]) error {
	recs := slices.Collect(edges)
	if err := checkEdges(rule, layer, recs); err != nil {
		return t.reject(err)
	}
	if srcs != nil {
		for i := range recs {
			if !slices.Contains(srcs, recs[i].Edge.Src) {
				return t.reject(fmt.Errorf("derivetest: edge %d has source %v outside the dirty sources", i, recs[i].Edge.Src))
			}
		}
	}
	for i := range recs {
		recs[i].Layer = layer
	}
	t.ops = append(t.ops, op{key, func(c *ctxState) error {
		c.st.edges = slices.DeleteFunc(c.st.edges, func(e store.EdgeRecord) bool {
			return e.Rule == rule && e.Layer == layer && (srcs == nil || slices.Contains(srcs, e.Edge.Src))
		})
		c.st.edges = append(c.st.edges, recs...)
		slices.SortFunc(c.st.edges, func(a, b store.EdgeRecord) int { return compareEdges(&a, &b) })
		return nil
	}})
	return nil
}

func compareNode(a, b engine.Node) int {
	return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.ID, b.ID))
}

// compareEdges is the documented list order: source, type, destination, then rule id.
func compareEdges(a, b *store.EdgeRecord) int {
	return cmp.Or(compareNode(a.Edge.Src, b.Edge.Src), cmp.Compare(a.Edge.Type, b.Edge.Type),
		compareNode(a.Edge.Dst, b.Edge.Dst), cmp.Compare(a.Rule, b.Rule))
}

func (f *edgeSel) match(e *store.EdgeRecord) bool {
	return (f.src == nil || e.Edge.Src == *f.src) && (f.dst == nil || e.Edge.Dst == *f.dst) &&
		inList(f.types, e.Edge.Type) && inList(f.tiers, e.Edge.Tier) && inList(f.layers, e.Layer) && inList(f.rules, e.Rule)
}

// edgeSel is store.EdgeFilter and store.Traversal's selection in one shape.
type edgeSel struct {
	src, dst *engine.Node
	types    []engine.EdgeType
	tiers    []engine.Tier
	layers   []engine.Layer
	rules    []string
}

func (g *Graph) edges(ctx context.Context, key store.SnapshotKey, sel *edgeSel) ([]store.EdgeRecord, error) {
	var out []store.EdgeRecord
	err := g.w.read(ctx, key, func(st *snapState, _ []store.SnapshotDocumentRecord) error {
		for i := range st.edges {
			if sel.match(&st.edges[i]) {
				out = append(out, st.edges[i])
			}
		}
		return nil
	})
	return out, err
}

// Edges implements store.GraphReader.
func (g *Graph) Edges(ctx context.Context, key store.SnapshotKey, f store.EdgeFilter, page store.Page) ([]store.EdgeRecord, store.Cursor, error) { //nolint:gocritic // hugeParam: the signature is the store interface's.
	all, err := g.edges(ctx, key, &edgeSel{src: f.Src, dst: f.Dst, types: f.Types, tiers: f.Tiers, layers: f.Layers, rules: f.Rules})
	if err != nil {
		return nil, "", err
	}
	return pageOf(all, page)
}

// Outbound implements store.GraphReader.
func (g *Graph) Outbound(ctx context.Context, key store.SnapshotKey, src engine.Node, page store.Page) ([]store.EdgeRecord, store.Cursor, error) {
	return g.Edges(ctx, key, store.EdgeFilter{Src: &src}, page)
}

// Inbound implements store.GraphReader.
func (g *Graph) Inbound(ctx context.Context, key store.SnapshotKey, dst engine.Node, page store.Page) ([]store.EdgeRecord, store.Cursor, error) {
	return g.Edges(ctx, key, store.EdgeFilter{Dst: &dst}, page)
}

// trav is the selected edges of a traversal and its bounds.
type trav struct {
	edges []store.EdgeRecord
	dir   store.Direction
	depth int
}

func (g *Graph) trav(ctx context.Context, key store.SnapshotKey, t *store.Traversal) (*trav, error) {
	if t.Direction != "" && !t.Direction.Valid() {
		return nil, fmt.Errorf("derivetest: invalid traversal direction %q", t.Direction)
	}
	es, err := g.edges(ctx, key, &edgeSel{types: t.Types, tiers: t.Tiers, layers: t.Layers, rules: t.Rules})
	if err != nil {
		return nil, err
	}
	r := &trav{edges: es, dir: t.Direction, depth: t.MaxDepth}
	if r.dir == "" {
		r.dir = store.DirBoth
	}
	if r.depth <= 0 || r.depth > store.MaxTraversalDepth {
		r.depth = store.MaxTraversalDepth
	}
	return r, nil
}

// step returns the edges that reach a node from the frontier, each with the node it reaches, in Edges order.
func (r *trav) step(frontier map[engine.Node]bool, visit func(to engine.Node, via *store.EdgeRecord)) {
	for i := range r.edges {
		e := &r.edges[i]
		if r.dir != store.DirIn && frontier[e.Edge.Src] {
			visit(e.Edge.Dst, e)
		}
		if r.dir != store.DirOut && frontier[e.Edge.Dst] {
			visit(e.Edge.Src, e)
		}
	}
}

// Neighbours implements store.GraphReader.
func (g *Graph) Neighbours(ctx context.Context, key store.SnapshotKey, start engine.Node, t store.Traversal, page store.Page) ([]store.Reach, store.Cursor, error) { //nolint:gocritic // hugeParam: the signature is the store interface's.
	r, err := g.trav(ctx, key, &t)
	if err != nil {
		return nil, "", err
	}
	seen := map[engine.Node]bool{start: true}
	frontier := map[engine.Node]bool{start: true}
	var out []store.Reach
	for depth := 1; depth <= r.depth && len(frontier) > 0; depth++ {
		next := map[engine.Node]bool{}
		r.step(frontier, func(to engine.Node, via *store.EdgeRecord) {
			if seen[to] {
				return
			}
			seen[to] = true
			next[to] = true
			out = append(out, store.Reach{Node: to, Depth: depth, Via: *via})
		})
		frontier = next
	}
	slices.SortFunc(out, func(a, b store.Reach) int {
		return cmp.Or(cmp.Compare(a.Depth, b.Depth), compareNode(a.Node, b.Node))
	})
	return pageOf(out, page)
}

// Path implements store.GraphReader. A path from a node to itself is empty and found.
func (g *Graph) Path(ctx context.Context, key store.SnapshotKey, from, to engine.Node, t store.Traversal) ([]store.EdgeRecord, bool, error) { //nolint:gocritic // hugeParam: the signature is the store interface's.
	r, err := g.trav(ctx, key, &t)
	if err != nil {
		return nil, false, err
	}
	if from == to {
		return nil, true, nil
	}
	via := map[engine.Node]store.EdgeRecord{}
	parent := map[engine.Node]engine.Node{}
	seen := map[engine.Node]bool{from: true}
	frontier := map[engine.Node]bool{from: true}
	for depth := 1; depth <= r.depth && len(frontier) > 0 && !seen[to]; depth++ {
		next := map[engine.Node]bool{}
		r.step(frontier, func(n engine.Node, e *store.EdgeRecord) {
			if seen[n] {
				return
			}
			seen[n] = true
			next[n] = true
			via[n] = *e
			if e.Edge.Src == n {
				parent[n] = e.Edge.Dst
			} else {
				parent[n] = e.Edge.Src
			}
		})
		frontier = next
	}
	if !seen[to] {
		return nil, false, nil
	}
	var path []store.EdgeRecord
	for n := to; n != from; n = parent[n] {
		path = append(path, via[n])
	}
	slices.Reverse(path)
	return path, true, nil
}

// ComponentNodes implements store.GraphReader.
func (g *Graph) ComponentNodes(ctx context.Context, key store.SnapshotKey, t store.Traversal, page store.Page) ([]store.ComponentNode, store.Cursor, error) { //nolint:gocritic // hugeParam: the signature is the store interface's.
	r, err := g.trav(ctx, key, &t)
	if err != nil {
		return nil, "", err
	}
	parent := map[engine.Node]engine.Node{}
	var find func(n engine.Node) engine.Node
	find = func(n engine.Node) engine.Node {
		p, ok := parent[n]
		if !ok {
			parent[n] = n
			return n
		}
		if p == n {
			return n
		}
		root := find(p)
		parent[n] = root
		return root
	}
	for i := range r.edges {
		a, b := find(r.edges[i].Edge.Src), find(r.edges[i].Edge.Dst)
		if a != b {
			if compareNode(a, b) < 0 {
				parent[b] = a
			} else {
				parent[a] = b
			}
		}
	}
	// The root of each set is its smallest node, so ordering the roots numbers the components.
	nodes := make([]engine.Node, 0, len(parent))
	for n := range parent {
		nodes = append(nodes, n)
	}
	slices.SortFunc(nodes, compareNode)
	ordinal := map[engine.Node]int{}
	var out []store.ComponentNode
	for _, n := range nodes {
		if root := find(n); root == n {
			ordinal[root] = len(ordinal)
		}
	}
	for _, n := range nodes {
		out = append(out, store.ComponentNode{Node: n, Component: ordinal[find(n)]})
	}
	slices.SortStableFunc(out, func(a, b store.ComponentNode) int { return cmp.Compare(a.Component, b.Component) })
	return pageOf(out, page)
}
