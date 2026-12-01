package history

import (
	"strings"
	"unicode"
)

var keptTrailers = []string{"Co-Authored-By", "Decision", "Docs-Not-Needed"}

// parseTrailers returns the trailers of the last paragraph of body, when every line of it is `Token: value` or a
// continuation line (git's own rule, minus its Signed-off-by-like heuristic). Only the kept tokens are returned,
// matched without regard to case and stored under their canonical spelling, values in message order.
func parseTrailers(body string) map[string][]string {
	lines := strings.Split(body, "\n")
	for len(lines) > 0 && blank(lines[len(lines)-1]) {
		lines = lines[:len(lines)-1]
	}
	if len(lines) == 0 {
		return nil
	}
	start := len(lines)
	for start > 0 && !blank(lines[start-1]) {
		start--
	}
	type entry struct{ token, value string }
	var entries []entry
	for _, line := range lines[start:] {
		if line[0] == ' ' || line[0] == '\t' {
			if len(entries) == 0 {
				return nil
			}
			entries[len(entries)-1].value += " " + strings.TrimSpace(line)
			continue
		}
		token, value, ok := splitTrailer(line)
		if !ok {
			return nil
		}
		entries = append(entries, entry{token, value})
	}
	var result map[string][]string
	for _, e := range entries {
		for _, canonical := range keptTrailers {
			if strings.EqualFold(canonical, e.token) {
				if result == nil {
					result = map[string][]string{}
				}
				result[canonical] = append(result[canonical], e.value)
				break
			}
		}
	}
	return result
}

func blank(s string) bool { return strings.TrimSpace(s) == "" }

func splitTrailer(line string) (token, value string, ok bool) {
	token, value, found := strings.Cut(line, ":")
	if !found || token == "" {
		return "", "", false
	}
	for i := range len(token) {
		c := token[i]
		letter := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
		if (!letter && (c < '0' || c > '9') && c != '-') || (i == 0 && !letter) {
			return "", "", false
		}
	}
	return token, strings.TrimSpace(value), true
}

func trimRightSpace(s string) string { return strings.TrimRightFunc(s, unicode.IsSpace) }
