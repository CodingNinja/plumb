package suppress

import (
	"errors"
	"slices"
	"testing"
)

func TestGlob(t *testing.T) {
	cases := []struct {
		pat, path string
		want      bool
	}{
		{"docs/notes/**", "docs/notes/a.md", true},
		{"docs/notes/**", "docs/notes/deep/er/a.md", true},
		{"docs/notes/**", "docs/arch/x.md", false},
		{"docs/notes/**", "docs/notes", false},
		{"docs/notes", "docs/notes/a.md", true},
		{"docs/notes/", "docs/notes/a.md", true},
		{"docs/**/a.md", "docs/a.md", true},
		{"docs/**/a.md", "docs/x/y/a.md", true},
		{"docs/**/a.md", "other/a.md", false},
		{"**/a.md", "a.md", true},
		{"**/a.md", "x/y/a.md", true},
		{"*.md", "README.md", true},
		{"*.md", "docs/deep/README.md", true},
		{"/*.md", "docs/README.md", false},
		{"/*.md", "README.md", true},
		{"docs/*.md", "docs/a.md", true},
		{"docs/*.md", "docs/sub/a.md", false},
		{"docs/?.md", "docs/a.md", true},
		{"docs/?.md", "docs/ab.md", false},
		{"docs/[ab].md", "docs/b.md", true},
		{"docs/[ab].md", "docs/c.md", false},
		{"docs/[a-c].md", "docs/b.md", true},
		{"docs/[!a-c].md", "docs/b.md", false},
		{"docs/[!a-c].md", "docs/z.md", true},
		{"docs/[^a-c].md", "docs/z.md", true},
		{"docs/[]a].md", "docs/].md", true},
		{`docs/\*.md`, "docs/*.md", true},
		{`docs/\*.md`, "docs/a.md", false},
		{"a*b*c", "aXbYc", true},
		{"a*b*c", "aXbY", false},
		{"adr-*", "docs/adr-0001/x.md", true},
		{"docs/**", "docs/a.md", true},
		{"**", "any/thing.md", true},
		{"./docs/**", "docs/a.md", true},
		{"docs/ü*.md", "docs/üb.md", true},
		{"*", "", false},
	}
	for _, c := range cases {
		g, err := CompileGlob(c.pat)
		if err != nil {
			t.Errorf("%q: %v", c.pat, err)
			continue
		}
		if got := g.Match(c.path); got != c.want {
			t.Errorf("%q vs %q = %v, want %v", c.pat, c.path, got, c.want)
		}
	}
}

func TestGlobErrors(t *testing.T) {
	for _, p := range []string{"", "/", "//", "docs/[ab", "docs/[", "docs/[]", `docs/a\`, "\xff"} {
		if _, err := CompileGlob(p); !errors.Is(err, ErrGlob) {
			t.Errorf("%q: err = %v, want ErrGlob", p, err)
		}
	}
	var g *Glob
	if g.Match("a") {
		t.Error("nil glob matched")
	}
}

const asOf int64 = 1_700_000_000_000

func ids(r Result) []string {
	var out []string
	for _, m := range r.Matches {
		out = append(out, m.Fingerprint+"<-"+m.SuppressionID)
	}
	return out
}

func eq(t *testing.T, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// TestInvariant12 is the exact pair of APP_DESIGN §15.3 #12.
func TestInvariant12(t *testing.T) {
	fs := []Finding{
		{Fingerprint: "fa", Rule: "orphan.no_inbound@1", Category: "orphan", Path: "docs/notes/a.md"},
		{Fingerprint: "fx", Rule: "orphan.no_inbound@1", Category: "orphan", Path: "docs/arch/x.md"},
	}
	s := Suppression{ID: "s1", RuleID: "orphan.no_inbound@1", PathGlob: "docs/notes/**"}
	eq(t, ids(Run(fs, []Suppression{s}, asOf)), []string{"fa<-s1"})
	s.ExpiresAtMs = asOf - 1
	eq(t, ids(Run(fs, []Suppression{s}, asOf)), nil)
	s.ExpiresAtMs = asOf // equal is not expired
	eq(t, ids(Run(fs, []Suppression{s}, asOf)), []string{"fa<-s1"})
	s.ExpiresAtMs = 0 // never
	eq(t, ids(Run(fs, []Suppression{s}, asOf)), []string{"fa<-s1"})
}

func TestScopes(t *testing.T) {
	fs := []Finding{
		{Fingerprint: "f1", Rule: "orphan.no_inbound@1", Category: "orphan", Doc: "d1", Path: "a/one.md", Intent: "guide"},
		{Fingerprint: "f2", Rule: "orphan.no_inbound@2", Category: "orphan", Doc: "d2", Path: "b/two.md", Intent: "adr"},
		{Fingerprint: "f3", Rule: "integrity.broken_link@1", Category: "integrity", Doc: "d1", Path: "a/one.md", Intent: "guide"},
		{Fingerprint: "f4", Rule: "integrity.broken_link@1", Category: "integrity"}, // not a document
	}
	cases := []struct {
		name string
		s    Suppression
		want []string
	}{
		{"rule is exact with version", Suppression{ID: "s", RuleID: "orphan.no_inbound@1"}, []string{"f1<-s"}},
		{"category", Suppression{ID: "s", Category: "orphan"}, []string{"f1<-s", "f2<-s"}},
		{"rule and category must agree", Suppression{ID: "s", RuleID: "orphan.no_inbound@1", Category: "integrity"}, nil},
		{"doc", Suppression{ID: "s", Category: "integrity", DocID: "d1"}, []string{"f3<-s"}},
		{"intent", Suppression{ID: "s", Category: "orphan", Intent: "adr"}, []string{"f2<-s"}},
		{"glob and intent are both required", Suppression{ID: "s", Category: "orphan", PathGlob: "a/**", Intent: "adr"}, nil},
		{"glob on a finding without a path", Suppression{ID: "s", Category: "integrity", PathGlob: "**"}, []string{"f3<-s"}},
		{"doc on a non-document", Suppression{ID: "s", Category: "integrity", DocID: "d1"}, []string{"f3<-s"}},
	}
	for _, c := range cases {
		eq(t, ids(Run(fs, []Suppression{c.s}, asOf)), c.want)
	}
}

func TestInvalidSuppressionsMatchNothing(t *testing.T) {
	fs := []Finding{{Fingerprint: "f1", Rule: "r@1", Category: "orphan", Path: "a.md", Doc: "d", Intent: "x"}}
	res := Run(fs, []Suppression{
		{ID: "none", PathGlob: "**", DocID: "d", Intent: "x"},
		{ID: "badglob", Category: "orphan", PathGlob: "a[b"},
		{ID: "ok", Category: "orphan"},
	}, asOf)
	eq(t, ids(res), []string{"f1<-ok"})
	eq(t, res.Invalid, []string{"badglob", "none"})
}

func TestOrderIndependenceAndSorting(t *testing.T) {
	fs := []Finding{{Fingerprint: "b", Category: "c"}, {Fingerprint: "a", Category: "c"}}
	ss := []Suppression{{ID: "2", Category: "c"}, {ID: "1", Category: "c"}, {ID: "1", Category: "c"}}
	want := []string{"a<-1", "a<-2", "b<-1", "b<-2"}
	eq(t, ids(Run(fs, ss, asOf)), want)
	eq(t, ids(Run([]Finding{fs[1], fs[0]}, []Suppression{ss[1], ss[0]}, asOf)), want)
}
