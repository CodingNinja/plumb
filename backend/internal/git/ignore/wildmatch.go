package ignore

import "strings"

// A compiled glob. It follows git's wildmatch with WM_PATHNAME (the mode gitignore uses): ? and [...] never match a
// slash, * matches any run of non-slash bytes, and ** matches slashes when it is a whole path element.

type tokKind uint8

const (
	tokLit    tokKind = iota // one literal byte
	tokAny                   // ?
	tokStar                  // * (a run of non-slash bytes, possibly empty)
	tokDEnter                // arrival at a ** that is a whole path element (consumes nothing)
	tokDLoop                 // the ** itself: any bytes, slashes included
	tokClass                 // [...]
	tokNever                 // malformed: the pattern matches nothing
)

type token struct {
	kind tokKind
	lit  byte
	// zeroDirs is set on tokDEnter when the next pattern byte is '/': "**/" may also match nothing at all, so
	// "**/x" matches "x" and "a/**/b" matches "a/b".
	zeroDirs bool
	class    *class
}

type classItem struct {
	lo, hi byte   // a byte or an inclusive range
	named  string // a [:name:] class, when set
}

type class struct {
	negate bool
	items  []classItem
}

// glob is a compiled pattern.
type glob struct {
	toks []token
	// lit is set (and used) when the pattern has no wildcard at all: then the glob is an exact string.
	lit   string
	isLit bool
	never bool
	nToks int
}

func compileGlob(p string) *glob {
	g := &glob{}
	i := 0
	for i < len(p) {
		switch c := p[i]; c {
		case '\\':
			if i+1 >= len(p) {
				g.toks = append(g.toks, token{kind: tokNever})
				i++
				continue
			}
			g.toks = append(g.toks, token{kind: tokLit, lit: p[i+1]})
			i += 2
		case '?':
			g.toks = append(g.toks, token{kind: tokAny})
			i++
		case '*':
			j := i
			for j < len(p) && p[j] == '*' {
				j++
			}
			whole := (i == 0 || p[i-1] == '/') &&
				(j == len(p) || p[j] == '/' || (p[j] == '\\' && j+1 < len(p) && p[j+1] == '/'))
			if j-i >= 2 && whole {
				g.toks = append(g.toks, token{kind: tokDEnter, zeroDirs: j < len(p) && p[j] == '/'}, token{kind: tokDLoop})
			} else {
				g.toks = append(g.toks, token{kind: tokStar})
			}
			i = j
		case '[':
			cl, next, ok := parseClass(p, i)
			if !ok {
				g.toks = append(g.toks, token{kind: tokNever})
				i = len(p)
				continue
			}
			g.toks = append(g.toks, token{kind: tokClass, class: cl})
			i = next
		default:
			g.toks = append(g.toks, token{kind: tokLit, lit: c})
			i++
		}
	}
	g.nToks = len(g.toks)
	lit := make([]byte, 0, len(g.toks))
	g.isLit = true
	for _, t := range g.toks {
		switch t.kind {
		case tokLit:
			lit = append(lit, t.lit)
		case tokNever:
			g.never = true
			g.isLit = false
		case tokAny, tokStar, tokDEnter, tokDLoop, tokClass:
			g.isLit = false
		}
	}
	if g.isLit {
		g.lit = string(lit)
	}
	return g
}

// parseClass parses the bracket expression starting at p[i] == '['. It returns the class, the index after the
// closing ']', and false when the expression is malformed (git then matches nothing).
func parseClass(p string, i int) (cl *class, next int, ok bool) {
	cl = &class{}
	j := i + 1
	if j < len(p) && (p[j] == '!' || p[j] == '^') {
		cl.negate = true
		j++
	}
	var prev byte
	first := true
	for {
		if j >= len(p) {
			return nil, 0, false
		}
		c := p[j]
		if c == ']' && !first {
			return cl, j + 1, true
		}
		first = false
		switch {
		case c == '\\':
			j++
			if j >= len(p) {
				return nil, 0, false
			}
			cl.items = append(cl.items, classItem{lo: p[j], hi: p[j]})
			prev = p[j]
			j++
		case c == '-' && prev != 0 && j+1 < len(p) && p[j+1] != ']':
			j++
			hi := p[j]
			if hi == '\\' {
				j++
				if j >= len(p) {
					return nil, 0, false
				}
				hi = p[j]
			}
			// The range replaces the single byte recorded for prev.
			cl.items[len(cl.items)-1].hi = hi
			prev = 0
			j++
		case c == '[' && j+1 < len(p) && p[j+1] == ':':
			end := strings.IndexByte(p[j+2:], ']')
			if end < 0 {
				return nil, 0, false
			}
			end += j + 2 // index of the first ']' after "[:"
			if end > j+2 && p[end-1] == ':' {
				name := p[j+2 : end-1]
				if !knownClass(name) {
					return nil, 0, false
				}
				cl.items = append(cl.items, classItem{named: name})
				prev = 0
				j = end + 1
				continue
			}
			// "[:" that does not close as a class: the '[' is an ordinary member.
			cl.items = append(cl.items, classItem{lo: '[', hi: '['})
			prev = '['
			j++
		default:
			cl.items = append(cl.items, classItem{lo: c, hi: c})
			prev = c
			j++
		}
	}
}

func knownClass(name string) bool {
	switch name {
	case "alnum", "alpha", "blank", "cntrl", "digit", "graph", "lower", "print", "punct", "space", "upper", "xdigit":
		return true
	default:
		return false
	}
}

func inNamed(name string, c byte) bool {
	switch name {
	case "alnum":
		return isAlpha(c) || isDigit(c)
	case "alpha":
		return isAlpha(c)
	case "blank":
		return c == ' ' || c == '\t'
	case "cntrl":
		return c < 0x20 || c == 0x7f
	case "digit":
		return isDigit(c)
	case "graph":
		return c > 0x20 && c < 0x7f
	case "lower":
		return c >= 'a' && c <= 'z'
	case "print":
		return c >= 0x20 && c < 0x7f
	case "punct":
		return c > 0x20 && c < 0x7f && !isAlpha(c) && !isDigit(c)
	case "space":
		return c == ' ' || (c >= '\t' && c <= '\r')
	case "upper":
		return c >= 'A' && c <= 'Z'
	case "xdigit":
		return isDigit(c) || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
	default:
		return false
	}
}

func isAlpha(c byte) bool { return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') }
func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func lower(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + ('a' - 'A')
	}
	return c
}

func upper(c byte) byte {
	if c >= 'a' && c <= 'z' {
		return c - ('a' - 'A')
	}
	return c
}

func (cl *class) hasExact(c byte) bool {
	for _, it := range cl.items {
		if it.named != "" {
			if inNamed(it.named, c) {
				return true
			}
			continue
		}
		if c >= it.lo && c <= it.hi {
			return true
		}
	}
	return false
}

func (cl *class) matches(c byte, fold bool) bool {
	m := cl.hasExact(c)
	if !m && fold {
		m = cl.hasExact(lower(c)) || cl.hasExact(upper(c))
	}
	return m != cl.negate
}

// match reports whether text matches the glob in full. It simulates the pattern as an automaton over text, so the
// cost is bounded by len(text)*len(pattern) whatever the wildcards.
func (g *glob) match(text string, fold bool) bool {
	if g.never {
		return false
	}
	if g.isLit && !fold {
		return g.lit == text
	}
	n := g.nToks
	cur := make([]bool, n+2)
	next := make([]bool, n+2)
	cur[0] = true
	g.closure(cur)
	for i := range len(text) {
		c := text[i]
		clear(next)
		any := false
		for k := range n {
			if !cur[k] {
				continue
			}
			t := &g.toks[k]
			switch t.kind {
			case tokLit:
				if t.lit == c || (fold && lower(t.lit) == lower(c)) {
					next[k+1], any = true, true
				}
			case tokAny:
				if c != '/' {
					next[k+1], any = true, true
				}
			case tokStar:
				if c != '/' {
					next[k], any = true, true
				}
			case tokDLoop:
				next[k], any = true, true
			case tokDEnter:
			case tokClass:
				if c != '/' && t.class.matches(c, fold) {
					next[k+1], any = true, true
				}
			case tokNever:
			}
		}
		if !any {
			return false
		}
		g.closure(next)
		cur, next = next, cur
	}
	return cur[n]
}

// closure adds the states reachable without consuming a byte: * and ** may match nothing, and "**/" may match
// nothing including its slash (only on arrival at it: inside the ** a later slash must be matched for real).
func (g *glob) closure(set []bool) {
	for k := range g.nToks {
		if !set[k] {
			continue
		}
		switch t := &g.toks[k]; t.kind {
		case tokStar:
			set[k+1] = true
		case tokDEnter:
			set[k+1] = true
			if t.zeroDirs {
				set[k+3] = true // skip the ** and the slash that follows it
			}
		case tokDLoop:
			set[k+1] = true
		case tokLit, tokAny, tokClass, tokNever:
		}
	}
}
