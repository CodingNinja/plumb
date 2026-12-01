package claims

import "plumb.app/backend/internal/markdown/doc"

// rangeIn maps the text offsets [start, end) of b to a source range. With spans it follows
// them: an offset at a span edge maps to the span's source edge; an offset inside a span
// moves by the same number of bytes (clamped to the span's source), which is exact when
// the span's text and source have the same length, and lines come from the spans.
// A block without spans falls back to its own range.
func rangeIn(b *doc.TextBlock, start, end int) doc.SourceRange {
	if end <= start {
		end = start
	}
	if len(b.Spans) == 0 {
		return fallbackRange(b, start, end)
	}
	sb, sl, sc := locate(b.Spans, start, false)
	eb, el, _ := locate(b.Spans, end, true)
	if eb < sb {
		eb = sb
	}
	if el < sl {
		el = sl
	}
	return doc.SourceRange{StartByte: sb, EndByte: eb, StartLine: sl, EndLine: el, Col: sc}
}

// locate returns the source byte, line and column of the text offset off. For an end
// offset (exclusive) it uses the last covered byte, so the result is the end of that span
// when off is the span's TextEnd.
func locate(spans []doc.TextSpan, off int, isEnd bool) (byteOff, line, col int) {
	probe := off
	if isEnd {
		probe = off - 1
	}
	var prev *doc.TextSpan
	for i := range spans {
		s := &spans[i]
		if probe >= s.TextStart && probe < s.TextEnd {
			return within(s, off, isEnd)
		}
		if s.TextStart > probe {
			if isEnd && prev != nil {
				return prev.Source.EndByte, prev.Source.EndLine, prev.Source.Col
			}
			return s.Source.StartByte, s.Source.StartLine, s.Source.Col
		}
		prev = s
	}
	if prev != nil {
		return prev.Source.EndByte, prev.Source.EndLine, prev.Source.Col
	}
	return 0, 1, 1
}

func within(s *doc.TextSpan, off int, isEnd bool) (byteOff, line, col int) {
	r := s.Source
	if isEnd {
		if off >= s.TextEnd {
			return r.EndByte, r.EndLine, r.Col
		}
		d := min(off-s.TextStart, r.Len())
		return r.StartByte + d, r.StartLine, r.Col + d
	}
	d := min(off-s.TextStart, r.Len())
	return r.StartByte + d, r.StartLine, r.Col + d
}

func fallbackRange(b *doc.TextBlock, start, end int) doc.SourceRange {
	r := b.Range
	s := min(start, r.Len())
	e := min(end, r.Len())
	out := doc.SourceRange{
		StartByte: r.StartByte + s, EndByte: r.StartByte + e,
		StartLine: r.StartLine, EndLine: r.EndLine, Col: r.Col,
	}
	if r.StartLine == r.EndLine {
		out.Col = r.Col + s
	}
	return out
}
