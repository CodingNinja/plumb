package index

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/store"
)

// The traversals are the one place that walks the graph (PO seam 56): a level at a time over the rel_src and rel_dst
// indexes, with no recursive SQL, so a new node or edge kind needs no change here. Each call walks from scratch and
// pages its result, so a cursor is only a sort key. The walk is bounded by MaxTraversalDepth.
const (
	listGraphReach      = "graph_reach"
	listGraphComponents = "graph_components"
)

// traversal is t with its defaults applied and the filter its edges must match.
func traversal(t *store.Traversal) (dir store.Direction, depth int, f store.EdgeFilter, err error) {
	dir = t.Direction
	if dir == "" {
		dir = store.DirBoth
	}
	if !dir.Valid() {
		return "", 0, f, fmt.Errorf("index: unknown traversal direction %q", dir)
	}
	depth = t.MaxDepth
	if depth <= 0 || depth > store.MaxTraversalDepth {
		depth = store.MaxTraversalDepth
	}
	f = store.EdgeFilter{Types: t.Types, Tiers: t.Tiers, Layers: t.Layers, Rules: t.Rules}
	return dir, depth, f, nil
}

func compareNodes(a, b engine.Node) int {
	return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.ID, b.ID))
}

func compareEdges(a, b *store.EdgeRecord) int {
	return slices.Compare(relKey(a), relKey(b))
}

// incident returns the edges at n that t follows, in Edges order, each once.
func (g *Graph) incident(ctx context.Context, snapID int64, n engine.Node, dir store.Direction, f *store.EdgeFilter) ([]store.EdgeRecord, error) {
	var out []store.EdgeRecord
	if dir != store.DirIn {
		ff := *f
		ff.Src = &n
		got, err := g.queryEdges(ctx, snapID, &ff, nil, 0)
		if err != nil {
			return nil, err
		}
		out = got
	}
	if dir != store.DirOut {
		ff := *f
		ff.Dst = &n
		got, err := g.queryEdges(ctx, snapID, &ff, nil, 0)
		if err != nil {
			return nil, err
		}
		for i := range got {
			if got[i].Edge.Src != n || dir == store.DirIn { // a self-loop was listed with the outbound edges
				out = append(out, got[i])
			}
		}
		slices.SortStableFunc(out, func(a, b store.EdgeRecord) int { return compareEdges(&a, &b) })
	}
	return out, nil
}

// other is the node at the far end of e from n.
func other(e *store.EdgeRecord, n engine.Node) engine.Node {
	if e.Edge.Src == n {
		return e.Edge.Dst
	}
	return e.Edge.Src
}

// Neighbours implements store.GraphReader.
//
//nolint:gocritic // hugeParam: the signature is store.GraphReader's.
func (g *Graph) Neighbours(ctx context.Context, key store.SnapshotKey, start engine.Node, t store.Traversal, page store.Page) ([]store.Reach, store.Cursor, error) {
	after, err := decodeCursor(page.Cursor, listGraphReach, 3)
	if err != nil {
		return nil, "", err
	}
	dir, maxDepth, f, err := traversal(&t)
	if err != nil {
		return nil, "", err
	}
	if err := checkNode("start", start); err != nil {
		return nil, "", err
	}
	id, err := g.snapshotID(ctx, key)
	if err != nil {
		return nil, "", err
	}
	seen := map[engine.Node]bool{start: true}
	frontier := []engine.Node{start}
	var all []store.Reach
	for depth := 1; depth <= maxDepth && len(frontier) > 0; depth++ {
		var level []store.Reach
		for _, n := range frontier {
			edges, err := g.incident(ctx, id, n, dir, &f)
			if err != nil {
				return nil, "", err
			}
			for i := range edges {
				if m := other(&edges[i], n); !seen[m] {
					seen[m] = true
					level = append(level, store.Reach{Node: m, Depth: depth, Via: edges[i]})
				}
			}
		}
		slices.SortFunc(level, func(a, b store.Reach) int { return compareNodes(a.Node, b.Node) })
		frontier = frontier[:0]
		for i := range level {
			frontier = append(frontier, level[i].Node)
		}
		all = append(all, level...)
	}
	page = page.Normalize()
	from := 0
	if after != nil {
		var d int
		if _, err := fmt.Sscanf(after[0], "%d", &d); err != nil {
			return nil, "", fmt.Errorf("%w: %q", store.ErrInvalidCursor, string(page.Cursor))
		}
		last := engine.Node{Kind: engine.NodeKind(after[1]), ID: after[2]}
		from = len(all)
		for i := range all {
			if all[i].Depth > d || all[i].Depth == d && compareNodes(all[i].Node, last) > 0 {
				from = i
				break
			}
		}
	}
	all = all[from:]
	if len(all) <= page.Limit {
		return all, "", nil
	}
	all = all[:page.Limit]
	l := &all[page.Limit-1]
	return all, encodeCursor(listGraphReach, strconv.Itoa(l.Depth), string(l.Node.Kind), l.Node.ID), nil
}

// Path implements store.GraphReader.
//
//nolint:gocritic // hugeParam: the signature is store.GraphReader's.
func (g *Graph) Path(ctx context.Context, key store.SnapshotKey, from, to engine.Node, t store.Traversal) ([]store.EdgeRecord, bool, error) {
	dir, maxDepth, f, err := traversal(&t)
	if err != nil {
		return nil, false, err
	}
	if err := checkNode("from", from); err != nil {
		return nil, false, err
	}
	if err := checkNode("to", to); err != nil {
		return nil, false, err
	}
	id, err := g.snapshotID(ctx, key)
	if err != nil {
		return nil, false, err
	}
	if from == to {
		return nil, true, nil
	}
	type step struct {
		prev engine.Node
		via  store.EdgeRecord
	}
	parent := map[engine.Node]step{}
	seen := map[engine.Node]bool{from: true}
	frontier := []engine.Node{from}
	for depth := 1; depth <= maxDepth && len(frontier) > 0; depth++ {
		var next []engine.Node
		for _, n := range frontier {
			edges, err := g.incident(ctx, id, n, dir, &f)
			if err != nil {
				return nil, false, err
			}
			for i := range edges {
				m := other(&edges[i], n)
				if seen[m] {
					continue
				}
				seen[m] = true
				parent[m] = step{prev: n, via: edges[i]}
				if m == to {
					var path []store.EdgeRecord
					for c := to; c != from; c = parent[c].prev {
						path = append(path, parent[c].via)
					}
					slices.Reverse(path)
					return path, true, nil
				}
				next = append(next, m)
			}
		}
		frontier = next
	}
	return nil, false, nil
}

// ComponentNodes implements store.GraphReader.
//
//nolint:gocritic // hugeParam: the signature is store.GraphReader's.
func (g *Graph) ComponentNodes(ctx context.Context, key store.SnapshotKey, t store.Traversal, page store.Page) ([]store.ComponentNode, store.Cursor, error) {
	after, err := decodeCursor(page.Cursor, listGraphComponents, 2)
	if err != nil {
		return nil, "", err
	}
	_, _, f, err := traversal(&t)
	if err != nil {
		return nil, "", err
	}
	id, err := g.snapshotID(ctx, key)
	if err != nil {
		return nil, "", err
	}
	cond, args, err := edgeWhere(&f)
	if err != nil {
		return nil, "", err
	}
	rows, err := g.db.Readers().QueryContext(ctx,
		`SELECT r.src_kind, r.src_id, r.dst_kind, r.dst_id FROM relationships r WHERE r.snapshot_id = ?`+cond,
		append([]any{id}, args...)...)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = rows.Close() }()
	parent := map[engine.Node]engine.Node{}
	var find func(engine.Node) engine.Node
	find = func(n engine.Node) engine.Node {
		p, ok := parent[n]
		if !ok {
			parent[n] = n
			return n
		}
		if p == n {
			return n
		}
		r := find(p)
		parent[n] = r
		return r
	}
	for rows.Next() {
		var sk, dk string
		var a, b engine.Node
		if err := rows.Scan(&sk, &a.ID, &dk, &b.ID); err != nil {
			return nil, "", err
		}
		a.Kind, b.Kind = engine.NodeKind(sk), engine.NodeKind(dk)
		if ra, rb := find(a), find(b); ra != rb {
			parent[ra] = rb
		}
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	nodes := make([]engine.Node, 0, len(parent))
	for n := range parent {
		nodes = append(nodes, n)
	}
	slices.SortFunc(nodes, compareNodes)
	ordinal := map[engine.Node]int{}
	all := make([]store.ComponentNode, 0, len(nodes))
	for _, n := range nodes {
		root := find(n)
		o, ok := ordinal[root]
		if !ok {
			o = len(ordinal)
			ordinal[root] = o
		}
		all = append(all, store.ComponentNode{Node: n, Component: o})
	}
	page = page.Normalize()
	if after != nil {
		last := engine.Node{Kind: engine.NodeKind(after[0]), ID: after[1]}
		i, _ := slices.BinarySearchFunc(all, last, func(c store.ComponentNode, n engine.Node) int { return compareNodes(c.Node, n) })
		if i < len(all) && all[i].Node == last {
			i++
		}
		all = all[i:]
	}
	if len(all) <= page.Limit {
		return all, "", nil
	}
	all = all[:page.Limit]
	l := all[page.Limit-1].Node
	return all, encodeCursor(listGraphComponents, string(l.Kind), l.ID), nil
}
