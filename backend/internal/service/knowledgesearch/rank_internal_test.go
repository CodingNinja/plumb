package knowledgesearch

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/knowledgesearch/fuzzy"
	"plumb.app/backend/internal/store"
)

// fakeIndex serves Names from a fixed set and counts the contents asked for.
type fakeIndex struct {
	store.SearchIndex
	names map[core.ContentOID]store.ContentNames
	asked map[core.ContentOID]int
}

func (f *fakeIndex) Names(_ context.Context, oids []core.ContentOID) ([]store.ContentNames, error) {
	var out []store.ContentNames
	for _, o := range oids {
		f.asked[o]++
		if n, ok := f.names[o]; ok {
			out = append(out, n)
		}
	}
	return out, nil
}

func oid(t *testing.T, n int) core.ContentOID {
	t.Helper()
	o, err := core.ParseContentOID(fmt.Sprintf("%040x", n))
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func docUID(t *testing.T, n int) core.DocUID {
	t.Helper()
	return core.CommittedDocUID(fmt.Sprintf("%040x", n), core.RepoPath{})
}

// fixture: four documents; the snapshot view holds them all.
func fixture(t *testing.T) (*view, *contentNames, *fakeIndex) {
	t.Helper()
	idx := &fakeIndex{names: map[core.ContentOID]store.ContentNames{}, asked: map[core.ContentOID]int{}}
	docs := []struct {
		path, title string
		headings    []string
	}{
		{"design/APP_DESIGN.md", "Plumb app design", []string{"4.5.5 System page (\"Engine Trim\")", "4.5.18 Command palette", "Systems list"}},
		{"design/amendments/AM1-go-core.md", "AM1: Go core", []string{"4.5 Storage boundary (SQLite now, swappable later)", "Search seam"}},
		{"decisions/b2-28-palette.md", "b2-28: the command palette (⌘K) and its search", []string{"Context", "Decisions"}},
		{"notes/apple-pods.md", "A pod's settings", []string{"Applied data stores", "Palettes of colour"}},
	}
	v := &view{byOID: map[core.ContentOID]int{}, exact: map[docKey]int{}}
	var oids []core.ContentOID
	for i, d := range docs {
		o := oid(t, i+1)
		rp, err := core.ParseRepoPath(d.path)
		if err != nil {
			t.Fatal(err)
		}
		v.docs = append(v.docs, store.SnapshotDocumentRecord{Doc: docUID(t, i+1), Path: rp, Content: o})
		v.byOID[o] = i
		v.paths.add(nkPath, d.path, uint32(i), -1, 0)
		cn := store.ContentNames{OID: o, Path: d.path, Title: d.title}
		for j, h := range d.headings {
			cn.Headings = append(cn.Headings, store.SectionName{Ordinal: j + 1, Heading: h, Line: 10 * (j + 1)})
		}
		idx.names[o] = cn
		oids = append(oids, o)
	}
	v.items = []item{{kind: nkSystem, key: "sys:indexer", title: "Indexer"}, {kind: nkDecision, key: "adr:0007", title: "Use SQLite for storage"}}
	for i, it := range v.items {
		v.itemNm.add(it.kind, it.title, uint32(i), -1, 0)
	}
	cn := &contentNames{byOID: map[core.ContentOID]uint32{}, absent: map[core.ContentOID]bool{}}
	if err := cn.ensure(t.Context(), idx, oids, false); err != nil {
		t.Fatal(err)
	}
	return v, cn, idx
}

// ranked runs the name side of a search and returns the candidates' texts, best first.
func ranked(t *testing.T, v *view, cn *contentNames, query string) []string {
	t.Helper()
	fq := fuzzy.Parse(query)
	cands := map[string]*cand{}
	add := func(c *cand) {
		if old, ok := cands[c.key]; ok {
			old.merge(c)
			return
		}
		cands[c.key] = c
	}
	all := func(gen.KnowledgeKind) bool { return true }
	any := func(int) bool { return true }
	if n := nameCands(fq, v, cn, all, any, 40, false, add); n < 3 && longWord(fq) {
		nameCands(fq, v, cn, all, any, 40, true, add)
	}
	list := make([]*cand, 0, len(cands))
	for _, c := range cands {
		list = append(list, c)
	}
	slices.SortFunc(list, cmpCand)
	var out []string
	for _, c := range list {
		switch {
		case c.item != nil:
			out = append(out, c.item.title)
		case c.kind == gen.KnowledgeResultKindSection:
			out = append(out, c.heading)
		default:
			out = append(out, v.docs[c.doc].Path.String())
		}
	}
	return out
}

func TestNameRanking(t *testing.T) {
	v, cn, _ := fixture(t)
	cases := []struct {
		query string
		top   string
	}{
		{"palet", "decisions/b2-28-palette.md"}, // a file name first, as in Alfred
		{"apds", "design/APP_DESIGN.md"},
		{"sysp", "4.5.5 System page (\"Engine Trim\")"},
		{"storage boundry", "4.5 Storage boundary (SQLite now, swappable later)"}, // a missing letter
		{"stroage", "Use SQLite for storage"},                                     // a swapped pair (typo); shorter first
		{"indx", "Indexer"},
	}
	for _, c := range cases {
		got := ranked(t, v, cn, c.query)
		if len(got) == 0 || got[0] != c.top {
			t.Errorf("%q: top %q, want %q (all %q)", c.query, first(got), c.top, got)
		}
	}
	// Word starts and contiguous runs beat letters spread out: "palet" puts both palette headings and the
	// palette document before anything else, the shorter heading first.
	got := ranked(t, v, cn, "palet")
	if len(got) < 3 || !slices.Contains(got[:3], "4.5.18 Command palette") || !slices.Contains(got[:3], "Palettes of colour") {
		t.Errorf("palet order: %q", got)
	}
}

func first(s []string) string {
	if len(s) == 0 {
		return ""
	}
	return s[0]
}

// TestNamesOncePerContent: two snapshots that share a content load and keep its names once, and each snapshot sees
// the hit at its own document.
func TestNamesOncePerContent(t *testing.T) {
	a, cn, idx := fixture(t)
	before := cn.names.len()
	// Snapshot b: content 2 at another path (a branch that moved the file), and content 1 again.
	b := &view{byOID: map[core.ContentOID]int{}, exact: map[docKey]int{}}
	for i, p := range []string{"moved/AM1.md", "design/APP_DESIGN.md"} {
		rp, _ := core.ParseRepoPath(p)
		o := oid(t, 2-i)
		b.docs = append(b.docs, store.SnapshotDocumentRecord{Doc: docUID(t, 10+i), Path: rp, Content: o})
		b.byOID[o] = i
		b.paths.add(nkPath, p, uint32(i), -1, 0)
	}
	if err := cn.ensure(t.Context(), idx, []core.ContentOID{oid(t, 2), oid(t, 1)}, false); err != nil {
		t.Fatal(err)
	}
	if cn.names.len() != before || idx.asked[oid(t, 1)] != 1 || idx.asked[oid(t, 2)] != 1 {
		t.Fatalf("names loaded again: %d -> %d, asked %v", before, cn.names.len(), idx.asked)
	}
	for _, v := range []*view{a, b} {
		got := ranked(t, v, cn, "storage boundary")
		if first(got) != "4.5 Storage boundary (SQLite now, swappable later)" {
			t.Fatalf("view %v: %q", v.docs[0].Path, got)
		}
	}
	// Content 3 is not in snapshot b: its headings are not hits there.
	if got := ranked(t, b, cn, "b2-28"); slices.Contains(got, "Context") || slices.Contains(got, "decisions/b2-28-palette.md") {
		t.Fatalf("b sees a's content: %q", got)
	}
}

// TestPicksLiftAHit: a hit picked before for the query goes first and says so.
func TestPicksLiftAHit(t *testing.T) {
	v, cn, _ := fixture(t)
	fq := fuzzy.Parse("pa")
	var list []*cand
	for i := range v.docs {
		list = append(list, &cand{key: fmt.Sprintf("d:%d", i), tier: tierName, score: float64(100 - i), kind: gen.KnowledgeResultKindDoc, doc: i, ord: -1})
	}
	picked := v.docs[3].Doc.String()
	hits, err := resolve(t.Context(), nil, v, cn, fq, list, map[string]float64{picked: 1})
	if err != nil {
		t.Fatal(err)
	}
	if hits[0].ID != picked || !slices.Contains(hits[0].Why.Priors, "picked") {
		t.Fatalf("picked not first: %+v", hits[0])
	}
	if hits[1].ID != v.docs[0].Doc.String() || len(hits[1].Why.Priors) != 0 {
		t.Fatalf("order after the pick: %+v", hits[1])
	}
}

func TestCleanRanged(t *testing.T) {
	s, rs := cleanRanged("a​bc", []fuzzy.Range{{Start: 2, End: 4}})
	if s != "abc" || len(rs) != 1 || rs[0].Start != 1 || rs[0].End != 3 {
		t.Fatalf("%q %v", s, rs)
	}
}
