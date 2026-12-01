package ranges_test

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/yuin/goldmark/ast"
	east "github.com/yuin/goldmark/extension/ast"

	"plumb.app/backend/internal/markdown/gm"
	"plumb.app/backend/internal/markdown/ranges"
)

// corpus lists the testdata files. Each <name>.want holds one line per
// non-text entry, in Entries order, with every span written as the bytes it
// slices out of <name>.md.
var corpus = []string{"blocks", "lists", "inlines", "tables", "footnotes", "edge", "tabs"}

//go:embed testdata/*.md testdata/*.want
var testdata embed.FS

func load(t *testing.T, name string) []byte {
	t.Helper()
	src, err := testdata.ReadFile("testdata/" + name + ".md")
	if err != nil {
		t.Fatal(err)
	}
	if bytes.ContainsRune(src, '\r') {
		t.Fatalf("%s.md must be CR-free (ranges work on normalised text)", name)
	}
	return src
}

func compute(t testing.TB, src []byte) (*ranges.Map, ast.Node) {
	t.Helper()
	root := gm.Parse(src)
	m, err := ranges.Compute(src, root)
	if err != nil {
		t.Fatal(err)
	}
	return m, root
}

// describe renders the entries the way the .want files hold them.
func describe(src []byte, m *ranges.Map) string {
	var sb strings.Builder
	cut := func(s ranges.Span) string { return fmt.Sprintf("%q", src[s.Start:s.End]) }
	for _, e := range m.Entries() {
		if e.Kind == ranges.KindText {
			continue
		}
		fmt.Fprintf(&sb, "%s full=%s", e.Kind, cut(e.Full))
		if e.Inner != e.Full {
			fmt.Fprintf(&sb, " inner=%s", cut(e.Inner))
		}
		if e.HasDest {
			fmt.Fprintf(&sb, " dest=%s", cut(e.Dest))
		}
		if e.HasInfo {
			fmt.Fprintf(&sb, " info=%s", cut(e.Info))
		}
		sb.WriteByte('\n')
	}
	return sb.String()
}

func TestCorpus(t *testing.T) {
	t.Parallel()
	for _, name := range corpus {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			src := load(t, name)
			m, root := compute(t, src)
			want, err := testdata.ReadFile("testdata/" + name + ".want")
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(string(want), describe(src, m)); diff != "" {
				t.Errorf("%s ranges (-want +got):\n%s", name, diff)
			}
			if u := m.Unranged(); len(u) != 0 {
				t.Errorf("%d node(s) left unranged: %v", len(u), u)
			}
			for _, msg := range check(src, m, root) {
				t.Error(msg)
			}
		})
	}
}

// TestCorpusCoversEveryKind keeps the corpus honest: each kind appears at least once.
func TestCorpusCoversEveryKind(t *testing.T) {
	t.Parallel()
	seen := map[ranges.Kind]bool{}
	for _, name := range corpus {
		m, _ := compute(t, load(t, name))
		for _, e := range m.Entries() {
			seen[e.Kind] = true
		}
	}
	for _, k := range []ranges.Kind{
		ranges.KindHeading, ranges.KindParagraph, ranges.KindBlockquote, ranges.KindList,
		ranges.KindListItem, ranges.KindFencedCode, ranges.KindIndentedCode, ranges.KindHTMLBlock,
		ranges.KindThematicBreak, ranges.KindLinkDefinition, ranges.KindTable, ranges.KindTableRow,
		ranges.KindTableCell, ranges.KindFootnote, ranges.KindText, ranges.KindCodeSpan,
		ranges.KindEmphasis, ranges.KindStrikethrough, ranges.KindLink, ranges.KindImage,
		ranges.KindAutoLink, ranges.KindRawHTML, ranges.KindTaskCheckBox, ranges.KindFootnoteRef,
	} {
		if !seen[k] {
			t.Errorf("no corpus entry of kind %s", k)
		}
	}
}

// check tests properties that hold whatever the .want files say: every
// ranged node has an entry, spans nest, and each span starts and ends with
// the bytes its construct requires.
func check(src []byte, m *ranges.Map, root ast.Node) []string {
	var errs []string
	fail := func(n ast.Node, format string, args ...any) {
		errs = append(errs, fmt.Sprintf("%s at %d: %s", n.Kind(), n.Pos(), fmt.Sprintf(format, args...)))
	}
	_ = ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n.Kind() {
		case ast.KindDocument, east.KindFootnoteList, east.KindFootnoteBacklink:
			return ast.WalkContinue, nil
		}
		e, ok := m.Lookup(n)
		if !ok {
			fail(n, "no entry")
			return ast.WalkContinue, nil
		}
		if !e.Full.Contains(e.Inner) {
			fail(n, "inner %v outside full %v", e.Inner, e.Full)
		}
		for p := n.Parent(); p != nil; p = p.Parent() {
			if pe, ok := m.Lookup(p); ok {
				if !pe.Full.Contains(e.Full) {
					fail(n, "full %v outside parent %s %v", e.Full, p.Kind(), pe.Full)
				}
				break
			}
		}
		for _, msg := range shape(src, n, &e) {
			fail(n, "%s: full=%q", msg, src[e.Full.Start:e.Full.End])
		}
		return ast.WalkContinue, nil
	})
	return errs
}

// shape checks the bytes at a construct's edges.
func shape(src []byte, n ast.Node, e *ranges.Entry) []string {
	full := string(src[e.Full.Start:e.Full.End])
	inner := string(src[e.Inner.Start:e.Inner.End])
	var bad []string
	want := func(ok bool, msg string) {
		if !ok {
			bad = append(bad, msg)
		}
	}
	switch v := n.(type) {
	case *ast.Text:
		want(inner == string(v.Segment.Value(src)), "text is not its segment")
	case *ast.Heading:
		setext := strings.HasSuffix(strings.TrimRight(full, "= -"), "\n") || strings.Contains(full, "\n")
		want(strings.HasPrefix(full, "#") || setext, "heading starts with neither # nor a setext text line")
		want(squeeze(inner) == squeeze(string(v.Lines().Value(src))), "heading inner is not its text")
	case *ast.CodeSpan:
		want(strings.HasPrefix(full, "`") && strings.HasSuffix(full, "`"), "code span not fenced by backticks")
		want(!strings.HasPrefix(inner, "`") || strings.HasPrefix(inner, " "), "code span inner starts with a backtick")
	case *ast.Emphasis:
		d := strings.Repeat(full[:1], v.Level)
		want(full[0] == '*' || full[0] == '_', "emphasis does not start with * or _")
		want(strings.HasPrefix(full, d) && strings.HasSuffix(full, d), "emphasis delimiters do not match its level")
	case *east.Strikethrough:
		want(strings.HasPrefix(full, "~") && strings.HasSuffix(full, "~"), "strikethrough not fenced by ~")
	case *ast.Link:
		want(strings.HasPrefix(full, "["), "link does not start with [")
		want(strings.HasSuffix(full, ")") || strings.HasSuffix(full, "]"), "link does not end with ) or ]")
		bad = append(bad, destMatches(src, e, v.Destination, v.Reference)...)
	case *ast.Image:
		want(strings.HasPrefix(full, "!["), "image does not start with ![")
		bad = append(bad, destMatches(src, e, v.Destination, v.Reference)...)
	case *ast.AutoLink:
		want(e.HasDest && bytes.Equal(src[e.Dest.Start:e.Dest.End], v.Label(src)), "autolink dest is not its label")
	case *ast.FencedCodeBlock:
		want(strings.HasPrefix(full, "```") || strings.HasPrefix(full, "~~~"), "fenced code does not start with a fence")
	case *east.TaskCheckBox:
		// Goldmark takes any ASCII space (also \f, \v) as unchecked.
		want(len(full) == 3 && full[0] == '[' && full[2] == ']', "task checkbox is not [?]")
	case *east.FootnoteLink:
		// Goldmark also reads "!x^label]" as a reference (it skips the byte after "!").
		want(len(full) > 2 && full[1] == '^' && strings.HasSuffix(full, "]"), "footnote ref is not [^...]")
	case *east.Footnote:
		want(strings.HasPrefix(full, "[^"), "footnote does not start with [^")
	case *ast.LinkReferenceDefinition:
		want(strings.HasPrefix(full, "[") && inner == string(v.Label), "definition label mismatch")
		want(e.HasDest && bytes.Equal(src[e.Dest.Start:e.Dest.End], v.Destination), "definition dest mismatch")
	case *east.TableCell:
		want(!strings.Contains(full, "|") || strings.Contains(full, `\|`), "table cell contains an unescaped pipe")
	}
	return bad
}

// squeeze drops what a multi-line span holds between goldmark's line
// segments (indentation, container prefixes, newlines).
func squeeze(s string) string {
	return strings.Map(func(r rune) rune {
		if r == ' ' || r == '\t' || r == '\n' || r == '>' {
			return -1
		}
		return r
	}, s)
}

// destMatches compares a link's Dest bytes with goldmark's decoded destination
// when the source spells it without escapes or entities.
func destMatches(src []byte, e *ranges.Entry, dest []byte, ref *ast.ReferenceLink) []string {
	if !e.HasDest {
		if ref == nil {
			return []string{"inline link without dest"}
		}
		return nil
	}
	got := src[e.Dest.Start:e.Dest.End]
	if bytes.ContainsAny(got, `\&%`) || bytes.ContainsAny(dest, "%") {
		return nil
	}
	if !bytes.Equal(got, dest) {
		return []string{fmt.Sprintf("dest %q, goldmark has %q", got, dest)}
	}
	return nil
}

func TestComputeRejects(t *testing.T) {
	t.Parallel()
	src := []byte("a\r\nb\n")
	if _, err := ranges.Compute(src, gm.Parse(src)); !errors.Is(err, ranges.ErrNotNormalised) {
		t.Errorf("CRLF input: err = %v, want ErrNotNormalised", err)
	}
	if _, err := ranges.Compute(nil, nil); !errors.Is(err, ranges.ErrNoDocument) {
		t.Errorf("nil root: err = %v, want ErrNoDocument", err)
	}
}

func FuzzCompute(f *testing.F) {
	for _, name := range corpus {
		src, err := testdata.ReadFile("testdata/" + name + ".md")
		if err != nil {
			f.Fatal(err)
		}
		f.Add(src)
	}
	f.Fuzz(func(t *testing.T, src []byte) {
		src = bytes.ReplaceAll(src, []byte("\r"), nil)
		m, root := compute(t, src)
		for _, msg := range check(src, m, root) {
			t.Error(msg)
		}
	})
}
