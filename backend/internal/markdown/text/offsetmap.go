package text

import (
	"sort"
	"sync"

	"plumb.app/backend/internal/markdown/doc"
)

// edit records one character whose size differs between the normalised text
// (n bytes at norm) and the original (o bytes at orig). Characters of equal
// size need no edit, so the table is empty for UTF-8 without CRLF.
type edit struct {
	norm, orig int
	n, o       uint8
}

// OffsetMap maps offsets in the normalised text back to the original bytes.
// It is safe for concurrent use.
type OffsetMap struct {
	norm    []byte // the normalised text (for the line table)
	origLen int
	bom     int // bytes before the first character in the original
	edits   []edit

	once  sync.Once
	lines []int // normalised offsets at which each line starts; built on first use
}

// Original returns the original byte offset of normalised offset n. n is
// clamped to [0, len(Text)]; Original(len(Text)) is the original length. The
// result never decreases as n grows. Lookups do not allocate.
func (m *OffsetMap) Original(n int) int {
	n = max(0, min(n, len(m.norm)))
	if n == len(m.norm) {
		return m.origLen
	}
	i := sort.Search(len(m.edits), func(i int) bool { return m.edits[i].norm > n }) - 1
	if i < 0 {
		return n + m.bom
	}
	e := m.edits[i]
	end := e.norm + int(e.n)
	if n < end {
		return e.orig
	}
	return n + e.orig + int(e.o) - end
}

// Identity reports whether normalised and original offsets are equal.
func (m *OffsetMap) Identity() bool { return m.bom == 0 && len(m.edits) == 0 }

func (m *OffsetMap) lineStarts() []int {
	m.once.Do(func() {
		starts := []int{0}
		for i, c := range m.norm {
			if c == '\n' {
				starts = append(starts, i+1)
			}
		}
		m.lines = starts
	})
	return m.lines
}

// LineCount is the number of lines of the original (and the normalised) text:
// one more than the number of line breaks, so a trailing break starts an empty
// last line.
func (m *OffsetMap) LineCount() int { return len(m.lineStarts()) }

// Position returns the original byte offset, 1-based line and 1-based byte
// column (counted in original bytes from the start of the original line,
// BOM included on line 1) of normalised offset n.
func (m *OffsetMap) Position(n int) (byteOffset, line, col int) {
	n = max(0, min(n, len(m.norm)))
	starts := m.lineStarts()
	line = sort.Search(len(starts), func(i int) bool { return starts[i] > n }) // 1-based
	lineStart := 0
	if line > 1 {
		lineStart = m.Original(starts[line-1])
	}
	byteOffset = m.Original(n)
	return byteOffset, line, byteOffset - lineStart + 1
}

// Range converts the normalised half-open range [start, end) to a SourceRange
// over the original bytes. EndLine is the line of the last byte of the range
// (StartLine when the range is empty).
func (m *OffsetMap) Range(start, end int) doc.SourceRange {
	start = max(0, min(start, len(m.norm)))
	end = max(start, min(end, len(m.norm)))
	sb, sl, col := m.Position(start)
	r := doc.SourceRange{StartByte: sb, EndByte: m.Original(end), StartLine: sl, EndLine: sl, Col: col}
	if end > start {
		_, r.EndLine, _ = m.Position(end - 1)
	}
	return r
}
