// Package text turns the original bytes of a Markdown file into the text the
// parser reads (UTF-8, LF line endings, no BOM) and keeps an offset map back
// to the original bytes, so every range the content engine produces refers to
// the file as it is on disk (APP_DESIGN §10.17; decisions/m3a-01-source-ranges-unit.md).
//
// Normalise is the entry point. It
//
//   - detects the encoding: a BOM wins (EF BB BF, FF FE, FE FF); without one, a
//     NUL byte pattern that looks like UTF-16 (NULs at every other byte, none at
//     the others) selects utf-16le or utf-16be; otherwise valid UTF-8 is
//     utf-8 and anything else is latin1 (ISO-8859-1);
//   - classifies the line endings (lf, crlf, cr, or mixed; a file with no line
//     break is lf);
//   - converts to UTF-8 + LF in memory;
//   - builds an OffsetMap: Original(normOffset) is the original byte offset,
//     Position gives the original line and byte column, Range builds a
//     doc.SourceRange; each lookup is O(log n);
//   - sniffs the content: larger than 2 MiB (source-only), a Git LFS pointer, or a
//     generated marker in the first 4 KB (decisions/m3a-03-sniff-rules.md).
//
// The common case, pure UTF-8 with LF and no BOM, costs nothing: Text aliases
// the input slice (callers must not modify it) and the map is the identity,
// with no edit table and no allocation per lookup. A BOM only shifts the map by
// its length; CRLF files hold one edit per CRLF; latin1 and UTF-16 files hold
// one edit per character that changes size.
//
// Vocabulary. The contents columns (doc.Encoding) are utf-8, utf-8-bom,
// utf-16le, utf-16be and latin1. The fixture expectations (scenario encodings)
// use a different spelling: source_encoding "iso-8859-1" is the column value
// latin1, and source_encoding "utf-8" with "bom": true is the column value
// utf-8-bom. EncodingFromLabel does that mapping.
//
// Offsets inside a character that changes size (the middle of a UTF-8 sequence
// that was one Latin-1 byte, or of a CRLF that became one LF) map to the start
// of that character in the original; they never occur in ranges built on
// character boundaries. Invalid input never fails: a malformed UTF-16 unit, or
// a malformed UTF-8 byte after a UTF-8 BOM, becomes U+FFFD.
//
// The package is pure (APP_DESIGN purity rule S33): bytes in, values out.
package text
