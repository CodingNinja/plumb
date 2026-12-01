// Package frontmatter splits YAML (--- fences) and TOML (+++ fences) front
// matter off the top of a Markdown file and decodes it into doc.Frontmatter
// (APP_DESIGN §10.3, §9.1). A broken block is never fatal: Result.Error holds
// the message (the frontmatter_error column) and the block still counts as
// consumed, so the body starts after it and body ranges stay exact.
//
// Parse takes the normalised text (UTF-8, LF, no BOM; see package text) and a
// function that turns normalised byte offsets into original SourceRanges, so
// the package has no dependency on the offset map itself. It is pure: no
// clock, no I/O; dates are parsed as values.
//
// YAML is read through goccy/go-yaml's syntax tree only, and the tree is
// walked here: tags are never resolved or executed, and aliases are expanded
// under a node budget, so an anchor/alias bomb ends as an error, not as memory.
package frontmatter

import (
	"bytes"

	"plumb.app/backend/internal/markdown/doc"
)

// MaxBlockBytes caps the size of a front matter block; a larger block is
// consumed but reported as an error rather than parsed.
const MaxBlockBytes = 64 << 10

// MaxNodes caps the number of values one block may expand to (aliases count
// every time they are expanded).
const MaxNodes = 10_000

// RangeFunc converts a half-open range of normalised byte offsets into a
// SourceRange of the original file.
type RangeFunc func(start, end int) doc.SourceRange

// Result is the outcome of Parse.
type Result struct {
	// Frontmatter is nil when there is no block or it could not be decoded.
	Frontmatter *doc.Frontmatter
	// Error is the frontmatter_error text; empty when there is none.
	Error string
	// Length is the number of normalised bytes the block occupies, closing fence
	// line and its line break included; 0 when the file has no front matter.
	// The body starts at src[Length:].
	Length int
	// Typed holds the recognised keys; the zero value when Frontmatter is nil.
	Typed Typed
}

// Parse splits and decodes the front matter at the start of src.
func Parse(src []byte, rng RangeFunc) Result {
	format, open, closeStart, length, ok := split(src)
	if !ok {
		return Result{}
	}
	res := Result{Length: length}
	content := src[open:closeStart]
	if len(content) > MaxBlockBytes {
		res.Error = "front matter is larger than the 64 KiB limit"
		return res
	}
	var fields []doc.Field
	var err error
	if format == doc.FrontmatterYAML {
		fields, err = parseYAML(content)
	} else {
		fields, err = parseTOML(content)
	}
	if err != nil {
		res.Error = err.Error()
		return res
	}
	res.Frontmatter = &doc.Frontmatter{Format: format, Range: rng(0, length), Fields: fields}
	res.Typed = decodeTyped(fields)
	return res
}

// split finds the fences. open is the offset of the first content byte,
// closeStart the offset of the closing fence line, length the block length.
func split(src []byte) (format doc.FrontmatterFormat, open, closeStart, length int, ok bool) {
	var fence string
	switch {
	case bytes.HasPrefix(src, []byte("---")):
		format, fence = doc.FrontmatterYAML, "---"
	case bytes.HasPrefix(src, []byte("+++")):
		format, fence = doc.FrontmatterTOML, "+++"
	default:
		return "", 0, 0, 0, false
	}
	first, next := line(src, 0)
	if string(bytes.TrimRight(first, " \t")) != fence {
		return "", 0, 0, 0, false
	}
	for pos := next; pos < len(src); {
		l, n := line(src, pos)
		t := string(bytes.TrimRight(l, " \t"))
		if t == fence || (format == doc.FrontmatterYAML && t == "...") {
			return format, next, pos, n, true
		}
		pos = n
	}
	return "", 0, 0, 0, false
}

// line returns the line starting at pos (without its break) and the offset of
// the next line.
func line(src []byte, pos int) (l []byte, next int) {
	i := bytes.IndexByte(src[pos:], '\n')
	if i < 0 {
		return bytes.TrimSuffix(src[pos:], []byte("\r")), len(src)
	}
	return bytes.TrimSuffix(src[pos:pos+i], []byte("\r")), pos + i + 1
}
