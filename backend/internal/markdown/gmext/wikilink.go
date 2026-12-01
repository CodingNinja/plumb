package gmext

import (
	"bytes"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

// KindWikiLink is the kind of WikiLink nodes.
var KindWikiLink = ast.NewNodeKind("WikiLink")

// WikiLink is an inline [[Target#Heading|alias]] reference. It has no
// children. Target, Heading and Alias are the trimmed texts (Heading and
// Alias are empty when absent; Target is empty for [[#Heading]], a link to a
// heading of the same document). The spans are the matching source bytes.
type WikiLink struct {
	ast.BaseInline
	Target, Heading, Alias string
	HasHeading, HasAlias   bool
	Full                   Span // "[[" through "]]"
	Inner                  Span // between the brackets
	TargetSpan             Span // trimmed; empty span at Inner.Start when no target
	HeadingSpan            Span // trimmed, without the "#"; zero when absent
	AliasSpan              Span // trimmed, without the "|"; zero when absent
}

// Kind implements ast.Node.
func (n *WikiLink) Kind() ast.NodeKind { return KindWikiLink }

// Dump implements ast.Node.
func (n *WikiLink) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, map[string]string{
		"Target": n.Target, "Heading": n.Heading, "Alias": n.Alias,
	}, nil)
}

// wikilinkTransformer replaces "[[...]]" in runs of text nodes. Goldmark
// splits the text of unmatched brackets into one node per "[" and "]", so a
// run of adjacent text nodes (contiguous in the source, on one line) is
// searched as a whole. Link and image labels, code spans and every other
// non-text node are left alone: "[[x]]" inside a link label stays text.
type wikilinkTransformer struct{}

func (wikilinkTransformer) Transform(doc *ast.Document, reader text.Reader, _ parser.Context) {
	src := reader.Source()
	var walk func(n ast.Node)
	walk = func(n ast.Node) {
		switch n.(type) {
		case *ast.Link, *ast.Image, *ast.CodeSpan, *ast.AutoLink, *ast.RawHTML,
			*ast.HTMLBlock, *ast.FencedCodeBlock, *ast.CodeBlock:
			return
		}
		for c := n.FirstChild(); c != nil; {
			t, ok := c.(*ast.Text)
			if !ok {
				walk(c)
				c = c.NextSibling()
				continue
			}
			// Gather the run starting at c.
			run := []*ast.Text{t}
			for last := t; !last.SoftLineBreak() && !last.HardLineBreak(); {
				nt, ok := last.NextSibling().(*ast.Text)
				if !ok || nt.Segment.Start != last.Segment.Stop {
					break
				}
				run = append(run, nt)
				last = nt
			}
			next := run[len(run)-1].NextSibling()
			rewriteRun(n, run, src)
			c = next
		}
	}
	walk(doc)
}

// rewriteRun replaces the text nodes of run (children of parent, in order)
// by text and WikiLink nodes when the run's bytes hold a wikilink.
func rewriteRun(parent ast.Node, run []*ast.Text, src []byte) {
	first, last := run[0], run[len(run)-1]
	a, b := first.Segment.Start, last.Segment.Stop
	if a < 0 || b > len(src) || !bytes.Contains(src[a:b], []byte("[[")) {
		return
	}
	var links []*WikiLink
	for i := a; i+1 < b; {
		if src[i] != '[' || src[i+1] != '[' || escaped(src, i) {
			i++
			continue
		}
		w, end := parseWikilink(src, i, b)
		if w == nil {
			i++
			continue
		}
		links = append(links, w)
		i = end
	}
	if len(links) == 0 {
		return
	}
	// Build the replacement: text between links, then the links.
	anchor := first.PreviousSibling()
	insert := func(n ast.Node) {
		if anchor == nil {
			parent.InsertBefore(parent, parent.FirstChild(), n)
		} else {
			parent.InsertAfter(parent, anchor, n)
		}
		anchor = n
	}
	for _, t := range run {
		parent.RemoveChild(parent, t)
	}
	pos := a
	for _, w := range links {
		if pos < w.Full.Start {
			insert(ast.NewTextSegment(text.NewSegment(pos, w.Full.Start)))
		}
		insert(w)
		pos = w.Full.End
	}
	// The tail carries the run's line-break flags, so it is kept even when
	// empty: the flags would otherwise be lost.
	soft, hard := last.SoftLineBreak(), last.HardLineBreak()
	if pos < b || soft || hard {
		t := ast.NewTextSegment(text.NewSegment(pos, b))
		t.SetSoftLineBreak(soft)
		t.SetHardLineBreak(hard)
		t.SetRaw(last.IsRaw())
		insert(t)
	}
}

// escaped reports whether the byte at i is preceded by an odd number of
// backslashes.
func escaped(src []byte, i int) bool {
	n := 0
	for j := i - 1; j >= 0 && src[j] == '\\'; j-- {
		n++
	}
	return n%2 == 1
}

// parseWikilink parses a wikilink whose "[[" is at src[i] and which must end
// before hi. It returns nil when the bytes are not a wikilink.
func parseWikilink(src []byte, i, hi int) (*WikiLink, int) {
	start := i + 2
	j := start
	for ; j < hi; j++ {
		if src[j] == '[' {
			return nil, 0
		}
		if src[j] == ']' {
			break
		}
	}
	if j+1 >= hi || src[j+1] != ']' || j == start {
		return nil, 0
	}
	w := &WikiLink{
		Full:  Span{i, j + 2},
		Inner: Span{start, j},
	}
	body := Span{start, j}
	if k := bytes.IndexByte(src[body.Start:body.End], '|'); k >= 0 {
		w.HasAlias = true
		w.AliasSpan = trim(src, Span{body.Start + k + 1, body.End})
		if w.AliasSpan.Len() == 0 {
			return nil, 0
		}
		w.Alias = string(w.AliasSpan.Slice(src))
		body.End = body.Start + k
	}
	if k := bytes.IndexByte(src[body.Start:body.End], '#'); k >= 0 {
		w.HasHeading = true
		w.HeadingSpan = trim(src, Span{body.Start + k + 1, body.End})
		if w.HeadingSpan.Len() == 0 {
			return nil, 0
		}
		w.Heading = string(w.HeadingSpan.Slice(src))
		body.End = body.Start + k
	}
	w.TargetSpan = trim(src, body)
	if w.TargetSpan.Len() == 0 {
		if !w.HasHeading {
			return nil, 0
		}
		w.TargetSpan = Span{body.Start, body.Start}
	}
	w.Target = string(w.TargetSpan.Slice(src))
	setPos(w, w.Full)
	return w, w.Full.End
}

// trim narrows s past leading and trailing blanks.
func trim(src []byte, s Span) Span {
	for s.Start < s.End && (src[s.Start] == ' ' || src[s.Start] == '\t') {
		s.Start++
	}
	for s.End > s.Start && (src[s.End-1] == ' ' || src[s.End-1] == '\t') {
		s.End--
	}
	return s
}
