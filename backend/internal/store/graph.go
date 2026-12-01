package store

import (
	"context"
	"iter"

	"plumb.app/backend/internal/engines/engine"
)

// GraphUnitRows is the most relationship rows a backend writes in one unit of a graph write (AM1 §12 S10, S31): the
// same bound as IndexUnitRows. An edge counts as one row, with its evidence row, and a step is never split.
const GraphUnitRows = IndexUnitRows

// GraphStore is the store of the relationship graph and its evidence (tables relationships and evidence, §9.2).
type GraphStore interface {
	GraphWriter
	GraphReader
}

// GraphWriter writes the relationships and evidence rows of one repository's index. Rows are owned by the engine
// whose rule id they carry, per layer (EngineSpec ownership, §8.6): an engine replaces only the rows of its own
// (snapshot, rule id, layer) and never touches another engine's. It follows the unit-of-work contract of this
// package: writes are applied in order in units of at most GraphUnitRows edges, each atomic with its change-feed rows
// (S4) and applied on the repository's writer lane (S31). Every write is idempotent, so a re-run completes an
// interrupted one.
type GraphWriter interface {
	// Update runs fn, which records writes on the GraphTx, and then applies them. If fn returns an error, or a call
	// on the GraphTx rejects its input, nothing is written.
	Update(ctx context.Context, fn func(GraphTx) error) error
}

// GraphTx is the write handle of one GraphWriter.Update. It is valid only until fn returns, and nothing is read
// inside it. Iterators passed to it are read while Update runs, after fn returns, and must stay valid until it
// returns. Feed entity (S4): "graph", entity id "<rule id>/<layer>" and view the snapshot's feed view, one row per
// (snapshot, rule, layer) per unit however many edges changed (decisions/m4-02-store-contracts.md).
type GraphTx interface {
	// ReplaceRuleRows makes the relationships and evidence rows of (key, rule, layer) exactly edges: every stored
	// row of that rule and layer is deleted and the edges are written, each with its evidence row (layer = layer,
	// rule_id = rule) when its Evidence is set. An edge whose rule is not the one given, a duplicate natural key
	// (src, type, dst), an invalid enum value, a Semantic edge without an AICacheKey or a confidence outside [0, 1]
	// is rejected, as is an unknown rule or layer. An unknown snapshot fails with ErrNotFound when applied.
	ReplaceRuleRows(key SnapshotKey, rule string, layer engine.Layer, edges iter.Seq[EdgeRecord]) error
	// ReplaceRuleRowsFrom is ReplaceRuleRows for a dirty-set run: only the rows of (key, rule, layer) whose source
	// is one of srcs are replaced, and edges must all have a source in srcs. The rest of the rule's rows stay.
	ReplaceRuleRowsFrom(key SnapshotKey, rule string, layer engine.Layer, srcs []engine.Node, edges iter.Seq[EdgeRecord]) error
}

// GraphReader reads what GraphWriter wrote. Lists take a Page (S9, S10) and return the cursor of the next page,
// empty after the last. No method returns a row id (S8).
type GraphReader interface {
	// Edges lists the snapshot's edges that match f, ordered by source kind, source id, type, destination kind,
	// destination id, then rule id. An unknown snapshot fails with ErrNotFound.
	Edges(ctx context.Context, key SnapshotKey, f EdgeFilter, page Page) ([]EdgeRecord, Cursor, error)
	// Outbound lists the edges leaving src, as Edges with a filter that has only Src.
	Outbound(ctx context.Context, key SnapshotKey, src engine.Node, page Page) ([]EdgeRecord, Cursor, error)
	// Inbound lists the edges arriving at dst, as Edges with a filter that has only Dst.
	Inbound(ctx context.Context, key SnapshotKey, dst engine.Node, page Page) ([]EdgeRecord, Cursor, error)

	// The traversals below are the ONLY graph traversal API (PO seam 56, lessons rule 14): impact(), the islands
	// engine and every other engine call these, and no engine writes recursive SQL of its own. They walk the one
	// generic edge model, so a new node or edge kind needs no change here.

	// Neighbours lists the nodes reachable from start within t.MaxDepth hops, breadth first, each once at its
	// shortest depth, ordered by depth, then node kind, then id. Reach.Via is the edge that first reached the node.
	Neighbours(ctx context.Context, key SnapshotKey, start engine.Node, t Traversal, page Page) ([]Reach, Cursor, error)
	// Path returns the edges of a shortest path from from to to under t, oldest hop first; ok is false when none
	// exists within t.MaxDepth. Ties are broken by the order Edges lists.
	Path(ctx context.Context, key SnapshotKey, from, to engine.Node, t Traversal) (path []EdgeRecord, ok bool, err error)
	// ComponentNodes lists the connected components of the graph under t (edges taken in both directions), each
	// node once with its component ordinal; components are numbered by their smallest node (kind, then id), so the
	// numbering is stable across rebuilds. Nodes without an edge under t are absent.
	ComponentNodes(ctx context.Context, key SnapshotKey, t Traversal, page Page) ([]ComponentNode, Cursor, error)
}

// Direction is the way a traversal follows edges.
type Direction string

// The directions.
const (
	DirOut  Direction = "out"
	DirIn   Direction = "in"
	DirBoth Direction = "both"
)

// Valid reports whether d is a known direction.
func (d Direction) Valid() bool { return d == DirOut || d == DirIn || d == DirBoth }

// MaxTraversalDepth is the deepest a traversal may go (S10: bounded work); a larger MaxDepth is clamped to it.
const MaxTraversalDepth = 32

// Traversal limits what a traversal follows. The zero value follows every edge in both directions to
// MaxTraversalDepth.
type Traversal struct {
	// Direction is DirBoth when empty.
	Direction Direction
	// Types, Tiers, Layers and Rules select the edges followed, as in EdgeFilter.
	Types  []engine.EdgeType
	Tiers  []engine.Tier
	Layers []engine.Layer
	Rules  []string
	// MaxDepth is in hops; 0 or less, or more than MaxTraversalDepth, means MaxTraversalDepth.
	MaxDepth int
}

// Reach is one node a traversal reached.
type Reach struct {
	Node  engine.Node
	Depth int
	// Via is the edge that first reached Node.
	Via EdgeRecord
}

// ComponentNode is one node of a connected component.
type ComponentNode struct {
	Node      engine.Node
	Component int
}

// EdgeFilter selects edges. A nil Src or Dst matches any node; an empty list matches everything; the fields are
// combined with AND, and the values of one list with OR.
type EdgeFilter struct {
	Src, Dst *engine.Node
	Types    []engine.EdgeType
	Tiers    []engine.Tier
	Layers   []engine.Layer
	// Rules are rule ids as stored ("links@1", "implements@1"), not rule names.
	Rules []string
}

// EdgeRecord is one relationships row with its evidence. Its natural key is (Edge.Src, Edge.Type, Edge.Dst, Rule);
// there is no row id (S8).
type EdgeRecord struct {
	Edge engine.Edge
	// Rule is the owning engine's rule id (relationships.rule_id). On write it must equal the rule of the call.
	Rule  string
	Layer engine.Layer
}
