package render

import (
	"bytes"
	"html"
	"regexp"
	"strings"

	"github.com/yuin/goldmark/ast"

	"plumb.app/backend/internal/markdown/ranges"
	"plumb.app/backend/internal/protocol/gen"
)

// The safe HTML subset (APP_DESIGN §10.3): <details>/<summary> blocks; <br>,
// <sup>, <sub>, <kbd> inline; <a href> as a link and <img src> as an image.
// Every other tag, comment or declaration is html_raw: dimmed source.
var (
	tagRe      = regexp.MustCompile(`(?s)^<(/?)([A-Za-z][A-Za-z0-9-]*)((?:\s[^>]*)?)>$`)
	attrRe     = regexp.MustCompile(`([A-Za-z_:][-A-Za-z0-9_:.]*)(?:\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'=<>` + "`" + `]+)))?`)
	detailsOpn = regexp.MustCompile(`(?i)<details(?:\s[^>]*)?>`)
	detailsCls = regexp.MustCompile(`(?i)</details\s*>`)
	summaryRe  = regexp.MustCompile(`(?is)<summary(?:\s[^>]*)?>(.*?)</summary\s*>`)
	anyTag     = regexp.MustCompile(`(?s)<[^>]*>`)
	openAttr   = regexp.MustCompile(`(?i)^<details\s(?:[^>]*\s)?open(?:[\s=/>]|$)`)
)

// tag is one parsed HTML tag.
type tag struct {
	name    string // lower case
	closing bool
	self    bool // ends in "/>"
	attrs   map[string]string
}

// parseTag parses a single tag; ok is false for comments, declarations,
// processing instructions and anything that is not one tag.
func parseTag(raw []byte) (tag, bool) {
	m := tagRe.FindSubmatch(bytes.TrimSpace(raw))
	if m == nil {
		return tag{}, false
	}
	t := tag{name: strings.ToLower(string(m[2])), closing: len(m[1]) > 0, attrs: map[string]string{}}
	rest := bytes.TrimSpace(m[3])
	if r, ok := bytes.CutSuffix(rest, []byte("/")); ok {
		t.self, rest = true, r
	}
	for _, a := range attrRe.FindAllSubmatch(rest, -1) {
		name := strings.ToLower(string(a[1]))
		if _, seen := t.attrs[name]; seen {
			continue
		}
		val := a[2]
		if val == nil {
			val = a[3]
		}
		if val == nil {
			val = a[4]
		}
		t.attrs[name] = html.UnescapeString(string(val))
	}
	return t, true
}

// inlineTags are the paired inline tags of the safe subset.
var inlineTags = map[string]gen.HtmlInlineTag{
	"kbd": gen.HtmlInlineTagKbd, "sup": gen.HtmlInlineTagSup, "sub": gen.HtmlInlineTagSub,
}

// details converts a <details> HTML block and the sibling blocks up to the
// matching </details> into one details block. ok is false when nodes[i] does
// not open a details element.
func (c *conv) details(nodes []ast.Node, i int, e *ranges.Entry, parentID string, depth int) ([]gen.RenderBlock, int, bool) {
	src := c.src[e.Full.Start:e.Full.End]
	open := detailsOpn.FindIndex(src)
	if len(open) == 0 || len(bytes.TrimSpace(src[:open[0]])) > 0 {
		return nil, 0, false
	}
	// Find the block that closes it, counting nested details. closer is
	// the index of the closing block (i when the opening block closes it
	// too, -1 when it is never closed: then it runs to the end of the
	// container, as browsers do); closeAt is where "</details>" starts.
	closer, closeAt, closeEnd, blockEnd := -1, -1, -1, -1
	inner := src[open[1]:]
	level := 1 + len(detailsOpn.FindAllIndex(inner, -1))
	for _, cl := range detailsCls.FindAllIndex(inner, -1) {
		if level--; level == 0 {
			closer, closeAt, closeEnd, blockEnd = i, e.Full.Start+open[1]+cl[0], e.Full.Start+open[1]+cl[1], e.Full.End
			break
		}
	}
	full := e.Full
	for j := i + 1; closer < 0 && j < len(nodes); j++ {
		je, ok := c.entry(nodes[j])
		if !ok {
			continue
		}
		full.End = je.Full.End
		if _, isHTML := nodes[j].(*ast.HTMLBlock); !isHTML {
			continue
		}
		js := c.src[je.Full.Start:je.Full.End]
		level += len(detailsOpn.FindAllIndex(js, -1))
		for _, cl := range detailsCls.FindAllIndex(js, -1) {
			if level--; level == 0 {
				closer, closeAt, closeEnd, blockEnd = j, je.Full.Start+cl[0], je.Full.Start+cl[1], je.Full.End
				break
			}
		}
	}
	if closer >= 0 {
		full.End = closeEnd // text after </details> is a sibling, not a child
	}
	stop, next := len(nodes), len(nodes) // body siblings are nodes[i+1:stop]
	if closer >= 0 {
		stop, next = closer, closer+1
	}
	b := c.mk(gen.RenderBlockKindDetails, full, parentID, depth)
	data := &gen.RenderDetails{Summary: []gen.RenderInline{}, Open: openAttr.Match(src[open[0]:open[1]]), Children: []gen.RenderBlock{}}

	// The rest of the opening block: the summary, then any body text.
	head := ranges.Span{Start: e.Full.Start + open[1], End: e.Full.End}
	if closer == i {
		head.End = closeAt
	}
	if sm := summaryRe.FindSubmatchIndex(c.src[head.Start:head.End]); sm != nil {
		data.Summary = c.htmlText(ranges.Span{Start: head.Start + sm[2], End: head.Start + sm[3]})
		head.Start += sm[1]
	}
	data.Children = append(data.Children, c.htmlBody(head, b.ID, depth+1)...)
	if stop > i+1 {
		data.Children = append(data.Children, c.seq(nodes[i+1:stop], b.ID, depth+1)...)
	}
	if closer > i {
		// Text before </details> in the closing block.
		ce, _ := c.rm.Lookup(nodes[closer])
		data.Children = append(data.Children, c.htmlBody(ranges.Span{Start: ce.Full.Start, End: closeAt}, b.ID, depth+1)...)
	}
	b.Data = data
	out := []gen.RenderBlock{b}
	if closer >= 0 {
		out = append(out, c.htmlBody(ranges.Span{Start: closeEnd, End: blockEnd}, parentID, depth)...)
	}
	return out, next, true
}

// htmlBody converts body text written inside an HTML block of a details
// element: plain text becomes a paragraph, anything with tags html_raw.
func (c *conv) htmlBody(s ranges.Span, parentID string, depth int) []gen.RenderBlock {
	for s.Start < s.End && isSpace(c.src[s.Start]) {
		s.Start++
	}
	for s.End > s.Start && isSpace(c.src[s.End-1]) {
		s.End--
	}
	if s.Len() == 0 {
		return nil
	}
	if bytes.IndexByte(c.src[s.Start:s.End], '<') >= 0 {
		b := c.mk(gen.RenderBlockKindHtmlRaw, s, parentID, depth)
		b.Data = &gen.RenderHtmlRaw{Source: string(c.src[s.Start:s.End])}
		return []gen.RenderBlock{b}
	}
	b := c.mk(gen.RenderBlockKindParagraph, s, parentID, depth)
	b.Data = &gen.RenderParagraph{Inlines: c.htmlText(s)}
	return []gen.RenderBlock{b}
}

// htmlText is the text of an HTML fragment (a summary) as one text inline:
// tags removed, character references decoded, white space collapsed.
func (c *conv) htmlText(s ranges.Span) []gen.RenderInline {
	raw := anyTag.ReplaceAll(c.src[s.Start:s.End], nil)
	t := strings.Join(strings.Fields(html.UnescapeString(string(raw))), " ")
	if t == "" {
		return []gen.RenderInline{}
	}
	return []gen.RenderInline{{Kind: gen.RenderInlineKindText, Range: c.span(s), Data: &gen.RenderText{Text: t}}}
}

func isSpace(b byte) bool { return b == ' ' || b == '\t' || b == '\n' }
