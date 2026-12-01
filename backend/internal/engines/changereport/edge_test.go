package changereport

import (
	"fmt"
	"math/bits"
	"slices"
	"strings"
	"testing"
)

func withHash(s Section, h uint64) Section { s.SimHash, s.HasSimHash = h, true; return s }

func changesByNew(al Alignment) map[int]Pair {
	m := map[int]Pair{}
	for _, p := range al.Pairs {
		m[p.New] = p
	}
	return m
}

func TestAlignEmpty(t *testing.T) {
	if p := Align(nil, nil).Pairs; len(p) != 0 {
		t.Fatalf("pairs = %v", p)
	}
	b := []Section{sec(0, "A", "h", 3)}
	if p := Align(nil, b).Pairs; len(p) != 1 || p[0].Change != Added || p[0].Old != -1 {
		t.Fatalf("pairs = %+v", p)
	}
	if p := Align(b, nil).Pairs; len(p) != 1 || p[0].Change != Removed || p[0].New != -1 {
		t.Fatalf("pairs = %+v", p)
	}
}

func TestAlignDuplicatePathsPairInOrder(t *testing.T) {
	a := []Section{sec(0, "Notes", "h1", 5), sec(1, "Notes", "h2", 5)}
	b := []Section{sec(0, "Notes", "h1", 5), sec(1, "Notes", "h2", 5), sec(2, "Notes", "h3", 5)}
	m := changesByNew(Align(a, b))
	if m[0].Old != 0 || m[1].Old != 1 || m[0].Change != Unchanged || m[1].Change != Unchanged {
		t.Fatalf("pairs = %+v", m)
	}
	if m[2].Change != Added {
		t.Fatalf("third = %+v", m[2])
	}
}

func TestAlignAnchorRequiresSameLevel(t *testing.T) {
	x := sec(0, "A › Same", "h1", 5)
	y := sec(0, "B › Same", "h1x", 5)
	y.Level = 3
	p := Align([]Section{x}, []Section{y}).Pairs
	if len(p) != 2 {
		t.Fatalf("different levels must not pair: %+v", p)
	}
}

func TestAlignEqualBodyDifferentHeadingIsRenamedUnchangedBody(t *testing.T) {
	x := sec(0, "Old", "same", 5)
	y := sec(0, "New", "same", 5)
	y.Anchor = "new"
	p := Align([]Section{x}, []Section{y}).Pairs
	if len(p) != 1 || p[0].Change != Renamed || p[0].BodyChanged {
		t.Fatalf("pairs = %+v", p)
	}
}

func TestAlignZeroWordBodiesDoNotPairByHash(t *testing.T) {
	x := sec(0, "Old", "empty", 0)
	y := sec(0, "New", "empty", 0)
	y.Anchor = "new"
	if p := Align([]Section{x}, []Section{y}).Pairs; len(p) != 2 {
		t.Fatalf("empty bodies must not pair by hash: %+v", p)
	}
}

func TestAlignHammingBoundary(t *testing.T) {
	mk := func(flip int) Alignment {
		x := withHash(sec(0, "Old", "a", 50), 0)
		y := withHash(sec(0, "New", "b", 50), (uint64(1)<<flip)-1)
		y.Anchor = "new"
		return Align([]Section{x}, []Section{y})
	}
	if d := bits.OnesCount64((uint64(1) << MaxHamming) - 1); d != MaxHamming {
		t.Fatal("test setup")
	}
	if p := mk(MaxHamming).Pairs; len(p) != 1 || p[0].Change != Renamed {
		t.Fatalf("distance %d must pair: %+v", MaxHamming, p)
	}
	if p := mk(MaxHamming + 1).Pairs; len(p) != 2 {
		t.Fatalf("distance %d must not pair: %+v", MaxHamming+1, p)
	}
}

func TestAlignSimHashClosestFirstAndOneToOne(t *testing.T) {
	a := []Section{withHash(sec(0, "O1", "a1", 50), 0b0)}
	b := []Section{
		withHash(sec(0, "N1", "b1", 50), 0b1111), // distance 4
		withHash(sec(1, "N2", "b2", 50), 0b1),    // distance 1: wins
	}
	b[0].Anchor, b[1].Anchor = "n1", "n2"
	m := changesByNew(Align(a, b))
	if m[1].Change != Renamed || m[1].Old != 0 || m[0].Change != Added {
		t.Fatalf("pairs = %+v", m)
	}
}

func TestAlignSimHashSkippedWhenTooManyPairs(t *testing.T) {
	n := 600 // 600*600 > MaxSimPairs
	var a, b []Section
	for i := range n {
		a = append(a, withHash(sec(i, fmt.Sprintf("O%d", i), fmt.Sprintf("a%d", i), 50), 7))
		b = append(b, withHash(sec(i, fmt.Sprintf("N%d", i), fmt.Sprintf("b%d", i), 50), 7))
	}
	for _, p := range Align(a, b).Pairs {
		if p.Change != Added && p.Change != Removed {
			t.Fatalf("beyond MaxSimPairs leftovers stay added/removed, got %+v", p)
		}
	}
}

func TestAlignDeterministicAndOrdered(t *testing.T) {
	var a, b []Section
	for i := range 20 {
		a = append(a, withHash(sec(i, fmt.Sprintf("O%d", i), fmt.Sprintf("a%d", i), 50), uint64(i)))
		b = append(b, withHash(sec(i, fmt.Sprintf("N%d", 19-i), fmt.Sprintf("b%d", i), 50), uint64(i)))
	}
	first := Align(a, b)
	for range 5 {
		if !slices.Equal(first.Pairs, Align(a, b).Pairs) {
			t.Fatal("not deterministic")
		}
	}
	// Pairs are ordered by new ordinal, removed after.
	last := -1
	for _, p := range first.Pairs {
		if p.New >= 0 {
			if p.New <= last {
				t.Fatalf("not ordered by new ordinal: %+v", first.Pairs)
			}
			last = p.New
		}
	}
}

func TestBuildNoChange(t *testing.T) {
	v := &Version{Sections: []Section{sec(0, "A", "h", 10)}}
	r := Build(v, v)
	if r.Headline != "No substantive change." || r.RewriteRatio != 0 || r.Counts.SectionsUnchanged != 1 {
		t.Fatalf("report = %+v", r)
	}
}

func TestBuildEmptyBothSides(t *testing.T) {
	r := Build(&Version{}, &Version{})
	if r.RewriteRatio != 0 || r.Headline != "No substantive change." {
		t.Fatalf("report = %+v", r)
	}
	j, err := r.JSON()
	if err != nil || !strings.Contains(string(j), `"claim_changes":[]`) || !strings.Contains(string(j), `"links_added":[]`) {
		t.Fatalf("empty lists must encode as [], got %s (%v)", j, err)
	}
}

func TestBuildRewriteRatio(t *testing.T) {
	a := &Version{Sections: []Section{sec(0, "A", "h1", 10), sec(1, "B", "h2", 10)}}
	b := &Version{Sections: []Section{sec(0, "A", "h1", 10), sec(1, "B", "h2x", 10)}}
	r := Build(a, b)
	if r.RewriteRatio != 0.5 { // 20 changed of 40 words
		t.Fatalf("ratio = %v", r.RewriteRatio)
	}
	if !strings.HasSuffix(r.Headline, "50% rewritten") {
		t.Fatalf("headline = %q", r.Headline)
	}
	// Added section only: its words count once.
	c := &Version{Sections: append(slices.Clone(a.Sections), sec(2, "C", "h3", 20))}
	r = Build(a, c)
	if r.RewriteRatio != 20.0/60.0 || r.Counts.SectionsAdded != 1 {
		t.Fatalf("ratio = %v counts %+v", r.RewriteRatio, r.Counts)
	}
}

func TestBuildMovedSectionBodyUnchangedAddsNoRewrite(t *testing.T) {
	a := &Version{Sections: []Section{sec(0, "A › X", "h", 10)}}
	m := sec(0, "B › X", "h", 10)
	m.Anchor = "x"
	r := Build(a, &Version{Sections: []Section{m}})
	if r.RewriteRatio != 0 || r.Counts.SectionsMoved != 1 {
		t.Fatalf("ratio %v counts %+v", r.RewriteRatio, r.Counts)
	}
}

func TestBuildTasksCompleted(t *testing.T) {
	x := sec(0, "T", "h1", 5)
	x.TasksTotal, x.TasksChecked = 4, 1
	y := sec(0, "T", "h2", 5)
	y.TasksTotal, y.TasksChecked = 4, 3
	r := Build(&Version{Sections: []Section{x}}, &Version{Sections: []Section{y}})
	if r.Counts.TasksCompleted != 2 || !strings.Contains(r.Headline, "2 tasks completed") {
		t.Fatalf("counts %+v headline %q", r.Counts, r.Headline)
	}
	// Un-checking does not count as negative.
	r = Build(&Version{Sections: []Section{y}}, &Version{Sections: []Section{x}})
	if r.Counts.TasksCompleted != 0 {
		t.Fatalf("counts %+v", r.Counts)
	}
}

func TestBuildClaims(t *testing.T) {
	a := &Version{Claims: []Claim{{"k1", "1", "one"}, {"k2", "2", "two"}, {"k3", "3", "three"}, {"k1", "9", "dup ignored"}}}
	b := &Version{Claims: []Claim{{"k1", "1", "one"}, {"k2", "22", "two!"}, {"k4", "4", "four"}}}
	r := Build(a, b)
	c := r.Counts
	if c.ClaimsChanged != 1 || c.ClaimsAdded != 1 || c.ClaimsRemoved != 1 {
		t.Fatalf("counts %+v", c)
	}
	if len(r.ClaimChanges) != 1 || r.ClaimChanges[0] != (ClaimChange{"k2", "two", "two!"}) {
		t.Fatalf("changes %+v", r.ClaimChanges)
	}
}

func TestBuildLinksDistinctAndSorted(t *testing.T) {
	a := &Version{Links: []string{"b", "b", "a"}}
	b := &Version{Links: []string{"d", "c", "c", "a"}}
	r := Build(a, b)
	if !slices.Equal(r.LinksAdded, []string{"c", "d"}) || !slices.Equal(r.LinksRemoved, []string{"b"}) {
		t.Fatalf("added %v removed %v", r.LinksAdded, r.LinksRemoved)
	}
	if r.Counts.LinksAdded != 2 || r.Counts.LinksRemoved != 1 {
		t.Fatalf("counts %+v", r.Counts)
	}
	if !strings.Contains(r.Headline, "2 references added, 1 reference removed") {
		t.Fatalf("headline %q", r.Headline)
	}
}

func TestBuildListsBoundedCountsFull(t *testing.T) {
	var links []string
	var claimsA, claimsB []Claim
	n := MaxListed + 50
	for i := range n {
		links = append(links, fmt.Sprintf("l%04d", i))
		k := fmt.Sprintf("k%04d", i)
		claimsA = append(claimsA, Claim{k, "1", "x"})
		claimsB = append(claimsB, Claim{k, "2", "y"})
	}
	r := Build(&Version{Claims: claimsA}, &Version{Links: links, Claims: claimsB})
	if len(r.LinksAdded) != MaxListed || r.Counts.LinksAdded != n {
		t.Fatalf("links %d counts %d", len(r.LinksAdded), r.Counts.LinksAdded)
	}
	if len(r.ClaimChanges) != MaxListed || r.Counts.ClaimsChanged != n {
		t.Fatalf("claims %d counts %d", len(r.ClaimChanges), r.Counts.ClaimsChanged)
	}
	if r.ClaimChanges[0].Key != "k0000" {
		t.Fatal("bounded list must keep the first keys in order")
	}
}

func TestBuildStatusChanges(t *testing.T) {
	a := &Version{
		Decisions: []Status{{"d2", "B", "proposed"}, {"d1", "A", "proposed"}, {"d3", "C", "accepted"}},
		Ideas:     []Status{{"i1", "I", "open"}},
	}
	b := &Version{
		Decisions: []Status{{"d1", "A", "accepted"}, {"d2", "B", "rejected"}, {"d3", "C", "accepted"}, {"d4", "New", "proposed"}},
		Ideas:     []Status{{"i1", "I", "adopted"}},
	}
	r := Build(a, b)
	if len(r.Decisions) != 2 || r.Decisions[0].Key != "d1" || r.Decisions[0].From != "proposed" || r.Decisions[0].To != "accepted" || r.Decisions[1].Key != "d2" {
		t.Fatalf("decisions %+v", r.Decisions)
	}
	if len(r.Ideas) != 1 || r.Counts.DecisionChanges != 2 || r.Counts.IdeaChanges != 1 {
		t.Fatalf("ideas %+v counts %+v", r.Ideas, r.Counts)
	}
	if !strings.Contains(r.Headline, "2 decision statuses changed") || !strings.Contains(r.Headline, "1 idea status changed") {
		t.Fatalf("headline %q", r.Headline)
	}
}

func TestBuildInputOrderDoesNotMatter(t *testing.T) {
	a := &Version{Links: []string{"x", "y"}, Claims: []Claim{{"a", "1", "1"}, {"b", "1", "1"}}}
	b := &Version{Links: []string{"z"}, Claims: []Claim{{"a", "2", "2"}, {"b", "2", "2"}}}
	a2 := &Version{Links: []string{"y", "x"}, Claims: []Claim{{"b", "1", "1"}, {"a", "1", "1"}}}
	b2 := &Version{Links: []string{"z"}, Claims: []Claim{{"b", "2", "2"}, {"a", "2", "2"}}}
	r1, r2 := Build(a, b), Build(a2, b2)
	j1, _ := r1.JSON()
	j2, _ := r2.JSON()
	if string(j1) != string(j2) {
		t.Fatalf("order changed the report:\n%s\n%s", j1, j2)
	}
}

func TestReportJSONGolden(t *testing.T) {
	a := &Version{
		Sections: []Section{sec(0, "A", "h1", 10), sec(1, "B", "h2", 10)},
		Claims:   []Claim{{"k1", "10", "rate is 10 Hz"}},
	}
	b := &Version{
		Sections: []Section{sec(0, "A", "h1", 10), sec(1, "B", "h2x", 10)},
		Claims:   []Claim{{"k1", "20", "rate is 20 Hz"}},
		Links:    []string{"inline|a.md#"},
	}
	r := Build(a, b)
	j, err := r.JSON()
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"rule_version":1,"headline":"1 fact changed, 1 reference added, 50% rewritten","rewrite_ratio":0.5,` +
		`"alignment":{"pairs":[{"change":"unchanged","old":0,"new":0,"path":"A","body_changed":false},{"change":"modified","old":1,"new":1,"path":"B","body_changed":false}]},` +
		`"counts":{"SectionsAdded":0,"SectionsRemoved":0,"SectionsModified":1,"SectionsMoved":0,"SectionsUnchanged":1,"ClaimsChanged":1,"ClaimsAdded":0,"ClaimsRemoved":0,"LinksAdded":1,"LinksRemoved":0,"DecisionChanges":0,"IdeaChanges":0,"TasksCompleted":0},` +
		`"claim_changes":[{"key":"k1","old":"rate is 10 Hz","new":"rate is 20 Hz"}],"links_added":["inline|a.md#"],"links_removed":[],"decision_changes":[],"idea_changes":[]}`
	got := string(j)
	if got != want {
		t.Fatalf("golden mismatch:\n got %s\nwant %s", got, want)
	}
}

func TestRules(t *testing.T) {
	if len(Rules()) != 1 || Rules()[0] != RuleID || RuleVersion < 1 {
		t.Fatal("rules catalogue")
	}
}
