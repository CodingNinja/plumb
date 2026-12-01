package impact

import (
	"container/heap"
	"slices"
	"strings"

	"plumb.app/backend/internal/engines/engine"
)

// DocInfo is what ranking needs to know about a document node.
type DocInfo struct {
	Path      string
	Intent    string
	Authority int // 0..100
}

// Input is one impact run. All of it is plain data or a pure lookup.
type Input struct {
	// Seeds are the changed nodes. Duplicates are ignored.
	Seeds []engine.Node
	// Reverse returns the edges whose destination is n, in any order; the engine sorts what it needs. It must be
	// bounded by the caller (S10).
	Reverse func(n engine.Node) []engine.Edge
	// Docs returns the facts of a document node (id is the doc uid); ok false drops the node from the report.
	Docs func(id string) (DocInfo, bool)
	// MaxDocHops is the most document-to-document hops on a path; 0 means DefaultMaxDocHops, negative means 0.
	MaxDocHops int
	// Limit caps the items of the report (0 = all); it is applied after ranking.
	Limit int
}

// Item is one impacted document.
type Item struct {
	Node  engine.Node
	Doc   DocInfo
	Score float64 // propagation score
	Rank  float64 // score x (0.5 + A/200) x intent sensitivity
	Tier  engine.Tier
	// Path lists the edges from the document to the seed, so Path[0].Src is the document: "A -> links -> B".
	Path []engine.Edge
	// Line is the referencing line: the evidence of the document's own edge (Path[0]); zero when unknown.
	Line    int
	Excerpt string
}

// Report is the ranked result, grouped by tier. Semantic is empty without AI (never in M5).
type Report struct {
	Direct, Structural, Semantic []Item
}

// All returns every item, strongest tier first, each group in rank order.
func (r Report) All() []Item {
	return slices.Concat(r.Direct, r.Structural, r.Semantic)
}

type entry struct {
	score float64
	node  engine.Node
	tier  engine.Tier
	path  []engine.Edge // seed-ward order reversed at the end; stored as discovered (seed first)
}

type best struct {
	score float64
	tier  engine.Tier
	path  []engine.Edge
}

// frontier is a max-heap on score; ties go to the smaller node key, then the stronger tier, then the shorter path.
type frontier []entry

func (h frontier) Len() int      { return len(h) }
func (h frontier) Swap(i, j int) { h[i], h[j] = h[j], h[i] }
func (h frontier) Less(i, j int) bool {
	a, b := h[i], h[j]
	if a.score != b.score {
		return a.score > b.score
	}
	if c := cmpNode(a.node, b.node); c != 0 {
		return c < 0
	}
	if a.tier != b.tier {
		return a.tier < b.tier
	}
	return len(a.path) < len(b.path)
}
func (h *frontier) Push(x any) { *h = append(*h, x.(entry)) }
func (h *frontier) Pop() any {
	old := *h
	n := len(old)
	x := old[n-1]
	*h = old[:n-1]
	return x
}

func cmpNode(a, b engine.Node) int {
	if c := strings.Compare(string(a.Kind), string(b.Kind)); c != 0 {
		return c
	}
	return strings.Compare(a.ID, b.ID)
}

func cmpEdge(a, b engine.Edge) int {
	if c := cmpNode(a.Src, b.Src); c != 0 {
		return c
	}
	if c := strings.Compare(string(a.Type), string(b.Type)); c != 0 {
		return c
	}
	return cmpNode(a.Dst, b.Dst)
}

// docHops counts the document-to-document hops of a path.
func docHops(path []engine.Edge) int {
	n := 0
	for _, e := range path {
		if e.Src.Kind == engine.NodeDoc && e.Dst.Kind == engine.NodeDoc {
			n++
		}
	}
	return n
}

// Impact propagates from the seeds over reverse edges and ranks the documents it reaches (§10.11).
func Impact(in *Input) Report {
	maxHops := in.MaxDocHops
	switch {
	case maxHops == 0:
		maxHops = DefaultMaxDocHops
	case maxHops < 0:
		maxHops = 0
	}
	var fr frontier
	seen := map[engine.Node]bool{}
	for _, s := range in.Seeds {
		if !seen[s] {
			seen[s] = true
			fr = append(fr, entry{score: 1.0, node: s, tier: engine.Direct})
		}
	}
	heap.Init(&fr)
	reached := map[engine.Node]best{}
	for fr.Len() > 0 {
		cur := heap.Pop(&fr).(entry)
		if cur.score < ScoreFloor-floorEpsilon {
			continue
		}
		if b, ok := reached[cur.node]; ok && b.score >= cur.score {
			continue
		}
		reached[cur.node] = best{cur.score, cur.tier, cur.path}
		if cur.node.Kind == engine.NodeDoc && docHops(cur.path) >= maxHops {
			continue
		}
		edges := slices.Clone(in.Reverse(cur.node))
		slices.SortFunc(edges, cmpEdge)
		for i := range edges {
			e := edges[i]
			if !followed[e.Type] {
				continue
			}
			decay := 1.0
			if e.Src.Kind == engine.NodeDoc && cur.node.Kind == engine.NodeDoc {
				decay = DocHopDecay
			}
			heap.Push(&fr, entry{
				score: cur.score * e.Confidence * decay,
				node:  e.Src,
				tier:  engine.Weakest(cur.tier, e.Tier),
				path:  append(slices.Clip(cur.path), e),
			})
		}
	}
	return rank(in, reached)
}

func rank(in *Input, reached map[engine.Node]best) Report {
	var items []Item
	for n, b := range reached {
		if n.Kind != engine.NodeDoc {
			continue
		}
		d, ok := in.Docs(n.ID)
		if !ok {
			continue
		}
		it := Item{Node: n, Doc: d, Score: b.score, Tier: b.tier}
		it.Rank = b.score * (0.5 + float64(d.Authority)/200) * Sensitivity(d.Intent)
		// Path was built seed-first; reported document-first.
		it.Path = slices.Clone(b.path)
		slices.Reverse(it.Path)
		if len(it.Path) > 0 {
			if ev := it.Path[0].Evidence; ev != nil {
				it.Line, it.Excerpt = ev.StartLine, ev.Excerpt
			}
		}
		items = append(items, it)
	}
	slices.SortFunc(items, func(a, b Item) int {
		switch {
		case a.Rank > b.Rank:
			return -1
		case a.Rank < b.Rank:
			return 1
		}
		if c := strings.Compare(a.Doc.Path, b.Doc.Path); c != 0 {
			return c
		}
		return strings.Compare(a.Node.ID, b.Node.ID)
	})
	if in.Limit > 0 && len(items) > in.Limit {
		items = items[:in.Limit]
	}
	var r Report
	for _, it := range items {
		switch it.Tier {
		case engine.Direct:
			r.Direct = append(r.Direct, it)
		case engine.Structural:
			r.Structural = append(r.Structural, it)
		default:
			r.Semantic = append(r.Semantic, it)
		}
	}
	return r
}
