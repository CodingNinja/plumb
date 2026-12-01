package parse

import (
	"html"
	"path"
	"regexp"
	"strings"

	"github.com/yuin/goldmark/ast"
	east "github.com/yuin/goldmark/extension/ast"

	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/markdown/gmext"
	"plumb.app/backend/internal/markdown/ranges"
)

var (
	htmlTag     = regexp.MustCompile(`(?is)<(a|img)\b[^>]*>`)
	htmlAttr    = regexp.MustCompile(`(?is)(?:^|\s)(href|src)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))`)
	htmlComment = regexp.MustCompile(`(?s)<!--.*?-->`)
)

// collect records the links and mentions that node n is or holds. Code spans
// and fenced blocks give mentions only; everything else gives links.
func (b *builder) collect(n ast.Node, e *ranges.Entry, ok bool) {
	switch v := n.(type) {
	case *ast.Link:
		b.refLink(v, doc.LinkInline, e, ok)
	case *ast.Image:
		b.refLink(v, doc.LinkImage, e, ok)
	case *ast.AutoLink:
		if ok {
			b.autoLink(v, e)
		}
	case *gmext.WikiLink:
		b.wikiLink(v)
	case *east.FootnoteLink:
		if ok {
			raw := string(b.slice(e.Full))
			label := strings.TrimSuffix(strings.TrimPrefix(raw, "[^"), "]")
			b.emit(doc.LinkReference, n, e.Full, label, "", Target{})
		}
	case *ast.RawHTML, *ast.HTMLBlock:
		if ok {
			b.htmlLinks(n, e.Full)
		}
	case *ast.CodeSpan:
		if ok {
			b.codeSpanMention(v, e)
		}
	case *ast.Text:
		b.proseMentions(v)
	case *ast.FencedCodeBlock:
		if ok {
			b.shellMentions(v, e)
		}
	}
}

// refLink records an inline or reference link, or an image. A link whose
// destination is written inside its own brackets is inline; otherwise the
// destination comes from a link reference definition.
func (b *builder) refLink(n ast.Node, kind doc.LinkKind, e *ranges.Entry, ok bool) {
	if !ok {
		return
	}
	var dest []byte
	switch v := n.(type) {
	case *ast.Link:
		dest = v.Destination
	case *ast.Image:
		dest = v.Destination
	}
	if kind == doc.LinkInline && (!e.HasDest || !e.Full.Contains(e.Dest)) {
		kind = doc.LinkReference
	}
	text := strings.TrimSpace(string(b.plainText(n, prose).text))
	d := string(dest)
	b.emit(kind, n, e.Full, d, text, NormalizeTarget(b.docPath, d))
}

// autoLink records "<url>" as an autolink and a bare GFM extended autolink
// (a URL or an e-mail address written in the text) as a URL mention.
func (b *builder) autoLink(v *ast.AutoLink, e *ranges.Entry) {
	url := string(v.URL(b.src))
	kind := doc.LinkURLMention
	if b.src[e.Full.Start] == '<' {
		kind = doc.LinkAutolink
	}
	if v.AutoLinkType == ast.AutoLinkEmail && !strings.HasPrefix(strings.ToLower(url), "mailto:") {
		url = "mailto:" + url
	}
	t := Target{External: true} // an autolink is always a URL or an address
	b.emit(kind, v, e.Full, url, "", t)
}

// wikiLink records [[Page#Heading|alias]]: the name is not a path (the
// resolver matches it against file stems, APP_DESIGN §10.5), so TargetPath is
// empty and Destination carries the page name.
func (b *builder) wikiLink(v *gmext.WikiLink) {
	full := ranges.Span(v.Full)
	text := v.Alias
	b.emit(doc.LinkWikilink, v, full, v.Target, text, Target{Anchor: v.Heading})
}

// htmlLinks records the href of every <a> and the src of every <img> in a raw
// HTML node or block, one link per tag, ranged on the tag.
func (b *builder) htmlLinks(n ast.Node, full ranges.Span) {
	buf := append([]byte(nil), b.slice(full)...)
	for _, c := range htmlComment.FindAllIndex(buf, -1) {
		for i := c[0]; i < c[1]; i++ {
			if buf[i] != '\n' {
				buf[i] = ' '
			}
		}
	}
	for _, m := range htmlTag.FindAllSubmatchIndex(buf, -1) {
		tag := buf[m[0]:m[1]]
		want := "href"
		if strings.EqualFold(string(buf[m[2]:m[3]]), "img") {
			want = "src"
		}
		for _, a := range htmlAttr.FindAllSubmatch(tag, -1) {
			if !strings.EqualFold(string(a[1]), want) {
				continue
			}
			val := a[2]
			if val == nil {
				val = a[3]
			}
			if val == nil {
				val = a[4]
			}
			dest := html.UnescapeString(string(val))
			if strings.TrimSpace(dest) == "" {
				break
			}
			span := ranges.Span{Start: full.Start + m[0], End: full.Start + m[1]}
			b.emit(doc.LinkHTML, n, span, dest, "", NormalizeTarget(b.docPath, dest))
			break
		}
	}
}

// codeSpanMention classifies the content of an inline code span: a URL, a
// command, a path or a symbol (one mention at most).
func (b *builder) codeSpanMention(v *ast.CodeSpan, e *ranges.Entry) {
	s := trimSpan(b.src, e.Inner)
	tok := string(b.slice(s))
	if tok == "" || strings.Contains(tok, "\n") {
		return
	}
	b.mention(v, s, tok, true)
}

// mention records tok (which occupies s) as the kind of mention it looks
// like; inCode allows commands and symbols, which prose never gives.
func (b *builder) mention(n ast.Node, s ranges.Span, tok string, inCode bool) {
	switch {
	case isURL(tok):
		b.emit(doc.LinkURLMention, n, s, tok, "", Target{External: true})
	case inCode && commandLine(tok, false):
		b.emit(doc.LinkCommandMention, n, s, tok, "", Target{})
	case pathCandidate(stripLineSuffix(tok), !inCode):
		p := path.Clean(strings.TrimPrefix(stripLineSuffix(tok), "/"))
		b.emit(doc.LinkPathMention, n, s, tok, "", Target{Path: p})
	case inCode:
		if sym := symbolCandidate(tok); sym != "" {
			b.emit(doc.LinkSymbolMention, n, s, sym, "", Target{})
		}
	}
}

// shellMentions records one command mention per command line of a fenced
// block whose language is a shell's (or none).
func (b *builder) shellMentions(v *ast.FencedCodeBlock, e *ranges.Entry) {
	lang := ""
	if e.HasInfo {
		if f := strings.Fields(string(b.slice(e.Info))); len(f) > 0 {
			lang = strings.ToLower(f[0])
		}
	}
	if !shellLanguages[lang] {
		return
	}
	lines := v.Lines()
	continued := false
	for i := range lines.Len() {
		seg := lines.At(i)
		line := ranges.Span{Start: seg.Start, End: seg.Stop}
		for line.End > line.Start && b.src[line.End-1] == '\n' {
			line.End--
		}
		s := trimSpan(b.src, line)
		wasContinued := continued
		continued = s.Len() > 0 && b.src[s.End-1] == '\\'
		if continued {
			s.End--
			s = trimSpan(b.src, s)
		}
		if wasContinued || s.Len() == 0 || b.src[s.Start] == '#' {
			continue
		}
		if p := b.slice(s); len(p) > 2 && p[0] == '$' && p[1] == ' ' {
			s.Start += 2
			s = trimSpan(b.src, s)
		}
		if tok := string(b.slice(s)); commandLine(tok, true) {
			b.emit(doc.LinkCommandMention, v, s, tok, "", Target{})
		}
	}
}

// proseMentions records path mentions: words of running text that end in a
// known file extension ("see docs/design.md."). A text run is the contiguous
// text nodes goldmark splits a line into at "_", "[" and the like.
func (b *builder) proseMentions(t *ast.Text) {
	if prev, ok := t.PreviousSibling().(*ast.Text); ok && prev.Segment.Stop == t.Segment.Start {
		return // not the start of a run
	}
	inHeading := false
	for p := t.Parent(); p != nil; p = p.Parent() {
		switch p.(type) {
		case *ast.Link, *ast.Image, *ast.CodeSpan:
			return
		case *ast.Heading:
			inHeading = true
		}
	}
	start, end := t.Segment.Start, t.Segment.Stop
	for n := t.NextSibling(); ; n = n.NextSibling() {
		nt, ok := n.(*ast.Text)
		if !ok || nt.Segment.Start != end {
			break
		}
		end = nt.Segment.Stop
	}
	for i := start; i < end; {
		if b.src[i] == ' ' || b.src[i] == '\t' || b.src[i] == '\n' {
			i++
			continue
		}
		j := i
		for j < end && b.src[j] != ' ' && b.src[j] != '\t' && b.src[j] != '\n' {
			j++
		}
		s := trimToken(b.src, ranges.Span{Start: i, End: j})
		i = j
		if s.Len() == 0 {
			continue
		}
		// trimToken strips the ")" of a call, so "name()" arrives as "name(" followed by ")".
		if s.End < len(b.src) && b.src[s.End] == ')' && b.src[s.End-1] == '(' {
			call := ranges.Span{Start: s.Start, End: s.End + 1}
			if sym := proseSymbol(string(b.slice(call)), inHeading); sym != "" {
				b.emit(doc.LinkSymbolMention, t, call, sym, "", Target{})
			}
			continue
		}
		if tok := string(b.slice(s)); !strings.ContainsRune(tok, '\\') {
			b.mention(t, s, tok, false)
		}
	}
}

// proseSymbol returns the symbol a call written in running text ("parse_packet_v2()") names, or "". Prose says
// "open()" about all sorts of things, so only an identifier that looks like code counts: it holds an underscore, a
// joint ("." or "::") or a capital after its first letter. Headings never give symbols.
func proseSymbol(tok string, inHeading bool) string {
	if inHeading || !strings.HasSuffix(tok, "()") {
		return ""
	}
	name := strings.TrimSuffix(tok, "()")
	sym := identPath(name, true)
	if sym == "" {
		return ""
	}
	codeLike := strings.ContainsAny(sym, "_.#") || strings.Contains(sym, "::")
	for i := 1; i < len(sym) && !codeLike; i++ {
		codeLike = sym[i] >= 'A' && sym[i] <= 'Z'
	}
	if !codeLike {
		return ""
	}
	return sym
}

// trimToken removes the punctuation that wraps a word in prose.
func trimToken(src []byte, s ranges.Span) ranges.Span {
	for s.Start < s.End && strings.IndexByte("([{\"'<`", src[s.Start]) >= 0 {
		s.Start++
	}
	for s.End > s.Start && strings.IndexByte(")]}\"'>`.,;:!?", src[s.End-1]) >= 0 {
		s.End--
	}
	return s
}

// trimSpan removes spaces and tabs around s.
func trimSpan(src []byte, s ranges.Span) ranges.Span {
	for s.Start < s.End && (src[s.Start] == ' ' || src[s.Start] == '\t') {
		s.Start++
	}
	for s.End > s.Start && (src[s.End-1] == ' ' || src[s.End-1] == '\t') {
		s.End--
	}
	return s
}

// emit appends a link or mention that occupies full in the normalised text.
func (b *builder) emit(kind doc.LinkKind, n ast.Node, full ranges.Span, dest, text string, t Target) {
	b.links = append(b.links, at[doc.Link]{full.Start, doc.Link{
		Kind:              kind,
		Raw:               string(b.slice(full)),
		Destination:       dest,
		Text:              text,
		TargetPath:        t.Path,
		TargetAnchor:      t.Anchor,
		IsExternal:        t.External,
		ContextSupersedes: b.supersedes(n, full, text),
		Range:             b.rng(full),
	}})
}

// supersedes reports whether the sentence around the span s (which is
// replaced by its text, so a destination cannot trigger it) says that
// something supersedes, replaces, obsoletes or deprecates something.
func (b *builder) supersedes(n ast.Node, s ranges.Span, text string) bool {
	block := ranges.Span{Start: lineStart(b.src, s.Start), End: lineEnd(b.src, s.End)}
	for p := n; p != nil; p = p.Parent() {
		switch p.(type) {
		case *ast.Paragraph, *ast.TextBlock, *ast.Heading, *east.TableCell:
			if e, ok := b.rm.Lookup(p); ok && e.Full.Contains(s) {
				block = e.Full
			}
			p = nil
		case *ast.FencedCodeBlock:
			p = nil
		}
		if p == nil {
			break
		}
	}
	lo, hi := s.Start, s.End
	for i := s.Start - 1; i >= block.Start; i-- {
		if sentenceEnd(b.src, i) {
			break
		}
		lo = i
	}
	for i := s.End; i < block.End; i++ {
		hi = i + 1
		if sentenceEnd(b.src, i) {
			break
		}
	}
	around := strings.ToLower(string(b.src[lo:s.Start]) + text + string(b.src[s.End:hi]))
	for _, w := range supersedesWords {
		if strings.Contains(around, w) {
			return true
		}
	}
	return false
}

// sentenceEnd reports whether src[i] ends a sentence: ".", "!" or "?" before
// white space or the end of the text.
func sentenceEnd(src []byte, i int) bool {
	if c := src[i]; c != '.' && c != '!' && c != '?' {
		return false
	}
	return i+1 == len(src) || src[i+1] == ' ' || src[i+1] == '\t' || src[i+1] == '\n'
}

func lineStart(src []byte, i int) int {
	for i > 0 && src[i-1] != '\n' {
		i--
	}
	return i
}

func lineEnd(src []byte, i int) int {
	for i < len(src) && src[i] != '\n' {
		i++
	}
	return i
}
