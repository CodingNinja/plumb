package islands

import (
	"cmp"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"plumb.app/backend/internal/engines/engine"
)

// Doc is one document of the snapshot.
type Doc struct {
	UID  string
	Path string
	// ContentOID is the document's content, quoted in the finding's evidence.
	ContentOID string
	// Root is true for a member of the root set R (refs.Roots): a component holding one is reachable, never an island.
	Root bool
	// ChangedMs is the commit time of the document's last change, Unix ms; 0 when unknown.
	ChangedMs int64
	// Headings are the heading texts of the document, for the island's label.
	Headings []string
}

// Subsystem is one subsystem node. Documented is true when the subsystem is documented (a subsystem with
// coverage 'documented'); a component holding one is never an island.
type Subsystem struct {
	ID         string
	Documented bool
}

// Link is one undirected connection between two nodes, taken from a relationships row. Only Direct and Structural
// links join components: an AI-proposed (Semantic) link never bridges islands. A link to a node that is neither a
// listed document nor a listed subsystem (a file, a symbol) is ignored.
type Link struct {
	A, B engine.Node
	Tier engine.Tier
}

// Input is everything Find reads.
type Input struct {
	Docs []Doc
	// Subsystems is the subsystem nodes of the snapshot. It is empty in M4: the subsystems engine (M5) fills it, and
	// the adapter then reads the documented flag from subsystems.coverage. The engine treats it as a plain parameter.
	Subsystems []Subsystem
	Links      []Link
	// AsOfMs is the injected clock (meta.as_of), Unix ms: the reference time of recency.
	AsOfMs int64
}

// Component is one connected component of two or more nodes. ID numbers the components from 1 by each one's
// smallest node (kind, then id), so it is stable across rebuilds.
type Component struct {
	ID    int
	Nodes []engine.Node
}

// Island is one isolated cluster of documents.
type Island struct {
	Component int
	// Docs are the member documents, sorted by uid.
	Docs []Doc
	// NewestMs and OldestMs are the newest and oldest known last-change times, Unix ms; 0 when none is known.
	NewestMs, OldestMs int64
	Label              string
	// Recency is the weight in (0, 1] of the newest change (0 when unknown); Score is len(Docs) x Recency.
	Recency, Score float64
	// AgeDays is the age of the newest change at as_of in whole days (0 when unknown or in the future).
	AgeDays int
	// Rank is 1 for the island with the highest score.
	Rank int
}

// Result is what Find returns: all components of two or more nodes, and the islands ranked by score (highest
// first, ties by component id).
type Result struct {
	Components []Component
	Islands    []Island
}

// Find runs the union-find. The output is a pure function of the input: it does not depend on the order of Docs,
// Subsystems or Links.
func Find(in *Input) Result {
	docs := map[string]*Doc{}
	parent := map[engine.Node]engine.Node{}
	for i := range in.Docs {
		d := &in.Docs[i]
		docs[d.UID] = d
		parent[engine.Node{Kind: engine.NodeDoc, ID: d.UID}] = engine.Node{Kind: engine.NodeDoc, ID: d.UID}
	}
	documented := map[engine.Node]bool{}
	for _, s := range in.Subsystems {
		n := engine.Node{Kind: engine.NodeSubsystem, ID: s.ID}
		parent[n] = n
		documented[n] = s.Documented
	}
	find := func(n engine.Node) engine.Node {
		for parent[n] != n {
			parent[n] = parent[parent[n]]
			n = parent[n]
		}
		return n
	}
	linked := map[engine.Node]bool{}
	for _, l := range in.Links {
		_, okA := parent[l.A]
		_, okB := parent[l.B]
		if !okA || !okB || l.A == l.B || (l.Tier != engine.Direct && l.Tier != engine.Structural) {
			continue
		}
		linked[l.A], linked[l.B] = true, true
		ra, rb := find(l.A), find(l.B)
		if ra != rb {
			parent[ra] = rb
		}
	}
	groups := map[engine.Node][]engine.Node{}
	for _, n := range slices.SortedFunc(maps.Keys(linked), compareNode) {
		r := find(n)
		groups[r] = append(groups[r], n)
	}
	var comps []Component
	for _, nodes := range groups {
		slices.SortFunc(nodes, compareNode)
		comps = append(comps, Component{Nodes: nodes})
	}
	slices.SortFunc(comps, func(a, b Component) int { return compareNode(a.Nodes[0], b.Nodes[0]) })
	var res Result
	for i := range comps {
		c := &comps[i]
		c.ID = i + 1
		if isl, ok := island(c, docs, documented, in.AsOfMs); ok {
			res.Islands = append(res.Islands, isl)
		}
	}
	res.Components = comps
	slices.SortStableFunc(res.Islands, func(a, b Island) int {
		return cmp.Or(cmp.Compare(b.Score, a.Score), cmp.Compare(a.Component, b.Component))
	})
	for i := range res.Islands {
		res.Islands[i].Rank = i + 1
	}
	return res
}

func compareNode(a, b engine.Node) int {
	return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.ID, b.ID))
}

// island turns a component into an island when it qualifies.
func island(c *Component, docs map[string]*Doc, documented map[engine.Node]bool, asOf int64) (Island, bool) {
	var members []Doc
	for _, n := range c.Nodes {
		switch {
		case n.Kind == engine.NodeSubsystem && documented[n]:
			return Island{}, false
		case n.Kind == engine.NodeDoc:
			d := docs[n.ID]
			if d.Root {
				return Island{}, false
			}
			members = append(members, *d)
		}
	}
	if len(members) < MinDocs {
		return Island{}, false
	}
	isl := Island{Component: c.ID, Docs: members, Label: label(members)}
	for i := range members {
		t := members[i].ChangedMs
		if t == 0 {
			continue
		}
		if isl.NewestMs == 0 || t > isl.NewestMs {
			isl.NewestMs = t
		}
		if isl.OldestMs == 0 || t < isl.OldestMs {
			isl.OldestMs = t
		}
	}
	if isl.NewestMs != 0 {
		ageDays := max(0, float64(asOf-isl.NewestMs)/float64(24*60*60*1000))
		isl.AgeDays = int(ageDays)
		isl.Recency = math.Pow(0.5, ageDays/RecencyHalfLifeDays)
	}
	isl.Score = float64(len(members)) * isl.Recency
	return isl, true
}

// label is the top LabelTerms heading terms by count across the members (lower-cased words of MinTermLen or more
// that are not stop words and not numbers), most frequent first, ties alphabetical, joined by a space.
func label(members []Doc) string {
	count := map[string]int{}
	for i := range members {
		for _, h := range members[i].Headings {
			for _, w := range strings.FieldsFunc(strings.ToLower(h), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
				if len([]rune(w)) < MinTermLen || stopWords[w] {
					continue
				}
				if _, err := strconv.Atoi(w); err == nil {
					continue
				}
				count[w]++
			}
		}
	}
	terms := make([]string, 0, len(count))
	for w := range count {
		terms = append(terms, w)
	}
	slices.SortFunc(terms, func(a, b string) int { return cmp.Or(cmp.Compare(count[b], count[a]), cmp.Compare(a, b)) })
	return strings.Join(terms[:min(LabelTerms, len(terms))], " ")
}
