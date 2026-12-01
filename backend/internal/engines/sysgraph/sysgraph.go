package sysgraph

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// The limits of one graph.
const (
	// MaxEdges is the most connections kept; the weaker ones are counted in Graph.More.
	MaxEdges = 1000
	// MaxEvidence is the most references kept as evidence of one connection.
	MaxEvidence = 5
)

// BasisDocLinks is Edge.Basis of a connection made of documents that point at another system's documents or files.
const BasisDocLinks = "doc_links"

// BasisCodeImports is Edge.Basis of a connection made of code files that import another system's code (m89-09).
const BasisCodeImports = "code_imports"

// KindCodeImport is Evidence.Kind of one such import.
const KindCodeImport = "code_import"

// The Edge.Kind values: a connection the documents show, or one the code shows. The same two systems can have one of
// each.
const (
	EdgeKindDoc  = "doc"
	EdgeKindCode = "code"
)

// KindDocLink is Evidence.Kind of one such reference.
const KindDocLink = "doc_link"

// System is a system of the snapshot (the fields of store.SubsystemRecord the graph needs).
type System struct {
	Key, Title, Parent string
	Roots              []string
}

// Member is a member document of a system, with the weight the subsystem engine gave it.
type Member struct {
	System, Doc string
	Weight      float64
}

// Doc is a document: its uid text and its repository path.
type Doc struct{ ID, Path string }

// Ref is one reference of a document that resolved to a target: a document (DstDoc) or a file (DstPath; for a
// symbol, the path of the symbol's file). Line is 1-based, 0 when unknown.
type Ref struct {
	Doc     string
	DstDoc  string
	DstPath string
	Line    int
}

// Import is one import of a code file that resolved to another file of the snapshot (an imports@1 edge). Line is
// 1-based, 0 when unknown.
type Import struct {
	From, To string
	Line     int
}

// Decision is a decision visible in the snapshot. System is the system key the store already holds for it, "".
type Decision struct {
	Key, DocID, Path, System string
}

// Input is everything Derive reads.
type Input struct {
	Systems   []System
	Members   []Member
	Docs      []Doc
	Refs      []Ref
	Imports   []Import
	Decisions []Decision
}

// Evidence is one reference behind a connection.
type Evidence struct {
	Kind         string `json:"kind"`
	Text         string `json:"text"`
	DocUID       string `json:"doc_uid,omitempty"`
	DocPath      string `json:"doc_path,omitempty"`
	Line         int    `json:"line,omitempty"`
	TargetPath   string `json:"target_path,omitempty"`
	TargetDocUID string `json:"target_doc_uid,omitempty"`
}

// Edge is a connection from one system to another.
type Edge struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Label string `json:"label"`
	Basis string `json:"basis"`
	// Kind is EdgeKindDoc or EdgeKindCode; "" in a graph stored before m89-09 means doc.
	Kind     string     `json:"kind,omitempty"`
	Count    int        `json:"count"`
	Strength float64    `json:"strength"`
	Evidence []Evidence `json:"evidence"`
}

// Graph is the output of Derive: Edges are strongest first (count, then from, then to), More the connections left out
// over MaxEdges, and DecisionCounts the visible decisions of each system that has any (by system key).
type Graph struct {
	Edges          []Edge         `json:"edges"`
	More           int            `json:"more"`
	DecisionCounts map[string]int `json:"decision_counts,omitempty"`
}

type pair struct {
	from, to int
	code     bool
}

// cand is one distinct reference of a pair.
type cand struct {
	doc, target string
	ev          Evidence
}

// placer places documents and paths in systems (the one rule of decisions/sys-map-backend.md): a document by its
// member systems, strongest first, else by the system root that holds its path; a path by the longest root that is a
// prefix of it.
type placer struct {
	systems      []System
	idx          map[string]int
	paths        map[string]string
	ofPath       func(string) (int, bool)
	systemsOfDoc func(string) []int
}

func newPlacer(in *Input) *placer {
	systems := slices.Clone(in.Systems)
	slices.SortFunc(systems, func(a, b System) int { return cmp.Compare(a.Key, b.Key) })
	idx := make(map[string]int, len(systems))
	roots := map[string]int{}
	for i := range systems {
		idx[systems[i].Key] = i
		for _, r := range systems[i].Roots {
			r = strings.Trim(r, "/")
			if r == "" {
				continue
			}
			if _, taken := roots[r]; !taken {
				roots[r] = i // sorted by key: the smaller key wins a shared root
			}
		}
	}
	ofPath := func(p string) (int, bool) {
		for p != "" && p != "." {
			if i, ok := roots[p]; ok {
				return i, true
			}
			j := strings.LastIndexByte(p, '/')
			if j < 0 {
				return 0, false
			}
			p = p[:j]
		}
		return 0, false
	}
	paths := make(map[string]string, len(in.Docs))
	for _, d := range in.Docs {
		paths[d.ID] = d.Path
	}
	members := slices.Clone(in.Members)
	slices.SortFunc(members, func(a, b Member) int {
		return cmp.Or(cmp.Compare(b.Weight, a.Weight), cmp.Compare(a.System, b.System), cmp.Compare(a.Doc, b.Doc))
	})
	docSys := map[string][]int{}
	for _, m := range members {
		if i, ok := idx[m.System]; ok && !slices.Contains(docSys[m.Doc], i) {
			docSys[m.Doc] = append(docSys[m.Doc], i)
		}
	}
	// systemsOfDoc: the member systems, strongest first; a document that is a member of none is placed by its path.
	systemsOfDoc := func(doc string) []int {
		if s := docSys[doc]; len(s) > 0 {
			return s
		}
		if i, ok := ofPath(paths[doc]); ok {
			return []int{i}
		}
		return nil
	}
	return &placer{systems: systems, idx: idx, paths: paths, ofPath: ofPath, systemsOfDoc: systemsOfDoc}
}

// Attribute returns the system of each decision key: the strongest member system of its source document, else the
// system whose root holds its source path. A decision with neither (a commit or agent decision without a path, or a
// path outside every system) has no entry. The stored System of a decision is ignored: this is what sets it.
func Attribute(in *Input) map[string]string {
	p := newPlacer(in)
	out := map[string]string{}
	for i := range in.Decisions {
		d := &in.Decisions[i]
		if _, done := out[d.Key]; done || d.Key == "" {
			continue
		}
		if d.DocID != "" {
			if l := p.systemsOfDoc(d.DocID); len(l) > 0 {
				out[d.Key] = p.systems[l[0]].Key
				continue
			}
		}
		if d.Path != "" {
			if s, ok := p.ofPath(d.Path); ok {
				out[d.Key] = p.systems[s].Key
			}
		}
	}
	return out
}

// Derive derives the connections and the decision counts.
func Derive(in *Input) Graph {
	pl := newPlacer(in)
	systems, idx, paths, ofPath, systemsOfDoc := pl.systems, pl.idx, pl.paths, pl.ofPath, pl.systemsOfDoc
	related := func(a, b int) bool { return a == b || ancestor(systems, idx, a, b) || ancestor(systems, idx, b, a) }

	cands := map[pair]map[[2]string]cand{}
	for i := range in.Refs {
		r := &in.Refs[i]
		src := systemsOfDoc(r.Doc)
		if len(src) == 0 {
			continue
		}
		var dst int
		var target string
		if r.DstDoc != "" {
			d := systemsOfDoc(r.DstDoc)
			if len(d) == 0 {
				continue
			}
			dst, target = d[0], paths[r.DstDoc]
			if target == "" {
				target = r.DstDoc
			}
		} else {
			d, ok := ofPath(r.DstPath)
			if !ok {
				continue
			}
			dst, target = d, r.DstPath
		}
		if slices.Contains(src, dst) {
			continue // the document belongs to the target system too: not a connection between two systems
		}
		docPath := paths[r.Doc]
		for _, s := range src {
			if related(s, dst) {
				continue
			}
			p := pair{from: s, to: dst}
			if cands[p] == nil {
				cands[p] = map[[2]string]cand{}
			}
			k := [2]string{r.Doc, target}
			ev := Evidence{Kind: KindDocLink, DocUID: r.Doc, DocPath: docPath, Line: r.Line, TargetPath: target, TargetDocUID: r.DstDoc}
			ev.Text = evidenceText(&ev)
			if old, seen := cands[p][k]; !seen || (r.Line > 0 && (old.ev.Line == 0 || r.Line < old.ev.Line)) {
				cands[p][k] = cand{doc: r.Doc, target: target, ev: ev}
			}
		}
	}

	// Code: a file's import of a file of another system, both placed by the longest system root holding their path.
	for i := range in.Imports {
		im := &in.Imports[i]
		s, ok := ofPath(im.From)
		if !ok {
			continue
		}
		d, ok := ofPath(im.To)
		if !ok || related(s, d) {
			continue
		}
		p := pair{from: s, to: d, code: true}
		if cands[p] == nil {
			cands[p] = map[[2]string]cand{}
		}
		k := [2]string{im.From, im.To}
		ev := Evidence{Kind: KindCodeImport, DocPath: im.From, Line: im.Line, TargetPath: im.To}
		ev.Text = evidenceText(&ev)
		if _, seen := cands[p][k]; !seen {
			cands[p][k] = cand{doc: im.From, target: im.To, ev: ev}
		}
	}

	g := Graph{Edges: []Edge{}}
	maxCount := map[string]int{} // per kind: code imports outnumber document links, so each kind is scaled on its own
	for p, m := range cands {
		e := Edge{
			From: systems[p.from].Key, To: systems[p.to].Key, Basis: BasisDocLinks, Kind: EdgeKindDoc, Count: len(m),
			Label: fmt.Sprintf("%s's documents refer to %s", systems[p.from].Title, systems[p.to].Title),
		}
		if p.code {
			e.Basis, e.Kind = BasisCodeImports, EdgeKindCode
			e.Label = fmt.Sprintf("%s's code uses %s", systems[p.from].Title, systems[p.to].Title)
		}
		list := make([]cand, 0, len(m))
		for _, c := range m {
			list = append(list, c)
		}
		e.Evidence = pickEvidence(list)
		g.Edges = append(g.Edges, e)
		maxCount[e.Kind] = max(maxCount[e.Kind], e.Count)
	}
	slices.SortFunc(g.Edges, func(a, b Edge) int {
		return cmp.Or(cmp.Compare(b.Count, a.Count), cmp.Compare(a.From, b.From), cmp.Compare(a.To, b.To), cmp.Compare(a.Kind, b.Kind))
	})
	for i := range g.Edges {
		g.Edges[i].Strength = float64(g.Edges[i].Count) / float64(maxCount[g.Edges[i].Kind])
	}
	if len(g.Edges) > MaxEdges {
		g.More = len(g.Edges) - MaxEdges
		g.Edges = g.Edges[:MaxEdges]
	}
	g.DecisionCounts = decisionCounts(in.Decisions, systems, idx, systemsOfDoc, ofPath)
	return g
}

// decisionCounts counts the distinct decisions of each system: the system the store holds for it, else the strongest
// member system of its source document, else the system whose root holds its source path.
func decisionCounts(ds []Decision, systems []System, idx map[string]int, ofDoc func(string) []int, ofPath func(string) (int, bool)) map[string]int {
	out := map[string]int{}
	seen := map[string]bool{}
	for i := range ds {
		d := &ds[i]
		if seen[d.Key] {
			continue
		}
		seen[d.Key] = true
		s, ok := idx[d.System]
		if !ok && d.DocID != "" {
			if l := ofDoc(d.DocID); len(l) > 0 {
				s, ok = l[0], true
			}
		}
		if !ok && d.Path != "" {
			s, ok = ofPath(d.Path)
		}
		if ok {
			out[systems[s].Key]++
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// ancestor reports whether system a is a (grand)parent of system b.
func ancestor(systems []System, idx map[string]int, a, b int) bool {
	for n := 0; n < len(systems); n++ {
		p, ok := idx[systems[b].Parent]
		if !ok {
			return false
		}
		if p == a {
			return true
		}
		b = p
	}
	return false
}

// pickEvidence keeps up to MaxEvidence references: one per document first (the ones with a line first), then more.
func pickEvidence(list []cand) []Evidence {
	slices.SortFunc(list, func(a, b cand) int {
		return cmp.Or(cmp.Compare(a.ev.DocPath, b.ev.DocPath), cmp.Compare(a.doc, b.doc), cmp.Compare(a.target, b.target))
	})
	out := make([]Evidence, 0, MaxEvidence)
	seenDoc := map[string]bool{}
	var rest []Evidence
	for _, c := range list {
		if !seenDoc[c.doc] && len(out) < MaxEvidence {
			seenDoc[c.doc] = true
			out = append(out, c.ev)
		} else {
			rest = append(rest, c.ev)
		}
	}
	for _, e := range rest {
		if len(out) == MaxEvidence {
			break
		}
		out = append(out, e)
	}
	return out
}

func evidenceText(e *Evidence) string {
	from := cmp.Or(e.DocPath, "A document")
	if e.Line > 0 {
		from = fmt.Sprintf("%s (line %d)", from, e.Line)
	}
	if e.Kind == KindCodeImport {
		return from + " imports " + e.TargetPath
	}
	return from + " points to " + e.TargetPath
}
