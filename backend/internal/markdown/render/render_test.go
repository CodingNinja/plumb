package render

import (
	"bytes"
	"context"
	"embed"
	"encoding/binary"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/google/go-cmp/cmp"

	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/markdown/parse"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/source/contract"
	"plumb.app/backend/internal/source/highlight"
)

// update rewrites the golden files: go test ./internal/markdown/render -run TestGolden -update.
// Review every changed golden before committing it.
var update = flag.Bool("update", false, "rewrite testdata/*.golden.json")

// corpus lists the testdata documents. Together they hold every block and
// inline kind (TestCorpusCoversEveryKind).
var corpus = []string{"blocks", "inlines", "crlf", "badfront", "toml", "schemes"}

//go:embed testdata
var testdata embed.FS

func load(t testing.TB, file string) []byte {
	t.Helper()
	b, err := testdata.ReadFile("testdata/" + file)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// known is the file set of the test resolver.
var known = map[string]bool{
	"docs/guide.md": true, "docs/img/logo.png": true, "docs/design.md": true, "docs/pic.png": true, "docs/other.md": true,
}

// resolveTable is the test resolver: a table instead of a snapshot.
func resolveTable(l *doc.Link) gen.LinkResolution {
	switch {
	case l.IsExternal:
		return gen.LinkResolution{Status: gen.LinkStatusExternalUnchecked, URL: l.Destination}
	case l.Kind == doc.LinkSymbolMention:
		return gen.LinkResolution{Status: gen.LinkStatusMissingSymbol, Symbol: l.Destination}
	case l.Kind == doc.LinkCommandMention:
		return gen.LinkResolution{Status: gen.LinkStatusOk}
	case l.Kind == doc.LinkWikilink && l.Destination == "Other":
		return gen.LinkResolution{Status: gen.LinkStatusAmbiguous, Candidates: []string{"a/Other.md", "b/Other.md"}}
	case l.Kind == doc.LinkWikilink && l.Destination != "":
		return gen.LinkResolution{Status: gen.LinkStatusOk, Path: "wiki/" + l.Destination + ".md", Anchor: l.TargetAnchor}
	case l.TargetPath == "":
		return gen.LinkResolution{Status: gen.LinkStatusOk, Anchor: l.TargetAnchor}
	case parse.OutsideRepo(l.TargetPath):
		return gen.LinkResolution{Status: gen.LinkStatusOutsideRepo, Path: l.TargetPath}
	case known[l.TargetPath]:
		return gen.LinkResolution{Status: gen.LinkStatusOk, Path: l.TargetPath, Anchor: l.TargetAnchor}
	}
	return gen.LinkResolution{Status: gen.LinkStatusMissingFile, Path: l.TargetPath}
}

// wordHighlighter is a deterministic highlighter for the goldens: Go's
// "package" and "func" are keywords, everything else plain.
type wordHighlighter struct{}

func (wordHighlighter) Highlight(_ context.Context, _ contract.Language, src []byte) ([]contract.Token, error) {
	var out []contract.Token
	for _, w := range []string{"package", "func"} {
		for i := 0; ; {
			j := bytes.Index(src[i:], []byte(w))
			if j < 0 {
				break
			}
			out = append(out, contract.Token{Kind: contract.TokenKeyword, StartByte: i + j, EndByte: i + j + len(w)})
			i += j + len(w)
		}
	}
	slices.SortFunc(out, func(a, b contract.Token) int { return a.StartByte - b.StartByte })
	return out, nil
}

func options() *Options {
	return &Options{
		DocUID: "doc_1", ContentOID: "oid_1", Path: "docs/page.md", Resolve: resolveTable, Highlighter: wordHighlighter{},
		Meta: gen.ResultMeta{SnapshotID: "snap_1", Generation: 1, IndexedAt: time.Date(2026, 11, 25, 0, 0, 0, 0, time.UTC)},
	}
}

func build(t testing.TB, src []byte, opts *Options) *gen.RenderPage {
	t.Helper()
	p, err := parse.Parse(t.Context(), src, parse.Options{Path: opts.Path})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	page, err := Build(t.Context(), p, opts)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	return page
}

func TestGolden(t *testing.T) {
	for _, name := range corpus {
		t.Run(name, func(t *testing.T) {
			page := build(t, load(t, name+".md"), options())
			got, err := json.Marshal(page, jsontext.WithIndent("  "), json.Deterministic(true))
			if err != nil {
				t.Fatal(err)
			}
			got = append(got, '\n')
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
		})
	}
}

// TestValidate checks every page against the catalogue's schema, and that
// it survives a round trip through the generated decoder.
func TestValidate(t *testing.T) {
	for _, name := range corpus {
		t.Run(name, func(t *testing.T) {
			page := build(t, load(t, name+".md"), options())
			if err := page.Validate(); err != nil {
				t.Fatalf("Validate: %v", err)
			}
			raw, err := json.Marshal(page, json.Deterministic(true))
			if err != nil {
				t.Fatal(err)
			}
			var back gen.RenderPage
			if err := json.Unmarshal(raw, &back); err != nil {
				t.Fatalf("Unmarshal: %v", err)
			}
			if d := cmp.Diff(page, &back); d != "" {
				t.Errorf("round trip differs (-built +decoded):\n%s", d)
			}
		})
	}
}

// position computes the 1-based line and byte column of offset off in the
// original bytes, independently of the offset map: a line ends after LF,
// CRLF or a lone CR.
func position(src []byte, off int) (line, col int) {
	line, start := 1, 0
	for i := 0; i < off && i < len(src); i++ {
		switch {
		case src[i] == '\n':
			line, start = line+1, i+1
		case src[i] == '\r' && (i+1 >= len(src) || src[i+1] != '\n'):
			line, start = line+1, i+1
		}
	}
	return line, off - start + 1
}

// checker walks a page and checks every range against the original bytes.
type checker struct {
	t   *testing.T
	src []byte
	ids map[string]bool
}

func (k *checker) rng(where string, r gen.SourceRange, within gen.SourceRange) {
	k.t.Helper()
	so, eo := int(r.StartOffset), int(r.EndOffset)
	if so < 0 || so > eo || eo > len(k.src) {
		k.t.Fatalf("%s: range [%d, %d) outside the %d-byte file", where, so, eo, len(k.src))
	}
	if so < int(within.StartOffset) || eo > int(within.EndOffset) {
		k.t.Errorf("%s: range [%d, %d) not inside its parent [%d, %d)", where, so, eo, within.StartOffset, within.EndOffset)
	}
	if l, c := position(k.src, so); int64(l) != r.StartLine || int64(c) != r.StartColumn {
		k.t.Errorf("%s: start %d:%d, the bytes say %d:%d", where, r.StartLine, r.StartColumn, l, c)
	}
	if l, c := position(k.src, eo); int64(l) != r.EndLine || int64(c) != r.EndColumn {
		k.t.Errorf("%s: end %d:%d, the bytes say %d:%d", where, r.EndLine, r.EndColumn, l, c)
	}
}

// slice is the original bytes of r with line endings normalised to LF.
func (k *checker) slice(r gen.SourceRange) string {
	s := string(k.src[r.StartOffset:r.EndOffset])
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}

func (k *checker) blocks(where string, bs []gen.RenderBlock, within gen.SourceRange) {
	k.t.Helper()
	for i, b := range bs {
		at := fmt.Sprintf("%s/%d(%s)", where, i, b.Kind)
		if k.ids[b.ID] {
			k.t.Errorf("%s: duplicate block id %s", at, b.ID)
		}
		k.ids[b.ID] = true
		k.rng(at, b.Range, within)
		switch d := b.Data.(type) {
		case *gen.RenderHeading:
			k.inlines(at, d.Inlines, b.Range)
		case *gen.RenderParagraph:
			k.inlines(at, d.Inlines, b.Range)
		case *gen.RenderBlockquote:
			k.blocks(at, d.Children, b.Range)
		case *gen.RenderCallout:
			k.inlines(at+"/title", d.Title, b.Range)
			k.blocks(at, d.Children, b.Range)
		case *gen.RenderDetails:
			k.inlines(at+"/summary", d.Summary, b.Range)
			k.blocks(at, d.Children, b.Range)
		case *gen.RenderFootnoteDefinition:
			k.blocks(at, d.Children, b.Range)
		case *gen.RenderList:
			for j, it := range d.Items {
				k.rng(fmt.Sprintf("%s/item%d", at, j), it.Range, b.Range)
				k.blocks(fmt.Sprintf("%s/item%d", at, j), it.Children, it.Range)
			}
		case *gen.RenderTable:
			for _, c := range d.Header {
				k.inlines(at+"/header", c.Inlines, b.Range)
			}
			for _, r := range d.Rows {
				for _, c := range r.Cells {
					k.inlines(at+"/row", c.Inlines, b.Range)
				}
			}
		case *gen.RenderCode:
			if !strings.Contains(k.slice(b.Range), strings.TrimSuffix(d.Text, "\n")) {
				k.t.Errorf("%s: code text %q is not in its source", at, d.Text)
			}
			for _, h := range d.Highlights {
				if h.Start < 0 || h.End > int64(len(d.Text)) || h.Start >= h.End {
					k.t.Errorf("%s: highlight [%d, %d) outside the %d-byte text", at, h.Start, h.End, len(d.Text))
				}
			}
		case *gen.RenderMermaid:
			if !strings.Contains(k.slice(b.Range), strings.TrimSuffix(d.Source, "\n")) {
				k.t.Errorf("%s: mermaid source is not in its range", at)
			}
		case *gen.RenderMath:
			if !strings.Contains(k.slice(b.Range), d.Tex) {
				k.t.Errorf("%s: tex %q is not in its range", at, d.Tex)
			}
		case *gen.RenderHtmlRaw:
			if k.slice(b.Range) != d.Source {
				k.t.Errorf("%s: html source %q, range holds %q", at, d.Source, k.slice(b.Range))
			}
		}
	}
}

func (k *checker) inlines(where string, ins []gen.RenderInline, within gen.SourceRange) {
	k.t.Helper()
	for i, in := range ins {
		at := fmt.Sprintf("%s/%d(%s)", where, i, in.Kind)
		k.rng(at, in.Range, within)
		raw := k.slice(in.Range)
		switch d := in.Data.(type) {
		case *gen.RenderText:
			if got := string(decode([]byte(raw))); got != d.Text && !strings.Contains(where, "summary") {
				k.t.Errorf("%s: text %q, range holds %q", at, d.Text, raw)
			}
		case *gen.RenderMention:
			if raw != d.Text {
				k.t.Errorf("%s: mention %q, range holds %q", at, d.Text, raw)
			}
		case *gen.RenderInlineCode:
			if !strings.Contains(strings.ReplaceAll(raw, "\n", " "), d.Text) {
				k.t.Errorf("%s: code %q not in %q", at, d.Text, raw)
			}
		case *gen.RenderMath:
			if !strings.Contains(raw, d.Tex) {
				k.t.Errorf("%s: tex %q not in %q", at, d.Tex, raw)
			}
		case *gen.RenderHtmlRaw:
			if raw != d.Source {
				k.t.Errorf("%s: html %q, range holds %q", at, d.Source, raw)
			}
		case *gen.RenderSpan:
			k.inlines(at, d.Children, in.Range)
		case *gen.RenderLink:
			k.inlines(at, d.Children, in.Range)
		case *gen.RenderHtmlInline:
			k.inlines(at, d.Children, in.Range)
		case *gen.RenderEmpty:
			if !strings.HasSuffix(raw, "\n") && int(in.Range.EndOffset) != len(k.src) {
				k.t.Errorf("%s: a break must end at a line ending, range holds %q", at, raw)
			}
		}
	}
}

func checkRanges(t *testing.T, src []byte, page *gen.RenderPage) {
	t.Helper()
	k := &checker{t: t, src: src, ids: map[string]bool{}}
	whole := gen.SourceRange{StartOffset: 0, EndOffset: int64(len(src))}
	k.blocks("", page.Blocks, whole)
	for i := 1; i < len(page.Blocks); i++ {
		if page.Blocks[i].Range.StartOffset < page.Blocks[i-1].Range.EndOffset {
			t.Errorf("top-level blocks %d and %d overlap or are out of order", i-1, i)
		}
	}
	if fm := page.Frontmatter; fm != nil {
		k.rng("frontmatter", fm.Range, whole)
		for _, p := range fm.Properties {
			k.rng("property "+p.Key, p.Range, fm.Range)
			if !strings.HasPrefix(k.slice(p.Range), p.Key) {
				t.Errorf("property %s: range holds %q", p.Key, k.slice(p.Range))
			}
		}
	}
	for _, a := range page.Anchors {
		if !k.ids[a.BlockID] {
			t.Errorf("anchor %s lands on unknown block %s", a.Slug, a.BlockID)
		}
	}
}

func TestRangesMatchOriginalBytes(t *testing.T) {
	for _, name := range corpus {
		t.Run(name, func(t *testing.T) {
			src := load(t, name+".md")
			checkRanges(t, src, build(t, src, options()))
		})
	}
}

// TestEncodingVariants renders the same document with a BOM, CRLF and as
// UTF-16LE: block ids stay the same and every range still matches the bytes.
func TestEncodingVariants(t *testing.T) {
	base := load(t, "inlines.md")
	want := build(t, base, options())
	crlf := bytes.ReplaceAll(base, []byte("\n"), []byte("\r\n"))
	bom := append([]byte("\xef\xbb\xbf"), crlf...)
	u16 := []byte{0xff, 0xfe}
	for _, u := range utf16.Encode([]rune(string(base))) {
		u16 = binary.LittleEndian.AppendUint16(u16, u)
	}
	for name, src := range map[string][]byte{"crlf": crlf, "bom": bom, "utf16le": u16} {
		t.Run(name, func(t *testing.T) {
			got := build(t, src, options())
			if !slices.Equal(ids(got.Blocks), ids(want.Blocks)) {
				t.Errorf("block ids differ from the LF UTF-8 render")
			}
			if name != "utf16le" { // the checker reads UTF-8 bytes
				checkRanges(t, src, got)
			}
			for i := range got.Blocks {
				if got.Blocks[i].Range.StartLine != want.Blocks[i].Range.StartLine {
					t.Errorf("block %d starts on line %d, want %d", i, got.Blocks[i].Range.StartLine, want.Blocks[i].Range.StartLine)
				}
			}
		})
	}
}

func ids(bs []gen.RenderBlock) []string {
	out := make([]string, len(bs))
	for i, b := range bs {
		out[i] = b.ID
	}
	return out
}

// kinds collects the block and inline kinds of a page.
func kinds(bs []gen.RenderBlock, blocks map[gen.RenderBlockKind]bool, inl map[gen.RenderInlineKind]bool) {
	var ins func([]gen.RenderInline)
	ins = func(xs []gen.RenderInline) {
		for _, x := range xs {
			inl[x.Kind] = true
			switch d := x.Data.(type) {
			case *gen.RenderSpan:
				ins(d.Children)
			case *gen.RenderLink:
				ins(d.Children)
			case *gen.RenderHtmlInline:
				ins(d.Children)
			}
		}
	}
	for _, b := range bs {
		blocks[b.Kind] = true
		switch d := b.Data.(type) {
		case *gen.RenderHeading:
			ins(d.Inlines)
		case *gen.RenderParagraph:
			ins(d.Inlines)
		case *gen.RenderBlockquote:
			kinds(d.Children, blocks, inl)
		case *gen.RenderCallout:
			ins(d.Title)
			kinds(d.Children, blocks, inl)
		case *gen.RenderDetails:
			ins(d.Summary)
			kinds(d.Children, blocks, inl)
		case *gen.RenderFootnoteDefinition:
			kinds(d.Children, blocks, inl)
		case *gen.RenderList:
			for _, it := range d.Items {
				kinds(it.Children, blocks, inl)
			}
		case *gen.RenderTable:
			for _, c := range d.Header {
				ins(c.Inlines)
			}
			for _, r := range d.Rows {
				for _, c := range r.Cells {
					ins(c.Inlines)
				}
			}
		}
	}
}

func TestCorpusCoversEveryKind(t *testing.T) {
	blocks, inl := map[gen.RenderBlockKind]bool{}, map[gen.RenderInlineKind]bool{}
	for _, name := range corpus {
		kinds(build(t, load(t, name+".md"), options()).Blocks, blocks, inl)
	}
	for _, k := range gen.RenderBlockKindValues() {
		if !blocks[k] {
			t.Errorf("no %s block in the corpus", k)
		}
	}
	for _, k := range gen.RenderInlineKindValues() {
		if !inl[k] {
			t.Errorf("no %s inline in the corpus", k)
		}
	}
}

// images returns every image of a page.
func images(bs []gen.RenderBlock) []*gen.RenderImage {
	var out []*gen.RenderImage
	for _, b := range bs {
		if p, ok := b.Data.(*gen.RenderParagraph); ok {
			for _, in := range p.Inlines {
				if img, ok := in.Data.(*gen.RenderImage); ok {
					out = append(out, img)
				}
			}
		}
	}
	return out
}

func TestRemoteImagesConsent(t *testing.T) {
	src := load(t, "inlines.md")
	blocked := 0
	for _, img := range images(build(t, src, options()).Blocks) {
		if img.RemoteBlocked != strings.HasPrefix(img.RawSrc, "https://") {
			t.Errorf("image %s: remote_blocked %v without consent", img.RawSrc, img.RemoteBlocked)
		}
		if img.RemoteBlocked {
			blocked++
		}
	}
	if blocked != 2 {
		t.Errorf("%d remote images blocked, want 2", blocked)
	}
	opts := options()
	opts.RemoteImages = true
	for _, img := range images(build(t, src, opts).Blocks) {
		if img.RemoteBlocked {
			t.Errorf("image %s blocked despite consent", img.RawSrc)
		}
	}
}

func TestDeterministic(t *testing.T) {
	src := load(t, "blocks.md")
	a, _ := json.Marshal(build(t, src, options()), json.Deterministic(true))
	b, _ := json.Marshal(build(t, src, options()), json.Deterministic(true))
	if !bytes.Equal(a, b) {
		t.Fatal("two renders of the same document differ")
	}
}

// TestIDsSurviveUnrelatedEdits: editing one paragraph changes its id only.
func TestIDsSurviveUnrelatedEdits(t *testing.T) {
	src := load(t, "blocks.md")
	edited := bytes.Replace(src, []byte("A plain quote."), []byte("A changed quote."), 1)
	a, b := build(t, src, options()), build(t, edited, options())
	if len(a.Blocks) != len(b.Blocks) {
		t.Fatalf("%d blocks, then %d", len(a.Blocks), len(b.Blocks))
	}
	changed := 0
	for i := range a.Blocks {
		if a.Blocks[i].ID != b.Blocks[i].ID {
			changed++
		}
	}
	if changed != 1 {
		t.Errorf("%d top-level ids changed, want 1 (the quote)", changed)
	}
}

func TestBuildErrors(t *testing.T) {
	p, err := parse.Parse(t.Context(), []byte("# x\n"), parse.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Build(t.Context(), p, &Options{}); !errors.Is(err, ErrNoResolver) {
		t.Errorf("no resolver: %v, want ErrNoResolver", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Build(ctx, p, options()); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v, want context.Canceled", err)
	}
}

// TestPartialParseRendersIndexedPart: a budget cut renders only what was
// indexed.
func TestPartialParseRendersIndexedPart(t *testing.T) {
	var sb strings.Builder
	for i := range 50 {
		fmt.Fprintf(&sb, "## S%d\n\nText %d.\n\n", i, i)
	}
	p, err := parse.Parse(t.Context(), []byte(sb.String()), parse.Options{Budget: parse.Budget{MaxNodes: 40}})
	if err != nil {
		t.Fatal(err)
	}
	if p.Doc.ParseStatus != doc.ParsePartialTimeout {
		t.Fatalf("parse status %s, want a partial parse", p.Doc.ParseStatus)
	}
	page, err := Build(t.Context(), p, options())
	if err != nil {
		t.Fatal(err)
	}
	headings := 0
	for _, b := range page.Blocks {
		if b.Kind == gen.RenderBlockKindHeading {
			headings++
		}
	}
	if headings != len(p.Doc.Sections) {
		t.Errorf("%d headings rendered, %d sections indexed", headings, len(p.Doc.Sections))
	}
}

// TestDefaultHighlighter runs the build's real highlighter (tree-sitter with
// cgo, plain without): spans stay inside the text, in order, never plain.
func TestDefaultHighlighter(t *testing.T) {
	opts := options()
	opts.Highlighter = highlight.Default()
	page := build(t, load(t, "blocks.md"), opts)
	found := false
	for _, b := range page.Blocks {
		code, ok := b.Data.(*gen.RenderCode)
		if !ok || code.Language != "go" {
			continue
		}
		found = true
		if code.Highlights == nil {
			t.Fatal("a go block was not highlighted")
		}
		var prev int64
		for _, h := range code.Highlights {
			if h.Start < prev || h.End <= h.Start || h.End > int64(len(code.Text)) || h.Token == gen.SyntaxTokenPlain {
				t.Errorf("bad highlight %+v after %d in %d bytes", h, prev, len(code.Text))
			}
			prev = h.End
		}
	}
	if !found {
		t.Fatal("no go block in blocks.md")
	}
}

// bench5k is a document of over 5,000 lines with every common block kind.
func bench5k(b *testing.B) []byte {
	var sb strings.Builder
	for i := range 250 {
		fmt.Fprintf(&sb, "## Section %d\n\nA paragraph with **bold**, `docs/x%d.md`, a [link](other.md#s%d) and see docs/y.md.\nIt wraps onto a second line.\n\n", i, i, i)
		sb.WriteString("- [ ] a task\n- [x] done\n  - nested\n\n> [!NOTE]\n> A note.\n\n| a | b |\n|---|--:|\n| x | 1 |\n\n")
		sb.WriteString("```go\nfunc f() {}\n```\n\n<kbd>K</kbd> and $x^2$ and [[Page]].\n\n")
	}
	src := []byte(sb.String())
	if n := bytes.Count(src, []byte("\n")); n < 5000 {
		b.Fatalf("benchmark document has %d lines", n)
	}
	return src
}

func BenchmarkBuild5kLines(b *testing.B) {
	src := bench5k(b)
	p, err := parse.Parse(b.Context(), src, parse.Options{Path: "bench.md"})
	if err != nil {
		b.Fatal(err)
	}
	opts := options()
	opts.Highlighter = nil
	b.SetBytes(int64(len(src)))
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Build(b.Context(), p, opts); err != nil {
			b.Fatal(err)
		}
	}
}

func TestRemoteImagesSchemes(t *testing.T) {
	src := load(t, "schemes.md")
	want := map[string]bool{ // blocked even with consent
		"file:///etc/passwd": true, "data:image/png;base64,AAAA": true,
		"//cdn.example/x.png": false, "file:///x.png": true, "https://example.com/ok.png": false,
	}
	opts := options()
	opts.RemoteImages = true
	got := images(build(t, src, opts).Blocks)
	if len(got) != len(want) {
		t.Fatalf("%d images, want %d", len(got), len(want))
	}
	for _, img := range got {
		if img.RemoteBlocked != want[img.RawSrc] {
			t.Errorf("image %s with consent: remote_blocked %v, want %v", img.RawSrc, img.RemoteBlocked, want[img.RawSrc])
		}
	}
	for _, img := range images(build(t, src, options()).Blocks) {
		if !img.RemoteBlocked {
			t.Errorf("image %s loaded without consent", img.RawSrc)
		}
	}
}

func TestDetailsTrailingBlock(t *testing.T) {
	page := build(t, load(t, "blocks.md"), options())
	for _, b := range page.Blocks {
		if raw, ok := b.Data.(*gen.RenderHtmlRaw); ok && raw.Source == "<div>after</div>" {
			return
		}
	}
	t.Fatal("content after </details> is not a sibling block")
}
