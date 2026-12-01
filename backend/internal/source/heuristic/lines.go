package heuristic

import (
	"sort"

	"plumb.app/backend/internal/markdown/doc"
)

// lineIndex maps byte offsets to doc.SourceRange lines and columns. A line
// ends after LF, CRLF or a lone CR (doc.SourceRange).
type lineIndex struct {
	starts []int
}

func newLineIndex(src []byte) lineIndex {
	starts := []int{0}
	for i := 0; i < len(src); i++ {
		switch src[i] {
		case '\n':
			starts = append(starts, i+1)
		case '\r':
			if i+1 < len(src) && src[i+1] == '\n' {
				i++
			}
			starts = append(starts, i+1)
		}
	}
	return lineIndex{starts: starts}
}

// count is the number of lines (a trailing terminator starts an empty last line).
func (l lineIndex) count() int { return len(l.starts) }

// line returns the 1-based line holding byte offset n.
func (l lineIndex) line(n int) int {
	return sort.Search(len(l.starts), func(i int) bool { return l.starts[i] > n })
}

// rangeOf returns the SourceRange of [start, end).
func (l lineIndex) rangeOf(start, end int) doc.SourceRange {
	startLine := l.line(start)
	endLine := startLine
	if end > start {
		endLine = l.line(end - 1)
	}
	return doc.SourceRange{
		StartByte: start, EndByte: end,
		StartLine: startLine, EndLine: endLine,
		Col: start - l.starts[startLine-1] + 1,
	}
}
