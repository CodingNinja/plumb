package subsystems

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// LayoutEntry is one top-level folder a document's layout block names (report WP8, 8a).
type LayoutEntry struct {
	// Folder is one path segment, without the trailing "/".
	Folder string
	// Description is the words after the folder on its line; "" when none.
	Description string
	// Doc is the repo path of the document, Line the 1-based line of the entry in it.
	Doc  string
	Line int
}

// MinLayoutLines is the fewest matching lines a fenced block needs to be read as a repository layout.
const MinLayoutLines = 3

// layoutLine is what remains of a line once the tree drawing is stripped: one folder name with a trailing "/",
// then optionally spaces and a description.
var layoutLine = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9._-]*)/(\s+(.*))?$`)

// layoutLead are the characters a tree drawing puts before a name: spaces, box drawing and list marks.
const layoutLead = " \t│├└─|+\\-*"

// ParseLayout returns the top-level entries of every layout block in a Markdown document's fenced code blocks.
// A layout block is a fenced block with at least MinLayoutLines lines naming a folder ("core/   shared units"),
// drawn as an indented list or a tree, or boxed with "│" at both ends. A first line that is less indented than
// every other entry and has no description is the repository's own name and is dropped; of the rest only the
// least indented lines are kept (deeper lines are ignored in v1). doc is the document's path, copied to each entry.
func ParseLayout(doc string, body []byte) []LayoutEntry {
	var out []LayoutEntry
	var block []rawLayoutLine
	fence := ""
	for i, line := range strings.Split(string(body), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if fence == "" {
			if f := openingFence(line); f != "" {
				fence = f
				block = block[:0]
			}
			continue
		}
		if closesFence(line, fence) {
			out = append(out, layoutOf(doc, block)...)
			fence = ""
			continue
		}
		if l, ok := parseLayoutLine(line); ok {
			l.line = i + 1
			block = append(block, l)
		}
	}
	return out
}

type rawLayoutLine struct {
	indent      int
	name, descr string
	line        int
}

// parseLayoutLine strips the tree drawing before a name and reports the folder it names, if any.
func parseLayoutLine(line string) (rawLayoutLine, bool) {
	rest := strings.TrimLeft(line, layoutLead)
	m := layoutLine.FindStringSubmatch(rest)
	if m == nil {
		return rawLayoutLine{}, false
	}
	d := strings.TrimRight(m[3], "│| \t")
	d = strings.TrimSpace(strings.TrimLeft(d, "#-—:"))
	return rawLayoutLine{indent: utf8.RuneCountInString(line[:len(line)-len(rest)]), name: m[1], descr: d}, true
}

// layoutOf turns the matching lines of one fenced block into entries; nil when it is not a layout block.
func layoutOf(doc string, lines []rawLayoutLine) []LayoutEntry {
	if len(lines) < MinLayoutLines {
		return nil
	}
	first := lines[0]
	root := first.descr == ""
	for _, l := range lines[1:] {
		if l.indent <= first.indent {
			root = false
			break
		}
	}
	if root {
		lines = lines[1:]
	}
	least := lines[0].indent
	for _, l := range lines {
		least = min(least, l.indent)
	}
	var out []LayoutEntry
	for _, l := range lines {
		if l.indent == least {
			out = append(out, LayoutEntry{Folder: l.name, Description: l.descr, Doc: doc, Line: l.line})
		}
	}
	return out
}

// openingFence returns the fence marker ("```", "~~~~", ...) a line opens, or "".
func openingFence(line string) string {
	t := strings.TrimLeft(line, " ")
	if len(line)-len(t) > 3 || len(t) < 3 || (t[0] != '`' && t[0] != '~') {
		return ""
	}
	n := 0
	for n < len(t) && t[n] == t[0] {
		n++
	}
	if n < 3 || (t[0] == '`' && strings.ContainsRune(t[n:], '`')) {
		return ""
	}
	return t[:n]
}

// closesFence reports whether line closes the block fence opened.
func closesFence(line, fence string) bool {
	t := strings.TrimLeft(line, " ")
	if len(line)-len(t) > 3 || !strings.HasPrefix(t, fence) {
		return false
	}
	return strings.TrimSpace(strings.TrimLeft(t, fence[:1])) == ""
}
