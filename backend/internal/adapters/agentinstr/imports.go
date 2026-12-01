package agentinstr

import (
	"regexp"
	"strings"

	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/markdown/text"
)

// importToken finds "@target" at the start of a line or after white space.
var importToken = regexp.MustCompile(`(?:^|[ \t])@(\S+)`)

// importRecords reads Claude's "@path" imports: a link of kind import whose
// Destination is the raw target. Resolution against the tree is M3b's, so
// TargetPath stays empty. Front matter, fenced code blocks and inline code
// spans are skipped, as Claude Code does. Without a "/", a "." or a "~" the
// target is taken only when it stands alone on its line (a bare "@README"),
// so prose such as "ask @alice" is not an import.
func importRecords(src []byte, sections []doc.Section) []doc.Link {
	n := text.Normalise(src)
	body := string(n.Text)
	links := []doc.Link{}
	var fence string
	frontmatter := strings.HasPrefix(body, "---\n")
	offset := 0
	for _, line := range strings.SplitAfter(body, "\n") {
		start := offset
		offset += len(line)
		trimmed := strings.TrimRight(line, "\n")
		if frontmatter {
			if start > 0 && strings.TrimRight(trimmed, " \t") == "---" {
				frontmatter = false
			}
			continue
		}
		if fence != "" {
			if closesFence(trimmed, fence) {
				fence = ""
			}
			continue
		}
		if f := opensFence(trimmed); f != "" {
			fence = f
			continue
		}
		scan := blankCodeSpans(trimmed)
		for _, m := range importToken.FindAllStringSubmatchIndex(scan, -1) {
			raw := scan[m[2]:m[3]]
			target := strings.TrimRight(raw, ".,;:!?)]}\"'")
			if target == "" || !plausibleImport(target, scan, m[2]-1, m[3]) {
				continue
			}
			s, e := start+m[2]-1, start+m[2]+len(target)
			links = append(links, doc.Link{
				Kind:           doc.LinkImport,
				SectionOrdinal: sectionAt(sections, n.Map.Range(s, e).StartLine),
				Raw:            "@" + target,
				Destination:    target,
				Range:          n.Map.Range(s, e),
			})
		}
	}
	return links
}

// plausibleImport applies the bare-name rule above.
func plausibleImport(target, line string, at, end int) bool {
	if strings.ContainsAny(target, "/.~") {
		return true
	}
	rest := strings.TrimLeft(strings.TrimLeft(line[:at], " \t-*+>"), " \t")
	return rest == "" && strings.TrimSpace(line[end:]) == ""
}

func opensFence(line string) string {
	t := strings.TrimLeft(line, " ")
	if len(line)-len(t) > 3 || len(t) < 3 {
		return ""
	}
	for _, c := range []string{"```", "~~~"} {
		if strings.HasPrefix(t, c) {
			return c[:1]
		}
	}
	return ""
}

func closesFence(line, fence string) bool {
	t := strings.TrimSpace(line)
	return len(t) >= 3 && strings.Trim(t, fence) == ""
}

// blankCodeSpans replaces the content of backtick code spans with spaces,
// keeping every offset.
func blankCodeSpans(line string) string {
	b := []byte(line)
	for i := 0; i < len(b); {
		if b[i] != '`' {
			i++
			continue
		}
		j := i
		for j < len(b) && b[j] == '`' {
			j++
		}
		run := string(b[i:j])
		k := strings.Index(string(b[j:]), run)
		if k < 0 {
			i = j
			continue
		}
		for x := i; x < j+k+len(run); x++ {
			b[x] = ' '
		}
		i = j + k + len(run)
	}
	return string(b)
}

// sectionAt is the ordinal of the section that holds line: the last section
// that starts at or before it, or 0.
func sectionAt(sections []doc.Section, line int) int {
	ord := 0
	best := 0
	for i := range sections {
		if l := sections[i].Range.StartLine; l <= line && l >= best {
			best, ord = l, sections[i].Ordinal
		}
	}
	return ord
}
