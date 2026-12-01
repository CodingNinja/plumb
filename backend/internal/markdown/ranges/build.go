package ranges

import (
	"slices"

	"github.com/yuin/goldmark/ast"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/util"
)

// builder walks the tree once. Each ranged node reserves its entry before its
// children are visited, so an enclosing entry precedes the entries inside it
// even when both cover the same bytes (the stable sort in Compute keeps that).
type builder struct {
	src     []byte
	entries []Entry
	valid   []bool
	// blockStarts holds every block's Pos, sorted; the fenced-code post-pass
	// uses it to tell a closing fence from a fence that opens the next block.
	blockStarts []int
	refs        []pendingRef
	// dropped holds ranged-kind nodes whose range fill or sane rejected.
	dropped []ast.Node
}

type pendingRef struct {
	entry int
	label string
}

func newBuilder(src []byte, root ast.Node) *builder {
	b := &builder{src: src}
	_ = ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering && n.Type() == ast.TypeBlock && n.Kind() != ast.KindDocument {
			if p := b.start(n); p >= 0 {
				b.blockStarts = append(b.blockStarts, p)
			}
		}
		return ast.WalkContinue, nil
	})
	slices.Sort(b.blockStarts)
	return b
}

// kindOf reports the Kind of n, or false for nodes with no source of their
// own (the document, goldmark's footnote list and backlinks, typographer
// strings, and node types from extensions Plumb does not enable).
func kindOf(n ast.Node) (Kind, bool) {
	switch n.(type) {
	case *ast.Heading:
		return KindHeading, true
	case *ast.Paragraph, *ast.TextBlock:
		return KindParagraph, true
	case *ast.Blockquote:
		return KindBlockquote, true
	case *ast.List:
		return KindList, true
	case *ast.ListItem:
		return KindListItem, true
	case *ast.FencedCodeBlock:
		return KindFencedCode, true
	case *ast.CodeBlock:
		return KindIndentedCode, true
	case *ast.HTMLBlock:
		return KindHTMLBlock, true
	case *ast.ThematicBreak:
		return KindThematicBreak, true
	case *ast.LinkReferenceDefinition:
		return KindLinkDefinition, true
	case *east.Table:
		return KindTable, true
	case *east.TableHeader, *east.TableRow:
		return KindTableRow, true
	case *east.TableCell:
		return KindTableCell, true
	case *east.Footnote:
		return KindFootnote, true
	case *ast.Text:
		return KindText, true
	case *ast.CodeSpan:
		return KindCodeSpan, true
	case *ast.Emphasis:
		return KindEmphasis, true
	case *east.Strikethrough:
		return KindStrikethrough, true
	case *ast.Link:
		return KindLink, true
	case *ast.Image:
		return KindImage, true
	case *ast.AutoLink:
		return KindAutoLink, true
	case *ast.RawHTML:
		return KindRawHTML, true
	case *east.TaskCheckBox:
		return KindTaskCheckBox, true
	case *east.FootnoteLink:
		return KindFootnoteRef, true
	}
	return "", false
}

// visit fills the entries of n and its descendants and returns n's Full span
// (for an unranged node, the union of its children's spans).
// visit's bounds are where n's previous sibling ends and its next sibling
// starts (by goldmark's Pos); only the tilde count of strikethrough uses them.
func (b *builder) visit(n ast.Node, lo, hi int) (Span, bool) {
	kind, ranged := kindOf(n)
	idx := -1
	if ranged {
		idx = len(b.entries)
		b.entries = append(b.entries, Entry{Node: n, Kind: kind})
		b.valid = append(b.valid, false)
	}
	var kids Span
	hasKids := false
	prevEnd := -1
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		ci := len(b.entries)
		hiC := len(b.src)
		if nx := c.NextSibling(); nx != nil && nx.Pos() >= 0 {
			hiC = nx.Pos()
		}
		s, ok := b.visit(c, max(prevEnd, 0), hiC)
		if !ok {
			continue
		}
		if _, isText := c.(*ast.Text); isText && s.Start < prevEnd {
			s = b.shiftLeftover(ci, s, prevEnd)
		}
		prevEnd = s.End
		if !hasKids {
			kids, hasKids = s, true
			continue
		}
		kids.Start = min(kids.Start, s.Start)
		kids.End = max(kids.End, s.End)
	}
	if !ranged {
		if n.Kind() == east.KindFootnoteList {
			// Goldmark moves footnote definitions to the end of the tree;
			// their spans must not stretch the document's last block.
			return Span{}, false
		}
		return kids, hasKids
	}
	k := kidSpan{span: kids, ok: hasKids, lo: lo, hi: hi}
	e := &b.entries[idx]
	ok := b.fill(e, k)
	if ok && b.sane(e) {
		b.valid[idx] = true
		if r, isRef := refLabel(n); isRef {
			b.refs = append(b.refs, pendingRef{entry: idx, label: r})
		}
		return e.Full, true
	}
	b.dropped = append(b.dropped, n)
	return Span{}, false
}

// shiftLeftover fixes the text goldmark leaves for the unused part of a
// closing delimiter run ("*a**" closes the emphasis with one "*"): goldmark
// keeps the run's first bytes as the segment, which overlap the emphasis
// that consumed them, while the bytes really left over are the last ones. The
// text entry at index i moves to start at prevEnd; both runs hold the same
// delimiter byte, so only the offsets change.
func (b *builder) shiftLeftover(i int, s Span, prevEnd int) Span {
	moved := Span{prevEnd, prevEnd + s.Len()}
	if s.Len() == 0 || moved.End > len(b.src) {
		return s
	}
	c := b.src[s.Start]
	if c != '*' && c != '_' && c != '~' {
		return s
	}
	for _, x := range b.src[moved.Start:moved.End] {
		if x != c {
			return s
		}
	}
	if b.valid[i] {
		b.entries[i].Full, b.entries[i].Inner = moved, moved
	}
	return moved
}

// kidSpan is the union of a node's children's spans, and the node's bounds.
type kidSpan struct {
	span   Span
	ok     bool
	lo, hi int
}

// sane rejects spans outside the text or an Inner outside Full: a guard so
// a construct the post-pass misreads yields no entry rather than a wrong one.
func (b *builder) sane(e *Entry) bool {
	in := func(s Span) bool { return 0 <= s.Start && s.Start <= s.End && s.End <= len(b.src) }
	if !in(e.Full) || !in(e.Inner) || !e.Full.Contains(e.Inner) {
		return false
	}
	return (!e.HasDest || in(e.Dest)) && (!e.HasInfo || in(e.Info))
}

func refLabel(n ast.Node) (string, bool) {
	var ref *ast.ReferenceLink
	switch v := n.(type) {
	case *ast.Link:
		ref = v.Reference
	case *ast.Image:
		ref = v.Reference
	}
	if ref == nil {
		return "", false
	}
	return util.ToLinkReference(ref.Value), true
}

// resolveReferences points each reference link's Dest at the destination of
// the first definition (in source order) with the same normalised label.
func (b *builder) resolveReferences() {
	defs := map[string]int{}
	for i := range b.entries {
		e := &b.entries[i]
		if !b.valid[i] || e.Kind != KindLinkDefinition {
			continue
		}
		d, ok := e.Node.(*ast.LinkReferenceDefinition)
		if !ok {
			continue
		}
		label := util.ToLinkReference(d.Label)
		if j, seen := defs[label]; !seen || e.Full.Start < b.entries[j].Full.Start {
			defs[label] = i
		}
	}
	for _, r := range b.refs {
		if j, ok := defs[r.label]; ok && b.entries[j].HasDest {
			b.entries[r.entry].Dest, b.entries[r.entry].HasDest = b.entries[j].Dest, true
		}
	}
	keep := b.entries[:0]
	for i := range b.entries {
		if b.valid[i] {
			keep = append(keep, b.entries[i])
		}
	}
	b.entries = keep
}

// fill computes e's spans from goldmark's segments and positions, and the
// raw-bytes post-pass where those are missing.
func (b *builder) fill(e *Entry, k kidSpan) bool {
	n := e.Node
	switch v := n.(type) {
	case *ast.Heading:
		return b.heading(e, v)
	case *ast.Paragraph, *ast.TextBlock:
		s, ok := b.lines(n)
		if !ok {
			s, ok = k.span, k.ok
		}
		e.Full, e.Inner = s, s
		return ok
	case *ast.Blockquote:
		p := b.start(n)
		return b.container(e, k, b.trimRight(p, b.lineEnd(p)))
	case *ast.List:
		return b.container(e, k, b.markerEnd(b.start(n)))
	case *ast.ListItem:
		return b.container(e, k, b.markerEnd(b.start(n)))
	case *ast.FencedCodeBlock:
		return b.fenced(e, v)
	case *ast.CodeBlock:
		s, ok := b.lines(n)
		if !ok {
			return false
		}
		e.Full, e.Inner = Span{min(s.Start, max(n.Pos(), 0)), s.End}, s
		return true
	case *ast.HTMLBlock:
		s, ok := b.lines(n)
		if v.HasClosure() {
			c := Span{v.ClosureLine.Start, b.trimNewline(v.ClosureLine.Start, v.ClosureLine.Stop)}
			if !ok {
				s, ok = c, true
			}
			s.End = max(s.End, c.End)
		}
		e.Full, e.Inner = s, s
		return ok
	case *ast.ThematicBreak:
		p := b.start(n)
		e.Full = Span{p, b.trimRight(p, b.lineEnd(p))}
		e.Inner = e.Full
		return p >= 0
	case *ast.LinkReferenceDefinition:
		return b.linkDefinition(e)
	case *east.Table:
		return b.table(e, k)
	case *east.TableHeader, *east.TableRow:
		p := b.skipBlank(n.Pos())
		e.Full = Span{p, b.trimRight(p, b.lineEnd(p))}
		e.Inner = e.Full
		return n.Pos() >= 0
	case *east.TableCell:
		return b.tableCell(e)
	case *east.Footnote:
		return b.footnote(e, k)
	case *ast.Text:
		e.Full = Span{v.Segment.Start, v.Segment.Stop}
		e.Inner = e.Full
		return true
	case *ast.CodeSpan:
		return b.codeSpan(e, k)
	case *ast.Emphasis:
		return b.delimited(e, k, v.Level)
	case *east.Strikethrough:
		return b.delimited(e, k, 0)
	case *ast.Link:
		return b.link(e, k, 1)
	case *ast.Image:
		return b.link(e, k, 2)
	case *ast.AutoLink:
		return b.autoLink(e, v)
	case *ast.RawHTML:
		if v.Segments == nil || v.Segments.Len() == 0 {
			return false
		}
		e.Full = Span{v.Segments.At(0).Start, v.Segments.At(v.Segments.Len() - 1).Stop}
		e.Inner = e.Full
		return true
	case *east.TaskCheckBox:
		p := n.Pos()
		e.Full = Span{p, p + 3}
		e.Inner = Span{p + 1, p + 2}
		return p >= 0
	case *east.FootnoteLink:
		p := n.Pos()
		if p >= 0 && p < len(b.src) && b.src[p] == '!' {
			// "![^x]" (and goldmark's laxer "!?^x]"): the "!" is a text node.
			p++
		}
		c := b.indexFrom(p+2, ']')
		if p < 0 || c < 0 {
			return false
		}
		e.Full, e.Inner = Span{p, c + 1}, Span{p + 2, c}
		return true
	}
	return false
}
