package text

import (
	"bytes"
	"unicode/utf16"
	"unicode/utf8"

	"plumb.app/backend/internal/markdown/doc"
)

// Normalised is a file decoded for parsing, with the way back to its bytes.
type Normalised struct {
	// Text is the file as UTF-8 with LF line endings and no BOM. For pure UTF-8 + LF
	// input it aliases the input slice: do not modify it.
	Text        []byte
	Encoding    doc.Encoding
	BOMLength   int
	LineEndings doc.LineEndings
	// Map converts offsets in Text to original bytes and lines.
	Map *OffsetMap
	// Sniff holds the content detections made on the original bytes.
	Sniff Sniff
}

// Normalise detects the encoding of orig, converts it to UTF-8 + LF and builds
// the offset map. It never fails: malformed input is replaced with U+FFFD.
func Normalise(orig []byte) *Normalised {
	enc, bom := Detect(orig)
	body := orig[bom:]
	n := &Normalised{Encoding: enc, BOMLength: bom}
	m := &OffsetMap{origLen: len(orig), bom: bom}
	n.Map = m

	switch {
	case (enc == doc.EncodingUTF8 || enc == doc.EncodingUTF8BOM && utf8.Valid(body)) && bytes.IndexByte(body, '\r') < 0:
		n.Text, n.LineEndings = body, doc.LineEndingsLF
	default:
		b := builder{out: make([]byte, 0, len(body)+len(body)/8), bom: bom}
		dec := decoderFor(enc)
		if dec == nil { // not reached: Detect returns only the five encodings
			dec = decoderFor(doc.EncodingLatin1)
		}
		b.run(body, dec)
		n.Text, n.LineEndings, m.edits = b.out, b.c.style(), b.edits
	}
	m.norm = n.Text
	n.Sniff = sniff(orig, n.Text)
	return n
}

// decoder returns the rune starting at b[i] and its size in bytes.
type decoder func(b []byte, i int) (rune, int)

func decoderFor(enc doc.Encoding) decoder {
	switch enc {
	case doc.EncodingUTF8, doc.EncodingUTF8BOM:
		return func(b []byte, i int) (rune, int) { return utf8.DecodeRune(b[i:]) }
	case doc.EncodingLatin1:
		return func(b []byte, i int) (rune, int) { return rune(b[i]), 1 }
	case doc.EncodingUTF16LE:
		return func(b []byte, i int) (rune, int) { return decodeUTF16(b, i, false) }
	case doc.EncodingUTF16BE:
		return func(b []byte, i int) (rune, int) { return decodeUTF16(b, i, true) }
	}
	return nil
}

func decodeUTF16(b []byte, i int, be bool) (rune, int) {
	unit := func(j int) (uint16, bool) {
		if j+2 > len(b) {
			return 0, false
		}
		if be {
			return uint16(b[j])<<8 | uint16(b[j+1]), true
		}
		return uint16(b[j+1])<<8 | uint16(b[j]), true
	}
	u, ok := unit(i)
	if !ok {
		return utf8.RuneError, 1 // a stray final byte
	}
	if !utf16.IsSurrogate(rune(u)) {
		return rune(u), 2
	}
	if u2, ok := unit(i + 2); ok && u < 0xDC00 {
		if r := utf16.DecodeRune(rune(u), rune(u2)); r != utf8.RuneError {
			return r, 4
		}
	}
	return utf8.RuneError, 2
}

// builder writes the normalised text and the edits.
type builder struct {
	out   []byte
	edits []edit
	c     counts
	bom   int
}

// run decodes body and appends each character to the output, folding CRLF and
// lone CR into LF.
func (b *builder) run(body []byte, dec decoder) {
	for i := 0; i < len(body); {
		r, sz := dec(body, i)
		switch r {
		case '\r':
			if i+sz < len(body) {
				if r2, sz2 := dec(body, i+sz); r2 == '\n' {
					b.c.crlf++
					b.add('\n', i, sz+sz2)
					i += sz + sz2
					continue
				}
			}
			b.c.cr++
			r = '\n'
		case '\n':
			b.c.lf++
		}
		b.add(r, i, sz)
		i += sz
	}
}

// add appends r, which stands for o original bytes starting at body offset i.
func (b *builder) add(r rune, i, o int) {
	at := len(b.out)
	b.out = utf8.AppendRune(b.out, r)
	if n := len(b.out) - at; n != o {
		b.edits = append(b.edits, edit{norm: at, orig: b.bom + i, n: uint8(n), o: uint8(o)}) //nolint:gosec // G115: a character is at most 4 bytes in UTF-8 and 4 in UTF-16
	}
}
