package render

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strconv"
	"strings"

	"github.com/yuin/goldmark/ast"
	east "github.com/yuin/goldmark/extension/ast"

	"plumb.app/backend/internal/markdown/gmext"
	"plumb.app/backend/internal/markdown/ranges"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/source/contract"
	"plumb.app/backend/internal/source/highlight"
)

// children converts the block children of parent.
func (c *conv) children(parent ast.Node, parentID string, depth int) []gen.RenderBlock {
	var nodes []ast.Node
	for n := parent.FirstChild(); n != nil; n = n.NextSibling() {
		nodes = append(nodes, n)
	}
	return c.seq(nodes, parentID, depth)
}

// seq converts a run of sibling blocks.
func (c *conv) seq(nodes []ast.Node, parentID string, depth int) []gen.RenderBlock {
	out := []gen.RenderBlock{}
	for i := 0; i < len(nodes); {
		bs, next := c.blockAt(nodes, i, parentID, depth)
		out = append(out, bs...)
		i = next
	}
	return out
}

// blockAt converts nodes[i] and returns the blocks it gives (none for a node
// without source, such as a link reference definition) and the index of the
// next sibling to convert: a <details> block consumes the siblings up to its
// closing tag.
func (c *conv) blockAt(nodes []ast.Node, i int, parentID string, depth int) ([]gen.RenderBlock, int) {
	n := nodes[i]
	e, ok := c.entry(n)
	if !ok {
		return nil, i + 1
	}
	if _, isHTML := n.(*ast.HTMLBlock); isHTML {
		if bs, next, isDetails := c.details(nodes, i, &e, parentID, depth); isDetails {
			return bs, next
		}
		b := c.mk(gen.RenderBlockKindHtmlRaw, e.Full, parentID, depth)
		b.Data = &gen.RenderHtmlRaw{Source: string(c.src[e.Full.Start:e.Full.End])}
		return []gen.RenderBlock{b}, i + 1
	}
	if _, isDef := n.(*ast.LinkReferenceDefinition); isDef {
		return nil, i + 1 // a link reference definition is not shown
	}
	return []gen.RenderBlock{c.block(n, &e, parentID, depth)}, i + 1
}

// block converts one block node.
func (c *conv) block(n ast.Node, e *ranges.Entry, parentID string, depth int) gen.RenderBlock {
	switch v := n.(type) {
	case *ast.Heading:
		return c.heading(v, e, parentID, depth)
	case *ast.Paragraph, *ast.TextBlock:
		b := c.mk(gen.RenderBlockKindParagraph, e.Full, parentID, depth)
		b.Data = &gen.RenderParagraph{Inlines: c.inlines(n)}
		return b
	case *ast.Blockquote:
		if b, ok := c.callout(v, e, parentID, depth); ok {
			return b
		}
		b := c.mk(gen.RenderBlockKindBlockquote, e.Full, parentID, depth)
		b.Data = &gen.RenderBlockquote{Children: c.children(v, b.ID, depth+1)}
		return b
	case *ast.List:
		return c.list(v, e, parentID, depth)
	case *ast.FencedCodeBlock:
		return c.code(v, e, parentID, depth)
	case *ast.CodeBlock:
		return c.code(v, e, parentID, depth)
	case *gmext.MathBlock:
		b := c.mk(gen.RenderBlockKindMath, e.Full, parentID, depth)
		b.Data = &gen.RenderMath{Tex: string(v.Source(c.src))}
		return b
	case *east.Table:
		return c.table(v, e, parentID, depth)
	case *ast.ThematicBreak:
		b := c.mk(gen.RenderBlockKindThematicBreak, e.Full, parentID, depth)
		b.Data = &gen.RenderEmpty{}
		return b
	case *east.Footnote:
		b := c.mk(gen.RenderBlockKindFootnoteDefinition, e.Full, parentID, depth)
		label := string(v.Ref)
		c.footIDs[label] = b.ID
		b.Data = &gen.RenderFootnoteDefinition{Label: label, Children: c.children(v, b.ID, depth+1)}
		return b
	}
	// A construct this converter does not know is shown as its source,
	// dimmed, like disallowed HTML: never dropped, never interpreted.
	b := c.mk(gen.RenderBlockKindHtmlRaw, e.Full, parentID, depth)
	b.Data = &gen.RenderHtmlRaw{Source: string(c.src[e.Full.Start:e.Full.End])}
	return b
}

func (c *conv) heading(h *ast.Heading, e *ranges.Entry, parentID string, depth int) gen.RenderBlock {
	b := c.mk(gen.RenderBlockKindHeading, e.Full, parentID, depth)
	anchor := b.ID // a heading without text has no slug (decisions/m3a-23-render-tree.md)
	if a, ok := c.headingAnchors[int(b.Range.StartOffset)]; ok && a.Slug != "" {
		anchor = a.Slug
	}
	c.headIDs[int(b.Range.StartOffset)] = b.ID
	b.Data = &gen.RenderHeading{Level: int64(h.Level), Inlines: c.inlines(h), Anchor: anchor}
	return b
}

func (c *conv) list(l *ast.List, e *ranges.Entry, parentID string, depth int) gen.RenderBlock {
	b := c.mk(gen.RenderBlockKindList, e.Full, parentID, depth)
	data := &gen.RenderList{Ordered: l.IsOrdered(), Start: 1, Tight: l.IsTight, Items: []gen.RenderListItem{}}
	if data.Ordered {
		data.Start = int64(l.Start)
	}
	i := 0
	for it := l.FirstChild(); it != nil; it = it.NextSibling() {
		ie, ok := c.rm.Lookup(it)
		if !ok {
			continue
		}
		item := gen.RenderListItem{
			Task:     taskOf(it),
			Range:    c.span(ie.Full),
			Children: c.children(it, b.ID+"/"+strconv.Itoa(i), depth+1),
		}
		data.Items = append(data.Items, item)
		i++
	}
	b.Data = data
	return b
}

// taskOf reads the [ ] or [x] that starts a list item's first paragraph.
func taskOf(item ast.Node) gen.ListItemTask {
	if p := item.FirstChild(); p != nil {
		if cb, ok := p.FirstChild().(*east.TaskCheckBox); ok {
			if cb.IsChecked {
				return gen.ListItemTaskDone
			}
			return gen.ListItemTaskOpen
		}
	}
	return gen.ListItemTaskNone
}

// code converts a fenced or indented code block; a mermaid fence becomes a
// mermaid block.
func (c *conv) code(n ast.Node, e *ranges.Entry, parentID string, depth int) gen.RenderBlock {
	var body []byte
	lines := n.Lines()
	for i := range lines.Len() {
		seg := lines.At(i)
		body = append(body, seg.Value(c.src)...)
	}
	if len(body) > 0 && body[len(body)-1] != '\n' {
		body = append(body, '\n')
	}
	info := ""
	if e.HasInfo {
		info = string(c.src[e.Info.Start:e.Info.End])
	}
	word := ""
	if f := strings.Fields(info); len(f) > 0 {
		word = strings.ToLower(f[0])
	}
	txt := string(body)
	if word == "mermaid" {
		b := c.mk(gen.RenderBlockKindMermaid, e.Full, parentID, depth)
		sum := sha256.Sum256(body)
		b.Data = &gen.RenderMermaid{Source: txt, DiagramKey: hex.EncodeToString(sum[:])}
		return b
	}
	b := c.mk(gen.RenderBlockKindCode, e.Full, parentID, depth)
	lang := highlight.LanguageOfInfo(info)
	b.Data = &gen.RenderCode{Language: string(lang), Info: info, Text: txt, Highlights: c.highlights(lang, body)}
	return b
}

// highlights returns the code's token spans, plain runs left out, or nil
// (render plain) when there is no highlighter, the language is unknown or
// highlighting fails.
func (c *conv) highlights(lang contract.Language, code []byte) []gen.CodeHighlight {
	if c.opts.Highlighter == nil || lang == "" {
		return nil
	}
	toks, err := c.opts.Highlighter.Highlight(c.ctx, lang, code)
	if err != nil {
		return nil
	}
	out := []gen.CodeHighlight{}
	for _, t := range toks {
		tok := gen.SyntaxToken(t.Kind)
		if tok == gen.SyntaxTokenPlain || !tok.Known() || t.EndByte <= t.StartByte {
			continue
		}
		out = append(out, gen.CodeHighlight{Start: int64(t.StartByte), End: int64(t.EndByte), Token: tok})
	}
	return out
}

func (c *conv) table(t *east.Table, e *ranges.Entry, parentID string, depth int) gen.RenderBlock {
	b := c.mk(gen.RenderBlockKindTable, e.Full, parentID, depth)
	data := &gen.RenderTable{Alignments: []gen.TableAlignment{}, Header: []gen.RenderTableCell{}, Rows: []gen.RenderTableRow{}}
	for _, a := range t.Alignments {
		data.Alignments = append(data.Alignments, alignment(a))
	}
	for r := t.FirstChild(); r != nil; r = r.NextSibling() {
		var cells []gen.RenderTableCell
		for cell := r.FirstChild(); cell != nil; cell = cell.NextSibling() {
			ins := c.inlines(cell)
			cells = append(cells, gen.RenderTableCell{Inlines: ins, Numeric: numericCell(ins)})
		}
		if cells == nil {
			cells = []gen.RenderTableCell{}
		}
		if _, isHeader := r.(*east.TableHeader); isHeader {
			data.Header = cells
		} else {
			data.Rows = append(data.Rows, gen.RenderTableRow{Cells: cells})
		}
	}
	b.Data = data
	return b
}

func alignment(a east.Alignment) gen.TableAlignment {
	switch a {
	case east.AlignNone:
		return gen.TableAlignmentNone
	case east.AlignLeft:
		return gen.TableAlignmentLeft
	case east.AlignCenter:
		return gen.TableAlignmentCenter
	case east.AlignRight:
		return gen.TableAlignmentRight
	}
	return gen.TableAlignmentNone
}

// numeric matches a number as tables write it: a sign, an optional currency
// symbol, digits with optional thousands separators, a decimal part, and an
// optional percent or unit-free suffix (decisions/m3a-23-render-tree.md).
var numeric = regexp.MustCompile(`^[-+−]?[$€£¥]?(?:\d{1,3}(?:,\d{3})+|\d+)?(?:\.\d+)?%?$`)

// numericCell reports whether a cell is one text run that is a number.
func numericCell(ins []gen.RenderInline) bool {
	if len(ins) != 1 || ins[0].Kind != gen.RenderInlineKindText {
		return false
	}
	t := strings.TrimSpace(ins[0].Data.(*gen.RenderText).Text)
	return t != "" && strings.ContainsAny(t, "0123456789") && numeric.MatchString(t)
}

// calloutMarker matches the first line of a callout: GitHub's [!NOTE] or
// Obsidian's [!type]+/- Title.
var calloutMarker = regexp.MustCompile(`^\[!([A-Za-z][A-Za-z0-9_-]*)\]([+-]?)[ \t]*`)

// githubCallouts are the five GitHub alert types; calloutAliases maps the
// common Obsidian types onto them.
var (
	githubCallouts = map[string]gen.CalloutKind{
		"note": gen.CalloutKindNote, "tip": gen.CalloutKindTip, "important": gen.CalloutKindImportant,
		"warning": gen.CalloutKindWarning, "caution": gen.CalloutKindCaution,
	}
	calloutAliases = map[string]gen.CalloutKind{
		"info": gen.CalloutKindNote, "hint": gen.CalloutKindTip, "attention": gen.CalloutKindWarning,
		"danger": gen.CalloutKindCaution, "error": gen.CalloutKindCaution,
	}
)

// callout classifies a block quote whose first paragraph starts with a
// [!TYPE] marker. The marker line's rest is the title; the paragraph's other
// lines and the quote's other blocks are the body.
func (c *conv) callout(q *ast.Blockquote, e *ranges.Entry, parentID string, depth int) (gen.RenderBlock, bool) {
	first, ok := q.FirstChild().(*ast.Paragraph)
	if !ok {
		return gen.RenderBlock{}, false
	}
	pe, ok := c.rm.Lookup(first)
	if !ok {
		return gen.RenderBlock{}, false
	}
	lineEnd := pe.Full.End
	if nl := bytes.IndexByte(c.src[pe.Full.Start:pe.Full.End], '\n'); nl >= 0 {
		lineEnd = pe.Full.Start + nl
	}
	m := calloutMarker.FindSubmatchIndex(c.src[pe.Full.Start:lineEnd])
	if m == nil {
		return gen.RenderBlock{}, false
	}
	raw := string(c.src[pe.Full.Start+m[2] : pe.Full.Start+m[3]])
	fold := m[5] > m[4]
	b := c.mk(gen.RenderBlockKindCallout, e.Full, parentID, depth)

	c.clip = pe.Full.Start + m[1]
	ins := c.inlines(first)
	c.clip = 0
	title, bodyIns := []gen.RenderInline{}, []gen.RenderInline{}
	for i, in := range ins {
		if in.Kind == gen.RenderInlineKindSoftBreak || in.Kind == gen.RenderInlineKindHardBreak {
			bodyIns = ins[i+1:]
			break
		}
		title = append(title, in)
	}
	body := []gen.RenderBlock{}
	if len(bodyIns) > 0 {
		start := lineEnd + 1
		for start < pe.Full.End && strings.IndexByte(" \t>", c.src[start]) >= 0 {
			start++
		}
		pb := c.mk(gen.RenderBlockKindParagraph, ranges.Span{Start: start, End: pe.Full.End}, b.ID, depth+1)
		pb.Data = &gen.RenderParagraph{Inlines: bodyIns}
		body = append(body, pb)
	}
	var rest []ast.Node
	for n := first.NextSibling(); n != nil; n = n.NextSibling() {
		rest = append(rest, n)
	}
	body = append(body, c.seq(rest, b.ID, depth+1)...)

	lower := strings.ToLower(raw)
	kind, isGitHub := githubCallouts[lower]
	if !isGitHub {
		if k, alias := calloutAliases[lower]; alias {
			kind = k
		} else {
			kind = gen.CalloutKindOther
		}
	}
	source := gen.CalloutSourceObsidian
	if isGitHub && !fold && len(title) == 0 {
		source = gen.CalloutSourceGithub
	}
	b.Data = &gen.RenderCallout{CalloutKind: kind, Source: source, RawType: raw, Title: title, Children: body}
	return b, true
}
