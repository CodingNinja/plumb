package gmext

import (
	"bytes"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// Node kinds of the math extensions.
var (
	KindMathBlock  = ast.NewNodeKind("MathBlock")
	KindMathInline = ast.NewNodeKind("InlineMath")
)

// MathBlock is a block of display math: "$$" lines or a ```math fence.
// Lines() holds the content lines. Full runs from the opening marker to the
// end of the closing marker (to the end of the last content line when the
// block is not closed); Inner is the content, from the start of the first
// content line to the end of the last (an empty span right after the opening marker when there are no lines).
type MathBlock struct {
	ast.BaseBlock
	// Fenced is true for a ```math (or ~~~math) fence, false for "$$".
	Fenced bool
	// Closed is true when the closing marker was found.
	Closed      bool
	Full, Inner Span
	fenceChar   byte
	fenceLen    int
	fenceIndent int
	singleLine  bool
	haveInner   bool
}

// Kind implements ast.Node.
func (n *MathBlock) Kind() ast.NodeKind { return KindMathBlock }

// IsRaw implements ast.Node: the content is not parsed as Markdown.
func (n *MathBlock) IsRaw() bool { return true }

// Dump implements ast.Node.
func (n *MathBlock) Dump(source []byte, level int) { ast.DumpHelper(n, source, level, nil, nil) }

// Source returns the math source (the content lines joined).
func (n *MathBlock) Source(src []byte) []byte {
	var b []byte
	for i := range n.Lines().Len() {
		s := n.Lines().At(i)
		b = append(b, s.Value(src)...)
	}
	return bytes.TrimSuffix(b, []byte("\n"))
}

// MathInline is conservative inline math, $...$. It has no children.
// Full includes the dollar signs; Inner is the math source between them.
type MathInline struct {
	ast.BaseInline
	Full, Inner Span
}

// Kind implements ast.Node.
func (n *MathInline) Kind() ast.NodeKind { return KindMathInline }

// Dump implements ast.Node.
func (n *MathInline) Dump(source []byte, level int) { ast.DumpHelper(n, source, level, nil, nil) }

type mathBlockParser struct{}

func (mathBlockParser) Trigger() []byte { return []byte{'$', '`', '~'} }

func (mathBlockParser) CanInterruptParagraph() bool { return true }
func (mathBlockParser) CanAcceptIndentedLine() bool { return false }

func (mathBlockParser) Open(_ ast.Node, reader text.Reader, pc parser.Context) (ast.Node, parser.State) {
	line, seg := reader.PeekLine()
	pos := pc.BlockOffset()
	if pos < 0 || pos >= len(line) {
		return nil, parser.NoChildren
	}
	base := seg.Start - seg.Padding + pos // source offset of line[pos]
	switch line[pos] {
	case '$':
		return openDollar(line, pos, base, seg, reader)
	case '`', '~':
		return openFence(line, pos, base, seg, reader)
	}
	return nil, parser.NoChildren
}

// openDollar opens a "$$" block: a line holding only "$$", or one line
// "$$ x $$" (a body that holds no "$$" itself).
func openDollar(line []byte, pos, base int, _ text.Segment, reader text.Reader) (ast.Node, parser.State) {
	rest := bytes.TrimRight(line[pos:], " \t\r\n")
	if !bytes.HasPrefix(rest, []byte("$$")) || (len(rest) > 2 && rest[2] == '$') {
		return nil, parser.NoChildren
	}
	n := &MathBlock{}
	if len(rest) == 2 {
		n.Full = Span{base, base + 2}
		n.Inner = Span{base + 2, base + 2}
		n.fenceLen = 2
		setPos(n, n.Full)
		reader.AdvanceToEOL()
		return n, parser.NoChildren
	}
	// One-line form: needs a closing "$$" at the end and no other "$$".
	if len(rest) < 5 || !bytes.HasSuffix(rest, []byte("$$")) {
		return nil, parser.NoChildren
	}
	body := rest[2 : len(rest)-2]
	if bytes.Contains(body, []byte("$$")) || len(bytes.TrimSpace(body)) == 0 {
		return nil, parser.NoChildren
	}
	n.singleLine, n.Closed = true, true
	n.Full = Span{base, base + len(rest)}
	n.Inner = Span{base + 2, base + len(rest) - 2}
	n.haveInner = true
	n.Lines().Append(text.NewSegment(n.Inner.Start, n.Inner.End))
	setPos(n, n.Full)
	reader.AdvanceToEOL()
	return n, parser.NoChildren
}

// openFence opens a ```math fence: three or more backticks or tildes whose
// info string starts with the word "math".
func openFence(line []byte, pos, base int, _ text.Segment, reader text.Reader) (ast.Node, parser.State) {
	ch := line[pos]
	i := pos
	for i < len(line) && line[i] == ch {
		i++
	}
	if i-pos < 3 {
		return nil, parser.NoChildren
	}
	info := bytes.TrimSpace(line[i:])
	if ch == '`' && bytes.IndexByte(info, '`') >= 0 {
		return nil, parser.NoChildren
	}
	word := info
	if k := bytes.IndexAny(info, " \t{"); k >= 0 {
		word = info[:k]
	}
	if string(word) != "math" {
		return nil, parser.NoChildren
	}
	n := &MathBlock{Fenced: true, fenceChar: ch, fenceLen: i - pos, fenceIndent: pos}
	n.Full = Span{base, base + (i - pos)}
	n.Inner = Span{n.Full.End, n.Full.End}
	setPos(n, n.Full)
	reader.AdvanceToEOL()
	return n, parser.NoChildren
}

func (mathBlockParser) Continue(node ast.Node, reader text.Reader, _ parser.Context) parser.State {
	n := node.(*MathBlock)
	if n.singleLine {
		return parser.Close
	}
	line, seg := reader.PeekLine()
	w, pos := util.IndentWidth(line, reader.LineOffset())
	if w < 4 && n.closes(line[pos:]) {
		n.Closed = true
		n.Full.End = seg.Start - seg.Padding + pos + n.markerLen(line[pos:])
		reader.AdvanceToEOL()
		return parser.Close
	}
	skip := 0
	if n.Fenced {
		for skip < n.fenceIndent && skip < len(line) && line[skip] == ' ' {
			skip++
		}
	}
	s := text.NewSegment(seg.Start+skip, seg.Stop)
	s.ForceNewline = true
	n.Lines().Append(s)
	end := seg.Stop
	if end > seg.Start && reader.Source()[end-1] == '\n' {
		end--
	}
	if !n.haveInner {
		n.Inner.Start, n.haveInner = s.Start, true
	}
	n.Inner.End = max(end, n.Inner.Start)
	reader.AdvanceToEOL()
	return parser.Continue | parser.NoChildren
}

// closes reports whether rest (a line without its indentation) closes n.
func (n *MathBlock) closes(rest []byte) bool {
	rest = bytes.TrimRight(rest, " \t\r\n")
	if !n.Fenced {
		return string(rest) == "$$"
	}
	k := 0
	for k < len(rest) && rest[k] == n.fenceChar {
		k++
	}
	return k >= n.fenceLen && k == len(rest)
}

// markerLen is the length of the closing marker at the start of rest.
func (n *MathBlock) markerLen(rest []byte) int {
	if !n.Fenced {
		return 2
	}
	k := 0
	for k < len(rest) && rest[k] == n.fenceChar {
		k++
	}
	return k
}

func (mathBlockParser) Close(node ast.Node, _ text.Reader, _ parser.Context) {
	n := node.(*MathBlock)
	if n.Closed {
		return
	}
	// Not closed: the block runs to the end of its last content line, or
	// stays just the opening marker.
	if n.haveInner {
		n.Full.End = n.Inner.End
	}
}

type inlineMathParser struct{}

func (inlineMathParser) Trigger() []byte { return []byte{'$'} }

// Parse applies the conservative rule (decisions/m3a-06-inline-math.md): an
// opening "$" is followed by a non-space, the first later unescaped "$" on
// the same line closes the span, and it must be preceded by a non-space and
// not be followed by a digit. "$5 and $10" is therefore never math. A "$"
// next to another "$" (so "$$" and "$a$$") and a body that holds a backtick
// are not math either.
func (inlineMathParser) Parse(_ ast.Node, block text.Reader, _ parser.Context) ast.Node {
	line, seg := block.PeekLine()
	src := block.Source()
	if len(line) < 3 || line[0] != '$' || isBlank(line[1]) || line[1] == '$' {
		return nil
	}
	if seg.Start > 0 && (src[seg.Start-1] == '$' || escaped(src, seg.Start)) {
		return nil
	}
	for i := 1; i < len(line); i++ {
		switch line[i] {
		case '\n', '\r':
			return nil
		case '`':
			return nil
		case '\\':
			if i+1 < len(line) && line[i+1] == '`' {
				return nil
			}
			i++
		case '$':
			if isBlank(line[i-1]) {
				return nil
			}
			if i+1 < len(line) && (line[i+1] == '$' || (line[i+1] >= '0' && line[i+1] <= '9')) {
				return nil
			}
			n := &MathInline{
				Full:  Span{seg.Start, seg.Start + i + 1},
				Inner: Span{seg.Start + 1, seg.Start + i},
			}
			setPos(n, n.Full)
			block.Advance(i + 1)
			return n
		}
	}
	return nil
}

func isBlank(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }
