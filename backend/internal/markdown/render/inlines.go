package render

import (
	"bufio"
	"bytes"
	"html"
	"slices"
	"sort"
	"strings"

	"github.com/yuin/goldmark/ast"
	east "github.com/yuin/goldmark/extension/ast"
	ghtml "github.com/yuin/goldmark/renderer/html"

	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/markdown/gmext"
	"plumb.app/backend/internal/markdown/parse"
	"plumb.app/backend/internal/markdown/ranges"
	"plumb.app/backend/internal/protocol/gen"
)

// inlines converts the inline children of a block.
func (c *conv) inlines(parent ast.Node) []gen.RenderInline {
	return c.iseq(kids(parent))
}

func kids(n ast.Node) []ast.Node {
	var out []ast.Node
	for k := n.FirstChild(); k != nil; k = k.NextSibling() {
		out = append(out, k)
	}
	return out
}

// iseq converts a run of sibling inlines. Adjacent text nodes (goldmark
// splits a line at "_", "[" and the like) are merged into one text run;
// paired inline HTML tags take the siblings between them as children.
func (c *conv) iseq(ns []ast.Node) []gen.RenderInline {
	out := []gen.RenderInline{}
	for i := 0; i < len(ns); i++ {
		switch v := ns[i].(type) {
		case *ast.Text:
			j := i
			end := v.Segment.Stop
			for j+1 < len(ns) {
				cur := ns[j].(*ast.Text)
				next, ok := ns[j+1].(*ast.Text)
				if !ok || cur.SoftLineBreak() || cur.HardLineBreak() || next.Segment.Start != end {
					break
				}
				j++
				end = next.Segment.Stop
			}
			out = append(out, c.textRun(v.Segment.Start, end, v.IsRaw())...)
			if last := ns[j].(*ast.Text); last.HardLineBreak() || last.SoftLineBreak() {
				out = append(out, c.lineBreak(end, last.HardLineBreak()))
			}
			i = j
		case *ast.RawHTML:
			ins, next := c.rawHTML(ns, i)
			out = append(out, ins...)
			i = next - 1
		default:
			if in, ok := c.inline(ns[i]); ok {
				out = append(out, in)
			}
		}
	}
	return out
}

// textRun converts the text [start, end) of the normalised source, split
// around the path mentions the parser found in it.
func (c *conv) textRun(start, end int, raw bool) []gen.RenderInline {
	if c.clip > start {
		start = min(c.clip, end)
	}
	if start >= end {
		return nil
	}
	var out []gen.RenderInline
	text := func(a, b int) {
		if a >= b {
			return
		}
		t := c.src[a:b]
		if !raw {
			t = decode(t)
		}
		out = append(out, gen.RenderInline{Kind: gen.RenderInlineKindText, Range: c.rng(a, b), Data: &gen.RenderText{Text: string(t)}})
	}
	pos := start
	os, oe := c.om.Original(start), c.om.Original(end)
	for _, l := range c.mentionsIn(os, oe) {
		ms := c.normAt(l.Range.StartByte, pos, end)
		me := c.normAt(l.Range.EndByte, ms, end)
		if ms < pos || me <= ms {
			continue
		}
		text(pos, ms)
		out = append(out, gen.RenderInline{Kind: gen.RenderInlineKindMention, Range: c.rng(ms, me), Data: &gen.RenderMention{
			MentionKind: gen.MentionKindPath, Text: string(c.src[ms:me]), Resolution: c.opts.Resolve(l),
		}})
		pos = me
	}
	text(pos, end)
	return out
}

// mentionsIn returns the prose path mentions inside the original byte range
// [start, end), in order.
func (c *conv) mentionsIn(start, end int) []*doc.Link {
	var out []*doc.Link
	ls := c.prose
	i := sort.Search(len(ls), func(i int) bool { return ls[i].Range.StartByte >= start })
	for ; i < len(ls) && ls[i].Range.StartByte < end; i++ {
		if ls[i].Range.EndByte <= end {
			out = append(out, ls[i])
		}
	}
	return out
}

// normAt returns the normalised offset in [lo, hi] whose original offset is
// orig (the first one at or after it).
func (c *conv) normAt(orig, lo, hi int) int {
	return lo + sort.Search(hi-lo, func(i int) bool { return c.om.Original(lo+i) >= orig })
}

// lineBreak is the soft or hard break after the text that ends at end: the
// trailing spaces or backslash and the line ending.
func (c *conv) lineBreak(end int, hard bool) gen.RenderInline {
	stop := end
	if nl := bytes.IndexByte(c.src[end:], '\n'); nl >= 0 {
		stop = end + nl + 1
	}
	kind := gen.RenderInlineKindSoftBreak
	if hard {
		kind = gen.RenderInlineKindHardBreak
	}
	return gen.RenderInline{Kind: kind, Range: c.rng(end, stop), Data: &gen.RenderEmpty{}}
}

// inline converts one inline node other than text and raw HTML.
func (c *conv) inline(n ast.Node) (gen.RenderInline, bool) {
	e, ok := c.entry(n)
	if !ok || (c.clip > 0 && e.Full.End <= c.clip) {
		return gen.RenderInline{}, false
	}
	in := gen.RenderInline{Range: c.span(e.Full)}
	switch v := n.(type) {
	case *ast.CodeSpan:
		in.Kind, in.Data = gen.RenderInlineKindCode, c.codeSpan(v, &e)
	case *ast.Emphasis:
		in.Kind = gen.RenderInlineKindEmphasis
		if v.Level >= 2 {
			in.Kind = gen.RenderInlineKindStrong
		}
		in.Data = &gen.RenderSpan{Children: c.inlines(v)}
	case *east.Strikethrough:
		in.Kind, in.Data = gen.RenderInlineKindStrikethrough, &gen.RenderSpan{Children: c.inlines(v)}
	case *ast.Link:
		raw := string(v.Destination)
		if e.HasDest {
			raw = string(c.src[e.Dest.Start:e.Dest.End])
		}
		_, res := c.resolve(e.Full, raw, doc.LinkInline, doc.LinkReference)
		in.Kind = gen.RenderInlineKindLink
		in.Data = &gen.RenderLink{Children: c.inlines(v), RawTarget: raw, Title: string(v.Title), Resolution: res}
	case *ast.Image:
		raw := string(v.Destination)
		if e.HasDest {
			raw = string(c.src[e.Dest.Start:e.Dest.End])
		}
		external, res := c.resolve(e.Full, raw, doc.LinkImage)
		in.Kind = gen.RenderInlineKindImage
		in.Data = &gen.RenderImage{
			Alt: c.plain(v), RawSrc: raw, Title: string(v.Title), Resolution: res,
			RemoteBlocked: c.remoteBlocked(raw, external),
		}
	case *ast.AutoLink:
		label := string(v.Label(c.src))
		_, res := c.resolve(e.Full, string(v.URL(c.src)), doc.LinkAutolink, doc.LinkURLMention)
		in.Kind = gen.RenderInlineKindLink
		text := gen.RenderInline{Kind: gen.RenderInlineKindText, Range: c.span(e.Inner), Data: &gen.RenderText{Text: label}}
		in.Data = &gen.RenderLink{Children: []gen.RenderInline{text}, RawTarget: label, Resolution: res}
	case *gmext.WikiLink:
		raw := c.src[v.Inner.Start:v.Inner.End]
		if bar := bytes.IndexByte(raw, '|'); bar >= 0 {
			raw = raw[:bar]
		}
		rawTarget := strings.TrimSpace(string(raw))
		_, res := c.resolve(e.Full, v.Target, doc.LinkWikilink)
		in.Kind = gen.RenderInlineKindWikilink
		in.Data = &gen.RenderWikilink{Text: firstNonEmpty(v.Alias, v.Target, v.Heading, rawTarget), RawTarget: rawTarget, Resolution: res}
	case *east.FootnoteLink:
		ref := &gen.RenderFootnoteRef{Label: c.footLabels[v.Index]}
		c.footRefs = append(c.footRefs, ref)
		in.Kind, in.Data = gen.RenderInlineKindFootnoteRef, ref
	case *gmext.MathInline:
		in.Kind, in.Data = gen.RenderInlineKindMath, &gen.RenderMath{Tex: string(v.Inner.Slice(c.src))}
	default:
		// Task checkboxes are the list item's task state; other nodes
		// without a render kind carry no text of their own.
		return gen.RenderInline{}, false
	}
	return in, true
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if s != "" {
			return s
		}
	}
	return ""
}

// codeSpan is inline code and, when the parser recognised a path, symbol or
// command in it, the mention.
func (c *conv) codeSpan(v *ast.CodeSpan, e *ranges.Entry) *gen.RenderInlineCode {
	var b []byte
	for k := v.FirstChild(); k != nil; k = k.NextSibling() {
		if t, ok := k.(*ast.Text); ok {
			val := t.Segment.Value(c.src)
			if trimmed, cut := bytes.CutSuffix(val, []byte("\n")); cut {
				b = append(b, trimmed...)
				b = append(b, ' ') // a line ending is a space (CommonMark 6.1)
				continue
			}
			b = append(b, val...)
		}
	}
	code := &gen.RenderInlineCode{Text: string(b)}
	inner := e.Inner
	for inner.Start < inner.End && (c.src[inner.Start] == ' ' || c.src[inner.Start] == '\t') {
		inner.Start++
	}
	for inner.End > inner.Start && (c.src[inner.End-1] == ' ' || c.src[inner.End-1] == '\t') {
		inner.End--
	}
	key := [2]int{c.om.Original(inner.Start), c.om.Original(inner.End)}
	for _, l := range c.links[key] {
		var kind gen.MentionKind
		switch l.Kind {
		case doc.LinkPathMention:
			kind = gen.MentionKindPath
		case doc.LinkSymbolMention:
			kind = gen.MentionKindSymbol
		case doc.LinkCommandMention:
			kind = gen.MentionKindCommand
		default:
			continue
		}
		code.Mention = &gen.RenderCodeMention{MentionKind: kind, Resolution: c.opts.Resolve(l)}
		break
	}
	return code
}

// resolve finds the parser's record of the link at s, of one of kinds, and
// asks the caller's resolver about it; external reports a destination with a
// URL scheme. A link the parser did not list (it
// always lists every one it saw; this is a safety net) is described from what
// the tree says.
func (c *conv) resolve(s ranges.Span, dest string, kinds ...doc.LinkKind) (external bool, res gen.LinkResolution) {
	r := c.tree.Range(s)
	for _, l := range c.links[[2]int{r.StartByte, r.EndByte}] {
		if slices.Contains(kinds, l.Kind) {
			return l.IsExternal, c.opts.Resolve(l)
		}
	}
	t := parse.NormalizeTarget(c.opts.Path, dest)
	l := doc.Link{
		Kind: kinds[0], SectionOrdinal: c.tree.SectionAt(s.Start), Raw: string(c.src[s.Start:s.End]),
		Destination: dest, TargetPath: t.Path, TargetAnchor: t.Anchor, IsExternal: t.External, Range: r,
	}
	return l.IsExternal, c.opts.Resolve(&l)
}

// rawHTML converts the inline HTML tag ns[i]: the safe subset natively,
// everything else as dimmed source. It returns the inlines and the index of
// the next sibling to convert (past the closing tag of a pair).
func (c *conv) rawHTML(ns []ast.Node, i int) ([]gen.RenderInline, int) {
	e, ok := c.rm.Lookup(ns[i])
	if !ok || (c.clip > 0 && e.Full.End <= c.clip) {
		return nil, i + 1
	}
	raw := c.src[e.Full.Start:e.Full.End]
	t, isTag := parseTag(raw)
	asRaw := func() ([]gen.RenderInline, int) {
		return []gen.RenderInline{{Kind: gen.RenderInlineKindHtmlRaw, Range: c.span(e.Full), Data: &gen.RenderHtmlRaw{Source: string(raw)}}}, i + 1
	}
	if !isTag || t.closing {
		return asRaw()
	}
	switch t.name {
	case "br":
		return []gen.RenderInline{{Kind: gen.RenderInlineKindHtmlInline, Range: c.span(e.Full), Data: &gen.RenderHtmlInline{
			Tag: gen.HtmlInlineTagBr, Children: []gen.RenderInline{},
		}}}, i + 1
	case "img":
		src, has := t.attrs["src"]
		if !has || strings.TrimSpace(src) == "" {
			return asRaw()
		}
		external, res := c.resolve(e.Full, src, doc.LinkHTML)
		return []gen.RenderInline{{Kind: gen.RenderInlineKindImage, Range: c.span(e.Full), Data: &gen.RenderImage{
			Alt: t.attrs["alt"], RawSrc: src, Title: t.attrs["title"], Resolution: res,
			RemoteBlocked: c.remoteBlocked(src, external),
		}}}, i + 1
	}
	_, inlineTag := inlineTags[t.name]
	if t.self || (!inlineTag && t.name != "a") {
		return asRaw()
	}
	k := matchClose(c, ns, i, t.name)
	if k < 0 {
		return asRaw()
	}
	ce, _ := c.rm.Lookup(ns[k])
	full := c.rng(e.Full.Start, ce.Full.End)
	children := c.iseq(ns[i+1 : k])
	if inlineTag {
		return []gen.RenderInline{{Kind: gen.RenderInlineKindHtmlInline, Range: full, Data: &gen.RenderHtmlInline{
			Tag: inlineTags[t.name], Children: children,
		}}}, k + 1
	}
	href, has := t.attrs["href"]
	if !has || strings.TrimSpace(href) == "" {
		// <a name|id> without a link: an anchor target, shown as its text.
		return children, k + 1
	}
	_, res := c.resolve(e.Full, href, doc.LinkHTML)
	return []gen.RenderInline{{Kind: gen.RenderInlineKindLink, Range: full, Data: &gen.RenderLink{
		Children: children, RawTarget: href, Title: t.attrs["title"], Resolution: res,
	}}}, k + 1
}

// matchClose returns the index of the sibling that closes the tag ns[i]
// named name, counting nested tags of the same name, or -1.
func matchClose(c *conv, ns []ast.Node, i int, name string) int {
	depth := 1
	for k := i + 1; k < len(ns); k++ {
		if _, ok := ns[k].(*ast.RawHTML); !ok {
			continue
		}
		e, ok := c.rm.Lookup(ns[k])
		if !ok {
			continue
		}
		t, ok := parseTag(c.src[e.Full.Start:e.Full.End])
		if !ok || t.name != name || t.self {
			continue
		}
		if t.closing {
			if depth--; depth == 0 {
				return k
			}
		} else {
			depth++
		}
	}
	return -1
}

// plain is the text of an image's alt: its inlines without markup.
func (c *conv) plain(n ast.Node) string {
	var b []byte
	_ = ast.Walk(n, func(k ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch v := k.(type) {
		case *ast.Text:
			val := v.Segment.Value(c.src)
			if !v.IsRaw() {
				val = decode(val)
			}
			b = append(b, val...)
			if v.SoftLineBreak() || v.HardLineBreak() {
				b = append(b, ' ')
			}
		case *ast.String:
			b = append(b, v.Value...)
		}
		return ast.WalkContinue, nil
	})
	return string(b)
}

// decode resolves the backslash escapes and character references of a text
// segment, the way goldmark's HTML writer does.
func decode(v []byte) []byte {
	if bytes.IndexByte(v, '\\') < 0 && bytes.IndexByte(v, '&') < 0 {
		return v
	}
	var buf bytes.Buffer
	w := bufio.NewWriter(&buf)
	ghtml.DefaultWriter.Write(w, v)
	_ = w.Flush() // a bytes.Buffer never fails a write
	return []byte(html.UnescapeString(buf.String()))
}

// remoteBlocked reports whether an image must not be loaded: every external
// source (any URL scheme) is blocked unless the remote-images consent is set
// and the source is http, https or scheme-relative. file:, data: and other
// schemes stay blocked even with consent (APP_DESIGN section 10.3).
func (c *conv) remoteBlocked(raw string, external bool) bool {
	s := strings.ToLower(strings.TrimSpace(raw))
	schemeRelative := strings.HasPrefix(s, "//")
	if !external && !schemeRelative {
		return false
	}
	if !c.opts.RemoteImages {
		return true
	}
	return !schemeRelative && !strings.HasPrefix(s, "http://") && !strings.HasPrefix(s, "https://")
}
