package fuzzy

import (
	"slices"
	"testing"
)

func rank(t *testing.T, query string, targets []string) []string {
	t.Helper()
	q := Parse(query)
	type scored struct {
		s string
		r Result
	}
	var got []scored
	for _, s := range targets {
		if r, ok := q.Match(s); ok {
			got = append(got, scored{s, r})
		}
	}
	slices.SortStableFunc(got, func(a, b scored) int {
		if a.r.How.Strong() != b.r.How.Strong() {
			if a.r.How.Strong() {
				return -1
			}
			return 1
		}
		return b.r.Score - a.r.Score
	})
	out := make([]string, len(got))
	for i, g := range got {
		out[i] = g.s
	}
	return out
}

func TestMatchKinds(t *testing.T) {
	cases := []struct {
		query, target string
		how           How
		ranges        []Range
	}{
		{"palet", "Command palette", Prefix, []Range{{8, 13}}},
		{"apds", "APP_DESIGN.md", Initials, []Range{{0, 2}, {4, 5}, {6, 7}}},
		{"sysp", "System page", Initials, []Range{{0, 3}, {7, 8}}},
		{"storage boundry", "4.5 Storage boundary (SQLite now)", Fuzzy, nil},
		{"bonudary", "Storage boundary", Typo, nil},
		{"boundory", "Storage boundary", Typo, nil},
		{"csr", "ContentStoreReader", Initials, []Range{{0, 1}, {7, 8}, {12, 13}}},
		{"knowsearch", "knowledgesearch/search.go", Initials, []Range{{0, 4}, {16, 22}}},
		{"palsrch", "Palette search", Fuzzy, nil},
	}
	for _, c := range cases {
		r, ok := Parse(c.query).Match(c.target)
		if !ok {
			t.Errorf("%q in %q: no match", c.query, c.target)
			continue
		}
		if r.How != c.how {
			t.Errorf("%q in %q: how %v, want %v (ranges %v)", c.query, c.target, r.How, c.how, r.Ranges)
		}
		if c.ranges != nil && !slices.Equal(r.Ranges, c.ranges) {
			t.Errorf("%q in %q: ranges %v, want %v", c.query, c.target, r.Ranges, c.ranges)
		}
	}
}

func TestNoMatch(t *testing.T) {
	for _, c := range [][2]string{
		{"ppl", "apple"},     // the first letter must be on a word start
		{"xyz", "System page"},
		{"pa", "map area"},   // short words get no typo tolerance and need a word start
		{"zqxw", "Palette"},
	} {
		if r, ok := Parse(c[0]).Match(c[1]); ok {
			t.Errorf("%q in %q: matched %+v", c[0], c[1], r)
		}
	}
}

func TestRankingOrder(t *testing.T) {
	targets := []string{
		"design/APP_DESIGN.md",
		"apps/plumbd/README.md",
		"A pod's settings",
	}
	got := rank(t, "apds", targets)
	if len(got) == 0 || got[0] != "design/APP_DESIGN.md" {
		t.Fatalf("apds: %v", got)
	}
	got = rank(t, "sysp", []string{"Systems list", "System page", "systemd units", "4.5.5 System page (\"Engine Trim\")"})
	if got[0] != "System page" {
		t.Fatalf("sysp: %v", got)
	}
	// A contiguous prefix beats letters spread out, and a shorter name beats a longer one.
	got = rank(t, "palet", []string{"Plumb: a list of everything", "Palette and search, longer heading", "Palette"})
	if !slices.Equal(got[:2], []string{"Palette", "Palette and search, longer heading"}) {
		t.Fatalf("palet: %v", got)
	}
}
