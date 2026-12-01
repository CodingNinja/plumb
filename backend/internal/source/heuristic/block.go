package heuristic

import (
	"regexp"
	"strings"

	"plumb.app/backend/internal/source/contract"
)

// maxDeclBytes bounds how far a declaration is followed before it is given up
// as unreadable (S10 bounded work).
const maxDeclBytes = 8 << 10

// extent is where a declaration ends and what its body is.
type extent struct {
	ok       bool
	sigEnd   int  // the signature is [decl start, sigEnd)
	end      int  // the declaration ends here (exclusive)
	open     int  // offset of the "{" that opens the body, or -1
	bodyFrom int  // body bytes [bodyFrom, bodyTo); both -1 when the end is not reliable
	bodyTo   int  //
	scopeEnd int  // where a container frame ends
	hasBlock bool // a block (brace pair, indented suite, or end-matched) was found
}

func noBody(sigEnd, end int) extent {
	return extent{ok: true, sigEnd: sigEnd, end: end, open: -1, bodyFrom: -1, bodyTo: -1, scopeEnd: end}
}

type termKind uint8

const (
	termNone  termKind = iota
	termBlock          // a "{"
	termSemi           // a ";"
	termExpr           // "= expr", "=> expr": the body is an expression
	termEOL            // the statement ended at a line break
)

type term struct {
	kind    termKind
	pos     int // "{", ";", "=" or the end of the declaration
	closeAt int // block: offset of the matching "}", or -1
	arrow   bool
}

// continues reports whether the line break at offset i does not end the
// statement: the line ends in an operator or comma, or the next line goes on
// with a chain, an operator, or (in a signature) a brace or clause.
func (x *run) continues(i int, sig bool) bool {
	j := i - 1
	for j >= 0 && (x.lx.skel[j] == ' ' || x.lx.skel[j] == '\t' || x.lx.skel[j] == '\r') {
		j--
	}
	if j >= 0 {
		switch x.lx.skel[j] {
		case ',', '(', '+', '-', '*', '/', '=', '&', '|', ':', '.', '?', '\\', '<', '[', '{':
			return true
		case '>':
			if j > 0 && (x.lx.skel[j-1] == '-' || x.lx.skel[j-1] == '=') {
				return true
			}
		}
	}
	n := x.nextNonBlank(i)
	if n >= len(x.lx.skel) {
		return false
	}
	rest := x.lx.skel[n:min(len(x.lx.skel), n+12)]
	switch rest[0] {
	case '.', '?', ':', '&', '|', ')', ']':
		return true
	case '{':
		return sig
	}
	if sig {
		for _, p := range []string{"where ", "throws", "rethrows", "async ", "->", "=>", "extends ", "implements ", "= "} {
			if strings.HasPrefix(string(rest), p) {
				return true
			}
		}
	}
	return false
}

// nextNonBlank returns the offset of the first non-space byte after i, across line breaks.
func (x *run) nextNonBlank(i int) int {
	for i < len(x.lx.skel) {
		switch x.lx.skel[i] {
		case ' ', '\t', '\r', '\n':
			i++
		default:
			return i
		}
	}
	return i
}

// trimBack returns i moved back over spaces, but not before from.
func (x *run) trimBack(from, i int) int {
	for i > from && (x.lx.skel[i-1] == ' ' || x.lx.skel[i-1] == '\t' || x.lx.skel[i-1] == '\r' || x.lx.skel[i-1] == '\n') {
		i--
	}
	return i
}

// findTerm scans a declaration's signature from offset from, following
// parentheses and brackets, and reports how it ends.
func (x *run) findTerm(from int, eqBody bool) term {
	skel := x.lx.skel
	if x.budget < 0 {
		return term{}
	}
	limit := min(len(skel), from+maxDeclBytes)
	depth := 0
	seenParen := false
	for i := from; i < limit; i++ {
		if (i-from)&255 == 255 && !x.spend(256) {
			return term{}
		}
		switch c := skel[i]; c {
		case '(', '[':
			seenParen = seenParen || c == '('
			depth++
		case ')', ']':
			depth--
			if depth < 0 {
				return term{}
			}
		case '{':
			if depth == 0 {
				return x.blockTerm(i, false)
			}
		case '}':
			if depth == 0 {
				return term{}
			}
		case ';':
			if depth == 0 {
				return term{kind: termSemi, pos: i}
			}
		case '=':
			if depth != 0 {
				break
			}
			if i+1 < len(skel) && skel[i+1] == '>' {
				j := x.nextNonBlank(i + 2)
				if j < len(skel) && skel[j] == '{' {
					return x.blockTerm(j, true)
				}
				return term{kind: termExpr, pos: i, arrow: true}
			}
			if i+1 < len(skel) && skel[i+1] == '=' {
				i++
			} else if eqBody && seenParen && i > 0 && !strings.ContainsRune("=!<>", rune(skel[i-1])) {
				if j := x.nextNonBlank(i + 1); j < len(skel) && skel[j] == '{' {
					return x.blockTerm(j, false)
				}
				return term{kind: termExpr, pos: i}
			}
		case '\n', '\r':
			if depth == 0 && x.sp.newlineEnds && !x.continues(i, true) {
				return term{kind: termEOL, pos: x.trimBack(from, i)}
			}
		}
	}
	return term{}
}

func (x *run) blockTerm(open int, arrow bool) term {
	if closeAt, ok := x.match[open]; ok {
		return term{kind: termBlock, pos: open, closeAt: closeAt, arrow: arrow}
	}
	return term{kind: termBlock, pos: open, closeAt: -1, arrow: arrow}
}

// stmtEnd returns the end of the statement starting at from: a ";" at the top
// nesting level, or the first line break that does not continue it.
func (x *run) stmtEnd(from int) int {
	skel := x.lx.skel
	if x.budget < 0 {
		return x.trimBack(from, x.lineEndOf(from))
	}
	limit := min(len(skel), from+4*maxDeclBytes)
	depth := 0
	for i := from; i < limit; i++ {
		if (i-from)&255 == 255 && !x.spend(256) {
			return x.trimBack(from, i)
		}
		switch skel[i] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			if depth == 0 {
				return x.trimBack(from, i)
			}
			depth--
		case ';':
			if depth == 0 {
				return i + 1
			}
		case '\n', '\r':
			if depth == 0 && !x.continues(i, false) {
				return x.trimBack(from, i)
			}
		}
	}
	return x.trimBack(from, limit)
}

// braceExtent works out where a brace-language declaration starting at a ends.
func (x *run) braceExtent(a int, h *hit) extent {
	from := a + h.from
	lineEnd := x.lineEndOf(a)
	if h.block == blkNone {
		end := max(x.stmtEnd(from), from)
		return noBody(min(end, lineEnd), end)
	}
	t := x.findTerm(from, x.sp.eqBody)
	if h.arrow && (t.kind == termNone || !t.arrow) {
		return extent{}
	}
	switch t.kind {
	case termBlock:
		if t.closeAt < 0 {
			return extent{ok: true, sigEnd: t.pos, end: x.lineEndOf(t.pos), open: t.pos, bodyFrom: -1, bodyTo: -1, scopeEnd: -1}
		}
		return extent{ok: true, sigEnd: t.pos, end: t.closeAt + 1, open: t.pos, bodyFrom: t.pos, bodyTo: t.closeAt + 1, scopeEnd: t.closeAt + 1, hasBlock: true}
	case termSemi:
		if h.block == blkReq {
			return extent{}
		}
		return noBody(t.pos, t.pos+1)
	case termExpr:
		if h.block == blkReq {
			return extent{}
		}
		w := 1
		if t.arrow {
			w = 2
		}
		return noBody(t.pos, max(x.stmtEnd(t.pos+w), t.pos+w))
	case termEOL:
		if h.block == blkReq {
			return extent{}
		}
		return noBody(t.pos, t.pos)
	case termNone:
	}
	if h.block == blkReq {
		return extent{}
	}
	return noBody(lineEnd, lineEnd)
}

// lineEndOf returns the offset of the end (before the terminator) of the line holding offset at.
func (x *run) lineEndOf(at int) int {
	return x.lineEnd[x.lines.line(at)-1]
}

// indentWidth is the width of the leading whitespace of the line [ls, le), tabs counting to the next multiple of 8.
func (x *run) indentWidth(ls, le int) int {
	w := 0
	for i := ls; i < le; i++ {
		switch x.lx.skel[i] {
		case ' ':
			w++
		case '\t':
			w = (w/8 + 1) * 8
		default:
			return w
		}
	}
	return w
}

// indentExtent finds the end of a Python def or class: the header ends at its
// top-level ":", the suite at the last line indented deeper than the header.
func (x *run) indentExtent(li, a int, h *hit) extent {
	skel := x.lx.skel
	if h.block == blkNone {
		end := max(x.stmtEnd(a+h.from), a+h.from)
		return noBody(min(end, x.lineEnd[li]), end)
	}
	if x.budget < 0 {
		return extent{}
	}
	limit := min(len(skel), a+h.from+4*maxDeclBytes)
	depth := 0
	colon := -1
scan:
	for i := a + h.from; i < limit; i++ {
		if (i-a)&255 == 255 && !x.spend(256) {
			return extent{}
		}
		switch skel[i] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case ':':
			if depth == 0 {
				colon = i
				break scan
			}
		case '\n', '\r':
			if depth == 0 && !x.continues(i, false) {
				return extent{}
			}
		}
	}
	if colon < 0 {
		return extent{}
	}
	declIndent := x.indentWidth(x.lines.starts[li], x.lineEnd[li])
	le := x.lineEndOf(colon)
	if rest := strings.TrimSpace(string(skel[colon+1 : le])); rest != "" {
		end := x.trimBack(colon+1, le)
		return extent{ok: true, sigEnd: colon, end: end, open: -1, bodyFrom: colon + 1, bodyTo: end, scopeEnd: end, hasBlock: true}
	}
	end := colon + 1
	for lj := x.lines.line(colon); lj < x.lines.count(); lj++ {
		ls, e := x.lines.starts[lj], x.lineEnd[lj]
		if !x.spend(e - ls + 1) {
			break
		}
		if strings.TrimSpace(string(skel[ls:e])) == "" {
			continue
		}
		if x.indentWidth(ls, e) <= declIndent {
			break
		}
		end = e
	}
	if end == colon+1 {
		return extent{ok: true, sigEnd: colon, end: end, open: -1, bodyFrom: -1, bodyTo: -1, scopeEnd: end}
	}
	return extent{ok: true, sigEnd: colon, end: end, open: -1, bodyFrom: colon + 1, bodyTo: end, scopeEnd: end, hasBlock: true}
}

var (
	rubyEndless = regexp.MustCompile(`^def\s+[^\s(=]+(?:\([^)]*\))?\s*=\s+\S`)
	rubyLoops   = map[string]bool{"while": true, "until": true, "for": true}
	rubyAlways  = map[string]bool{"class": true, "module": true, "def": true}
	rubyStmt    = map[string]bool{"if": true, "unless": true, "while": true, "until": true, "case": true, "begin": true, "for": true}
)

// endExtent finds the end of a Ruby or Lua construct by counting openers and
// "end" words from the declaration. Without a balanced end the extent is just the declaration line.
func (x *run) endExtent(li, a int, h *hit, line string) extent {
	le := x.lineEnd[li]
	if h.block == blkNone || (x.lang == contract.Ruby && rubyEndless.MatchString(line)) {
		end := max(x.stmtEnd(a+h.from), a+h.from)
		return noBody(min(end, le), end)
	}
	skel := x.lx.skel
	if x.budget < 0 {
		return noBody(le, le)
	}
	limit := min(len(skel), a+64*maxDeclBytes)
	depth := 0
	firstOnLine, loopLine, started := true, false, false
	for i := a; i < limit; {
		if (i-a)&255 == 255 && !x.spend(256) {
			break
		}
		c := skel[i]
		switch {
		case c == '\n' || c == '\r':
			firstOnLine, loopLine = true, false
			i++
		case c == ' ' || c == '\t':
			i++
		case isIdent(c) && c != '$':
			j := i
			for j < len(skel) && isIdent(skel[j]) && skel[j] != '$' {
				j++
			}
			w := string(skel[i:j])
			delta := x.endWord(w, i, j, firstOnLine, &loopLine)
			firstOnLine = false
			i = j
			if delta != 0 {
				depth += delta
				started = started || delta > 0
				if started && depth <= 0 {
					end := j
					return extent{ok: true, sigEnd: le, end: end, open: -1, bodyFrom: min(le, end), bodyTo: end, scopeEnd: end, hasBlock: true}
				}
			}
		default:
			firstOnLine = false
			i++
		}
	}
	return noBody(le, le)
}

// endWord classifies a word of a Ruby or Lua file: +1 opens a block, -1 closes one.
func (x *run) endWord(w string, i, j int, firstOnLine bool, loopLine *bool) int {
	skel := x.lx.skel
	prev, next := byte(0), byte(0)
	if i > 0 {
		prev = skel[i-1]
	}
	if j < len(skel) {
		next = skel[j]
	}
	if x.lang == contract.Lua {
		switch w {
		case "function", "if", "do", "repeat":
			return 1
		case "end", "until":
			return -1
		}
		return 0
	}
	if prev == '.' || prev == '@' || prev == '$' || prev == ':' || next == ':' && (j+1 >= len(skel) || skel[j+1] != ':') {
		return 0
	}
	switch {
	case w == "end":
		return -1
	case w == "def" && rubyEndless.MatchString(string(skel[i:x.lineEndOf(i)])):
		return 0
	case rubyAlways[w]:
		*loopLine = false
		return 1
	case rubyStmt[w] && (firstOnLine || x.afterAssign(i)):
		*loopLine = *loopLine || (firstOnLine && rubyLoops[w])
		return 1
	case w == "do" && !*loopLine:
		return 1
	}
	return 0
}

// afterAssign reports whether the last non-space byte before i is "=", "(" or ",".
func (x *run) afterAssign(i int) bool {
	for j := i - 1; j >= 0; j-- {
		switch x.lx.skel[j] {
		case ' ', '\t':
		case '=', '(', ',':
			return true
		default:
			return false
		}
	}
	return false
}
