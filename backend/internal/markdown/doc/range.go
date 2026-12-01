package doc

import (
	"cmp"
	"fmt"
)

// SourceRange locates a record in the ORIGINAL file bytes: before BOM removal,
// decoding and line-ending normalisation (decisions/m3a-01-source-ranges-unit.md).
//
//   - StartByte, EndByte: half-open byte offsets [StartByte, EndByte) into the
//     original bytes. A UTF-8 BOM counts, so the first character of a file with a
//     BOM is at offset 3.
//   - StartLine, EndLine: 1-based original line numbers. A line ends after LF,
//     CRLF or a lone CR. StartLine holds StartByte; EndLine holds the last byte
//     of the range (EndByte-1), or equals StartLine when the range is empty.
//   - Col: 1-based column of StartByte in StartLine, counted in original BYTES
//     (not runes, UTF-16 units or graphemes; clients convert for display).
//
// The zero value means "no range".
type SourceRange struct {
	StartByte int `json:"start_byte"`
	EndByte   int `json:"end_byte"`
	StartLine int `json:"start_line"`
	EndLine   int `json:"end_line"`
	Col       int `json:"col"`
}

// IsZero reports whether r is the zero value.
func (r SourceRange) IsZero() bool { return r == SourceRange{} }

// Len is the number of bytes in r.
func (r SourceRange) Len() int { return r.EndByte - r.StartByte }

// Contains reports whether o lies inside r (byte offsets only).
func (r SourceRange) Contains(o SourceRange) bool {
	return r.StartByte <= o.StartByte && o.EndByte <= r.EndByte
}

// Compare orders ranges by start byte, then by end byte, so a shorter range
// sorts before a longer one that starts at the same byte.
func (r SourceRange) Compare(o SourceRange) int {
	if c := cmp.Compare(r.StartByte, o.StartByte); c != 0 {
		return c
	}
	return cmp.Compare(r.EndByte, o.EndByte)
}

// Validate checks r's internal consistency and that it lies within a file of
// size bytes. It cannot check the line numbers against the bytes; tests that
// hold the original bytes do that.
func (r SourceRange) Validate(size int) error {
	switch {
	case r.StartByte < 0 || r.EndByte < r.StartByte || r.EndByte > size:
		return fmt.Errorf("source range bytes [%d, %d) outside [0, %d]: %w", r.StartByte, r.EndByte, size, ErrInvalid)
	case r.StartLine < 1 || r.EndLine < r.StartLine:
		return fmt.Errorf("source range lines %d-%d: %w", r.StartLine, r.EndLine, ErrInvalid)
	case r.Col < 1:
		return fmt.Errorf("source range column %d: %w", r.Col, ErrInvalid)
	}
	return nil
}

// String formats r as "L<start>:<col>-L<end> [<start>,<end>)".
func (r SourceRange) String() string {
	return fmt.Sprintf("L%d:%d-L%d [%d,%d)", r.StartLine, r.Col, r.EndLine, r.StartByte, r.EndByte)
}
