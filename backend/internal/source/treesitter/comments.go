//go:build cgo

package treesitter

import (
	"context"
	"strings"

	ts "github.com/tree-sitter/go-tree-sitter"

	"plumb.app/backend/internal/source/contract"
)

// comment is one comment, or a run of adjacent line comments merged into one.
type comment struct {
	start, end int
	style      string // the opening marker: "///", "//!", "//", "#", "/**", "/*!", "/*", or `"""` for a docstring
	kind       contract.CommentKind
	text       string
	documents  string
}

// commentNodeKinds are the comment node types of each grammar.
var commentNodeKinds = map[string]bool{
	"comment": true, "multiline_comment": true, "line_comment": true, "block_comment": true,
}

// lineStyles are the markers of line comments, which merge when adjacent.
var lineStyles = map[string]bool{"///": true, "//!": true, "//": true, "#": true}

// innerDocStyles document their enclosing item (Rust //! and /*!), never the next one.
var innerDocStyles = map[string]bool{"//!": true, "/*!": true}

func commentStyle(raw string) string {
	switch {
	case strings.HasPrefix(raw, "///") && !strings.HasPrefix(raw, "////"):
		return "///"
	case strings.HasPrefix(raw, "//!"):
		return "//!"
	case strings.HasPrefix(raw, "//"):
		return "//"
	case strings.HasPrefix(raw, "#"):
		return "#"
	case strings.HasPrefix(raw, "/**") && !strings.HasPrefix(raw, "/**/") && !strings.HasPrefix(raw, "/***"):
		return "/**"
	case strings.HasPrefix(raw, "/*!"):
		return "/*!"
	default:
		return "/*"
	}
}

func styleKind(style string) contract.CommentKind {
	switch style {
	case "///", "//!", "/**", "/*!", `"""`:
		return contract.CommentDoc
	case "//", "#":
		return contract.CommentLine
	default:
		return contract.CommentBlock
	}
}

// comments walks the tree for comment nodes (and Python docstrings), merges
// adjacent line comments and cleans their text.
func (x *extraction) comments(ctx context.Context) ([]comment, error) {
	cursor := x.root.Walk()
	defer cursor.Close()
	var raw []comment
	visited := 0
	for {
		n := cursor.Node()
		visited++
		if visited%cancelEvery == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		descend := true
		switch {
		case commentNodeKinds[n.Kind()]:
			// Some grammars (Rust doc comments) include the line break.
			text := strings.TrimRight(x.text(n), " \t\r\n")
			start := int(n.StartByte())
			raw = append(raw, comment{start: start, end: start + len(text), style: commentStyle(text), text: text})
			descend = false
		case x.g.spec.lang == contract.Python && isDocstring(n):
			raw = append(raw, comment{start: int(n.StartByte()), end: int(n.EndByte()), style: `"""`, text: x.text(n)})
			descend = false
		}
		if descend && cursor.GotoFirstChild() {
			continue
		}
		for !cursor.GotoNextSibling() {
			if !cursor.GotoParent() {
				return x.mergeComments(raw), nil
			}
		}
	}
}

// isDocstring reports whether n is a Python docstring: a lone string
// statement first in a module, class or function body.
func isDocstring(n *ts.Node) bool {
	if n.Kind() != "expression_statement" || n.NamedChildCount() != 1 || n.NamedChild(0).Kind() != "string" {
		return false
	}
	p := n.Parent()
	if p == nil {
		return false
	}
	switch p.Kind() {
	case "module":
	case "block":
		gp := p.Parent()
		if gp == nil || (gp.Kind() != "class_definition" && gp.Kind() != "function_definition") {
			return false
		}
	default:
		return false
	}
	first := firstStatement(p)
	return first != nil && first.Id() == n.Id()
}

// firstStatement returns n's first named child that is not a comment.
func firstStatement(n *ts.Node) *ts.Node {
	for i := range n.NamedChildCount() {
		c := n.NamedChild(i)
		if !commentNodeKinds[c.Kind()] {
			return c
		}
	}
	return nil
}

// ownLine reports whether only spaces and tabs precede byte offset at on its line.
func (x *extraction) ownLine(at int) bool {
	for i := at - 1; i >= 0; i-- {
		switch x.src[i] {
		case ' ', '\t':
		case '\n', '\r':
			return true
		default:
			return false
		}
	}
	return true
}

func (x *extraction) mergeComments(raw []comment) []comment {
	out := []comment{}
	for i := 0; i < len(raw); {
		c := raw[i]
		parts := []string{c.text}
		j := i + 1
		if lineStyles[c.style] && x.ownLine(c.start) {
			col := x.lines.rangeOf(c.start, c.end).Col
			for j < len(raw) {
				next := raw[j]
				prevLine := x.lines.rangeOf(c.start, c.end).EndLine
				r := x.lines.rangeOf(next.start, next.end)
				if next.style != c.style || r.StartLine != prevLine+1 || r.Col != col || !x.ownLine(next.start) {
					break
				}
				parts = append(parts, next.text)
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

// cleanComment strips the comment markers and the common indentation.
func cleanComment(style string, parts []string) string {
	var lines []string
	switch {
	case style == `"""`:
		return cleanDocstring(parts[0])
	case lineStyles[style]:
		for _, p := range parts {
			lines = append(lines, strings.TrimPrefix(strings.TrimSpace(p), style))
		}
	default:
		body := strings.TrimSuffix(strings.TrimPrefix(parts[0], style), "*/")
		lines = splitLines(body)
		for i := 1; i < len(lines); i++ {
			if rest, ok := strings.CutPrefix(strings.TrimLeft(lines[i], " \t"), "*"); ok {
				lines[i] = rest
			}
		}
		// The first line follows the marker, so its indentation is not the block's.
		return trimBlank(append([]string{strings.TrimSpace(lines[0])}, dedent(lines[1:])...))
	}
	return trimBlank(dedent(lines))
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

// wrapperKinds are nodes that wrap a definition, so its doc comment precedes
// the wrapper (export const f, template <class T> f, a Go group of one spec).
var wrapperKinds = map[contract.Language]map[string]bool{
	contract.TypeScript: {"export_statement": true, "lexical_declaration": true, "variable_declaration": true},
	contract.TSX:        {"export_statement": true, "lexical_declaration": true, "variable_declaration": true},
	contract.JavaScript: {"export_statement": true, "lexical_declaration": true, "variable_declaration": true},
	contract.Go:         {"const_declaration": true, "type_declaration": true, "var_declaration": true},
	contract.CPP:        {"template_declaration": true},
	contract.Python:     {"decorated_definition": true},
}

// attributeKinds sit between a doc comment and its definition.
var attributeKinds = map[string]bool{"attribute_item": true, "decorator": true, "attribute_declaration": true}

// docComment finds e's doc comment: for Python the docstring of its body,
// otherwise a doc comment (any comment in Go) ending on the line before the
// definition, its wrappers and its attributes.
func (x *extraction) docComment(e *entry, byEnd, byStart map[int]int, comments []comment) (int, bool) {
	lang := x.g.spec.lang
	if lang == contract.Python {
		body := e.node.ChildByFieldName("body")
		if body == nil {
			return 0, false
		}
		first := firstStatement(body)
		if first == nil || !isDocstring(first) {
			return 0, false
		}
		i, ok := byStart[int(first.StartByte())]
		return i, ok
	}
	anchor := e.node
	for p := anchor.Parent(); p != nil && wrapperKinds[lang][p.Kind()]; p = anchor.Parent() {
		if lang == contract.Go && specCount(p) != 1 {
			break
		}
		anchor = *p
	}
	for s := anchor.PrevNamedSibling(); s != nil && attributeKinds[s.Kind()]; s = anchor.PrevNamedSibling() {
		anchor = *s
	}
	at := int(anchor.StartByte())
	breaks := 0
	for at > 0 && breaks <= 1 {
		ch := x.src[at-1]
		if ch != ' ' && ch != '\t' && ch != '\n' && ch != '\r' {
			break
		}
		if ch == '\n' || (ch == '\r' && (at >= len(x.src) || x.src[at] != '\n')) {
			breaks++
		}
		at--
	}
	if breaks > 1 {
		return 0, false
	}
	i, ok := byEnd[at]
	if !ok || !x.ownLine(comments[i].start) || comments[i].documents != "" || innerDocStyles[comments[i].style] {
		return 0, false
	}
	if comments[i].kind != contract.CommentDoc && lang != contract.Go {
		return 0, false
	}
	return i, true
}

// specCount counts the specs in a Go declaration group.
func specCount(n *ts.Node) int {
	count := 0
	for i := range n.NamedChildCount() {
		if !commentNodeKinds[n.NamedChild(i).Kind()] {
			count++
		}
	}
	return count
}
