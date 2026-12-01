package parse

import (
	"bytes"

	"github.com/yuin/goldmark/ast"
)

// Budget is the deterministic work budget of one parse
// (decisions/m3a-07-parse-budget.md). When a document exceeds it, indexing
// stops at the cut, ParseStatus is partial_timeout, and every section completed
// before the cut is kept. Zero fields take DefaultBudget's values.
type Budget struct {
	// MaxLineBytes is the longest line (in normalised UTF-8 bytes) that is
	// parsed. The text from the start of the first longer line on is not
	// parsed at all: a single huge line (minified or generated Markdown) is
	// one huge inline-parsed block, the costliest input there is.
	MaxLineBytes int
	// MaxWork caps the estimated parse work, counted before parsing: one unit
	// per line plus one per byte that can start or end an inline construct
	// (see isInlineMark). Measured on the M1 fixtures, the syntax tree has
	// at most about three nodes per unit. The text from the start of the
	// line that takes the count past MaxWork on is not parsed.
	MaxWork int
	// MaxNodes caps the syntax-tree nodes that are indexed (a guard behind
	// MaxWork's estimate). The top-level block that takes the running count
	// past it is the cut.
	MaxNodes int
}

// DefaultBudget is sized so ordinary documents up to the 2 MiB source-only
// threshold (which the adapter applies, not Parse) parse completely in well
// under the 500 ms parse timeout (the 2.3 MB prose fixture is about 19,000
// units and 28,000 nodes; a 1 MB changelog about 178,000 units), while a one-line 1.8 MB minified document stops at
// its first line and 2 MB of dense inline markup stops after about 250,000
// units (decisions/m3a-07-parse-budget.md has the measurements).
var DefaultBudget = Budget{MaxLineBytes: 256 << 10, MaxWork: 250_000, MaxNodes: 300_000}

func (b Budget) withDefaults() Budget {
	if b.MaxLineBytes <= 0 {
		b.MaxLineBytes = DefaultBudget.MaxLineBytes
	}
	if b.MaxWork <= 0 {
		b.MaxWork = DefaultBudget.MaxWork
	}
	if b.MaxNodes <= 0 {
		b.MaxNodes = DefaultBudget.MaxNodes
	}
	return b
}

// cut returns the offset of the start of the first line at or after from that
// is longer than MaxLineBytes (newline excluded) or takes the work estimate
// past MaxWork, or len(t) when the whole text fits the budget.
func (b Budget) cut(t []byte, from int) int {
	work := 0
	for start := from; start < len(t); {
		n := bytes.IndexByte(t[start:], '\n')
		if n < 0 {
			n = len(t) - start
		}
		if n > b.MaxLineBytes {
			return start
		}
		work++
		for _, c := range t[start : start+n] {
			if isInlineMark(c) {
				work++
			}
		}
		if work > b.MaxWork {
			return start
		}
		start += n + 1
	}
	return len(t)
}

// isInlineMark reports whether c can start or end an inline construct (emphasis,
// code, links, images, autolinks, raw HTML, entities, escapes, math,
// strikethrough, table pipes, extended autolinks): where goldmark splits text
// into nodes.
func isInlineMark(c byte) bool {
	switch c {
	case '*', '_', '`', '[', ']', '(', ')', '!', '<', '>', '&', '\\', '$', '~', '|', ':', '@':
		return true
	}
	return false
}

// countNodes counts n and every node below it.
func countNodes(n ast.Node) int {
	count := 1
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		count += countNodes(c)
	}
	return count
}
