package parse

import "testing"

func TestNormalizeTarget(t *testing.T) {
	cases := []struct {
		doc, dest string
		want      Target
	}{
		{"docs/a.md", "b.md", Target{Path: "docs/b.md"}},
		{"docs/a.md", "./b.md", Target{Path: "docs/b.md"}},
		{"docs/a.md", "../b.md#x", Target{Path: "b.md", Anchor: "x"}},
		{"docs/a.md", "/b.md", Target{Path: "b.md"}},
		{"docs/a.md", "sub/../c/./d.md", Target{Path: "docs/c/d.md"}},
		{"a.md", "docs/", Target{Path: "docs"}},
		{"docs/a.md", "..", Target{Path: "."}},
		{"docs/a.md", ".", Target{Path: "docs"}},
		{"docs/a.md", "../../x.md", Target{Path: "../x.md"}},
		{"a.md", "../x.md", Target{Path: "../x.md"}},
		{"docs/a.md", "/../x.md", Target{Path: "../x.md"}}, // escaping the root is outside the repo
		{"docs/a.md", "a%20b.md", Target{Path: "docs/a b.md"}},
		{"docs/a.md", "a%2Fb.md", Target{Path: "docs/a/b.md"}},
		{"docs/a.md", "100%.md", Target{Path: "docs/100%.md"}},
		{"docs/a.md", "a%zz.md", Target{Path: "docs/a%zz.md"}},
		{"docs/a.md", "a.md?plain=1", Target{Path: "docs/a.md"}},
		{"docs/a.md", "a.md?x=1#frag", Target{Path: "docs/a.md", Anchor: "frag"}},
		{"docs/a.md", "a%3Fb.md", Target{Path: "docs/a?b.md"}},
		{"docs/a.md", "#sec%20tion", Target{Anchor: "sec tion"}},
		{"docs/a.md", "#", Target{}},
		{"docs/a.md", "", Target{}},
		{"docs/a.md", "?x=1", Target{}},
		{"docs/a.md", "https://x.example/a.md#b", Target{External: true}},
		{"docs/a.md", "HTTP://x.example", Target{External: true}},
		{"docs/a.md", "mailto:a@b.co", Target{External: true}},
		{"docs/a.md", "//cdn.example/x.js", Target{External: true}},
		{"docs/a.md", "C:/x.md", Target{Path: "docs/C:/x.md"}},
		{"docs/a.md", "ab:c.md", Target{External: true}},
		{"", "b.md", Target{Path: "b.md"}},
		{"docs/a.md", "  b.md ", Target{Path: "docs/b.md"}},
	}
	for _, c := range cases {
		if got := NormalizeTarget(c.doc, c.dest); got != c.want {
			t.Errorf("NormalizeTarget(%q, %q) = %+v, want %+v", c.doc, c.dest, got, c.want)
		}
	}
}

func TestOutsideRepo(t *testing.T) {
	for p, want := range map[string]bool{"../x.md": true, "..": true, "../../a": true, "a/../b": false, "..x/a": false, ".": false, "": false} {
		if OutsideRepo(p) != want {
			t.Errorf("OutsideRepo(%q) = %t, want %t", p, !want, want)
		}
	}
}
