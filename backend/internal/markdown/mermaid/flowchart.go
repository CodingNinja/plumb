package mermaid

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Statement keywords that carry no nodes.
var flowSkip = map[string]bool{
	"end": true, "style": true, "classdef": true, "class": true, "click": true,
	"linkstyle": true, "direction": true, "accdescr": true, "acctitle": true,
}

var (
	// "-- text -->", "== text ==>", "-. text .->" (and their open-ended forms).
	edgeText = regexp.MustCompile(`^[<ox]?(?:--|==|-\.)[ \t]+(.+?)[ \t]+(?:-{2,}[>ox-]?|={2,}>?|\.+-+>?)`)
	// "-->", "---", "-.->", "==>", "<-->", "--o", "~~~".
	edgePlain = regexp.MustCompile(`^[<ox]?(?:-\.+-+>?|-{2,}[>ox-]?|={2,}>?|~{3,})`)
)

// shapes lists node shape delimiters, longest opener first.
var shapes = [][2]string{
	{"(((", ")))"},
	{"((", "))"},
	{"([", "])"},
	{"[(", ")]"},
	{"[[", "]]"},
	{"{{", "}}"},
	{"[/", "/]"},
	{"[\\", "\\]"},
	{"[/", "\\]"},
	{"[\\", "/]"},
	{"[", "]"},
	{"(", ")"},
	{"{", "}"},
	{">", "]"},
}

func (b *builder) flowchart(s string, pos int) {
	for pos < len(s) {
		end := lineEnd(s, pos)
		b.flowLine(s, pos, end)
		pos = end + 1
	}
}

func (b *builder) flowLine(s string, lo, hi int) {
	line := s[lo:hi]
	if t := strings.TrimSpace(line); strings.HasPrefix(t, "%%") {
		return
	}
	i := 0
	for i < len(line) {
		i = skipSpace(line, i)
		if i >= len(line) {
			return
		}
		if line[i] == ';' {
			i++
			continue
		}
		if strings.HasPrefix(line[i:], "%%") {
			return
		}
		i = b.statement(line, i, lo)
	}
}

func skipSpace(s string, i int) int {
	for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\r') {
		i++
	}
	return i
}

// statement parses one chain "A & B --> C" starting at i and returns the
// index after it (at ';' or the end of the line). Unknown text is skipped.
func (b *builder) statement(line string, i, base int) int {
	word := line[i:]
	if j := strings.IndexAny(word, " \t;"); j >= 0 {
		word = word[:j]
	}
	lw := strings.ToLower(word)
	if flowSkip[lw] {
		return skipToSemicolon(line, i)
	}
	if lw == "subgraph" {
		return skipToSemicolon(line, i)
	}
	for {
		j, ok := b.nodeGroup(line, i, base)
		if !ok {
			return skipToSemicolon(line, max(i, j))
		}
		j = skipSpace(line, j)
		if j >= len(line) || line[j] == ';' {
			return j
		}
		k, ok := b.edgeAt(line, j, base)
		if !ok {
			return skipToSemicolon(line, j)
		}
		i = skipSpace(line, k)
	}
}

func skipToSemicolon(line string, i int) int {
	if j := strings.IndexByte(line[i:], ';'); j >= 0 {
		return i + j
	}
	return len(line)
}

// nodeGroup parses "A", "A[text]" and "A & B" lists.
func (b *builder) nodeGroup(line string, i, base int) (int, bool) {
	for {
		j, ok := b.parseNode(line, i, base)
		if !ok {
			return j, false
		}
		k := skipSpace(line, j)
		if k < len(line) && line[k] == '&' {
			i = skipSpace(line, k+1)
			continue
		}
		return j, true
	}
}

func isIDRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

// parseNode parses an id, an optional shape with text, ":::class" and "@{...}".
func (b *builder) parseNode(line string, i, base int) (int, bool) {
	j := i
	for j < len(line) {
		r, n := utf8.DecodeRuneInString(line[j:])
		if !isIDRune(r) {
			break
		}
		j += n
	}
	if j == i {
		return i, false
	}
	id := line[i:j]
	label := ""
	if j < len(line) {
		if line[j] == '@' && j+1 < len(line) && line[j+1] == '{' {
			if e := strings.IndexByte(line[j:], '}'); e >= 0 {
				j += e + 1
			}
		} else if strings.ContainsRune("[({>", rune(line[j])) {
			if body, e, ok := bracketBody(line, j); ok {
				label = shapeLabel(body)
				j = e
			}
		}
	}
	if strings.HasPrefix(line[j:], ":::") {
		j += 3
		for j < len(line) && isIDByte(line[j]) {
			j++
		}
	}
	b.add(RoleNode, id, label, base+i)
	return j, true
}

func isIDByte(c byte) bool {
	return c == '_' || c == '-' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// bracketBody returns the text from the opener at i through its balancing
// closer and the index after it. Quoted text may hold brackets.
func bracketBody(line string, i int) (string, int, bool) {
	depth, quoted := 0, false
	start := i
	if line[i] == '>' { // asymmetric shape ">text]" has no opening bracket
		depth, start = 1, i+1
	}
	for j := start; j < len(line); j++ {
		c := line[j]
		switch {
		case c == '"':
			quoted = !quoted
		case quoted:
		case c == '[' || c == '(' || c == '{':
			depth++
		case c == ']' || c == ')' || c == '}':
			depth--
			if depth == 0 {
				return line[i : j+1], j + 1, true
			}
		}
	}
	return "", i, false
}

// shapeLabel strips the shape delimiters and quotes from "[text]".
func shapeLabel(body string) string {
	for _, sh := range shapes {
		if strings.HasPrefix(body, sh[0]) && strings.HasSuffix(body, sh[1]) && len(body) >= len(sh[0])+len(sh[1]) {
			text, _ := unquote(body[len(sh[0]) : len(body)-len(sh[1])])
			return text
		}
	}
	return ""
}

// edgeAt parses an arrow with its optional label at i.
func (b *builder) edgeAt(line string, i, base int) (int, bool) {
	rest := line[i:]
	var end int
	if m := edgeText.FindStringSubmatchIndex(rest); m != nil {
		text, d := unquote(rest[m[2]:m[3]])
		b.edge(text, base+i+m[2]+d)
		return i + m[1], true
	}
	m := edgePlain.FindStringIndex(rest)
	if m == nil {
		return i, false
	}
	end = i + m[1]
	j := skipSpace(line, end)
	if j < len(line) && line[j] == '|' {
		if e := strings.IndexByte(line[j+1:], '|'); e >= 0 {
			text, d := unquote(line[j+1 : j+1+e])
			b.edge(text, base+j+1+d)
			end = j + 1 + e + 1
		}
	}
	return end, true
}
