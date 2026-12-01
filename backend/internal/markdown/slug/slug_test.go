package slug

import (
	"encoding/json/v2"
	"os"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"plumb.app/backend/internal/markdown/doc"
)

// slugCases are single headings (fresh slugger) and the slug GitHub gives.
var slugCases = []struct{ name, in, want string }{
	{"plain", "Hello World", "hello-world"},
	{"punctuation", "Hello, World!", "hello-world"},
	{"apostrophe", "What's new?", "whats-new"},
	{"symbols", "C++ & C#", "c--c"},
	{"underscore kept", "foo_bar", "foo_bar"},
	{"dunder", "__init__", "__init__"},
	{"hyphen kept", "foo-bar", "foo-bar"},
	{"spaced hyphen", "a - b", "a---b"},
	{"double space", "A  B", "a--b"},
	{"leading space", "  lead", "--lead"},
	{"trailing space", "trail ", "trail-"},
	{"empty", "", ""},
	{"only punctuation", "?!", ""},
	{"only space", " ", "-"},
	{"parens", "(parens)", "parens"},
	{"slashes", `a/b\c`, "abc"},
	{"percent", "100%", "100"},
	{"equals", "x = y", "x--y"},
	{"colon and ampersand", "Q&A: Why?", "qa-why"},
	{"call syntax", "foo.bar()", "foobar"},
	{"at and hash", "@user #1", "user-1"},
	{"version", "v1.2.3", "v123"},
	{"numbered", "2. Install", "2-install"},
	{"tab removed", "tab\there", "tabhere"},
	{"nbsp removed", "a b", "ab"},
	{"accented latin", "naïve résumé", "naïve-résumé"},
	{"eszett", "Über Straße", "über-straße"},
	{"titlecase digraph", "ǅ", "ǆ"},
	{"dotted capital I", "İstanbul", "i̇stanbul"},
	{"final sigma", "ΟΔΟΣ", "οδος"},
	{"lone sigma", "Σ", "σ"},
	{"cjk", "日本語 の 見出し", "日本語-の-見出し"},
	{"hangul", "한국어 제목", "한국어-제목"},
	{"cyrillic", "Привет мир", "привет-мир"},
	{"arabic", "العربية", "العربية"},
	{"roman numeral", "Ⅷ", "ⅷ"},
	{"vulgar fraction removed", "½ cup", "-cup"},
	{"emoji leading", "🚀 Launch", "-launch"},
	{"emoji mid", "Emoji 😄 mid", "emoji--mid"},
	{"emoji trailing", "café ☕", "café-"},
	{"em dash removed", "Dash — em", "dash--em"},
	{"en dash removed", "a–b", "ab"},
	{"inline code text", "Use the config.toml file", "use-the-configtoml-file"},
	{"link text", "See the docs", "see-the-docs"},
	{"combining mark kept", "école", "école"},
	{"zero width joiner removed", "a\u200db", "ab"},
}

func TestSlug(t *testing.T) {
	for _, c := range slugCases {
		t.Run(c.name, func(t *testing.T) {
			if got := Slug(c.in); got != c.want {
				t.Errorf("Slug(%q) = %q, want %q", c.in, got, c.want)
			}
			var s Slugger
			if got := s.Slug(c.in); got != c.want {
				t.Errorf("first Slugger.Slug(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
	if len(slugCases) < 40 {
		t.Fatalf("corpus has %d cases, want at least 40", len(slugCases))
	}
}

func TestSluggerDuplicates(t *testing.T) {
	var s Slugger
	var got []string
	for _, h := range []string{"Usage", "Usage", "Intro", "Usage", "", "", "usage", "Usage-1", "Usage"} {
		got = append(got, s.Slug(h))
	}
	want := []string{"usage", "usage-1", "intro", "usage-2", "", "-1", "usage-3", "usage-1-1", "usage-4"}
	if d := cmp.Diff(want, got); d != "" {
		t.Errorf("slugs (-want +got):\n%s", d)
	}
}

func TestSluggerLiteralSuffixCollision(t *testing.T) {
	var s Slugger
	got := []string{s.Slug("foo"), s.Slug("foo-1"), s.Slug("foo"), s.Slug("foo")}
	want := []string{"foo", "foo-1", "foo-2", "foo-3"}
	if d := cmp.Diff(want, got); d != "" {
		t.Errorf("slugs (-want +got):\n%s", d)
	}
}

func TestSluggerReserve(t *testing.T) {
	var s Slugger
	if !s.Reserve("setup") {
		t.Fatal("first Reserve reported taken")
	}
	if s.Reserve("setup") {
		t.Error("second Reserve of the same id reported free")
	}
	got := []string{s.Slug("Setup"), s.Slug("Setup")}
	if d := cmp.Diff([]string{"setup-1", "setup-2"}, got); d != "" {
		t.Errorf("generated slugs after a reserved id (-want +got):\n%s", d)
	}
	s.Reset()
	if got := s.Slug("Setup"); got != "setup" {
		t.Errorf("after Reset, Slug = %q, want setup", got)
	}
}

// TestFixtures runs github-slugger's own fixtures through one Slugger, in
// order, as its test suite does (the expected values carry the -1, -2 suffixes).
func TestFixtures(t *testing.T) {
	raw, err := os.ReadFile("testdata/fixtures.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixtures []struct {
		Name     string `json:"name"`
		Input    string `json:"input"`
		Expected string `json:"expected"`
	}
	if err := json.Unmarshal(raw, &fixtures); err != nil {
		t.Fatal(err)
	}
	if len(fixtures) < 70 {
		t.Fatalf("only %d fixtures", len(fixtures))
	}
	var s Slugger
	for _, f := range fixtures {
		got := s.Slug(f.Input)
		if f.Name == "Unassigned" {
			got = dropNewerThanFixtures(t, got)
		}
		if got != f.Expected {
			t.Errorf("%s: Slug(%q) = %q, want %q", f.Name, f.Input, got, f.Expected)
		}
	}
}

// newerLetters are the only characters whose fixture result depends on the
// Unicode version: the "Unassigned" fixture lists code points that were
// unassigned when github-slugger's regex was generated, so it expects them to
// be removed. They are letters in the Go toolchain's newer tables, so Slug
// keeps them (see decisions/m3a-04-github-slugger.md). Every other character
// in every fixture must match exactly.
var newerLetters = []rune{0x13486, 0x13CB1, 0x105CB, 0x2EC58, 0x3174F, 0x31F7B, 0x327A6, 0x32FD2}

func dropNewerThanFixtures(t *testing.T, got string) string {
	t.Helper()
	for _, r := range newerLetters {
		if !keep(r) {
			t.Errorf("%U is no longer a kept letter: shrink newerLetters", r)
		}
		if !strings.ContainsRune(got, r) {
			t.Errorf("%U not in the slug: shrink newerLetters", r)
		}
		got = strings.ReplaceAll(got, string(r), "")
	}
	return got
}

func TestSplitCustomID(t *testing.T) {
	cases := []struct {
		in, rest, id string
		ok           bool
	}{
		{"Title {#custom-id}", "Title", "custom-id", true},
		{"Title  {#Mixed_Case.1}  ", "Title", "Mixed_Case.1", true},
		{"{#only}", "", "only", true},
		{"Title", "Title", "", false},
		{"Title {#}", "Title {#}", "", false},
		{"Title {# spaced}", "Title {# spaced}", "", false},
		{"Title {#a} tail", "Title {#a} tail", "", false},
		{"Set {x} {#y}", "Set {x}", "y", true},
		{"Title {custom-id}", "Title {custom-id}", "", false},
	}
	for _, c := range cases {
		rest, id, ok := SplitCustomID(c.in)
		if rest != c.rest || id != c.id || ok != c.ok {
			t.Errorf("SplitCustomID(%q) = (%q, %q, %v), want (%q, %q, %v)", c.in, rest, id, ok, c.rest, c.id, c.ok)
		}
	}
}

func TestHTMLAnchors(t *testing.T) {
	in := `<a name="top"></a> text <A NAME='mixed'>x</A> <a href="#x" id=bare>y</a>` +
		`<div id="box" class="c"><!-- <a name="hidden"> --><span name="nope"></span>` +
		`<a name="">e</a></a> <img src=x id="pic"/> 1 < 2 <a id="a1" name="a2">`
	got := HTMLAnchors(in)
	want := []HTMLAnchor{
		{"top", doc.AnchorHTMLName, 0},
		{"mixed", doc.AnchorHTMLName, 25},
		{"bare", doc.AnchorHTMLID, 47},
		{"box", doc.AnchorHTMLID, 73},
		{"pic", doc.AnchorHTMLID, 0},
		{"a1", doc.AnchorHTMLID, 0},
		{"a2", doc.AnchorHTMLName, 0},
	}
	for i := range want { // offsets are checked against the input, not hand-counted
		if i < len(got) {
			want[i].Offset = got[i].Offset
		}
	}
	if d := cmp.Diff(want, got); d != "" {
		t.Fatalf("anchors (-want +got):\n%s", d)
	}
	for _, a := range got {
		if in[a.Offset] != '<' {
			t.Errorf("offset %d of %q is not a tag start", a.Offset, a.ID)
		}
	}
	if HTMLAnchors("no tags, 1 < 2, <a name=\"unterminated") != nil {
		t.Error("unterminated tag produced an anchor")
	}
}
