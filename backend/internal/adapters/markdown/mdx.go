package markdown

import (
	"bytes"
	"strings"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/markdown/text"
)

// isMDX reports whether p is an MDX file.
func isMDX(p core.RepoPath) bool { return strings.HasSuffix(strings.ToLower(p.String()), ".mdx") }

// maskESM blanks the ESM blocks of an MDX file (top-level import and export
// statements, each running to the next blank line) so that JavaScript is not
// read as prose. Every byte but line breaks becomes a space, so every offset
// and line number in the result is the original's. Only ASCII-compatible
// encodings are touched (UTF-16 has no byte-level lines); the input is never
// modified.
func maskESM(src []byte) []byte {
	if enc, _ := text.Detect(src); enc == doc.EncodingUTF16LE || enc == doc.EncodingUTF16BE {
		return src
	}
	var out []byte // allocated on the first masked line
	fenced, esm := false, false
	fence := ""
	for pos := 0; pos < len(src); {
		end := bytes.IndexByte(src[pos:], '\n')
		if end < 0 {
			end = len(src) - pos
		} else {
			end++
		}
		line := string(src[pos : pos+end])
		trimmed := strings.TrimSpace(line)
		switch {
		case fenced:
			if strings.HasPrefix(trimmed, fence) {
				fenced = false
			}
		case trimmed == "":
			esm = false
		case esm || isESMStart(line):
			esm = true
			if out == nil {
				out = bytes.Clone(src)
			}
			for i := pos; i < pos+end; i++ {
				if out[i] != '\n' && out[i] != '\r' {
					out[i] = ' '
				}
			}
		case strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~"):
			fenced, fence = true, trimmed[:3]
		}
		pos += end
	}
	if out == nil {
		return src
	}
	return out
}

func isESMStart(line string) bool {
	for _, kw := range []string{"import", "export"} {
		if rest, ok := strings.CutPrefix(line, kw); ok && rest != "" && (rest[0] == ' ' || rest[0] == '{' || rest[0] == '*') {
			return true
		}
	}
	return false
}
