package changereport

import (
	"strings"
	"testing"
)

func sec(ord int, path, body string, words int) Section {
	h := path
	if i := strings.LastIndex(path, " › "); i >= 0 {
		h = path[i+len(" › "):]
	}
	return Section{Ordinal: ord, Level: 2, Heading: h, Anchor: strings.ToLower(h), Path: path, WordCount: words, BodySHA256: body}
}

func TestAlignKinds(t *testing.T) {
	a := []Section{sec(0, "A", "h1", 10), sec(1, "B", "h2", 10), sec(2, "C", "h3", 10), sec(3, "D", "h4", 10)}
	moved := sec(1, "X › B", "h2", 10)
	moved.Anchor = "b"
	b := []Section{sec(0, "A", "h1", 10), moved, sec(2, "C", "h3x", 11), sec(3, "E", "h5", 5)}
	got := map[string]Change{}
	for _, p := range Align(a, b).Pairs {
		got[p.Path] = p.Change
	}
	want := map[string]Change{"A": Unchanged, "X › B": Moved, "C": Modified, "E": Added, "D": Removed}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
}

func TestAlignSimHashRename(t *testing.T) {
	x := sec(0, "Old name", "h1", 50)
	x.SimHash, x.HasSimHash = 0xFFFF, true
	y := sec(0, "New name", "h2", 50)
	y.SimHash, y.HasSimHash = 0xFFF0, true
	p := Align([]Section{x}, []Section{y}).Pairs
	if len(p) != 1 || p[0].Change != Renamed || !p[0].BodyChanged {
		t.Fatalf("pairs = %+v", p)
	}
	y.SimHash = ^uint64(0) // far away
	if p := Align([]Section{x}, []Section{y}).Pairs; len(p) != 2 {
		t.Fatalf("far hashes should not pair: %+v", p)
	}
}

func TestBuildDeterministic(t *testing.T) {
	a := &Version{
		Sections:  []Section{sec(0, "A", "h1", 10)},
		Claims:    []Claim{{"k1", "10", "rate is 10 Hz"}},
		Links:     []string{"inline|a.md#", "inline|b.md#"},
		Decisions: []Status{{"d1", "Poll", "proposed"}},
	}
	b := &Version{
		Sections:  []Section{sec(0, "A", "h2", 10)},
		Claims:    []Claim{{"k1", "20", "rate is 20 Hz"}},
		Links:     []string{"inline|a.md#", "inline|c.md#"},
		Decisions: []Status{{"d1", "Poll", "accepted"}},
	}
	r1, r2 := Build(a, b), Build(a, b)
	j1, err := r1.JSON()
	if err != nil {
		t.Fatal(err)
	}
	j2, _ := r2.JSON()
	if string(j1) != string(j2) {
		t.Fatal("not deterministic")
	}
	if r1.Counts.ClaimsChanged != 1 || r1.Counts.LinksAdded != 1 || r1.Counts.LinksRemoved != 1 || r1.Counts.DecisionChanges != 1 {
		t.Fatalf("counts = %+v", r1.Counts)
	}
	if r1.RewriteRatio != 1 || !strings.Contains(r1.Headline, "1 fact changed") {
		t.Fatalf("ratio %v headline %q", r1.RewriteRatio, r1.Headline)
	}
}
