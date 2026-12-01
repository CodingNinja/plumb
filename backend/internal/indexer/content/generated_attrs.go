package content

import (
	"bufio"
	"bytes"
	"path"
	"strings"
)

// linguistAttr is the one attribute the pass reads.
const linguistAttr = "linguist-generated"

// attrState is the state of linguist-generated for a path.
type attrState int

const (
	attrUnspecified attrState = iota
	attrSet
	attrUnset
)

// attrRule is one .gitattributes line that mentions linguist-generated.
type attrRule struct {
	segs     []string // the pattern split on "/", "**" kept as its own segment
	anchored bool     // the pattern holds a "/" (other than a trailing one): it matches from the file's directory
	state    attrState
}

// attrFile holds the rules of one .gitattributes file and the directory it sits in ("" for the root).
type attrFile struct {
	dir   string
	rules []attrRule
}

// parseAttrFile reads the supported subset of the gitattributes syntax (decisions/m3b-19-gitattributes.md): lines
// "pattern attr...", comments, blank lines; the attribute forms linguist-generated, -linguist-generated,
// !linguist-generated, linguist-generated=true and linguist-generated=false. Macro lines "[attr]", quoted
// patterns and patterns ending in "/" are skipped, as git skips patterns ending in "/".
func parseAttrFile(dir string, data []byte) attrFile {
	f := attrFile{dir: dir}
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == '#' || line[0] == '"' || strings.HasPrefix(line, "[attr]") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		pat := fields[0]
		if strings.HasSuffix(pat, "/") {
			continue
		}
		state, ok := attrStateOf(fields[1:])
		if !ok {
			continue
		}
		anchored := strings.Contains(pat, "/")
		pat = strings.TrimPrefix(pat, "/")
		f.rules = append(f.rules, attrRule{segs: strings.Split(pat, "/"), anchored: anchored, state: state})
	}
	return f
}

// attrStateOf returns the state the attribute list gives linguist-generated; the last mention wins.
func attrStateOf(attrs []string) (attrState, bool) {
	state, found := attrUnspecified, false
	for _, a := range attrs {
		switch a {
		case linguistAttr, linguistAttr + "=true":
			state, found = attrSet, true
		case "-" + linguistAttr, linguistAttr + "=false":
			state, found = attrUnset, true
		case "!" + linguistAttr:
			state, found = attrUnspecified, true
		}
	}
	return state, found
}

// attrMatcher decides linguist-generated for paths from a set of .gitattributes files.
type attrMatcher struct {
	files []attrFile // ordered by depth, shallowest first
}

// newAttrMatcher orders files so that deeper files are applied later and win.
func newAttrMatcher(files []attrFile) *attrMatcher {
	m := &attrMatcher{files: append([]attrFile(nil), files...)}
	// Stable insertion by depth keeps equal-depth files in the order given.
	for i := 1; i < len(m.files); i++ {
		for j := i; j > 0 && depth(m.files[j].dir) < depth(m.files[j-1].dir); j-- {
			m.files[j], m.files[j-1] = m.files[j-1], m.files[j]
		}
	}
	return m
}

func depth(dir string) int {
	if dir == "" {
		return 0
	}
	return strings.Count(dir, "/") + 1
}

// Generated reports whether p is linguist-generated: the last matching rule of the deepest .gitattributes file
// that mentions the path decides, and later lines of one file win over earlier ones.
func (m *attrMatcher) Generated(p string) bool {
	state := attrUnspecified
	for i := range m.files {
		f := &m.files[i]
		rel, ok := relTo(f.dir, p)
		if !ok {
			continue
		}
		for j := range f.rules {
			r := &f.rules[j]
			if r.matches(rel) {
				state = r.state
			}
		}
	}
	return state == attrSet
}

// relTo returns p relative to dir, when p lies below it.
func relTo(dir, p string) (string, bool) {
	if dir == "" {
		return p, true
	}
	if strings.HasPrefix(p, dir+"/") {
		return p[len(dir)+1:], true
	}
	return "", false
}

func (r *attrRule) matches(rel string) bool {
	if !r.anchored {
		return globSeg(r.segs[0], path.Base(rel))
	}
	return globSegs(r.segs, strings.Split(rel, "/"))
}

// globSegs matches pattern segments against path segments; "**" matches zero or more whole segments, except that
// a trailing "**" needs at least one (it matches what is inside a directory, as in gitignore).
func globSegs(pat, segs []string) bool {
	for len(pat) > 0 {
		if pat[0] == "**" {
			rest := pat[1:]
			if len(rest) == 0 {
				return len(segs) > 0
			}
			for i := 0; i <= len(segs); i++ {
				if globSegs(rest, segs[i:]) {
					return true
				}
			}
			return false
		}
		if len(segs) == 0 || !globSeg(pat[0], segs[0]) {
			return false
		}
		pat, segs = pat[1:], segs[1:]
	}
	return len(segs) == 0
}

// globSeg matches one path segment with *, ?, [set] (with ! or ^ negation and ranges) and backslash escapes.
func globSeg(pat, s string) bool {
	px, sx := 0, 0
	nextPx, nextSx := -1, -1
	for px < len(pat) || sx < len(s) {
		if px < len(pat) {
			switch c := pat[px]; c {
			case '*':
				nextPx, nextSx = px, sx+1
				px++
				continue
			case '?':
				if sx < len(s) {
					px++
					sx++
					continue
				}
			case '[':
				if sx < len(s) {
					if ok, n := matchClass(pat[px:], s[sx]); n > 0 {
						if ok {
							px += n
							sx++
							continue
						}
					} else if s[sx] == '[' {
						px++
						sx++
						continue
					}
				}
			case '\\':
				if px+1 < len(pat) {
					if sx < len(s) && s[sx] == pat[px+1] {
						px += 2
						sx++
						continue
					}
					break
				}
				fallthrough
			default:
				if sx < len(s) && s[sx] == c {
					px++
					sx++
					continue
				}
			}
		}
		if nextSx > 0 && nextSx <= len(s) {
			px, sx = nextPx, nextSx
			continue
		}
		return false
	}
	return true
}

// matchClass matches b against the class at the start of pat ("[...]"). It returns the class length, or 0 when the
// class is not closed (the "[" is then a literal).
func matchClass(pat string, b byte) (matched bool, n int) {
	i := 1
	negate := false
	if i < len(pat) && (pat[i] == '!' || pat[i] == '^') {
		negate = true
		i++
	}
	first := true
	for i < len(pat) {
		c := pat[i]
		if c == ']' && !first {
			return matched != negate, i + 1
		}
		first = false
		if c == '\\' && i+1 < len(pat) {
			i++
			c = pat[i]
		}
		if i+2 < len(pat) && pat[i+1] == '-' && pat[i+2] != ']' {
			hi := pat[i+2]
			if c <= b && b <= hi {
				matched = true
			}
			i += 3
			continue
		}
		if c == b {
			matched = true
		}
		i++
	}
	return false, 0
}
