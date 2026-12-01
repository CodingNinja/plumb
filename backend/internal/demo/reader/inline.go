package reader

import (
	"bytes"
	"regexp"
	"sort"
	"strings"

	"github.com/yuin/goldmark/ast"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/util"

	"plumb.app/backend/internal/protocol/gen"
)

func decodeText(raw []byte) string {
	return string(util.ResolveEntityNames(util.ResolveNumericReferences(util.UnescapePunctuations(bytes.Clone(raw)))))
}

func (c *conv) in(kind gen.RenderInlineKind, start, end int, data gen.RenderInlineData) gen.RenderInline {
	c.cur = max(c.cur, end)
	return gen.RenderInline{Kind: kind, Range: c.li.rng(start, end), Data: data}
}

// inlines converts the inline children of parent.
func (c *conv) inlines(parent ast.Node) []gen.RenderInline {
	out := []gen.RenderInline{}
	var run []*ast.Text
	flush := func() {
		if len(run) > 0 {
			out = append(out, c.textRun(run)...)
			run = nil
		}
	}
	for ch := parent.FirstChild(); ch != nil; ch = ch.NextSibling() {
		if n, ok := ch.(*ast.Text); ok {
			if len(run) > 0 && run[len(run)-1].Segment.Stop != n.Segment.Start {
				flush()
			}
			run = append(run, n)
			if n.SoftLineBreak() || n.HardLineBreak() {
				flush()
				out = append(out, c.lineBreak(n))
			}
			continue
		}
		flush()
		out = append(out, c.inline(ch)...)
	}
	flush()
	return pairHTML(out)
}

func (c *conv) lineBreak(n *ast.Text) gen.RenderInline {
	start := n.Segment.Stop
	end := start
	if i := bytes.IndexByte(c.src[start:], '\n'); i >= 0 {
		end = start + i + 1
	}
	if n.HardLineBreak() {
		return c.in(gen.RenderInlineKindHardBreak, start, end, &gen.RenderEmpty{})
	}
	return c.in(gen.RenderInlineKindSoftBreak, start, end, &gen.RenderEmpty{})
}

var (
	wikilinkRe = regexp.MustCompile(`\[\[([^\[\]|#\n]+)(?:#([^\[\]|\n]+))?(?:\|([^\[\]\n]+))?\]\]`)
	mathRe     = regexp.MustCompile(`\$([^\s$](?:[^$\n]*[^\s$])?)\$`)
	pathTokRe  = regexp.MustCompile(`[\w.@+-]+(?:/[\w.@+-]+)+\.[A-Za-z0-9]{1,6}`)
)

type span struct {
	start, end int
	kind       int // 0 wikilink, 1 math, 2 path
	groups     []string
}

func isWordByte(b byte) bool {
	return b == '_' || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= 0x80
}

// textRun converts a run of contiguous Text nodes. Wikilinks, inline math and bare path mentions are found here,
// on the joined text, because goldmark splits text at every bracket.
func (c *conv) textRun(run []*ast.Text) []gen.RenderInline {
	base := run[0].Segment.Start
	end := run[len(run)-1].Segment.Stop
	raw := c.src[base:end]
	var spans []span
	for _, m := range wikilinkRe.FindAllSubmatchIndex(raw, -1) {
		g := func(i int) string {
			if m[2*i] < 0 {
				return ""
			}
			return string(raw[m[2*i]:m[2*i+1]])
		}
		spans = append(spans, span{start: m[0], end: m[1], kind: 0, groups: []string{g(1), g(2), g(3)}})
	}
	for _, m := range mathRe.FindAllSubmatchIndex(raw, -1) {
		if m[0] > 0 && isWordByte(raw[m[0]-1]) {
			continue
		}
		if m[1] < len(raw) && raw[m[1]] >= '0' && raw[m[1]] <= '9' {
			continue
		}
		spans = append(spans, span{start: m[0], end: m[1], kind: 1, groups: []string{string(raw[m[2]:m[3]])}})
	}
	for _, m := range pathTokRe.FindAllIndex(raw, -1) {
		if m[0] > 0 && (isWordByte(raw[m[0]-1]) || raw[m[0]-1] == '/') {
			continue
		}
		if m[1] < len(raw) && (isWordByte(raw[m[1]]) || raw[m[1]] == '/') {
			continue
		}
		tok := string(raw[m[0]:m[1]])
		if c.env.Resolver.Has(tok) {
			spans = append(spans, span{start: m[0], end: m[1], kind: 2, groups: []string{tok}})
		}
	}
	sort.SliceStable(spans, func(i, j int) bool { return spans[i].start < spans[j].start })
	out := []gen.RenderInline{}
	pos := 0
	text := func(from, to int) {
		if to > from {
			out = append(out, c.in(gen.RenderInlineKindText, base+from, base+to, &gen.RenderText{Text: decodeText(raw[from:to])}))
		}
	}
	for _, s := range spans {
		if s.start < pos {
			continue
		}
		text(pos, s.start)
		switch s.kind {
		case 0:
			page, heading, alias := s.groups[0], s.groups[1], s.groups[2]
			label := page
			if alias != "" {
				label = alias
			}
			target := page
			if heading != "" {
				target += "#" + heading
			}
			out = append(out, c.in(gen.RenderInlineKindWikilink, base+s.start, base+s.end, &gen.RenderWikilink{
				Text: label, RawTarget: target, Resolution: c.env.Resolver.Wikilink(c.env.DocUID, page, heading),
			}))
		case 1:
			out = append(out, c.in(gen.RenderInlineKindMath, base+s.start, base+s.end, &gen.RenderMath{Tex: s.groups[0]}))
		default:
			out = append(out, c.in(gen.RenderInlineKindMention, base+s.start, base+s.end, &gen.RenderMention{
				MentionKind: gen.MentionKindPath, Text: s.groups[0], Resolution: c.env.Resolver.Mention(c.env.DocUID, gen.MentionKindPath, s.groups[0]),
			}))
		}
		pos = s.end
	}
	text(pos, len(raw))
	return out
}

func (c *conv) inline(n ast.Node) []gen.RenderInline {
	switch v := n.(type) {
	case *ast.Emphasis:
		kids := c.inlines(v)
		kind, w := gen.RenderInlineKindEmphasis, v.Level
		if v.Level >= 2 {
			kind = gen.RenderInlineKindStrong
		}
		s, e := c.cur, c.cur
		if len(kids) > 0 {
			s, e = int(kids[0].Range.StartOffset)-w, int(kids[len(kids)-1].Range.EndOffset)+w
		}
		return []gen.RenderInline{c.in(kind, s, e, &gen.RenderSpan{Children: kids})}
	case *east.Strikethrough:
		kids := c.inlines(v)
		s, e := c.cur, c.cur
		if len(kids) > 0 {
			s, e = int(kids[0].Range.StartOffset), int(kids[len(kids)-1].Range.EndOffset)
			for s > 0 && c.src[s-1] == '~' {
				s--
			}
			for e < len(c.src) && c.src[e] == '~' {
				e++
			}
		}
		return []gen.RenderInline{c.in(gen.RenderInlineKindStrikethrough, s, e, &gen.RenderSpan{Children: kids})}
	case *ast.CodeSpan:
		return []gen.RenderInline{c.codeSpan(v)}
	case *ast.Link:
		return []gen.RenderInline{c.link(v)}
	case *ast.Image:
		return []gen.RenderInline{c.image(v)}
	case *ast.AutoLink:
		return []gen.RenderInline{c.autolink(v)}
	case *ast.RawHTML:
		segs := v.Segments
		s, e := segs.At(0).Start, segs.At(segs.Len()-1).Stop
		return []gen.RenderInline{c.in(gen.RenderInlineKindHtmlRaw, s, e, &gen.RenderHtmlRaw{Source: string(c.src[s:e])})}
	case *east.FootnoteLink:
		label := c.foot[v.Index]
		tok := []byte("[^" + label + "]")
		s := c.cur
		if i := bytes.Index(c.src[c.cur:], tok); i >= 0 {
			s = c.cur + i
		}
		r := &gen.RenderFootnoteRef{Label: label}
		c.footRefs = append(c.footRefs, r)
		return []gen.RenderInline{c.in(gen.RenderInlineKindFootnoteRef, s, s+len(tok), r)}
	case *ast.String:
		return []gen.RenderInline{c.in(gen.RenderInlineKindText, c.cur, c.cur, &gen.RenderText{Text: string(v.Value)})}
	}
	return nil
}

func (c *conv) codeSpan(v *ast.CodeSpan) gen.RenderInline {
	var s, e int
	if first := v.FirstChild(); first != nil {
		fs := first.(*ast.Text).Segment.Start
		ls := v.LastChild().(*ast.Text).Segment.Stop
		a := fs
		if a > 0 && c.src[a-1] == ' ' {
			a--
		}
		ticks := 0
		for a-ticks > 0 && c.src[a-ticks-1] == '`' {
			ticks++
		}
		s = a - ticks
		b := ls
		if b < len(c.src) && c.src[b] == ' ' {
			b++
		}
		e = min(b+ticks, len(c.src))
	} else {
		i := bytes.IndexByte(c.src[c.cur:], '`')
		s = c.cur
		if i >= 0 {
			s = c.cur + i
		}
		e = min(s+2, len(c.src))
	}
	ticks := 0
	for s+ticks < e && c.src[s+ticks] == '`' {
		ticks++
	}
	inner := ""
	if e-ticks >= s+ticks {
		inner = strings.ReplaceAll(string(c.src[s+ticks:e-ticks]), "\n", " ")
	}
	if len(inner) > 2 && inner[0] == ' ' && inner[len(inner)-1] == ' ' && strings.TrimSpace(inner) != "" {
		inner = inner[1 : len(inner)-1]
	}
	data := &gen.RenderInlineCode{Text: inner}
	if kind, ok := c.env.Resolver.ClassifyCode(inner); ok {
		data.Mention = &gen.RenderCodeMention{MentionKind: kind, Resolution: c.env.Resolver.Mention(c.env.DocUID, kind, inner)}
	}
	return c.in(gen.RenderInlineKindCode, s, e, data)
}

// bracketed finds the extent of [text](target) or ![alt](target) around the converted children kids.
func (c *conv) bracketed(kids []gen.RenderInline, image bool, dest string) (start, end int, raw string) {
	var open, closeAt int
	if len(kids) > 0 {
		ks, ke := int(kids[0].Range.StartOffset), int(kids[len(kids)-1].Range.EndOffset)
		open = bytes.LastIndexByte(c.src[:ks], '[')
		if i := bytes.IndexByte(c.src[ke:], ']'); i >= 0 {
			closeAt = ke + i
		} else {
			closeAt = ke
		}
	} else {
		pat := "["
		if image {
			pat = "!["
		}
		i := bytes.Index(c.src[c.cur:], []byte(pat))
		if i < 0 {
			return c.cur, c.cur, dest
		}
		open = c.cur + i + len(pat) - 1
		if j := bytes.IndexByte(c.src[open:], ']'); j >= 0 {
			closeAt = open + j
		} else {
			closeAt = open
		}
	}
	if open < 0 {
		open = 0
	}
	start = open
	if image && start > 0 && c.src[start-1] == '!' {
		start--
	}
	p := closeAt + 1
	switch {
	case p < len(c.src) && c.src[p] == '(':
		depth, quote := 0, byte(0)
		q := p
		for ; q < len(c.src); q++ {
			ch := c.src[q]
			if ch == '\\' {
				q++
				continue
			}
			if quote != 0 {
				if ch == quote {
					quote = 0
				}
				continue
			}
			if ch == '"' || ch == '\'' {
				quote = ch
				continue
			}
			if ch == '(' {
				depth++
			} else if ch == ')' {
				if depth--; depth == 0 {
					break
				}
			}
		}
		end = min(q+1, len(c.src))
		inner := strings.TrimSpace(string(c.src[p+1 : max(end-1, p+1)]))
		switch {
		case strings.HasPrefix(inner, "<"):
			if gt := strings.IndexByte(inner, '>'); gt > 0 {
				inner = inner[1:gt]
			}
		default:
			if f := strings.Fields(inner); len(f) > 0 {
				inner = f[0]
			}
		}
		raw = inner
	case p < len(c.src) && c.src[p] == '[':
		if j := bytes.IndexByte(c.src[p:], ']'); j >= 0 {
			end = p + j + 1
		} else {
			end = p
		}
		raw = dest
	default:
		end, raw = closeAt+1, dest
	}
	return start, end, raw
}

func (c *conv) link(v *ast.Link) gen.RenderInline {
	kids := c.inlines(v)
	s, e, raw := c.bracketed(kids, false, string(v.Destination))
	return c.in(gen.RenderInlineKindLink, s, e, &gen.RenderLink{
		Children: kids, RawTarget: raw, Title: string(v.Title),
		Resolution: c.env.Resolver.Link(c.env.DocUID, c.env.DocPath, raw, c.own),
	})
}

func (c *conv) image(v *ast.Image) gen.RenderInline {
	kids := c.inlines(v)
	s, e, raw := c.bracketed(kids, true, string(v.Destination))
	res := c.env.Resolver.Link(c.env.DocUID, c.env.DocPath, raw, c.own)
	remote := res.Status == gen.LinkStatusExternalUnchecked
	return c.in(gen.RenderInlineKindImage, s, e, &gen.RenderImage{
		Alt: strings.TrimSpace(c.plain(v)), RawSrc: raw, Title: string(v.Title), Resolution: res, RemoteBlocked: remote,
	})
}

func (c *conv) autolink(v *ast.AutoLink) gen.RenderInline {
	label := string(v.Label(c.body))
	tok := []byte("<" + label + ">")
	s := c.cur
	if i := bytes.Index(c.src[c.cur:], tok); i >= 0 {
		s = c.cur + i
	}
	e := min(s+len(tok), len(c.src))
	url := string(v.URL(c.body))
	kids := []gen.RenderInline{c.in(gen.RenderInlineKindText, min(s+1, e), max(e-1, s), &gen.RenderText{Text: label})}
	return c.in(gen.RenderInlineKindLink, s, e, &gen.RenderLink{
		Children: kids, RawTarget: url, Resolution: c.env.Resolver.Link(c.env.DocUID, c.env.DocPath, url, c.own),
	})
}

var (
	htmlOpenRe  = regexp.MustCompile(`(?i)^<(kbd|sup|sub)\s*>$`)
	htmlCloseRe = regexp.MustCompile(`(?i)^</(kbd|sup|sub)\s*>$`)
	htmlBrRe    = regexp.MustCompile(`(?i)^<br\s*/?>$`)
)

// pairHTML turns the raw inline tags kbd, sup, sub and br into html_inline; any other raw tag stays html_raw.
func pairHTML(items []gen.RenderInline) []gen.RenderInline {
	src := func(i int) string {
		if items[i].Kind != gen.RenderInlineKindHtmlRaw {
			return ""
		}
		return items[i].Data.(*gen.RenderHtmlRaw).Source
	}
	out := make([]gen.RenderInline, 0, len(items))
	for i := 0; i < len(items); i++ {
		s := src(i)
		if s == "" {
			out = append(out, items[i])
			continue
		}
		if htmlBrRe.MatchString(s) {
			out = append(out, gen.RenderInline{
				Kind: gen.RenderInlineKindHtmlInline, Range: items[i].Range,
				Data: &gen.RenderHtmlInline{Tag: gen.HtmlInlineTagBr, Children: []gen.RenderInline{}},
			})
			continue
		}
		if m := htmlOpenRe.FindStringSubmatch(s); m != nil {
			tag := strings.ToLower(m[1])
			closed := -1
			for j := i + 1; j < len(items); j++ {
				if cm := htmlCloseRe.FindStringSubmatch(src(j)); len(cm) > 1 && strings.EqualFold(cm[1], tag) {
					closed = j
					break
				}
			}
			if closed > 0 {
				r := items[i].Range
				r.EndLine, r.EndColumn, r.EndOffset = items[closed].Range.EndLine, items[closed].Range.EndColumn, items[closed].Range.EndOffset
				kids := append([]gen.RenderInline{}, items[i+1:closed]...)
				out = append(out, gen.RenderInline{
					Kind: gen.RenderInlineKindHtmlInline, Range: r,
					Data: &gen.RenderHtmlInline{Tag: gen.HtmlInlineTag(tag), Children: kids},
				})
				i = closed
				continue
			}
		}
		out = append(out, items[i])
	}
	return out
}
