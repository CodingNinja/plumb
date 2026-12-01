package parse

import (
	"bytes"
	"context"
	"embed"
	"encoding/binary"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"unicode/utf16"

	"github.com/google/go-cmp/cmp"

	"plumb.app/backend/internal/markdown/doc"
)

// update rewrites the golden files: go test ./internal/markdown/parse -run TestGolden -update.
// Review every changed golden before committing it.
var update = flag.Bool("update", false, "rewrite testdata/*.golden.json")

//go:embed testdata/*.md testdata/*.golden.json
var testdata embed.FS

// corpus lists the testdata documents; the variants of encodings.md are
// built in variants().
var corpus = []string{
	"preamble", "headings", "frontmatter-yaml", "frontmatter-toml", "frontmatter-error",
	"tasks", "code-math", "text", "links", "encodings",
}

func load(t *testing.T, name string) []byte {
	t.Helper()
	b, err := testdata.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func mustParse(t testing.TB, src []byte, opts Options) *Result {
	t.Helper()
	r, err := Parse(t.Context(), src, opts)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return r
}

func marshal(t *testing.T, d *doc.ParsedDocument) []byte {
	t.Helper()
	b, err := json.Marshal(d, jsontext.WithIndent("  "), json.Deterministic(true))
	if err != nil {
		t.Fatal(err)
	}
	return append(b, '\n')
}

// golden compares got with testdata/<name>.golden.json (or writes it with -update).
func golden(t *testing.T, name string, got []byte) {
	t.Helper()
	file := name + ".golden.json"
	if *update {
		//plumblint:ignore repowrite the -update flag rewrites this package's own goldens on request
		if err := os.WriteFile(filepath.Join("testdata", file), got, 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	if d := cmp.Diff(string(load(t, file)), string(got)); d != "" {
		t.Errorf("%s differs from its golden (-want +got):\n%s", name, d)
	}
}

// encodeVariant re-encodes LF UTF-8 text as one of the encodings fixtures use.
type variant struct {
	name   string
	encode func([]byte) []byte
	decode func([]byte) []byte // original bytes of a range back to LF UTF-8
}

func crlf(b []byte) []byte   { return bytes.ReplaceAll(b, []byte("\n"), []byte("\r\n")) }
func uncrlf(b []byte) []byte { return bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n")) }

func utf16le(b []byte) []byte {
	var out []byte
	for _, u := range utf16.Encode([]rune(string(b))) {
		out = binary.LittleEndian.AppendUint16(out, u)
	}
	return out
}

func fromUTF16le(b []byte) []byte {
	if len(b) >= 2 && b[0] == 0xFF && b[1] == 0xFE {
		b = b[2:]
	}
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = uint16(b[2*i]) | uint16(b[2*i+1])<<8
	}
	return []byte(string(utf16.Decode(u)))
}

func variants() []variant {
	return []variant{
		{"crlf", crlf, uncrlf},
		{
			"utf16le-crlf", func(b []byte) []byte { return append([]byte{0xFF, 0xFE}, utf16le(crlf(b))...) },
			func(b []byte) []byte { return uncrlf(fromUTF16le(b)) },
		},
		{
			"utf8-bom", func(b []byte) []byte { return append([]byte{0xEF, 0xBB, 0xBF}, b...) },
			func(b []byte) []byte { return bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF}) },
		},
	}
}

func TestGolden(t *testing.T) {
	for _, name := range corpus {
		t.Run(name, func(t *testing.T) {
			src := load(t, name+".md")
			r := mustParse(t, src, Options{Path: "docs/" + name + ".md"})
			checkInvariants(t, src, r.Doc)
			golden(t, name, marshal(t, r.Doc))
		})
	}
	base := load(t, "encodings.md")
	for _, v := range variants()[:2] {
		t.Run("encodings-"+v.name, func(t *testing.T) {
			src := v.encode(base)
			r := mustParse(t, src, Options{Path: "docs/encodings.md"})
			checkInvariants(t, src, r.Doc)
			golden(t, "encodings-"+v.name, marshal(t, r.Doc))
		})
	}
}

// TestVariantsAgree parses every corpus document re-encoded (CRLF, UTF-16LE
// with a BOM, UTF-8 with a BOM) and checks that each range of the variant
// covers, in the variant's original bytes, exactly the text the plain LF
// UTF-8 parse's range covers, on the same lines, and that nothing else differs.
func TestVariantsAgree(t *testing.T) {
	for _, name := range corpus {
		lf := load(t, name+".md")
		want := mustParse(t, lf, Options{Path: "x.md"}).Doc
		for _, v := range variants() {
			t.Run(name+"/"+v.name, func(t *testing.T) {
				src := v.encode(lf)
				got := mustParse(t, src, Options{Path: "x.md"}).Doc
				checkInvariants(t, src, got)
				wr, gr := allRanges(want), allRanges(got)
				if len(wr) != len(gr) {
					t.Fatalf("%d ranges, want %d", len(gr), len(wr))
				}
				for i := range wr {
					w, g := *wr[i], *gr[i]
					if g.StartLine != w.StartLine || g.EndLine != w.EndLine {
						t.Errorf("range %d lines %d-%d, want %d-%d", i, g.StartLine, g.EndLine, w.StartLine, w.EndLine)
					}
					if gt, wt := v.decode(src[g.StartByte:g.EndByte]), lf[w.StartByte:w.EndByte]; !bytes.Equal(gt, wt) {
						t.Errorf("range %d covers %q, want %q", i, gt, wt)
					}
				}
				w2, g2 := *want, *got
				zeroRanges(&w2)
				zeroRanges(&g2)
				g2.Encoding, g2.BOMLength, g2.LineEndings, g2.ByteSize = w2.Encoding, w2.BOMLength, w2.LineEndings, w2.ByteSize
				if d := cmp.Diff(w2, g2); d != "" {
					t.Errorf("variant differs beyond its ranges (-lf +variant):\n%s", d)
				}
			})
		}
	}
}

// allRanges lists pointers to every SourceRange in d, in a fixed order.
// Zeroing through them mutates d: call it on a copy whose slices are cloned.
func allRanges(d *doc.ParsedDocument) []*doc.SourceRange {
	var out []*doc.SourceRange
	if d.Frontmatter != nil {
		out = append(out, &d.Frontmatter.Range)
	}
	for i := range d.Sections {
		out = append(out, &d.Sections[i].Range, &d.Sections[i].HeadingRange)
	}
	for i := range d.Anchors {
		out = append(out, &d.Anchors[i].Range)
	}
	for i := range d.CodeBlocks {
		out = append(out, &d.CodeBlocks[i].Range, &d.CodeBlocks[i].ContentRange)
	}
	for i := range d.Math {
		out = append(out, &d.Math[i].Range)
	}
	for i := range d.Links {
		out = append(out, &d.Links[i].Range)
	}
	for i := range d.TextBlocks {
		out = append(out, &d.TextBlocks[i].Range)
		for j := range d.TextBlocks[i].Spans {
			out = append(out, &d.TextBlocks[i].Spans[j].Source)
		}
	}
	return out
}

func zeroRanges(d *doc.ParsedDocument) {
	if d.Frontmatter != nil {
		fm := *d.Frontmatter
		d.Frontmatter = &fm
	}
	d.Sections = append([]doc.Section(nil), d.Sections...)
	d.Anchors = append([]doc.Anchor(nil), d.Anchors...)
	d.CodeBlocks = append([]doc.CodeBlock(nil), d.CodeBlocks...)
	d.Math = append([]doc.Math(nil), d.Math...)
	d.Links = append([]doc.Link(nil), d.Links...)
	d.TextBlocks = append([]doc.TextBlock(nil), d.TextBlocks...)
	for i := range d.TextBlocks {
		d.TextBlocks[i].Spans = append([]doc.TextSpan(nil), d.TextBlocks[i].Spans...)
	}
	for _, r := range allRanges(d) {
		*r = doc.SourceRange{}
	}
}

// checkInvariants checks what must hold for any parse of src.
func checkInvariants(t *testing.T, src []byte, d *doc.ParsedDocument) {
	t.Helper()
	for i, r := range allRanges(d) {
		if r.IsZero() {
			continue
		}
		if err := r.Validate(len(src)); err != nil {
			t.Errorf("range %d: %v", i, err)
		}
	}
	ordinals := map[int]doc.Section{}
	for i := range d.Sections {
		s := &d.Sections[i]
		if i > 0 && s.Ordinal <= d.Sections[i-1].Ordinal {
			t.Errorf("section %d: ordinal %d not increasing", i, s.Ordinal)
		}
		if (s.Level == 0) != (s.Ordinal == 0) {
			t.Errorf("section %d: level %d with ordinal %d", i, s.Level, s.Ordinal)
		}
		if s.Parent != doc.NoSection {
			p, ok := ordinals[s.Parent]
			if !ok || p.Level >= s.Level || !p.Range.Contains(s.Range) {
				t.Errorf("section %d: parent %d does not enclose it", s.Ordinal, s.Parent)
			}
		}
		ordinals[s.Ordinal] = *s
	}
	for _, tb := range d.TextBlocks {
		if _, ok := ordinals[tb.SectionOrdinal]; !ok {
			t.Errorf("text block %q: section %d does not exist", tb.Text, tb.SectionOrdinal)
		}
		if s := ordinals[tb.SectionOrdinal]; !s.Range.Contains(tb.Range) {
			t.Errorf("text block %q outside its section %d", tb.Text, tb.SectionOrdinal)
		}
		end := 0
		for _, sp := range tb.Spans {
			if sp.TextStart < end || sp.TextEnd <= sp.TextStart || sp.TextEnd > len(tb.Text) {
				t.Errorf("text block %q: span [%d,%d) out of order", tb.Text, sp.TextStart, sp.TextEnd)
			}
			end = sp.TextEnd
			if !tb.Range.Contains(sp.Source) {
				t.Errorf("text block %q: span source %v outside the block %v", tb.Text, sp.Source, tb.Range)
			}
		}
	}
	if len([]rune(d.FirstParagraph)) > FirstParagraphMax {
		t.Errorf("first paragraph has %d characters", len([]rune(d.FirstParagraph)))
	}
}

// TestSpansSliceTheSource checks, on UTF-8 LF input, that a text span whose
// source has no escape or entity covers exactly its text.
func TestSpansSliceTheSource(t *testing.T) {
	for _, name := range corpus {
		src := load(t, name+".md")
		for _, tb := range mustParse(t, src, Options{}).Doc.TextBlocks {
			for _, sp := range tb.Spans {
				raw := src[sp.Source.StartByte:sp.Source.EndByte]
				if sp.Kind == doc.SpanCode || bytes.ContainsAny(raw, `\&`) {
					continue
				}
				if got := tb.Text[sp.TextStart:sp.TextEnd]; got != string(raw) {
					t.Errorf("%s: span text %q, source %q", name, got, raw)
				}
			}
		}
	}
}

func TestStructure(t *testing.T) {
	d := mustParse(t, load(t, "headings.md"), Options{Path: "docs/headings.md"}).Doc
	type row struct {
		Ord, Parent, Level int
		Anchor, Path       string
	}
	var got []row
	for _, s := range d.Sections {
		got = append(got, row{s.Ordinal, s.Parent, s.Level, s.Anchor, s.Path})
	}
	want := []row{
		{0, -1, 0, "", ""},
		{1, -1, 1, "project-title", "Project Title"},
		{2, 1, 2, "install", "Project Title › Install"},
		{3, 2, 3, "linux", "Project Title › Install › Linux"},
		{4, 3, 4, "debian", "Project Title › Install › Linux › Debian"},
		{5, 2, 3, "linux-1", "Project Title › Install › Linux"},
		{6, 1, 2, "run-it", "Project Title › Usage"},
		{7, 1, 2, "usage", "Project Title › Usage"},
		{8, 7, 6, "six-after-two", "Project Title › Usage › Six after two"},
		{9, -1, 1, "second-top-level", "Second top level"},
		{10, 9, 2, "intro-paragraph-before-the-first-heading", "Second top level › Intro paragraph before the first heading"},
		{11, 9, 2, "", "Second top level › "},
	}
	if d := cmp.Diff(want, got); d != "" {
		t.Errorf("sections (-want +got):\n%s", d)
	}
	if d.Title != "Project Title" || d.TitleSource != doc.TitleFromSetext {
		t.Errorf("title %q from %q", d.Title, d.TitleSource)
	}
	var anchors []string
	for _, a := range d.Anchors {
		anchors = append(anchors, string(a.Source)+":"+a.Slug)
	}
	wantAnchors := []string{
		"heading:project-title", "heading:install", "heading:linux", "heading:debian", "heading:linux-1",
		"custom_id:run-it", "heading:usage", "heading:six-after-two", "heading:second-top-level",
		"heading:quoted-heading", "html_name:legacy-anchor", "html_id:inline-id",
		"heading:intro-paragraph-before-the-first-heading",
	}
	if d := cmp.Diff(wantAnchors, anchors); d != "" {
		t.Errorf("anchors (-want +got):\n%s", d)
	}
}

func TestTitleSources(t *testing.T) {
	cases := []struct {
		src, path, title string
		source           doc.TitleSource
	}{
		{"---\ntitle: FM\n---\n# H\n", "a.md", "FM", doc.TitleFromFrontmatter},
		{"+++\ntitle = \"T\"\n+++\n# H\n", "a.md", "T", doc.TitleFromFrontmatter},
		{"## Two\n\n# One\n", "a.md", "One", doc.TitleFromH1},
		{"One\n===\n", "a.md", "One", doc.TitleFromSetext},
		{"Two\n---\n\ntext\n", "dir/My Doc.md", "My Doc", doc.TitleFromFilename},
		{"> # Quoted H1 is not the title\n", "README.markdown", "README", doc.TitleFromFilename},
		{"text\n", "", "", ""},
	}
	for _, c := range cases {
		d := mustParse(t, []byte(c.src), Options{Path: c.path}).Doc
		if d.Title != c.title || d.TitleSource != c.source {
			t.Errorf("%q: title %q from %q, want %q from %q", c.src, d.Title, d.TitleSource, c.title, c.source)
		}
	}
}

func TestFirstParagraph(t *testing.T) {
	long := strings.Repeat("word ", 200)
	d := mustParse(t, []byte("# T\n\n"+long+"\n"), Options{}).Doc
	if n := len([]rune(d.FirstParagraph)); n > FirstParagraphMax || n < FirstParagraphMax-1 {
		t.Errorf("first paragraph has %d characters, want %d (trailing space trimmed)", n, FirstParagraphMax)
	}
	d = mustParse(t, []byte("[![a](b)](c)\n\n- list text\n\n> quote\n\nReal *text* here.\n"), Options{}).Doc
	if d.FirstParagraph != "Real text here." {
		t.Errorf("first paragraph %q", d.FirstParagraph)
	}
}

func TestCounts(t *testing.T) {
	d := mustParse(t, load(t, "tasks.md"), Options{}).Doc
	var got []TaskCounts
	for _, s := range d.Sections {
		got = append(got, TaskCounts(s.Tasks))
	}
	want := []TaskCounts{{2, 1}, {3, 1}, {0, 0}}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("tasks per section (-want +got):\n%s", diff)
	}
	cases := []struct {
		src          string
		lines, words int
	}{
		{"", 0, 0},
		{"a", 1, 1},
		{"a\n", 1, 1},
		{"a\n\n", 2, 1},
		{"a\r\nb", 2, 2},
		{"# Two words\n\n`code` and - dash\n\n```\nnot counted\n```\n", 7, 5},
	}
	for _, c := range cases {
		d := mustParse(t, []byte(c.src), Options{}).Doc
		if d.LineCount != c.lines || d.WordCount != c.words {
			t.Errorf("%q: %d lines %d words, want %d and %d", c.src, d.LineCount, d.WordCount, c.lines, c.words)
		}
	}
}

// TaskCounts mirrors doc.TaskCounts for readable diffs.
type TaskCounts struct{ Total, Checked int }

func TestCodeAndMath(t *testing.T) {
	d := mustParse(t, load(t, "code-math.md"), Options{}).Doc
	type cb struct {
		Lang          string
		Fenced, Mmaid bool
		Text          string
	}
	var got []cb
	for _, c := range d.CodeBlocks {
		got = append(got, cb{c.Language, c.Fenced, c.IsMermaid, c.Text})
	}
	want := []cb{
		{"mermaid", true, true, "graph TD\n  A --> B"},
		{"go", true, false, "package main"},
		{"", false, false, "indented code\nsecond line"},
		{"", true, false, "quoted fence"},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("code blocks (-want +got):\n%s", diff)
	}
	var math []string
	for _, m := range d.Math {
		math = append(math, string(m.Syntax)+":"+m.TeX)
	}
	wantMath := []string{"fence:E = mc^2", `double_dollar:\int_0^1 x\,dx`, "dollar:a^2 + b^2"}
	if diff := cmp.Diff(wantMath, math); diff != "" {
		t.Errorf("math (-want +got):\n%s", diff)
	}
}

func TestBudget(t *testing.T) {
	long := strings.Repeat("x", 300)
	src := "# One\n\ntext\n\n# Two\n\nmore\n\n" + long + "\n\n# Three\n"
	r := mustParse(t, []byte(src), Options{Budget: Budget{MaxLineBytes: 200}})
	d := r.Doc
	if d.ParseStatus != doc.ParsePartialTimeout {
		t.Fatalf("status %q, want partial_timeout", d.ParseStatus)
	}
	if len(d.Sections) != 1 || d.Sections[0].Heading != "One" {
		t.Errorf("sections %+v, want only the completed section One", d.Sections)
	}
	if d.LineCount != 11 || d.ByteSize != len(src) {
		t.Errorf("line count %d, byte size %d: counts cover the whole file", d.LineCount, d.ByteSize)
	}
	for _, tb := range d.TextBlocks {
		if tb.SectionOrdinal != 1 {
			t.Errorf("text block %q kept from a dropped section", tb.Text)
		}
	}
	if r.Tree.SectionAt(len("# One\n\nte")) != 1 || r.Tree.SectionAt(len("# One\n\ntext\n\n# T")) != doc.NoSection {
		t.Error("SectionAt does not follow the cut")
	}

	// The work estimate cuts at the line that takes it past MaxWork (1 unit
	// per line plus 1 per inline mark: "# B" makes 7, "more" 9). The section
	// the cut falls in is dropped, even when the cut line is a heading: the
	// text before a pre-parse cut cannot tell that its last section ended.
	work := []byte("# A\n\n*x*\n\n# B\n\nmore\n")
	d = mustParse(t, work, Options{Budget: Budget{MaxWork: 8}}).Doc
	if d.ParseStatus != doc.ParsePartialTimeout || len(d.Sections) != 1 || d.Sections[0].Heading != "A" {
		t.Errorf("work budget: %q, %+v", d.ParseStatus, d.Sections)
	}
	d = mustParse(t, work, Options{Budget: Budget{MaxWork: 6}}).Doc
	if d.ParseStatus != doc.ParsePartialTimeout || len(d.Sections) != 0 {
		t.Errorf("work budget at a heading: %q, %+v", d.ParseStatus, d.Sections)
	}
	d = mustParse(t, work, Options{Budget: Budget{MaxWork: 9}}).Doc
	if d.ParseStatus != doc.ParseComplete || len(d.Sections) != 2 {
		t.Errorf("work budget not reached: %q, %d sections", d.ParseStatus, len(d.Sections))
	}

	// The node budget cuts at a top-level heading: the section before it is complete.
	d = mustParse(t, []byte("# A\n\none two\n\n# B\n\nthree\n"), Options{Budget: Budget{MaxNodes: 5}}).Doc
	if d.ParseStatus != doc.ParsePartialTimeout || len(d.Sections) != 1 || d.Sections[0].WordCount != 3 {
		t.Errorf("node budget: %q, %+v", d.ParseStatus, d.Sections)
	}

	// A cancelled context indexes nothing but still describes the bytes.
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	r, err := Parse(ctx, []byte("# A\n\ntext\n"), Options{Path: "a.md"})
	if err != nil {
		t.Fatal(err)
	}
	if r.Doc.ParseStatus != doc.ParsePartialTimeout || len(r.Doc.Sections) != 0 || r.Doc.LineCount != 3 {
		t.Errorf("cancelled: %q, %d sections, %d lines", r.Doc.ParseStatus, len(r.Doc.Sections), r.Doc.LineCount)
	}
}

func TestParallel(t *testing.T) {
	srcs := make([][]byte, 0, len(corpus))
	want := make([]string, 0, len(corpus))
	for _, name := range corpus {
		src := load(t, name+".md")
		srcs = append(srcs, src)
		want = append(want, string(marshal(t, mustParse(t, src, Options{Path: name}).Doc)))
	}
	var wg sync.WaitGroup
	errs := make(chan string, 8*len(srcs))
	for range 8 {
		wg.Go(func() {
			for i, src := range srcs {
				r, err := Parse(t.Context(), src, Options{Path: corpus[i]})
				if err != nil {
					errs <- err.Error()
					continue
				}
				b, err := json.Marshal(r.Doc, jsontext.WithIndent("  "), json.Deterministic(true))
				if err != nil || string(b)+"\n" != want[i] {
					errs <- corpus[i] + ": concurrent parse differs"
				}
			}
		})
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Error(e)
	}
}

func BenchmarkParse5kLines(b *testing.B) {
	var sb strings.Builder
	for i := range 500 {
		sb.WriteString("## Section ")
		sb.WriteString(strings.Repeat("x", i%7+1))
		sb.WriteString("\n\nA paragraph with **bold**, `code` and a [link](https://example.com).\nIt wraps onto a second line.\n\n")
		sb.WriteString("- [ ] a task\n- [x] done\n\n```go\nfunc f() {}\n```\n")
	}
	src := []byte(sb.String())
	if n := bytes.Count(src, []byte("\n")); n < 5000 {
		b.Fatalf("benchmark document has %d lines", n)
	}
	b.SetBytes(int64(len(src)))
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Parse(b.Context(), src, Options{Path: "bench.md"}); err != nil {
			b.Fatal(err)
		}
	}
}

func TestChangelogShapeBudget(t *testing.T) {
	var b strings.Builder
	b.WriteString("# Changelog\n\n")
	for i := 0; b.Len() < 1<<20; i++ {
		fmt.Fprintf(&b, "## [1.%d.0](https://github.com/o/r/compare/v1.%d.0...v1.%d.0) (2024-01-01)\n\n", i, i-1, i)
		fmt.Fprintf(&b, "* **core:** fix `parse()` crash ([#%d](https://github.com/o/r/issues/%d)) ([abc%07d](https://github.com/o/r/commit/abc%07d))\n", i, i, i, i)
		fmt.Fprintf(&b, "* **ui:** add `Button` support, see [docs](https://example.com/docs/%d) and _more_\n\n", i)
	}
	d := mustParse(t, []byte(b.String()), Options{Path: "CHANGELOG.md"}).Doc
	if d.ParseStatus != doc.ParseComplete {
		t.Errorf("1 MB changelog: status %q with %d sections, want complete", d.ParseStatus, len(d.Sections))
	}
}

func TestSlugIgnoresImageAlt(t *testing.T) {
	d := mustParse(t, []byte("# Logo ![badge](x.png) end\n"), Options{Path: "a.md"}).Doc
	if len(d.Anchors) == 0 || d.Anchors[0].Slug != "logo--end" {
		t.Errorf("anchors %+v, want logo--end", d.Anchors)
	}
}
