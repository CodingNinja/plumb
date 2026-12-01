package gmext_test

import (
	"embed"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/google/go-cmp/cmp"
	"github.com/yuin/goldmark/ast"

	"plumb.app/backend/internal/markdown/gm"
	"plumb.app/backend/internal/markdown/gmext"
	"plumb.app/backend/internal/markdown/ranges"
)

//go:embed testdata/*.md testdata/*.want
var testdata embed.FS

var corpus = []string{"wikilinks", "math", "anchors"}

func load(t testing.TB, name string) []byte {
	t.Helper()
	b, err := testdata.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func q(src []byte, s gmext.Span) string {
	return fmt.Sprintf("[%d,%d)%q", s.Start, s.End, src[s.Start:s.End])
}

// dump writes the tree as indented lines: the kind, and for text nodes and
// every gmext node the source range with the bytes it slices out of src.
func dump(src []byte, root ast.Node) string {
	var b strings.Builder
	var walk func(n ast.Node, depth int)
	walk = func(n ast.Node, depth int) {
		b.WriteString(strings.Repeat("  ", depth))
		b.WriteString(n.Kind().String())
		switch v := n.(type) {
		case *ast.Text:
			s := gmext.Span{Start: v.Segment.Start, End: v.Segment.Stop}
			b.WriteString(" " + q(src, s))
			if v.SoftLineBreak() {
				b.WriteString(" soft")
			}
			if v.HardLineBreak() {
				b.WriteString(" hard")
			}
		case *gmext.WikiLink:
			fmt.Fprintf(&b, " full=%s inner=%s target=%q", q(src, v.Full), q(src, v.Inner), v.Target)
			if v.HasHeading {
				fmt.Fprintf(&b, " heading=%q@%s", v.Heading, q(src, v.HeadingSpan))
			}
			if v.HasAlias {
				fmt.Fprintf(&b, " alias=%q@%s", v.Alias, q(src, v.AliasSpan))
			}
		case *gmext.MathBlock:
			fmt.Fprintf(&b, " fenced=%v closed=%v full=%s inner=%s", v.Fenced, v.Closed, q(src, v.Full), q(src, v.Inner))
		case *gmext.MathInline:
			fmt.Fprintf(&b, " full=%s inner=%s", q(src, v.Full), q(src, v.Inner))
		case *gmext.Anchor:
			fmt.Fprintf(&b, " full=%s", q(src, v.Full))
			for _, a := range v.Attrs {
				fmt.Fprintf(&b, " %s=%q@%s", a.Name, a.Value, q(src, a.Inner))
			}
		}
		b.WriteByte('\n')
		for c := n.FirstChild(); c != nil; c = c.NextSibling() {
			walk(c, depth+1)
		}
	}
	walk(root, 0)
	return b.String()
}

func TestGolden(t *testing.T) {
	t.Parallel()
	for _, name := range corpus {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			src := load(t, name+".md")
			got := dump(src, gm.Parse(src))
			want := string(load(t, name+".want"))
			if d := cmp.Diff(want, got); d != "" {
				t.Errorf("%s AST differs (-want +got):\n%s", name, d)
			}
		})
	}
}

// checkInvariants verifies every gmext node's spans against src: they lie
// inside src, nest, and start and end with the markers the node requires.
func checkInvariants(t testing.TB, src []byte, root ast.Node) {
	t.Helper()
	inside := func(what string, s gmext.Span) bool {
		if s.Start < 0 || s.End < s.Start || s.End > len(src) {
			t.Errorf("%s span %v outside the source (len %d)", what, s, len(src))
			return false
		}
		return true
	}
	_ = ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch v := n.(type) {
		case *gmext.WikiLink:
			if !inside("wikilink", v.Full) || !inside("wikilink inner", v.Inner) {
				break
			}
			full := string(src[v.Full.Start:v.Full.End])
			if !strings.HasPrefix(full, "[[") || !strings.HasSuffix(full, "]]") || strings.ContainsAny(full, "\n") {
				t.Errorf("wikilink %q is not one-line [[...]]", full)
			}
			if v.Inner.Start != v.Full.Start+2 || v.Inner.End != v.Full.End-2 {
				t.Errorf("wikilink inner %v not inside brackets of %v", v.Inner, v.Full)
			}
			if v.Target == "" && !v.HasHeading {
				t.Errorf("wikilink %q has neither target nor heading", full)
			}
			if v.Pos() != v.Full.Start {
				t.Errorf("wikilink Pos %d != Full.Start %d", v.Pos(), v.Full.Start)
			}
		case *gmext.MathInline:
			if !inside("math", v.Full) {
				break
			}
			full := src[v.Full.Start:v.Full.End]
			if full[0] != '$' || full[len(full)-1] != '$' || v.Inner.Start != v.Full.Start+1 || v.Inner.End != v.Full.End-1 {
				t.Errorf("inline math %q malformed", full)
			}
			if i := strings.IndexAny(string(full), "\n`"); i >= 0 {
				t.Errorf("inline math %q holds a newline or backtick", full)
			}
			if !utf8.Valid(full) {
				t.Errorf("inline math %q is not valid UTF-8", full)
			}
		case *gmext.MathBlock:
			if !inside("math block", v.Full) || !inside("math block inner", v.Inner) {
				break
			}
			if v.Inner.Start < v.Full.Start || (v.Closed && v.Inner.End > v.Full.End) {
				t.Errorf("math block inner %v escapes full %v", v.Inner, v.Full)
			}
			if f := src[v.Full.Start]; f != '$' && f != '`' && f != '~' {
				t.Errorf("math block starts with %q", f)
			}
		case *gmext.Anchor:
			if !inside("anchor", v.Full) {
				break
			}
			full := strings.ToLower(string(src[v.Full.Start:v.Full.End]))
			if !strings.HasPrefix(full, "<a") || !strings.HasSuffix(full, ">") {
				t.Errorf("anchor %q is not an <a ...> tag", full)
			}
			if len(v.Attrs) == 0 {
				t.Errorf("anchor %q has no attributes", full)
			}
			for _, a := range v.Attrs {
				if inside("anchor attribute", a.Inner) && string(src[a.Inner.Start:a.Inner.End]) != a.Value {
					t.Errorf("anchor attribute value %q does not match its span", a.Value)
				}
			}
		}
		return ast.WalkContinue, nil
	})
}

func TestInvariantsAndRanges(t *testing.T) {
	t.Parallel()
	for _, name := range corpus {
		src := load(t, name+".md")
		root := gm.Parse(src)
		checkInvariants(t, src, root)
		// markdown/ranges must still compute over a tree with our nodes.
		if _, err := ranges.Compute(src, root); err != nil {
			t.Errorf("%s: ranges.Compute: %v", name, err)
		}
	}
}

func count(root ast.Node, kind ast.NodeKind) int {
	n := 0
	_ = ast.Walk(root, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering && c.Kind() == kind {
			n++
		}
		return ast.WalkContinue, nil
	})
	return n
}

func TestOptionsTurnExtensionsOff(t *testing.T) {
	t.Parallel()
	src := []byte("[[P]] $x$ <a name=\"n\"></a>\n\n$$\nm\n$$\n")
	parse := func(opts ...gm.Option) ast.Node {
		md := gm.New(opts...)
		return md.Parser().Parse(textReader(src))
	}
	all := parse()
	for _, k := range []ast.NodeKind{gmext.KindWikiLink, gmext.KindMathInline, gmext.KindAnchor, gmext.KindMathBlock} {
		if count(all, k) != 1 {
			t.Errorf("default builder: %d %s nodes, want 1", count(all, k), k)
		}
	}
	cases := []struct {
		opt  gm.Option
		kind ast.NodeKind
	}{
		{gm.WithWikilinks(false), gmext.KindWikiLink},
		{gm.WithInlineMath(false), gmext.KindMathInline},
		{gm.WithAnchors(false), gmext.KindAnchor},
		{gm.WithBlockMath(false), gmext.KindMathBlock},
	}
	for _, c := range cases {
		root := parse(c.opt)
		if got := count(root, c.kind); got != 0 {
			t.Errorf("option off: %d %s nodes remain", got, c.kind)
		}
		for _, other := range cases {
			if other.kind != c.kind && count(root, other.kind) != 1 {
				t.Errorf("turning %s off removed %s", c.kind, other.kind)
			}
		}
	}
}

func TestWikilinkFields(t *testing.T) {
	t.Parallel()
	src := []byte("[[ Page One # Sub Head | the alias ]] [[#Local]] [[P]]")
	var got []*gmext.WikiLink
	_ = ast.Walk(gm.Parse(src), func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if w, ok := n.(*gmext.WikiLink); ok && entering {
			got = append(got, w)
		}
		return ast.WalkContinue, nil
	})
	if len(got) != 3 {
		t.Fatalf("got %d wikilinks, want 3", len(got))
	}
	a, b, c := got[0], got[1], got[2]
	if a.Target != "Page One" || a.Heading != "Sub Head" || a.Alias != "the alias" || !a.HasHeading || !a.HasAlias {
		t.Errorf("first wikilink = %+v", a)
	}
	if b.Target != "" || b.Heading != "Local" || b.HasAlias {
		t.Errorf("second wikilink = %+v", b)
	}
	if c.Target != "P" || c.HasHeading || c.HasAlias {
		t.Errorf("third wikilink = %+v", c)
	}
}

func TestMathBlockSource(t *testing.T) {
	t.Parallel()
	src := []byte("$$\na\nb\n$$\n\n```math\nc\n```\n")
	var srcs []string
	_ = ast.Walk(gm.Parse(src), func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if m, ok := n.(*gmext.MathBlock); ok && entering {
			srcs = append(srcs, string(m.Source(src)))
		}
		return ast.WalkContinue, nil
	})
	if d := cmp.Diff([]string{"a\nb", "c"}, srcs); d != "" {
		t.Errorf("math sources (-want +got):\n%s", d)
	}
}

func FuzzParse(f *testing.F) {
	for _, name := range corpus {
		b, err := testdata.ReadFile("testdata/" + name + ".md")
		if err != nil {
			f.Fatal(err)
		}
		f.Add(b)
	}
	f.Add([]byte("> $$\n> x\n"))
	f.Add([]byte("[[a]]\n[[b\n]]"))
	f.Fuzz(func(t *testing.T, src []byte) {
		if strings.ContainsRune(string(src), '\r') || !utf8.Valid(src) {
			t.Skip()
		}
		root := gm.Parse(src)
		checkInvariants(t, src, root)
		if _, err := ranges.Compute(src, root); err != nil {
			t.Fatal(err)
		}
	})
}
