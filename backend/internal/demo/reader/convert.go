package reader

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"

	"plumb.app/backend/internal/protocol/gen"
)

// RendererVersion is the renderer_version of every page this converter builds.
const RendererVersion = "demo-goldmark@1"

// Env is what the converter needs to know about the document it converts.
type Env struct {
	DocUID   string
	DocPath  string
	Resolver *Resolver
}

// Tree is a converted document: the render tree before paging.
type Tree struct {
	Frontmatter *gen.RenderFrontmatter
	Anchors     []gen.RenderAnchor
	Blocks      []gen.RenderBlock
}

type head struct {
	level int
	text  string
	start int
	slug  string
	path  []string
}

type conv struct {
	src, body []byte
	li        *lineIndex
	env       *Env
	ordinals  map[string]int
	heads     []head
	own       map[string]bool // every anchor of this document
	foot      map[int]string  // footnote index -> label
	footRefs  []*gen.RenderFootnoteRef
	footIDs   map[string]string
	anchors   []gen.RenderAnchor
	cur       int
}

// Convert builds the render tree of src, the raw bytes of the document env describes.
func Convert(src []byte, env *Env) (*Tree, error) {
	c := &conv{
		src: src, li: newLineIndex(src), env: env, ordinals: map[string]int{}, own: map[string]bool{},
		foot: map[int]string{}, footIDs: map[string]string{},
	}
	fm, body := c.frontmatter()
	c.body = body
	md := goldmark.New(
		goldmark.WithExtensions(extension.Table, extension.Strikethrough, extension.TaskList, extension.Footnote),
		goldmark.WithParserOptions(parser.WithAttribute()),
	)
	doc := md.Parser().Parse(text.NewReader(body))
	c.prepass(doc)
	blocks := c.blocks(doc, 0)
	sort.SliceStable(blocks, func(i, j int) bool { return blocks[i].Range.StartOffset < blocks[j].Range.StartOffset })
	for _, r := range c.footRefs {
		r.BlockID = c.footIDs[r.Label]
	}
	return &Tree{Frontmatter: fm, Anchors: c.anchors, Blocks: blocks}, nil
}

var fenceFM = map[string]gen.FrontmatterFormat{"---": gen.FrontmatterFormatYaml, "+++": gen.FrontmatterFormatToml}

// frontmatter finds a leading YAML (---) or TOML (+++) block. The returned body is src with the block blanked out
// (same length), so offsets stay valid for the parser.
func (c *conv) frontmatter() (*gen.RenderFrontmatter, []byte) {
	src := c.src
	nl := bytes.IndexByte(src, '\n')
	if nl < 0 {
		return nil, src
	}
	format, ok := fenceFM[strings.TrimRight(string(src[:nl]), "\r")]
	if !ok {
		return nil, src
	}
	fence := strings.TrimRight(string(src[:nl]), "\r")
	end, closeStart := -1, 0
	for ls := nl + 1; ls < len(src); {
		le := c.li.lineEnd(ls)
		if strings.TrimRight(string(src[ls:le]), " \t") == fence {
			end, closeStart = le, ls
			break
		}
		next := bytes.IndexByte(src[ls:], '\n')
		if next < 0 {
			break
		}
		ls += next + 1
	}
	if end < 0 {
		return nil, src
	}
	fm := &gen.RenderFrontmatter{Format: format, Range: c.li.rng(0, end), Properties: []gen.FrontmatterProperty{}}
	var key string
	var valStart, valEnd int
	flush := func() {
		if key != "" {
			fm.Properties = append(fm.Properties, gen.FrontmatterProperty{Key: key, Value: cleanValue(string(src[valStart:valEnd])), Range: c.li.rng(valStart-len(key)-1, valEnd)})
		}
		key = ""
	}
	for ls := nl + 1; ls < closeStart; {
		le := c.li.lineEnd(ls)
		line := string(src[ls:le])
		trim := strings.TrimSpace(line)
		switch {
		case trim == "" || strings.HasPrefix(trim, "#"):
		case line[0] == ' ' || line[0] == '\t' || strings.HasPrefix(line, "- "):
			if key != "" {
				valEnd = le
			}
		default:
			flush()
			sep := ":"
			if format == gen.FrontmatterFormatToml {
				sep = "="
			}
			k, v, found := strings.Cut(line, sep)
			if !found || strings.TrimSpace(k) == "" {
				if fm.Error == nil {
					fm.Error = &gen.FrontmatterError{Message: "not a key: value pair", Line: int64(c.li.line(ls))}
				}
				break
			}
			key = strings.TrimSpace(k)
			vs := ls + len(k) + 1
			for vs < le && (src[vs] == ' ' || src[vs] == '\t') {
				vs++
			}
			valStart, valEnd = vs, le
			_ = v
		}
		next := bytes.IndexByte(src[ls:], '\n')
		if next < 0 {
			break
		}
		ls += next + 1
	}
	flush()
	body := bytes.Clone(src)
	for i := range end {
		if body[i] != '\n' {
			body[i] = ' '
		}
	}
	return fm, body
}

func cleanValue(v string) string {
	v = strings.TrimSpace(v)
	if len(v) >= 2 && (v[0] == '"' && v[len(v)-1] == '"' || v[0] == '\'' && v[len(v)-1] == '\'') {
		return v[1 : len(v)-1]
	}
	return v
}

// prepass finds the sections and the anchors, so every block knows its section_path and links can check anchors.
func (c *conv) prepass(doc ast.Node) {
	sl := newSlugger()
	var stack []head
	for n := doc.FirstChild(); n != nil; n = n.NextSibling() {
		h, ok := n.(*ast.Heading)
		if !ok {
			continue
		}
		start, _ := c.headingRange(h)
		txt := strings.TrimSpace(c.plain(h))
		for len(stack) > 0 && stack[len(stack)-1].level >= h.Level {
			stack = stack[:len(stack)-1]
		}
		slug := sl.next(txt)
		hd := head{level: h.Level, text: txt, start: start, slug: slug}
		stack = append(stack, hd)
		hd.path = make([]string, len(stack))
		for i := range stack {
			hd.path[i] = stack[i].text
		}
		c.heads = append(c.heads, hd)
		c.own[slug] = true
		if id, ok := h.AttributeString("id"); ok {
			if s, ok := id.([]byte); ok && len(s) > 0 {
				c.own[string(s)] = true
			}
		}
	}
	// footnote labels by index
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if f, ok := n.(*east.Footnote); ok && entering {
			c.foot[f.Index] = string(f.Ref)
		}
		return ast.WalkContinue, nil
	})
}

func (c *conv) sectionAt(off int) []string {
	i := sort.Search(len(c.heads), func(i int) bool { return c.heads[i].start > off })
	if i == 0 {
		return []string{}
	}
	return c.heads[i-1].path
}

// plain is the text of a node without markup.
func (c *conv) plain(n ast.Node) string {
	var b strings.Builder
	var walk func(ast.Node)
	walk = func(n ast.Node) {
		for ch := n.FirstChild(); ch != nil; ch = ch.NextSibling() {
			switch v := ch.(type) {
			case *ast.Text:
				b.Write(c.body[v.Segment.Start:v.Segment.Stop])
				if v.SoftLineBreak() || v.HardLineBreak() {
					b.WriteByte(' ')
				}
			case *ast.String:
				b.Write(v.Value)
			default:
				walk(ch)
			}
		}
	}
	walk(n)
	return b.String()
}

func (c *conv) mk(kind gen.RenderBlockKind, start, end int, data gen.RenderBlockData) gen.RenderBlock {
	path := c.sectionAt(start)
	key := string(kind) + "\x00" + strings.Join(path, " › ")
	ord := c.ordinals[key]
	c.ordinals[key]++
	sum := sha256.Sum256([]byte(key + "\x00" + strconv.Itoa(ord)))
	return gen.RenderBlock{
		ID: "b_" + hex.EncodeToString(sum[:6]), Kind: kind, Range: c.li.rng(start, end),
		SectionPath: append([]string{}, path...), Data: data,
	}
}

// blocks converts the children of parent. after is the offset where the previous sibling ended.
func (c *conv) blocks(parent ast.Node, after int) []gen.RenderBlock {
	out := []gen.RenderBlock{}
	for n := parent.FirstChild(); n != nil; n = n.NextSibling() {
		switch v := n.(type) {
		case *east.FootnoteList:
			for f := v.FirstChild(); f != nil; f = f.NextSibling() {
				if fn, ok := f.(*east.Footnote); ok {
					out = append(out, c.footnote(fn, after))
				}
			}
			continue
		case *ast.HTMLBlock:
			if b, next, ok := c.details(v); ok {
				out = append(out, b)
				after = int(b.Range.EndOffset)
				n = next
				continue
			}
		}
		for _, b := range c.block(n, after) {
			out = append(out, b)
			after = int(b.Range.EndOffset)
		}
	}
	return out
}

func (c *conv) block(n ast.Node, after int) []gen.RenderBlock {
	switch v := n.(type) {
	case *ast.Heading:
		return []gen.RenderBlock{c.heading(v)}
	case *ast.Paragraph, *ast.TextBlock:
		return []gen.RenderBlock{c.paragraph(n)}
	case *ast.Blockquote:
		return []gen.RenderBlock{c.blockquote(v, after)}
	case *ast.List:
		return []gen.RenderBlock{c.list(v, after)}
	case *ast.FencedCodeBlock:
		return []gen.RenderBlock{c.fenced(v, after)}
	case *ast.CodeBlock:
		s, e := c.linesBounds(v)
		s = c.li.lineStart(s)
		code := c.joinLines(v)
		return []gen.RenderBlock{c.mk(gen.RenderBlockKindCode, s, e, &gen.RenderCode{Text: code, Language: "", Info: ""})}
	case *ast.HTMLBlock:
		s, e := c.linesBounds(v)
		if v.HasClosure() {
			e = max(e, c.closureEnd(v))
		}
		html := string(c.src[s:e])
		b := c.mk(gen.RenderBlockKindHtmlRaw, s, e, &gen.RenderHtmlRaw{Source: html})
		c.recordHTMLAnchors(html, b.ID)
		return []gen.RenderBlock{b}
	case *ast.ThematicBreak:
		s, e := c.findThematic(after)
		return []gen.RenderBlock{c.mk(gen.RenderBlockKindThematicBreak, s, e, &gen.RenderEmpty{})}
	case *east.Table:
		return []gen.RenderBlock{c.table(v)}
	}
	return nil
}

func (c *conv) closureEnd(v *ast.HTMLBlock) int {
	cl := v.ClosureLine
	return c.li.lineEnd(cl.Start)
}

// linesBounds is the extent of a block's own line segments, from the first content byte to the last, without the
// line break.
func (c *conv) linesBounds(n ast.Node) (int, int) {
	ls := n.Lines()
	if ls.Len() == 0 {
		return c.cur, c.cur
	}
	first, last := ls.At(0), ls.At(ls.Len()-1)
	start := first.Start
	end := last.Stop
	for end > start && (c.src[end-1] == '\n' || c.src[end-1] == '\r') {
		end--
	}
	return start, end
}

func (c *conv) joinLines(n ast.Node) string {
	var b strings.Builder
	ls := n.Lines()
	for i := range ls.Len() {
		seg := ls.At(i)
		b.Write(seg.Value(c.body))
	}
	return b.String()
}

// isThematic reports whether line is a thematic break: three or more of one of - * _, spaces allowed between.
func isThematic(line []byte) bool {
	t := bytes.TrimSpace(line)
	if len(t) < 3 || len(line)-len(bytes.TrimLeft(line, " ")) > 3 {
		return false
	}
	ch := t[0]
	if ch != '-' && ch != '*' && ch != '_' {
		return false
	}
	n := 0
	for _, b := range t {
		switch b {
		case ch:
			n++
		case ' ', '\t':
		default:
			return false
		}
	}
	return n >= 3
}

// findThematic locates the thematic break at or after offset after (goldmark keeps no segment for it).
func (c *conv) findThematic(after int) (int, int) {
	for ls := c.li.lineStart(min(after, max(len(c.src)-1, 0))); ls < len(c.src); {
		le := c.li.lineEnd(ls)
		line := c.src[ls:le]
		if i := bytes.LastIndexAny(line, ">"); i >= 0 {
			line = line[i+1:]
		}
		if ls >= after || le > after {
			if isThematic(line) {
				s := c.li.firstNonSpace(le - len(line))
				return s, le
			}
		}
		next := bytes.IndexByte(c.src[ls:], '\n')
		if next < 0 {
			break
		}
		ls += next + 1
	}
	return after, after
}

func (c *conv) headingRange(h *ast.Heading) (int, int) {
	s, e := c.linesBounds(h)
	ls := c.li.lineStart(s)
	start := c.li.firstNonSpace(ls)
	end := c.li.lineEnd(e)
	// setext: the underline follows the last content line
	if start < len(c.src) && c.src[start] != '#' {
		next := c.li.lineEnd(e) + 1
		if next < len(c.src) {
			ne := c.li.lineEnd(next)
			if u := strings.TrimSpace(string(c.src[next:ne])); u != "" && strings.Trim(u, "=") == "" || u != "" && strings.Trim(u, "-") == "" {
				end = ne
			}
		}
	}
	return start, end
}

func (c *conv) heading(h *ast.Heading) gen.RenderBlock {
	start, end := c.headingRange(h)
	c.cur = start
	inl := c.inlines(h)
	custom := ""
	if id, ok := h.AttributeString("id"); ok {
		if s, ok := id.([]byte); ok {
			custom = string(s)
		}
	}
	b := c.mk(gen.RenderBlockKindHeading, start, end, &gen.RenderHeading{Level: int64(h.Level), Inlines: inl})
	slug := c.headSlug(start)
	anchor := slug
	c.anchors = append(c.anchors, gen.RenderAnchor{Slug: slug, BlockID: b.ID, Source: gen.AnchorSourceHeading})
	if custom != "" {
		anchor = custom
		c.anchors = append(c.anchors, gen.RenderAnchor{Slug: custom, BlockID: b.ID, Source: gen.AnchorSourceCustom})
	}
	b.Data.(*gen.RenderHeading).Anchor = anchor
	return b
}

// headSlug is the slug the prepass assigned to the heading starting at start.
func (c *conv) headSlug(start int) string {
	i := sort.Search(len(c.heads), func(i int) bool { return c.heads[i].start >= start })
	if i < len(c.heads) && c.heads[i].start == start {
		return c.heads[i].slug
	}
	return slugify("")
}

func (c *conv) paragraph(n ast.Node) gen.RenderBlock {
	s, e := c.linesBounds(n)
	c.cur = s
	raw := strings.TrimSpace(string(c.src[s:e]))
	if strings.HasPrefix(raw, "$$") && strings.HasSuffix(raw, "$$") && len(raw) >= 4 {
		tex := strings.TrimSpace(raw[2 : len(raw)-2])
		return c.mk(gen.RenderBlockKindMath, s, e, &gen.RenderMath{Tex: tex})
	}
	return c.mk(gen.RenderBlockKindParagraph, s, e, &gen.RenderParagraph{Inlines: c.inlines(n)})
}

// prefixStart finds where a container (blockquote, list item, footnote definition) begins, given where its first
// child starts: the marker sits on the same line before it.
func (c *conv) prefixStart(childStart int, kind byte) int {
	ls := c.li.lineStart(childStart)
	prefix := c.src[ls:childStart]
	trimmed := bytes.TrimRight(prefix, " \t")
	switch kind {
	case '>':
		if i := bytes.LastIndexByte(trimmed, '>'); i >= 0 {
			return ls + i
		}
	case '-':
		for {
			i := bytes.LastIndexAny(trimmed, " \t>") + 1
			tok := trimmed[i:]
			if (len(tok) == 3 && tok[0] == '[' && tok[2] == ']') && i > 0 { // a task checkbox
				trimmed = bytes.TrimRight(trimmed[:i], " \t")
				continue
			}
			return ls + i
		}
	}
	return c.li.firstNonSpace(ls)
}

func (c *conv) blockquote(q *ast.Blockquote, after int) gen.RenderBlock {
	children := c.blocks(q, after)
	if len(children) == 0 {
		return c.mk(gen.RenderBlockKindBlockquote, after, after, &gen.RenderBlockquote{Children: children})
	}
	start := c.prefixStart(int(children[0].Range.StartOffset), '>')
	end := int(children[len(children)-1].Range.EndOffset)
	if cb, ok := c.callout(children, start, end); ok {
		return cb
	}
	return c.mk(gen.RenderBlockKindBlockquote, start, end, &gen.RenderBlockquote{Children: children})
}

var (
	calloutRe  = regexp.MustCompile(`^\[!([A-Za-z][A-Za-z0-9_-]*)\]([+-])?[ \t]*`)
	githubKind = map[string]bool{"NOTE": true, "TIP": true, "IMPORTANT": true, "WARNING": true, "CAUTION": true}
)

// callout recognises GitHub (> [!NOTE]) and Obsidian (> [!tip]- Title) callouts in a block quote's children.
func (c *conv) callout(children []gen.RenderBlock, start, end int) (gen.RenderBlock, bool) {
	first, ok := children[0].Data.(*gen.RenderParagraph)
	if !ok || len(first.Inlines) == 0 {
		return gen.RenderBlock{}, false
	}
	head, ok := first.Inlines[0].Data.(*gen.RenderText)
	if !ok {
		return gen.RenderBlock{}, false
	}
	m := calloutRe.FindStringSubmatch(head.Text)
	if m == nil {
		return gen.RenderBlock{}, false
	}
	raw := m[1]
	title := []gen.RenderInline{}
	rest := head.Text[len(m[0]):]
	if rest != "" {
		r := first.Inlines[0].Range
		r.StartOffset += int64(len(m[0]))
		r.StartColumn += int64(len(m[0]))
		title = append(title, gen.RenderInline{Kind: gen.RenderInlineKindText, Range: r, Data: &gen.RenderText{Text: rest}})
	}
	i := 1
	for ; i < len(first.Inlines); i++ {
		k := first.Inlines[i].Kind
		if k == gen.RenderInlineKindSoftBreak || k == gen.RenderInlineKindHardBreak {
			i++
			break
		}
		title = append(title, first.Inlines[i])
	}
	body := []gen.RenderBlock{}
	if i < len(first.Inlines) {
		last := first.Inlines[len(first.Inlines)-1].Range
		s := int(first.Inlines[i].Range.StartOffset)
		body = append(body, c.mk(gen.RenderBlockKindParagraph, s, int(last.EndOffset), &gen.RenderParagraph{Inlines: first.Inlines[i:]}))
	}
	body = append(body, children[1:]...)
	kind := gen.CalloutKind(strings.ToLower(raw))
	switch kind {
	case gen.CalloutKindNote, gen.CalloutKindTip, gen.CalloutKindImportant, gen.CalloutKindWarning, gen.CalloutKindCaution:
	default:
		kind = gen.CalloutKindOther
	}
	source := gen.CalloutSourceObsidian
	if githubKind[raw] && m[2] == "" && len(title) == 0 {
		source = gen.CalloutSourceGithub
	}
	return c.mk(gen.RenderBlockKindCallout, start, end, &gen.RenderCallout{
		CalloutKind: kind, Source: source, RawType: raw, Title: title, Children: body,
	}), true
}

func (c *conv) list(l *ast.List, after int) gen.RenderBlock {
	items := []gen.RenderListItem{}
	start, end := -1, after
	for it := l.FirstChild(); it != nil; it = it.NextSibling() {
		li, ok := it.(*ast.ListItem)
		if !ok {
			continue
		}
		children := c.blocks(li, after)
		task := gen.ListItemTaskNone
		if tb := li.FirstChild(); tb != nil {
			if cb, ok := tb.FirstChild().(*east.TaskCheckBox); ok {
				task = gen.ListItemTaskOpen
				if cb.IsChecked {
					task = gen.ListItemTaskDone
				}
			}
		}
		s, e := after, after
		if len(children) > 0 {
			s = c.prefixStart(int(children[0].Range.StartOffset), '-')
			e = int(children[len(children)-1].Range.EndOffset)
		}
		if start < 0 {
			start = s
		}
		end = e
		after = e
		items = append(items, gen.RenderListItem{Task: task, Range: c.li.rng(s, e), Children: children})
	}
	if start < 0 {
		start = after
	}
	startNum := int64(1)
	if l.IsOrdered() {
		startNum = int64(l.Start)
	}
	return c.mk(gen.RenderBlockKindList, start, end, &gen.RenderList{Ordered: l.IsOrdered(), Start: startNum, Tight: l.IsTight, Items: items})
}

func (c *conv) footnote(f *east.Footnote, after int) gen.RenderBlock {
	children := c.blocks(f, after)
	start, end := after, after
	if len(children) > 0 {
		start = c.prefixStart(int(children[0].Range.StartOffset), '-')
		end = int(children[len(children)-1].Range.EndOffset)
	}
	b := c.mk(gen.RenderBlockKindFootnoteDefinition, start, end, &gen.RenderFootnoteDefinition{Label: string(f.Ref), Children: children})
	c.footIDs[string(f.Ref)] = b.ID
	return b
}

var htmlAnchorRe = regexp.MustCompile(`(?i)<a\s+[^>]*?(?:name|id)\s*=\s*"([^"]+)"`)

func (c *conv) recordHTMLAnchors(html, id string) {
	for _, m := range htmlAnchorRe.FindAllStringSubmatch(html, -1) {
		c.anchors = append(c.anchors, gen.RenderAnchor{Slug: m[1], BlockID: id, Source: gen.AnchorSourceHtml})
		c.own[m[1]] = true
	}
}

var (
	detailsOpenRe  = regexp.MustCompile(`(?is)^\s*<details(\s+open)?\s*>`)
	summaryRe      = regexp.MustCompile(`(?is)<summary>(.*?)</summary>`)
	detailsCloseRe = regexp.MustCompile(`(?i)</details\s*>`)
)

// details fuses an HTML block that opens <details> with the blocks up to the HTML block that closes it.
func (c *conv) details(open *ast.HTMLBlock) (gen.RenderBlock, ast.Node, bool) {
	s, e := c.linesBounds(open)
	html := string(c.src[s:e])
	m := detailsOpenRe.FindStringSubmatch(html)
	if m == nil {
		return gen.RenderBlock{}, nil, false
	}
	var summary []gen.RenderInline
	if sm := summaryRe.FindStringSubmatchIndex(html); sm != nil {
		ss, se := s+sm[2], s+sm[3]
		summary = []gen.RenderInline{{Kind: gen.RenderInlineKindText, Range: c.li.rng(ss, se), Data: &gen.RenderText{Text: strings.TrimSpace(html[sm[2]:sm[3]])}}}
	} else {
		summary = []gen.RenderInline{}
	}
	if detailsCloseRe.MatchString(html) {
		return c.mk(gen.RenderBlockKindDetails, s, e, &gen.RenderDetails{Summary: summary, Open: m[1] != "", Children: []gen.RenderBlock{}}), open, true
	}
	var body []gen.RenderBlock
	end := e
	var last ast.Node = open
	closed := false
	pos := e
	for n := open.NextSibling(); n != nil; n = n.NextSibling() {
		if hb, ok := n.(*ast.HTMLBlock); ok {
			cs, ce := c.linesBounds(hb)
			if detailsCloseRe.MatchString(string(c.src[cs:ce])) {
				end, last, closed = ce, n, true
				break
			}
		}
		for _, b := range c.block(n, pos) {
			body = append(body, b)
			pos = int(b.Range.EndOffset)
		}
		last = n
	}
	if !closed {
		return gen.RenderBlock{}, nil, false
	}
	if body == nil {
		body = []gen.RenderBlock{}
	}
	return c.mk(gen.RenderBlockKindDetails, s, end, &gen.RenderDetails{Summary: summary, Open: m[1] != "", Children: body}), last, true
}

func (c *conv) fenced(f *ast.FencedCodeBlock, after int) gen.RenderBlock {
	info := ""
	if f.Info != nil {
		info = strings.TrimSpace(string(f.Info.Segment.Value(c.body)))
	}
	code := c.joinLines(f)
	// the opening fence is the line above the first content line; with no content it is the first fence at or after after
	var start, end int
	ls := f.Lines()
	if ls.Len() > 0 {
		first := ls.At(0)
		openLine := max(c.li.lineStart(first.Start)-1, 0)
		ols := c.li.lineStart(openLine)
		start = c.fenceStart(ols)
		lastSeg := ls.At(ls.Len() - 1)
		closeStart := lastSeg.Stop
		end = c.li.lineEnd(max(closeStart-1, 0))
		if closeStart < len(c.src) {
			cl := c.li.lineEnd(closeStart)
			if isFence(c.src[closeStart:cl]) {
				end = cl
			}
		}
	} else {
		start, end = c.findEmptyFence(after)
	}
	lang := ""
	if fields := strings.Fields(info); len(fields) > 0 {
		lang = strings.ToLower(fields[0])
	}
	switch lang {
	case "mermaid":
		sum := sha256.Sum256([]byte(code))
		return c.mk(gen.RenderBlockKindMermaid, start, end, &gen.RenderMermaid{Source: code, DiagramKey: hex.EncodeToString(sum[:])})
	case "math":
		return c.mk(gen.RenderBlockKindMath, start, end, &gen.RenderMath{Tex: strings.TrimSpace(code)})
	}
	data := &gen.RenderCode{Info: info, Text: code}
	data.Language, data.Highlights = highlight(lang, code)
	return c.mk(gen.RenderBlockKindCode, start, end, data)
}

func isFence(line []byte) bool {
	t := bytes.TrimLeft(line, " \t>")
	return bytes.HasPrefix(t, []byte("```")) || bytes.HasPrefix(t, []byte("~~~"))
}

// fenceStart is the offset of the fence characters on the line starting at ls.
func (c *conv) fenceStart(ls int) int {
	le := c.li.lineEnd(ls)
	line := c.src[ls:le]
	for _, f := range []string{"```", "~~~"} {
		if i := bytes.Index(line, []byte(f)); i >= 0 {
			return ls + i
		}
	}
	return c.li.firstNonSpace(ls)
}

func (c *conv) findEmptyFence(after int) (int, int) {
	for ls := c.li.lineStart(min(after, max(len(c.src)-1, 0))); ls < len(c.src); {
		le := c.li.lineEnd(ls)
		if isFence(c.src[ls:le]) {
			s := c.fenceStart(ls)
			next := le + 1
			if next < len(c.src) {
				ne := c.li.lineEnd(next)
				if isFence(c.src[next:ne]) {
					return s, ne
				}
			}
			return s, le
		}
		i := bytes.IndexByte(c.src[ls:], '\n')
		if i < 0 {
			break
		}
		ls += i + 1
	}
	return after, after
}

var numericRe = regexp.MustCompile(`^[+\-−]?[$€£]?\d[\d,_]*(\.\d+)?(\s?(-|–|to)\s?[+\-−]?\d[\d,_]*(\.\d+)?)?\s?(%|°|[A-Za-z]{1,3})?$`)

func (c *conv) table(t *east.Table) gen.RenderBlock {
	aligns := make([]gen.TableAlignment, len(t.Alignments))
	for i, a := range t.Alignments {
		switch a {
		case east.AlignLeft:
			aligns[i] = gen.TableAlignmentLeft
		case east.AlignCenter:
			aligns[i] = gen.TableAlignmentCenter
		case east.AlignRight:
			aligns[i] = gen.TableAlignmentRight
		default:
			aligns[i] = gen.TableAlignmentNone
		}
	}
	start, end := -1, 0
	cells := func(row ast.Node, header bool) []gen.RenderTableCell {
		out := []gen.RenderTableCell{}
		for cell := row.FirstChild(); cell != nil; cell = cell.NextSibling() {
			if ls := cell.Lines(); ls.Len() > 0 {
				c.cur = ls.At(0).Start
				if start < 0 {
					start = c.li.firstNonSpace(c.li.lineStart(ls.At(0).Start))
				}
				end = max(end, c.li.lineEnd(ls.At(ls.Len()-1).Stop))
			}
			inl := c.inlines(cell)
			numeric := !header && numericRe.MatchString(strings.TrimSpace(c.plain(cell)))
			out = append(out, gen.RenderTableCell{Inlines: inl, Numeric: numeric})
		}
		return out
	}
	var header []gen.RenderTableCell
	rows := []gen.RenderTableRow{}
	for ch := t.FirstChild(); ch != nil; ch = ch.NextSibling() {
		switch ch.(type) {
		case *east.TableHeader:
			header = cells(ch, true)
		case *east.TableRow:
			rows = append(rows, gen.RenderTableRow{Cells: cells(ch, false)})
		}
	}
	if header == nil {
		header = []gen.RenderTableCell{}
	}
	if start < 0 {
		start, end = c.cur, c.cur
	}
	// the delimiter row lies between header and body: the end of the last row line covers it
	return c.mk(gen.RenderBlockKindTable, start, end, &gen.RenderTable{Alignments: aligns, Header: header, Rows: rows})
}
