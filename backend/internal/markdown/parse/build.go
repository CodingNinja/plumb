package parse

import (
	"bytes"
	"context"
	"strings"

	"github.com/yuin/goldmark/ast"
	east "github.com/yuin/goldmark/extension/ast"

	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/markdown/gmext"
	"plumb.app/backend/internal/markdown/ranges"
	"plumb.app/backend/internal/markdown/slug"
	"plumb.app/backend/internal/markdown/text"
)

// at is a record and the normalised offset it starts at; the offset decides
// its section and whether it lies before the cut.
type at[T any] struct {
	pos int
	v   T
}

// head is a top-level heading: the start of a section.
type head struct {
	level  int
	text   string
	anchor string
	setext bool
	full   ranges.Span
}

type builder struct {
	src    []byte
	rm     *ranges.Map
	norm   *text.Normalised
	budget Budget
	slugs  slug.Slugger

	heads []head
	// content lists the spans of the top-level blocks and footnote
	// definitions: what section ranges are built from.
	content []ranges.Span
	// firstHeading is the index in content of the first top-level heading,
	// or -1; content before it is the preamble.
	firstHeading int

	anchors    []at[doc.Anchor]
	codeBlocks []at[doc.CodeBlock]
	math       []at[doc.Math]
	textBlocks []at[doc.TextBlock]
	tasks      []at[bool] // checked
	links      []at[doc.Link]

	// docPath is the document's repo-relative path (the base of relative links).
	docPath string
}

func newBuilder(src []byte, rm *ranges.Map, n *text.Normalised, budget Budget, docPath string) *builder {
	return &builder{src: src, rm: rm, norm: n, budget: budget, firstHeading: -1, docPath: docPath}
}

// walk reads every top-level block in order, checking the context and the
// node budget before each. It returns the normalised offset where indexing
// stops (len(src) when the whole document is indexed) and whether it stopped
// early. truncated says the text was already cut short before parsing.
func (b *builder) walk(ctx context.Context, root ast.Node, truncated bool) (limit int, partial bool) {
	nodes := 0
	var cutAt ast.Node
	for c := root.FirstChild(); c != nil; c = c.NextSibling() {
		if ctx.Err() != nil {
			cutAt = c
			break
		}
		if nodes += countNodes(c); nodes > b.budget.MaxNodes {
			cutAt = c
			break
		}
		b.topLevel(c)
	}
	switch {
	case cutAt == nil && !truncated:
		return len(b.src), false
	case cutAt != nil && cutAt.Kind() == ast.KindHeading:
		// The cut falls exactly between sections: the one before it is complete.
		if e, ok := b.rm.Lookup(cutAt); ok {
			return e.Full.Start, true
		}
	}
	// The cut falls inside the last section begun: drop it.
	if len(b.heads) > 0 {
		return b.heads[len(b.heads)-1].full.Start, true
	}
	return 0, true
}

func (b *builder) topLevel(c ast.Node) {
	if fl, ok := c.(*east.FootnoteList); ok {
		// Goldmark moves footnote definitions to a synthetic list at the end;
		// each one still belongs where it was written.
		for f := fl.FirstChild(); f != nil; f = f.NextSibling() {
			if e, ok := b.rm.Lookup(f); ok {
				b.content = append(b.content, e.Full)
			}
		}
	} else if e, ok := b.rm.Lookup(c); ok {
		if h, ok := c.(*ast.Heading); ok {
			if b.firstHeading < 0 {
				b.firstHeading = len(b.content)
			}
			b.heads = append(b.heads, head{level: h.Level, full: e.Full, setext: bytes.IndexByte(b.slice(e.Full), '\n') >= 0})
		}
		b.content = append(b.content, e.Full)
	}
	_ = ast.Walk(c, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		return b.visit(n, n == c), nil
	})
}

func (b *builder) visit(n ast.Node, top bool) ast.WalkStatus {
	e, ok := b.rm.Lookup(n)
	b.collect(n, &e, ok)
	switch v := n.(type) {
	case *ast.CodeSpan:
		return ast.WalkSkipChildren
	case *ast.Heading:
		b.heading(v, &e, ok, top)
	case *ast.Paragraph, *ast.TextBlock:
		if ok {
			b.textBlock(n, textKind(n), e.Full)
		}
	case *east.TableCell:
		if ok {
			b.textBlock(n, doc.TextTableCell, e.Full)
		}
	case *ast.FencedCodeBlock:
		if ok {
			b.codeBlock(v, &e, true)
		}
		return ast.WalkSkipChildren
	case *ast.CodeBlock:
		if ok {
			b.codeBlock(v, &e, false)
		}
		return ast.WalkSkipChildren
	case *gmext.MathBlock:
		syntax := doc.MathDoubleDollar
		if v.Fenced {
			syntax = doc.MathFence
		}
		b.math = append(b.math, at[doc.Math]{v.Full.Start, doc.Math{
			Syntax: syntax, Display: true, TeX: string(v.Source(b.src)), Range: b.rng(ranges.Span(v.Full)),
		}})
	case *gmext.MathInline:
		b.math = append(b.math, at[doc.Math]{v.Full.Start, doc.Math{
			Syntax: doc.MathDollar, TeX: string(v.Inner.Slice(b.src)), Range: b.rng(ranges.Span(v.Full)),
		}})
	case *east.TaskCheckBox:
		if ok {
			b.tasks = append(b.tasks, at[bool]{e.Full.Start, v.IsChecked})
		}
	case *gmext.Anchor:
		for _, a := range v.Attrs {
			src := doc.AnchorHTMLID
			if a.Name == "name" {
				src = doc.AnchorHTMLName
			}
			b.anchors = append(b.anchors, at[doc.Anchor]{a.Full.Start, doc.Anchor{
				Slug: a.Value, Source: src, Range: b.rng(ranges.Span(a.Full)),
			}})
		}
	}
	return ast.WalkContinue
}

func (b *builder) rng(s ranges.Span) doc.SourceRange { return b.norm.Map.Range(s.Start, s.End) }

// textKind names the block a paragraph sits in: its nearest container.
func textKind(n ast.Node) doc.TextBlockKind {
	for p := n.Parent(); p != nil; p = p.Parent() {
		switch p.(type) {
		case *ast.ListItem:
			return doc.TextListItem
		case *ast.Blockquote:
			return doc.TextBlockQuote
		}
	}
	return doc.TextParagraph
}

func (b *builder) textBlock(n ast.Node, kind doc.TextBlockKind, full ranges.Span) {
	p := b.plainText(n, prose)
	if len(bytes.TrimSpace(p.text)) == 0 {
		return
	}
	b.textBlocks = append(b.textBlocks, at[doc.TextBlock]{full.Start, doc.TextBlock{
		Kind: kind, Text: string(p.text), Spans: p.spans, Range: b.rng(full),
	}})
}

// heading records a heading's anchor and text block and, for a top-level
// heading, the section text. Explicit {#id}s are read by goldmark's heading
// attribute parser (markdown/gm), which also removes them from the text.
func (b *builder) heading(h *ast.Heading, e *ranges.Entry, ok, top bool) {
	if !ok {
		return
	}
	var anchor doc.Anchor
	if id, has := h.AttributeString("id"); has {
		if v, isBytes := id.([]byte); isBytes && len(v) > 0 {
			anchor = doc.Anchor{Slug: string(v), Source: doc.AnchorCustomID}
			b.slugs.Reserve(anchor.Slug)
		}
	}
	if anchor.Slug == "" {
		anchor = doc.Anchor{Slug: b.slugs.Slug(string(b.plainText(h, slugText).text)), Source: doc.AnchorHeading}
	}
	if anchor.Slug != "" {
		anchor.Range = b.rng(e.Full)
		b.anchors = append(b.anchors, at[doc.Anchor]{e.Full.Start, anchor})
	}
	p := b.plainText(h, prose)
	if top {
		last := &b.heads[len(b.heads)-1]
		last.text, last.anchor = strings.TrimSpace(string(p.text)), anchor.Slug
	}
	if len(bytes.TrimSpace(p.text)) > 0 {
		b.textBlocks = append(b.textBlocks, at[doc.TextBlock]{e.Full.Start, doc.TextBlock{
			Kind: doc.TextHeading, Text: string(p.text), Spans: p.spans, Range: b.rng(e.Full),
		}})
	}
}

func (b *builder) codeBlock(n ast.Node, e *ranges.Entry, fenced bool) {
	var content []byte
	lines := n.Lines()
	for i := range lines.Len() {
		seg := lines.At(i)
		content = append(content, seg.Value(b.src)...)
	}
	content = bytes.TrimSuffix(content, []byte("\n"))
	cb := doc.CodeBlock{
		Fenced: fenced, Text: string(content), Range: b.rng(e.Full), ContentRange: b.rng(e.Inner),
	}
	if e.HasInfo {
		cb.Info = string(b.slice(e.Info))
		if f := strings.Fields(cb.Info); len(f) > 0 {
			cb.Language = strings.ToLower(f[0])
		}
		cb.IsMermaid = cb.Language == "mermaid"
	}
	b.codeBlocks = append(b.codeBlocks, at[doc.CodeBlock]{e.Full.Start, cb})
}

func (b *builder) slice(s ranges.Span) []byte { return b.src[s.Start:s.End] }
