package lang

import (
	"regexp"
	"strings"
)

var (
	inlineCode = regexp.MustCompile("`[^`\n]*`")
	htmlTag    = regexp.MustCompile(`</?[A-Za-z][^>\n]*>`)
	linkTarget = regexp.MustCompile(`\]\([^)\n]*\)`)
	bareURL    = regexp.MustCompile(`(?i)\b(?:https?://|www\.)\S+`)
	pathLike   = regexp.MustCompile(`\S*[/\\]\S*\.\w+`)
)

func stripURLs(s string) string {
	return pathLike.ReplaceAllString(bareURL.ReplaceAllString(s, " "), " ")
}

// proseOf removes code and addresses from Markdown source.
func proseOf(src string) string {
	var out strings.Builder
	fence := ""
	for line := range strings.SplitSeq(strings.ReplaceAll(src, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimLeft(line, " ")
		if fence != "" {
			if strings.HasPrefix(trimmed, fence) && strings.Trim(trimmed, fence[:1]+" \t") == "" {
				fence = ""
			}
			continue
		}
		if f := fenceOf(trimmed); f != "" && len(line)-len(trimmed) < 4 {
			fence = f
			continue
		}
		if strings.HasPrefix(line, "    ") || strings.HasPrefix(line, "\t") {
			continue
		}
		out.WriteString(line)
		out.WriteByte('\n')
	}
	s := out.String()
	s = inlineCode.ReplaceAllString(s, " ")
	s = htmlTag.ReplaceAllString(s, " ")
	s = linkTarget.ReplaceAllString(s, "]")
	return stripURLs(s)
}

// fenceOf returns the fence marker (three or more backticks or tildes) that
// opens a code block on this line, or "".
func fenceOf(trimmed string) string {
	for _, c := range []byte{'`', '~'} {
		n := 0
		for n < len(trimmed) && trimmed[n] == c {
			n++
		}
		if n >= 3 {
			return strings.Repeat(string(c), n)
		}
	}
	return ""
}
