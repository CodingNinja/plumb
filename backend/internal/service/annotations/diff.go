package annotations

import (
	"strings"

	"plumb.app/backend/internal/protocol/gen"
)

// maxLCSCells bounds the line diff's table (lines changed in the middle, old times new): past it the changed middle
// is shown as removed then added, which is still exact, only less minimal.
const maxLCSCells = 4_000_000

func splitLines(s string) []string {
	var out []string
	for l := range strings.Lines(s) {
		out = append(out, strings.TrimSuffix(l, "\n"))
	}
	return out
}

// DiffLines is the whole file as a line diff from old to next, in file order. The lines both share at the start
// and the end are kept as they are; the middle is a longest-common-subsequence diff. The file holds one judgment
// per line, so a judgment added or removed is one added or removed line.
func DiffLines(old, next string) []gen.ExportLine {
	x, y := splitLines(old), splitLines(next)
	out := make([]gen.ExportLine, 0, max(len(x), len(y)))
	pre := 0
	for pre < len(x) && pre < len(y) && x[pre] == y[pre] {
		pre++
	}
	suf := 0
	for suf < len(x)-pre && suf < len(y)-pre && x[len(x)-1-suf] == y[len(y)-1-suf] {
		suf++
	}
	for _, l := range x[:pre] {
		out = append(out, gen.ExportLine{Op: gen.ExportLineOpSame, Text: l})
	}
	out = append(out, middle(x[pre:len(x)-suf], y[pre:len(y)-suf])...)
	for _, l := range x[len(x)-suf:] {
		out = append(out, gen.ExportLine{Op: gen.ExportLineOpSame, Text: l})
	}
	return out
}

func middle(x, y []string) []gen.ExportLine {
	var out []gen.ExportLine
	if len(x)*len(y) > maxLCSCells {
		for _, l := range x {
			out = append(out, gen.ExportLine{Op: gen.ExportLineOpRemove, Text: l})
		}
		for _, l := range y {
			out = append(out, gen.ExportLine{Op: gen.ExportLineOpAdd, Text: l})
		}
		return out
	}
	w := len(y) + 1
	lcs := make([]int32, (len(x)+1)*w)
	for i := len(x) - 1; i >= 0; i-- {
		for j := len(y) - 1; j >= 0; j-- {
			if x[i] == y[j] {
				lcs[i*w+j] = lcs[(i+1)*w+j+1] + 1
			} else {
				lcs[i*w+j] = max(lcs[(i+1)*w+j], lcs[i*w+j+1])
			}
		}
	}
	i, j := 0, 0
	for i < len(x) || j < len(y) {
		switch {
		case i < len(x) && j < len(y) && x[i] == y[j]:
			out = append(out, gen.ExportLine{Op: gen.ExportLineOpSame, Text: x[i]})
			i, j = i+1, j+1
		case j < len(y) && (i == len(x) || lcs[i*w+j+1] >= lcs[(i+1)*w+j]):
			out = append(out, gen.ExportLine{Op: gen.ExportLineOpAdd, Text: y[j]})
			j++
		default:
			out = append(out, gen.ExportLine{Op: gen.ExportLineOpRemove, Text: x[i]})
			i++
		}
	}
	return out
}
