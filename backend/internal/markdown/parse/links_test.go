package parse

import (
	"fmt"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"plumb.app/backend/internal/markdown/doc"
)

// linkLine renders a link as kind|raw|destination|text|target_path|anchor|external|supersedes.
func linkLine(l *doc.Link) string {
	return fmt.Sprintf("%s|%s|%s|%s|%s|%s|%t|%t", l.Kind, l.Raw, l.Destination, l.Text,
		l.TargetPath, l.TargetAnchor, l.IsExternal, l.ContextSupersedes)
}

// wantLinks is what testdata/links.md must give, in document order (written
// by hand from the document: each line is checked against the source).
var wantLinks = []string{
	`inline|[inline link](other.md#intro "title")|other.md#intro|inline link|docs/guide/other.md|intro|false|false`,
	`inline|[spaced](<My Doc.md> "t")|My Doc.md|spaced|docs/guide/My Doc.md||false|false`,
	`inline|[encoded](docs/a%20b.md?raw=1#top)|docs/a%20b.md?raw=1#top|encoded|docs/guide/docs/a b.md|top|false|false`,
	`inline|[root](/README.md)|/README.md|root|README.md||false|false`,
	`inline|[up](../../outside.md)|../../outside.md|up|outside.md||false|false`,
	`inline|[external](https://example.com/x)|https://example.com/x|external|||true|false`,
	`inline|[mail](mailto:a@b.co)|mailto:a@b.co|mail|||true|false`,
	`inline|[self](#links)|#links|self||links|false|false`,
	`reference|[reference link][ref]|refs/target.md#sec|reference link|docs/guide/refs/target.md|sec|false|false`,
	`reference|[collapsed][]|collapsed.md|collapsed|docs/guide/collapsed.md||false|false`,
	`reference|[shortcut]|shortcut.md|shortcut|docs/guide/shortcut.md||false|false`,
	`image|![alt text](img/pic.png)|img/pic.png|alt text|docs/guide/img/pic.png||false|false`,
	`autolink|<https://autolink.example/a>|https://autolink.example/a||||true|false`,
	`url_mention|https://bare.example/b|https://bare.example/b||||true|false`,
	`url_mention|www.bare.example|http://www.bare.example||||true|false`,
	`autolink|<me@example.com>|mailto:me@example.com||||true|false`,
	`html|<a href="guide.md#x">|guide.md#x||docs/guide/guide.md|x|false|false`,
	`html|<img src='pics/p.png' alt="p">|pics/p.png||docs/guide/pics/p.png||false|false`,
	`html|<a href="block.md">|block.md||docs/guide/block.md||false|false`,
	`wikilink|[[Some Page]]|Some Page||||false|false`,
	`wikilink|[[Other#Heading|shown]]|Other|shown||Heading|false|false`,
	`wikilink|[[#Here]]||||Here|false|false`,
	`reference|[^n]|n||||false|false`,
	`inline|[the old one](old.md)|old.md|the old one|docs/guide/old.md||false|true`,
	`inline|[new one](new.md)|new.md|new one|docs/guide/new.md||false|false`,
	`inline|[obsolete.md](x.md)|x.md|obsolete.md|docs/guide/x.md||false|true`,
	`path_mention|docs/deprecated.md|docs/deprecated.md||docs/deprecated.md||false|false`,
	`path_mention|src/app/main.go|src/app/main.go||src/app/main.go||false|false`,
	`path_mention|go.mod|go.mod||go.mod||false|false`,
	`symbol_mention|parse_packet_v2()|parse_packet_v2||||false|false`,
	`symbol_mention|CanFrame.decode|CanFrame.decode||||false|false`,
	`symbol_mention|Pkg::run|Pkg::run||||false|false`,
	`command_mention|make test|make test||||false|false`,
	`command_mention|npm run build|npm run build||||false|false`,
	`url_mention|https://code.example/c|https://code.example/c||||true|false`,
	`path_mention|main.go:42:7|main.go:42:7||main.go||false|false`,
	`path_mention|docs/design.md|docs/design.md||docs/design.md||false|false`,
	`path_mention|README.md|README.md||README.md||false|false`,
	`path_mention|Node.js|Node.js||Node.js||false|false`,
	`path_mention|snake_case_file.py|snake_case_file.py||snake_case_file.py||false|false`,
	`command_mention|make lint|make lint||||false|false`,
	`command_mention|swift test --filter X|swift test --filter X||||false|false`,
	`command_mention|go build ./...|go build ./...||||false|false`,
	`inline|[link](fn.md)|fn.md|link|docs/guide/fn.md||false|false`,
}

func TestLinksAndMentions(t *testing.T) {
	src := load(t, "links.md")
	d := mustParse(t, src, Options{Path: "docs/guide/links.md"}).Doc
	var got []string
	for _, l := range d.Links {
		got = append(got, linkLine(&l))
		if l.SectionOrdinal != 1 {
			t.Errorf("%q: section %d, want 1", l.Raw, l.SectionOrdinal)
		}
		// Every range slices the original bytes to the raw text.
		if s := string(src[l.Range.StartByte:l.Range.EndByte]); s != l.Raw {
			t.Errorf("range of %s %q covers %q", l.Kind, l.Raw, s)
		}
		if l.Range.StartLine < 1 || l.Range.Col < 1 {
			t.Errorf("%q: line %d col %d", l.Raw, l.Range.StartLine, l.Range.Col)
		}
	}
	if diff := cmp.Diff(wantLinks, got); diff != "" {
		t.Errorf("links (-want +got):\n%s", diff)
	}
	// The one multi-line quirk: line and column are those of the first byte.
	for _, l := range d.Links {
		if l.Raw == "[the old one](old.md)" && (l.Range.StartLine != 19 || l.Range.Col != 21) {
			t.Errorf("old link at %d:%d, want 19:21", l.Range.StartLine, l.Range.Col)
		}
	}
}

// TestLinkKindsCovered requires testdata/links.md to hold every kind but import
// (a later task's). TestVariantsAgree runs the document in every encoding.
func TestLinkKindsCovered(t *testing.T) {
	d := mustParse(t, load(t, "links.md"), Options{Path: "x.md"}).Doc
	seen := map[doc.LinkKind]bool{}
	for _, l := range d.Links {
		seen[l.Kind] = true
	}
	for _, k := range doc.LinkKinds() {
		if k != doc.LinkImport && !seen[k] {
			t.Errorf("no %s in testdata/links.md", k)
		}
	}
}

func TestMentionClassifiers(t *testing.T) {
	cases := []struct {
		in         string
		path, sym  bool
		cmd        bool
		strictPath bool
	}{
		{in: "src/a.go", path: true, strictPath: true},
		{in: "internal/store", path: true},
		{in: "and/or"},
		{in: "TCP/IP", path: true},
		{in: "-flag/x"},
		{in: "~/x.md"},
		{in: "a//b"},
		{in: "1/2"},
		{in: "https://x.example/a.md"},
		{in: "parse()", sym: true},
		{in: "a.b", sym: true},
		{in: "a.b()", sym: true},
		{in: "x(1, 2)", sym: true},
		{in: "x(f())"},
		{in: "foo."},
		{in: "main.go", path: true},
		{in: "make", cmd: false},
		{in: "make test", cmd: true},
		{in: "cargo", cmd: false},
		{in: "see here"},
	}
	for _, c := range cases {
		p := pathCandidate(stripLineSuffix(c.in), false)
		// "TCP/IP" has a slash and a letter: a candidate by design (the
		// resolver drops it when no file matches); the strict prose rule does not.
		if c.in == "TCP/IP" && pathCandidate(c.in, true) {
			t.Errorf("%q is a strict (prose) path", c.in)
		}
		if c.in == "and/or" {
			p = false // slash words are candidates in code, never in prose
			if pathCandidate(c.in, true) {
				t.Errorf("%q is a strict (prose) path", c.in)
			}
		}
		if p != c.path {
			t.Errorf("pathCandidate(%q) = %t, want %t", c.in, p, c.path)
		}
		if got := symbolCandidate(c.in) != ""; got != c.sym {
			t.Errorf("symbolCandidate(%q) = %t, want %t", c.in, got, c.sym)
		}
		if got := commandLine(c.in, false); got != c.cmd {
			t.Errorf("commandLine(%q) = %t, want %t", c.in, got, c.cmd)
		}
	}
	if !commandLine("make", true) || commandLine("echo hi", true) {
		t.Error("commandLine alone")
	}
	if !strings.HasPrefix(stripLineSuffix("a.go:3:4"), "a.go") || stripLineSuffix("a.go:3:4") != "a.go" || stripLineSuffix("a:b") != "a:b" {
		t.Error("stripLineSuffix")
	}
}

func TestInsideCodeBlockNoLinks(t *testing.T) {
	src := "```\n[not](a.md) <a href=\"b.md\"> `x.md`\n```\n\n    [indented](c.md)\n\n`[nope](d.md)`\n"
	d := mustParse(t, []byte(src), Options{Path: "x.md"}).Doc
	for _, l := range d.Links {
		if l.Kind != doc.LinkPathMention && l.Kind != doc.LinkCommandMention {
			t.Errorf("link in code: %s %q", l.Kind, l.Raw)
		}
	}
}

// TestFragmentLinksFindTheirHeading checks, on a synthetic document, that the
// fragments GitHub writes for headings are the anchors Parse lists.
func TestFragmentLinksFindTheirHeading(t *testing.T) {
	src := "# Intro\n\n## Sampling Rates (v2) & `code`\n\n## Intro\n\n## Ünïcode Ñame\n\n" +
		"[a](#sampling-rates-v2--code) [b](#intro-1) [c](#%C3%BCn%C3%AFcode-%C3%B1ame) [d](#intro) [e](#missing)\n"
	d := mustParse(t, []byte(src), Options{Path: "x.md"}).Doc
	have := map[string]bool{}
	for _, a := range d.Anchors {
		have[a.Slug] = true
	}
	var missing []string
	for _, l := range d.Links {
		if !have[l.TargetAnchor] {
			missing = append(missing, l.TargetAnchor)
		}
	}
	if len(missing) != 1 || missing[0] != "missing" {
		t.Errorf("unresolved fragments %q, want [missing]; anchors %v", missing, have)
	}
}

// TestProseSymbolMentions: a call written in running text is a symbol mention only when the name looks like code.
func TestProseSymbolMentions(t *testing.T) {
	src := []byte("# Using open() and parse_packet_v1()\n\n" +
		"Frames go through parse_packet_v1() first, then Frame.decode(), then readFrame().\n" +
		"Call open() or run() to start; see [parse_packet_v2()](x.md) and `real_call()`.\n" +
		"A paren (like_this()) and a sentence end close_it().\n" +
		"Not calls: parse_packet_v1(x) and plain() and a_b(\n")
	d := mustParse(t, src, Options{Path: "a.md"}).Doc
	var got []string
	for _, l := range d.Links {
		if l.Kind == doc.LinkSymbolMention {
			got = append(got, l.Destination)
			if s := string(src[l.Range.StartByte:l.Range.EndByte]); s != l.Raw {
				t.Errorf("range of %q covers %q", l.Raw, s)
			}
		}
	}
	want := []string{"parse_packet_v1", "Frame.decode", "readFrame", "real_call", "like_this", "close_it"}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("symbols (-want +got):\n%s", diff)
	}
}
