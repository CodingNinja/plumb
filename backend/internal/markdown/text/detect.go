package text

import (
	"strings"
	"unicode/utf8"

	"plumb.app/backend/internal/markdown/doc"
)

// Detect returns the encoding of b and the length of its BOM (0, 2 or 3).
// Order: BOM, UTF-16 NUL pattern, UTF-8 validity, else Latin-1.
func Detect(b []byte) (doc.Encoding, int) {
	switch {
	case len(b) >= 3 && b[0] == 0xEF && b[1] == 0xBB && b[2] == 0xBF:
		return doc.EncodingUTF8BOM, 3
	case len(b) >= 2 && b[0] == 0xFF && b[1] == 0xFE:
		return doc.EncodingUTF16LE, 2
	case len(b) >= 2 && b[0] == 0xFE && b[1] == 0xFF:
		return doc.EncodingUTF16BE, 2
	}
	if enc, ok := utf16ByNULs(b); ok {
		return enc, 0
	}
	if utf8.Valid(b) {
		return doc.EncodingUTF8, 0
	}
	return doc.EncodingLatin1, 0
}

// utf16ByNULs recognises BOM-less UTF-16 of mostly Latin text: at least a
// quarter of the 16-bit units have a NUL high byte and (almost) no unit has a
// NUL in the other position. BOM-less UTF-16 without NULs (for example only
// CJK) is indistinguishable from other encodings and falls through.
func utf16ByNULs(b []byte) (doc.Encoding, bool) {
	units := len(b) / 2
	if units == 0 {
		return "", false
	}
	var even, odd int // NULs at even and odd byte indexes
	for i := 0; i+1 < len(b); i += 2 {
		if b[i] == 0 {
			even++
		}
		if b[i+1] == 0 {
			odd++
		}
	}
	switch {
	case odd*4 >= units && even*10 <= odd:
		return doc.EncodingUTF16LE, true
	case even*4 >= units && odd*10 <= even:
		return doc.EncodingUTF16BE, true
	}
	return "", false
}

// ClassifyLineEndings reports the line-ending style of b, which may be in any
// encoding whose line breaks are single bytes (UTF-8, Latin-1); Normalise
// classifies after decoding, so it also works for UTF-16.
func ClassifyLineEndings(b []byte) doc.LineEndings {
	var c counts
	for i := 0; i < len(b); i++ {
		switch b[i] {
		case '\n':
			c.lf++
		case '\r':
			if i+1 < len(b) && b[i+1] == '\n' {
				c.crlf++
				i++
			} else {
				c.cr++
			}
		}
	}
	return c.style()
}

type counts struct{ lf, crlf, cr int }

func (c counts) style() doc.LineEndings {
	kinds := 0
	for _, n := range [...]int{c.lf, c.crlf, c.cr} {
		if n > 0 {
			kinds++
		}
	}
	switch {
	case kinds > 1:
		return doc.LineEndingsMixed
	case c.crlf > 0:
		return doc.LineEndingsCRLF
	case c.cr > 0:
		return doc.LineEndingsCR
	}
	return doc.LineEndingsLF
}

// EncodingFromLabel maps the fixture vocabulary (source_encoding plus the bom
// flag) to the column vocabulary; ok is false for an unknown label.
func EncodingFromLabel(label string, bom bool) (doc.Encoding, bool) {
	switch strings.ToLower(label) {
	case "utf-8", "utf8":
		if bom {
			return doc.EncodingUTF8BOM, true
		}
		return doc.EncodingUTF8, true
	case "utf-8-bom":
		return doc.EncodingUTF8BOM, true
	case "utf-16le":
		return doc.EncodingUTF16LE, true
	case "utf-16be":
		return doc.EncodingUTF16BE, true
	case "iso-8859-1", "latin1", "latin-1":
		return doc.EncodingLatin1, true
	}
	return "", false
}
