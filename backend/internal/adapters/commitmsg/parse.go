package commitmsg

import (
	"cmp"
	"regexp"
	"slices"
	"strings"

	"plumb.app/backend/internal/adapters/contract"
)

// line is one message line with the byte offset of its start.
type line struct {
	text  string
	start int
}

// normalise turns CRLF and CR line ends into LF and trims trailing space
// lines, as git does when it stores a message.
func normalise(m string) string {
	m = strings.ReplaceAll(m, "\r\n", "\n")
	m = strings.ReplaceAll(m, "\r", "\n")
	return strings.TrimRight(m, " \t\n")
}

func splitLines(m string) []line {
	if m == "" {
		return nil
	}
	var out []line
	pos := 0
	for t := range strings.SplitSeq(m, "\n") {
		out = append(out, line{text: t, start: pos})
		pos += len(t) + 1
	}
	return out
}

// trailer is one parsed trailer: its first and last line (0-based) and byte range.
type trailer struct {
	key, value         string
	first, last        int
	startByte, endByte int
}

var trailerLine = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9-]*)[ \t]*:[ \t]*(.*)$`)

// parseTrailers applies git's trailer rules: the trailers are the last
// paragraph, which is not the first one, when every line is a trailer or the
// continuation of one (a line starting with white space); or when at least
// a quarter of the lines are trailers and one is a Signed-off-by line or a
// cherry-pick note.
func parseTrailers(lines []line) []trailer {
	if len(lines) == 0 {
		return nil
	}
	begin := len(lines)
	for begin > 0 && strings.TrimSpace(lines[begin-1].text) != "" {
		begin--
	}
	if begin == 0 {
		return nil // the only paragraph is the subject
	}
	var out []trailer
	other, known := 0, false
	for i := begin; i < len(lines); i++ {
		t := lines[i].text
		if len(out) > 0 && (t[0] == ' ' || t[0] == '\t') {
			p := &out[len(out)-1]
			p.value += " " + strings.TrimSpace(t)
			p.last, p.endByte = i, lines[i].start+len(t)
			continue
		}
		if m := trailerLine.FindStringSubmatch(t); m != nil {
			out = append(out, trailer{
				key: m[1], value: strings.TrimSpace(m[2]), first: i, last: i,
				startByte: lines[i].start, endByte: lines[i].start + len(t),
			})
			if strings.EqualFold(m[1], "Signed-off-by") {
				known = true
			}
			continue
		}
		other++
		if strings.HasPrefix(t, "(cherry picked from commit ") {
			known = true
		}
	}
	total := len(out) + other
	if len(out) == 0 || (other > 0 && (!known || len(out)*4 < total)) {
		return nil
	}
	return out
}

func sortRefs(refs []contract.Ref) {
	slices.SortFunc(refs, func(a, b contract.Ref) int {
		return cmp.Or(strings.Compare(a.Name, b.Name), cmp.Compare(a.Version, b.Version))
	})
}
