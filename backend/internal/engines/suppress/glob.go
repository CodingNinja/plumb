package suppress

import (
	"errors"
	"strings"
	"unicode/utf8"
)

// ErrGlob is wrapped by every glob error.
var ErrGlob = errors.New("suppress: bad glob")

// Glob is a compiled gitignore-style path pattern: "**" matches any number of path segments, "*" and "?" match
// within one segment, "[abc]", "[a-z]" and "[!abc]" match one character, and a backslash escapes the next one. A
// pattern without a slash (apart from a trailing one) matches at any depth; a leading slash anchors it; a trailing
// slash only matches directories, so a file matches through its parents. A pattern that matches a directory covers
// everything below it. There is no regular expression and no negation ("!" at the start is a plain character).
type Glob struct {
	segs []string
}

// CompileGlob parses pattern. An empty pattern, a pattern of only slashes and an unterminated class are errors.
func CompileGlob(pattern string) (*Glob, error) {
	if !utf8.ValidString(pattern) {
		return nil, errors.Join(ErrGlob, errors.New("not valid UTF-8"))
	}
	p := strings.TrimPrefix(pattern, "./")
	anchored := strings.HasPrefix(p, "/")
	p = strings.Trim(p, "/")
	if p == "" {
		return nil, errors.Join(ErrGlob, errors.New("empty pattern"))
	}
	anchored = anchored || strings.Contains(p, "/")
	segs := strings.Split(p, "/")
	if !anchored {
		segs = append([]string{"**"}, segs...)
	}
	// Collapse runs of "**" and validate every segment.
	out := segs[:0:0]
	for _, s := range segs {
		if s == "" {
			continue
		}
		if s == "**" && len(out) > 0 && out[len(out)-1] == "**" {
			continue
		}
		if err := checkSegment(s); err != nil {
			return nil, errors.Join(ErrGlob, err)
		}
		out = append(out, s)
	}
	return &Glob{segs: out}, nil
}

// Match reports whether the repo path (slash separated, no leading slash) is covered by the pattern: the whole path
// or one of its parent directories matches.
func (g *Glob) Match(path string) bool {
	if g == nil || path == "" {
		return false
	}
	parts := strings.Split(strings.Trim(path, "/"), "/")
	// The last segment of a pattern ending in "**" needs something below; a directory prefix match handles the rest.
	for end := len(parts); end >= 1; end-- {
		if matchSegs(g.segs, parts[:end]) {
			return true
		}
	}
	return false
}

func matchSegs(pat, parts []string) bool {
	for len(pat) > 0 {
		if pat[0] == "**" {
			if len(pat) == 1 {
				return len(parts) > 0
			}
			for i := 0; i <= len(parts); i++ {
				if matchSegs(pat[1:], parts[i:]) {
					return true
				}
			}
			return false
		}
		if len(parts) == 0 || !matchSegment(pat[0], parts[0]) {
			return false
		}
		pat, parts = pat[1:], parts[1:]
	}
	return len(parts) == 0
}

// checkSegment validates one segment's classes and escapes.
func checkSegment(s string) error {
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		switch rs[i] {
		case '\\':
			if i+1 >= len(rs) {
				return errors.New("trailing backslash")
			}
			i++
		case '[':
			end, err := classEnd(rs, i)
			if err != nil {
				return err
			}
			i = end
		}
	}
	return nil
}

// classEnd returns the index of the "]" closing the class opened at rs[i].
func classEnd(rs []rune, i int) (int, error) {
	j := i + 1
	if j < len(rs) && (rs[j] == '!' || rs[j] == '^') {
		j++
	}
	first := true
	for ; j < len(rs); j++ {
		switch {
		case rs[j] == '\\':
			j++
		case rs[j] == ']' && !first:
			return j, nil
		}
		first = false
	}
	return 0, errors.New("unterminated character class")
}

// matchSegment matches one path segment against one pattern segment (already validated).
func matchSegment(pat, name string) bool {
	return matchRunes([]rune(pat), []rune(name))
}

func matchRunes(p, n []rune) bool {
	for len(p) > 0 {
		switch p[0] {
		case '*':
			for len(p) > 0 && p[0] == '*' {
				p = p[1:]
			}
			if len(p) == 0 {
				return true
			}
			for i := 0; i <= len(n); i++ {
				if matchRunes(p, n[i:]) {
					return true
				}
			}
			return false
		case '?':
			if len(n) == 0 {
				return false
			}
			p, n = p[1:], n[1:]
		case '[':
			if len(n) == 0 {
				return false
			}
			end, err := classEnd(p, 0)
			if err != nil || !classHas(p[1:end], n[0]) {
				return false
			}
			p, n = p[end+1:], n[1:]
		default:
			lit := p[0]
			if lit == '\\' && len(p) > 1 {
				p = p[1:]
				lit = p[0]
			}
			if len(n) == 0 || n[0] != lit {
				return false
			}
			p, n = p[1:], n[1:]
		}
	}
	return len(n) == 0
}

// classHas reports whether r is in the class body (between the brackets).
func classHas(body []rune, r rune) bool {
	negate := false
	if len(body) > 0 && (body[0] == '!' || body[0] == '^') {
		negate, body = true, body[1:]
	}
	in := false
	for i := 0; i < len(body); i++ {
		lo := body[i]
		if lo == '\\' && i+1 < len(body) {
			i++
			lo = body[i]
		}
		hi := lo
		if i+2 < len(body) && body[i+1] == '-' {
			hi = body[i+2]
			if hi == '\\' && i+3 < len(body) {
				hi = body[i+3]
				i++
			}
			i += 2
		}
		if lo <= r && r <= hi {
			in = true
		}
	}
	return in != negate
}
