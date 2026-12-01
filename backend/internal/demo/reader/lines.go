package reader

import (
	"bytes"
	"sort"

	"plumb.app/backend/internal/protocol/gen"
)

// lineIndex maps byte offsets of a file to 1-based lines and byte columns.
type lineIndex struct {
	src    []byte
	starts []int // starts[i] is the offset of line i+1
}

func newLineIndex(src []byte) *lineIndex {
	starts := []int{0}
	for i, b := range src {
		if b == '\n' && i+1 < len(src) {
			starts = append(starts, i+1)
		}
	}
	return &lineIndex{src: src, starts: starts}
}

// lines is the number of lines: a trailing newline does not start another one.
func (l *lineIndex) lines() int {
	if len(l.src) == 0 {
		return 0
	}
	return len(l.starts)
}

// line is the 1-based line holding offset off (an offset past the end belongs to the last line).
func (l *lineIndex) line(off int) int {
	i := sort.SearchInts(l.starts, off+1) // first start > off
	if i == 0 {
		return 1
	}
	return i
}

func (l *lineIndex) lineStart(off int) int { return l.starts[l.line(off)-1] }

// lineEnd is the offset of the end of the line holding off, before its line break.
func (l *lineIndex) lineEnd(off int) int {
	if off > len(l.src) {
		off = len(l.src)
	}
	i := bytes.IndexByte(l.src[off:], '\n')
	end := len(l.src)
	if i >= 0 {
		end = off + i
	}
	if end > off && l.src[end-1] == '\r' {
		end--
	}
	return end
}

// rng is the SourceRange of [start, end).
func (l *lineIndex) rng(start, end int) gen.SourceRange {
	if end < start {
		end = start
	}
	sl, el := l.line(start), l.line(end)
	return gen.SourceRange{
		StartLine:   int64(sl),
		StartColumn: int64(start - l.starts[sl-1] + 1),
		EndLine:     int64(el),
		EndColumn:   int64(end - l.starts[el-1] + 1),
		StartOffset: int64(start),
		EndOffset:   int64(end),
	}
}

// firstNonSpace is the offset of the first byte of the line starting at ls that is not a space or tab.
func (l *lineIndex) firstNonSpace(ls int) int {
	for ls < len(l.src) && (l.src[ls] == ' ' || l.src[ls] == '\t') {
		ls++
	}
	return ls
}
