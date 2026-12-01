package ranges

import (
	"bytes"
	"sort"

	"github.com/yuin/goldmark/ast"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// This file is the post-pass: everything that reads raw bytes because
// goldmark recorded no end (or no reliable start) for a construct.

// lineEnd is the index of the newline ending the line that holds i, or
// len(src) on the last line.
func (b *builder) lineEnd(i int) int {
	if i < 0 {
		return -1
	}
	if j := bytes.IndexByte(b.src[min(i, len(b.src)):], '\n'); j >= 0 {
		return i + j
	}
	return len(b.src)
}

// nextLine is the start of the line after the one holding i (len(src) if
// there is none).
func (b *builder) nextLine(i int) int { return min(b.lineEnd(i)+1, len(b.src)) }

func isBlank(c byte) bool { return c == ' ' || c == '\t' }

// trimRight moves end left over spaces and tabs, not past start.
func (b *builder) trimRight(start, end int) int {
	for end > start && isBlank(b.src[end-1]) {
		end--
	}
	return end
}

// trimNewline drops one trailing newline from [start, end).
func (b *builder) trimNewline(start, end int) int {
	if end > start && b.src[end-1] == '\n' {
		return end - 1
	}
	return end
}

// skipBlank moves i right over spaces and tabs.
func (b *builder) skipBlank(i int) int {
	for i >= 0 && i < len(b.src) && isBlank(b.src[i]) {
		i++
	}
	return i
}

// indexFrom is the index of the first c at or after i that no backslash
// escapes, or -1.
func (b *builder) indexFrom(i int, c byte) int {
	if i < 0 {
		return -1
	}
	for ; i < len(b.src); i++ {
		switch {
		case b.escaped(i):
			i++
		case b.src[i] == c:
			return i
		}
	}
	return -1
}

// escaped reports whether src[i] is a backslash escaping the next byte
// (CommonMark escapes only ASCII punctuation).
func (b *builder) escaped(i int) bool {
	return b.src[i] == '\\' && i+1 < len(b.src) && util.IsPunct(b.src[i+1])
}

// lines spans a leaf block's goldmark lines, without the final newline.
func (b *builder) lines(n ast.Node) (Span, bool) {
	ls := n.Lines()
	if ls == nil || ls.Len() == 0 {
		return Span{}, false
	}
	first, last := ls.At(0), ls.At(ls.Len()-1)
	return Span{first.Start, b.trimNewline(first.Start, last.Stop)}, true
}

// start is where block n begins. Goldmark's Pos for a block counts the
// indentation before it in columns, so after a tab that a container prefix
// only partly consumed ("- a\n\t> q") it lands up to three bytes past the
// real start, sometimes on the next line. start moves it back to the
// construct's first marker byte when that byte follows a tab.
func (b *builder) start(n ast.Node) int {
	p := n.Pos()
	var ok func(c byte) bool
	switch v := n.(type) {
	case *ast.Heading:
		if v.Lines().Len() > 0 {
			if j, atx := b.atxStart(v); atx {
				return j
			}
			return v.Lines().At(0).Start // setext: the first content byte
		}
		ok = func(c byte) bool { return c == '#' }
	case *ast.ThematicBreak:
		ok = func(c byte) bool { return c == '*' || c == '-' || c == '_' }
	case *ast.FencedCodeBlock:
		ok = func(c byte) bool { return c == '`' || c == '~' }
	case *ast.Blockquote:
		ok = func(c byte) bool { return c == '>' }
	case *ast.List, *ast.ListItem:
		ok = func(c byte) bool { return c == '-' || c == '+' || c == '*' || (c >= '0' && c <= '9') }
	case *ast.LinkReferenceDefinition, *east.Footnote:
		ok = func(c byte) bool { return c == '[' }
	default:
		return p
	}
	if p < 0 {
		return p
	}
	lo := max(0, p-3)
	if p < len(b.src) && ok(b.src[p]) {
		// p may be right; only a marker earlier on its own line can be the real start.
		lo = max(lo, bytes.LastIndexByte(b.src[:p], '\n')+1)
	}
	for r := lo; r <= min(p, len(b.src)-1); r++ {
		if !ok(b.src[r]) {
			continue
		}
		if r == p {
			return p
		}
		if b.afterTab(r) {
			return r
		}
	}
	return p
}

// atxStart finds the "#" run right before an ATX heading's text; it reports
// false for a setext heading (whose text starts its line).
func (b *builder) atxStart(h *ast.Heading) (int, bool) {
	i := h.Lines().At(0).Start
	for i > 0 && isBlank(b.src[i-1]) {
		i--
	}
	j := i
	for j > 0 && b.src[j-1] == '#' {
		j--
	}
	return j, j < i && i-j == h.Level
}

// afterTab reports whether the blanks right before r include a tab.
func (b *builder) afterTab(r int) bool {
	for i := r - 1; i >= 0 && isBlank(b.src[i]); i-- {
		if b.src[i] == '\t' {
			return true
		}
	}
	return false
}

// blockStartsIn reports whether some block begins in [start, end].
func (b *builder) blockStartsIn(start, end int) bool {
	i := sort.SearchInts(b.blockStarts, start)
	return i < len(b.blockStarts) && b.blockStarts[i] <= end
}

// markerEnd is the end of the list marker at p: "-", "+", "*", or digits
// followed by "." or ")".
func (b *builder) markerEnd(p int) int {
	if p < 0 || p >= len(b.src) {
		return p
	}
	i := p
	for i < len(b.src) && b.src[i] >= '0' && b.src[i] <= '9' {
		i++
	}
	return min(i+1, len(b.src))
}

// container spans a block that holds other blocks: from goldmark's Pos to the
// later of its own first-line marker and its last child.
func (b *builder) container(e *Entry, k kidSpan, markerEnd int) bool {
	p := b.start(e.Node)
	if p < 0 {
		return false
	}
	e.Full = Span{p, max(markerEnd, p)}
	if k.ok {
		e.Full.Start = min(e.Full.Start, k.span.Start)
		e.Full.End = max(e.Full.End, k.span.End)
		e.Inner = k.span
	} else {
		e.Inner = Span{e.Full.End, e.Full.End}
	}
	return true
}

func (b *builder) heading(e *Entry, h *ast.Heading) bool {
	p := b.start(h)
	content, hasContent := b.lines(h)
	if p < 0 {
		return false
	}
	atx := !hasContent && p < len(b.src) && b.src[p] == '#'
	if hasContent {
		_, atx = b.atxStart(h)
	}
	if atx {
		e.Full = Span{p, b.trimRight(p, b.lineEnd(p))}
		if !hasContent {
			at := min(p+h.Level, e.Full.End)
			content = Span{at, at}
		}
		e.Inner = content
		return true
	}
	if !hasContent {
		return false
	}
	// Setext: the underline is the line after the last content line.
	u := b.nextLine(content.End)
	e.Full = Span{min(p, content.Start), b.trimRight(u, b.lineEnd(u))}
	e.Inner = content
	return true
}

func (b *builder) fenced(e *Entry, f *ast.FencedCodeBlock) bool {
	p := b.start(f)
	if p < 0 || p >= len(b.src) {
		return false
	}
	fc := b.src[p]
	run := 0
	for p+run < len(b.src) && b.src[p+run] == fc {
		run++
	}
	if f.Info != nil {
		e.Info, e.HasInfo = Span{f.Info.Segment.Start, f.Info.Segment.Stop}, true
	}
	openEnd := b.trimRight(p, b.lineEnd(p))
	content, hasContent := b.lines(f)
	end := openEnd
	cand := b.nextLine(p)
	if hasContent {
		end = content.End
		cand = b.nextLine(f.Lines().At(f.Lines().Len() - 1).Start)
	}
	if cand < len(b.src) && cand > p {
		le := b.lineEnd(cand)
		if !b.blockStartsIn(cand, le) && b.isCloser(cand, le, fc, run) {
			end = b.trimRight(cand, le)
		}
	}
	e.Full = Span{p, end}
	if hasContent {
		e.Inner = content
	} else {
		at := min(b.nextLine(p), end)
		e.Inner = Span{at, at}
	}
	return true
}

// isCloser reports whether line [start, end) closes a fence of run fc
// characters: an optional container prefix of spaces, tabs and ">", at least
// run fence characters, then only blanks.
func (b *builder) isCloser(start, end int, fc byte, run int) bool {
	i := start
	for i < end && (isBlank(b.src[i]) || b.src[i] == '>') {
		i++
	}
	j := i
	for j < end && b.src[j] == fc {
		j++
	}
	return j-i >= run && b.skipBlank(j) >= end
}

// skipSpace moves i over blanks and line breaks. After a line break it goes
// to where goldmark's next line segment of n's block starts, which is past
// that line's container prefix (quote markers, list indentation).
func (b *builder) skipSpace(n ast.Node, i int) int {
	lines := leafLines(n)
	for i < len(b.src) {
		switch c := b.src[i]; {
		case isBlank(c):
			i++
		case c == '\n':
			i++
			if lines == nil {
				continue
			}
			for j := range lines.Len() {
				if seg := lines.At(j); seg.Start >= i {
					if seg.Start <= b.lineEnd(i) {
						i = seg.Start
					}
					break
				}
			}
		default:
			return i
		}
	}
	return i
}

// leafLines returns the lines of the nearest block holding n (n itself for
// a block).
func leafLines(n ast.Node) *text.Segments {
	for p := n; p != nil; p = p.Parent() {
		if p.Type() == ast.TypeBlock {
			return p.Lines()
		}
	}
	return nil
}

// quoteDepth counts the blockquotes around n.
func quoteDepth(n ast.Node) int {
	d := 0
	for p := n.Parent(); p != nil; p = p.Parent() {
		if p.Kind() == ast.KindBlockquote {
			d++
		}
	}
	return d
}

// destination reads a link destination at i the way goldmark does: "<...>"
// on one line, or a run of non-space bytes with balanced parentheses. It
// returns the destination without angle brackets and the index after it.
func (b *builder) destination(i int) (dest Span, next int, ok bool) {
	if i >= len(b.src) {
		return Span{}, i, false
	}
	if b.src[i] == '<' {
		for j := i + 1; j < len(b.src); j++ {
			switch {
			case b.escaped(j):
				j++
			case b.src[j] == '\n':
				return Span{}, i, false
			case b.src[j] == '>':
				return Span{i + 1, j}, j + 1, true
			}
		}
		return Span{}, i, false
	}
	depth := 0
	j := i
loop:
	for ; j < len(b.src); j++ {
		switch c := b.src[j]; {
		case b.escaped(j):
			j++
		case util.IsSpace(c):
			break loop
		case c == '(':
			depth++
		case c == ')':
			if depth == 0 {
				break loop
			}
			depth--
		}
	}
	return Span{i, j}, j, true
}

// title skips an optional link title at i ("...", '...' or (...)) and
// returns the index after it.
func (b *builder) title(i int) int {
	if i >= len(b.src) {
		return i
	}
	closer := byte(0)
	switch b.src[i] {
	case '"', '\'':
		closer = b.src[i]
	case '(':
		closer = ')'
	default:
		return i
	}
	if c := b.indexFrom(i+1, closer); c >= 0 {
		return c + 1
	}
	return i
}

func (b *builder) link(e *Entry, k kidSpan, open int) bool {
	p := e.Node.Pos()
	if p < 0 {
		return false
	}
	textStart := p + open
	textEnd := textStart
	if k.ok {
		textEnd = max(textEnd, k.span.End)
	}
	closeAt := b.indexFrom(textEnd, ']')
	if closeAt < 0 {
		return false
	}
	e.Inner = Span{textStart, closeAt}
	e.Full = Span{p, closeAt + 1}
	var ref *ast.ReferenceLink
	switch v := e.Node.(type) {
	case *ast.Link:
		ref = v.Reference
	case *ast.Image:
		ref = v.Reference
	}
	i := closeAt + 1
	switch {
	case ref == nil:
		if i >= len(b.src) || b.src[i] != '(' {
			return true
		}
		d, next, ok := b.destination(b.skipSpace(e.Node, i+1))
		if !ok {
			return true
		}
		j := b.skipSpace(e.Node, b.title(b.skipSpace(e.Node, next)))
		if j < len(b.src) && b.src[j] == ')' {
			e.Full.End = j + 1
			e.Dest, e.HasDest = d, true
		}
	case ref.Type == ast.ReferenceLinkFull, ref.Type == ast.ReferenceLinkCollapsed:
		if i < len(b.src) && b.src[i] == '[' {
			if c := b.indexFrom(i+1, ']'); c >= 0 {
				e.Full.End = c + 1
			}
		}
	}
	return true
}

// linkDefinition spans "[label]: destination". Goldmark's lines for a
// definition whose label spans lines cover only its first line, so the end
// is also taken from the label and destination read here.
func (b *builder) linkDefinition(e *Entry) bool {
	s, ok := b.lines(e.Node)
	p := b.start(e.Node)
	if !ok || p < 0 {
		return false
	}
	e.Full = Span{min(p, s.Start), b.trimRight(s.Start, s.End)}
	c := b.indexFrom(p+1, ']')
	if c < 0 || c+1 >= len(b.src) || b.src[c+1] != ':' {
		return false
	}
	e.Inner = Span{p + 1, c}
	e.Full.End = max(e.Full.End, c+2)
	if d, next, ok := b.destination(b.skipSpace(e.Node, c+2)); ok {
		e.Dest, e.HasDest = d, true
		e.Full.End = max(e.Full.End, next)
	}
	return true
}

func (b *builder) table(e *Entry, k kidSpan) bool {
	p := e.Node.Pos()
	header := e.Node.FirstChild()
	if p < 0 || !k.ok || header == nil {
		return false
	}
	// The delimiter row ("|---|:-:|") has no node: it is the line after the header.
	d := b.nextLine(max(header.Pos(), 0))
	e.Full = Span{min(b.skipBlank(p), k.span.Start), max(k.span.End, b.trimRight(d, b.lineEnd(d)))}
	e.Inner = e.Full
	return true
}

func (b *builder) tableCell(e *Entry) bool {
	row := e.Node.Parent()
	if row == nil || row.Pos() < 0 {
		return false
	}
	rowStart := b.skipBlank(row.Pos())
	rowEnd := b.trimRight(rowStart, b.lineEnd(rowStart))
	s, ok := b.lines(e.Node)
	if !ok {
		// A padding cell goldmark adds to a short row: empty, at the row's end.
		e.Full, e.Inner = Span{rowEnd, rowEnd}, Span{rowEnd, rowEnd}
		return true
	}
	// Full is the cell between its pipes: Inner plus the blanks around it.
	e.Inner = s
	start, end := s.Start, s.End
	for start > rowStart && isBlank(b.src[start-1]) {
		start--
	}
	for end < rowEnd && isBlank(b.src[end]) {
		end++
	}
	e.Full = Span{start, end}
	return true
}

func (b *builder) footnote(e *Entry, k kidSpan) bool {
	p := b.start(e.Node)
	c := b.indexFrom(p, ']')
	if p < 0 || c < 0 {
		return false
	}
	labelEnd := min(c+2, len(b.src)) // "]:"
	e.Full = Span{p, labelEnd}
	if k.ok {
		e.Full.End = max(e.Full.End, k.span.End)
		e.Inner = k.span
	} else {
		e.Inner = Span{labelEnd, labelEnd}
	}
	return true
}

func (b *builder) codeSpan(e *Entry, k kidSpan) bool {
	p := e.Node.Pos()
	if p < 0 {
		return false
	}
	run := 0
	for p+run < len(b.src) && b.src[p+run] == '`' {
		run++
	}
	from := p + run
	if k.ok {
		from = max(from, k.span.End)
	}
	for i := from; i < len(b.src); {
		if b.src[i] != '`' {
			i++
			continue
		}
		j := i
		for j < len(b.src) && b.src[j] == '`' {
			j++
		}
		if j-i == run {
			e.Full, e.Inner = Span{p, j}, Span{p + run, i}
			return true
		}
		i = j
	}
	return false
}

// delimited spans emphasis and strikethrough from their content: goldmark's
// Pos for a nested run ("***a***") is the start of the whole run, so the
// delimiters are read from the bytes next to the content instead (past a
// line break if goldmark let one in). level 0 means count the tildes
// (strikethrough takes one or two).
func (b *builder) delimited(e *Entry, k kidSpan, level int) bool {
	if !k.ok {
		return false
	}
	s := k.span
	left, right := s.Start, s.End
	quoted := quoteDepth(e.Node) > 0
	for left > 0 && !isDelim(b.src[left-1]) && (isBlank(b.src[left-1]) || b.src[left-1] == '\n' || (quoted && b.src[left-1] == '>')) {
		left--
	}
	if right < len(b.src) && !isDelim(b.src[right]) {
		if b.src[right] == '\\' && right+1 < len(b.src) && b.src[right+1] == '\n' {
			right++ // a backslash hard break: goldmark's text stops before the "\"
		}
		right = b.skipSpace(e.Node, right)
	}
	if level == 0 {
		// Goldmark pairs runs of unequal length ("~~a~") and splits one
		// run between neighbours ("~a~~b~"), so count at most two tildes,
		// and past the first only up to the siblings' bounds.
		l, r := 0, 0
		for l < 2 && left-l-1 >= 0 && b.src[left-l-1] == '~' && (l == 0 || left-l-1 >= k.lo) {
			l++
		}
		for r < 2 && right+r < len(b.src) && b.src[right+r] == '~' && (r == 0 || right+r < k.hi) {
			r++
		}
		level = min(l, r)
	}
	if level == 0 || left-level < 0 || right+level > len(b.src) {
		return false
	}
	c := b.src[left-1]
	for _, x := range b.src[left-level : left] {
		if x != c {
			return false
		}
	}
	for _, x := range b.src[right : right+level] {
		if x != c {
			return false
		}
	}
	e.Inner = s
	e.Full = Span{left - level, right + level}
	return true
}

func isDelim(c byte) bool { return c == '*' || c == '_' || c == '~' }

func (b *builder) autoLink(e *Entry, a *ast.AutoLink) bool {
	p := a.Pos()
	label := a.Label(b.src)
	if p < 0 || len(label) == 0 {
		return false
	}
	if p < len(b.src) && b.src[p] == '<' {
		d := Span{p + 1, p + 1 + len(label)}
		e.Full, e.Inner, e.Dest, e.HasDest = Span{p, d.End + 1}, d, d, true
		return true
	}
	// Extended autolinks: goldmark's Pos can be the byte before the URL.
	k := bytes.Index(b.src[p:], label)
	if k < 0 {
		return false
	}
	d := Span{p + k, p + k + len(label)}
	e.Full, e.Inner, e.Dest, e.HasDest = d, d, d, true
	return true
}
