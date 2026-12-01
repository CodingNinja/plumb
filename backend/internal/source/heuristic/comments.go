package heuristic

import (
	"regexp"
	"strings"

	"plumb.app/backend/internal/source/contract"
)

// comment is one comment, or a run of adjacent line comments merged into one.
type comment struct {
	start, end int
	style      string // the opening marker: "///", "//!", "//", "#", "--", "---", "/**", "/*!", "/*", "--[[", "=begin" or `"""`
	kind       contract.CommentKind
	text       string
	documents  string
}

// lineStyles are the markers of line comments, which merge when adjacent.
var lineStyles = map[string]bool{"///": true, "//!": true, "//": true, "#": true, "--": true, "---": true}

// innerDocStyles document their enclosing item (Rust //! and /*!), never the next one.
var innerDocStyles = map[string]bool{"//!": true, "/*!": true}

func commentStyle(raw []byte) string {
	s := string(raw)
	switch {
	case strings.HasPrefix(s, "///") && !strings.HasPrefix(s, "////"):
		return "///"
	case strings.HasPrefix(s, "//!"):
		return "//!"
	case strings.HasPrefix(s, "//"):
		return "//"
	case strings.HasPrefix(s, "#"):
		return "#"
	case strings.HasPrefix(s, "---") && !strings.HasPrefix(s, "----"):
		return "---"
	case strings.HasPrefix(s, "--"):
		return "--"
	case strings.HasPrefix(s, "/**") && !strings.HasPrefix(s, "/**/") && !strings.HasPrefix(s, "/***"):
		return "/**"
	case strings.HasPrefix(s, "/*!"):
		return "/*!"
	default:
		return "/*"
	}
}

// mergeKey makes Lua's "---" doc lines and "--" lines one run.
func mergeKey(style string) string {
	if style == "---" {
		return "--"
	}
	return style
}

func styleKind(style string) contract.CommentKind {
	switch style {
	case "///", "//!", "/**", "/*!", "---", `"""`:
		return contract.CommentDoc
	case "//", "#", "--":
		return contract.CommentLine
	default:
		return contract.CommentBlock
	}
}

// ownLine reports whether only spaces and tabs precede byte offset at on its line.
func ownLine(src []byte, at int) bool {
	for i := at - 1; i >= 0; i-- {
		switch src[i] {
		case ' ', '\t':
		case '\n', '\r':
			return true
		default:
			return false
		}
	}
	return true
}

// mergeComments joins runs of adjacent line comments (same marker, same
// column, consecutive lines, each on a line of its own) and cleans their text.
func mergeComments(src []byte, lines lineIndex, raw []rawComment) []comment {
	out := make([]comment, 0, len(raw))
	for i := 0; i < len(raw); {
		c := comment{start: raw[i].start, end: raw[i].end, style: raw[i].style}
		parts := []string{string(src[c.start:c.end])}
		j := i + 1
		if lineStyles[c.style] && ownLine(src, c.start) {
			col := lines.rangeOf(c.start, c.end).Col
			for j < len(raw) {
				next := raw[j]
				prevLine := lines.rangeOf(c.start, c.end).EndLine
				r := lines.rangeOf(next.start, next.end)
				if mergeKey(next.style) != mergeKey(c.style) || r.StartLine != prevLine+1 || r.Col != col || !ownLine(src, next.start) {
					break
				}
				parts = append(parts, string(src[next.start:next.end]))
				c.end = next.end
				j++
			}
		}
		c.kind = styleKind(c.style)
		c.text = cleanComment(c.style, parts)
		out = append(out, c)
		i = j
	}
	return out
}

var (
	luaOpen  = regexp.MustCompile(`^--\[=*\[`)
	luaClose = regexp.MustCompile(`\]=*\]$`)
)

// cleanComment strips the comment markers and the common indentation.
func cleanComment(style string, parts []string) string {
	switch {
	case style == `"""`:
		return cleanDocstring(parts[0])
	case lineStyles[style]:
		lines := make([]string, len(parts))
		for i, p := range parts {
			p = strings.TrimSpace(p)
			lines[i] = strings.TrimPrefix(p, commentStyle([]byte(p)))
		}
		return trimBlank(dedent(lines))
	case style == "=begin":
		lines := splitLines(parts[0])
		lines[0] = strings.TrimSpace(strings.TrimPrefix(lines[0], "=begin"))
		if n := len(lines); n > 1 && strings.HasPrefix(lines[n-1], "=end") {
			lines = lines[:n-1]
		}
		return trimBlank(append([]string{lines[0]}, dedent(lines[1:])...))
	case style == "--[[":
		body := luaClose.ReplaceAllString(luaOpen.ReplaceAllString(parts[0], ""), "")
		lines := splitLines(body)
		return trimBlank(append([]string{strings.TrimSpace(lines[0])}, dedent(lines[1:])...))
	default:
		body := strings.TrimSuffix(strings.TrimPrefix(parts[0], style), "*/")
		lines := splitLines(body)
		for i := 1; i < len(lines); i++ {
			if rest, ok := strings.CutPrefix(strings.TrimLeft(lines[i], " \t"), "*"); ok {
				lines[i] = rest
			}
		}
		// The first line follows the marker, so its indentation is not the block's.
		return trimBlank(append([]string{strings.TrimSpace(lines[0])}, dedent(lines[1:])...))
	}
}

// cleanDocstring removes a Python string's prefix and quotes and trims it as
// PEP 257 describes.
func cleanDocstring(raw string) string {
	s := strings.TrimLeft(raw, "rRuUbBfF")
	for _, q := range []string{`"""`, `'''`, `"`, `'`} {
		if strings.HasPrefix(s, q) && strings.HasSuffix(s, q) && len(s) >= 2*len(q) {
			s = s[len(q) : len(s)-len(q)]
			break
		}
	}
	lines := splitLines(s)
	return trimBlank(append([]string{strings.TrimSpace(lines[0])}, dedent(lines[1:])...))
}

func splitLines(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return strings.Split(s, "\n")
}

// dedent removes trailing spaces and the common leading whitespace of the
// non-blank lines.
func dedent(lines []string) []string {
	indent := -1
	out := make([]string, len(lines))
	for i, l := range lines {
		l = strings.TrimRight(l, " \t")
		out[i] = l
		if l == "" {
			continue
		}
		n := len(l) - len(strings.TrimLeft(l, " \t"))
		if indent < 0 || n < indent {
			indent = n
		}
	}
	for i, l := range out {
		if indent > 0 && len(l) >= indent {
			out[i] = l[indent:]
		}
	}
	return out
}

// trimBlank drops leading and trailing blank lines and joins the rest.
func trimBlank(lines []string) string {
	for len(lines) > 0 && lines[0] == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}
