package proposals

import (
	"bytes"
	"context"
	"fmt"
	"strings"

	"plumb.app/backend/internal/protocol/gen"
)

// maxMergeCells bounds the line-by-line comparison table of one merge (about 64 MB); a bigger file is not merged.
const maxMergeCells = 16_000_000

// Merge is a line-based three-way merge (diff3). base is the common ancestor, ours the file now, theirs the file
// with the proposal applied. It returns the merged text, how many lines of ours changed since base and were kept
// (changed), and how many places both sides changed differently (conflicts). With conflicts > 0 the text is not
// to be written. ok is false when the files are too large to compare.
func Merge(base, ours, theirs string) (text string, changed, conflicts int, ok bool) {
	b, o, t := splitLines(base), splitLines(ours), splitLines(theirs)
	mo, ok1 := lineMatches(b, o)
	mt, ok2 := lineMatches(b, t)
	if !ok1 || !ok2 {
		return "", 0, 0, false
	}
	var out []string
	pb, po, pt := -1, -1, -1
	emit := func(nb, no, nt int) {
		cb, co, ct := b[pb+1:nb], o[po+1:no], t[pt+1:nt]
		switch {
		case equalLines(co, cb):
			out = append(out, ct...)
		case equalLines(ct, cb), equalLines(co, ct):
			out = append(out, co...)
			changed += max(len(co), len(cb))
		default:
			conflicts++
		}
	}
	for i := range b {
		if mo[i] < 0 || mt[i] < 0 {
			continue
		}
		emit(i, mo[i], mt[i])
		out = append(out, b[i])
		pb, po, pt = i, mo[i], mt[i]
	}
	emit(len(b), len(o), len(t))
	text = strings.Join(out, "\n")
	if len(out) > 0 && (ours == "" || strings.HasSuffix(ours, "\n")) {
		text += "\n"
	}
	return text, changed, conflicts, true
}

func equalLines(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// lineMatches pairs each line of a with a line of b along a longest common subsequence: m[i] is the index in b
// matched with a[i], or -1. ok is false when the table would be too big.
func lineMatches(a, b []string) (m []int, ok bool) {
	m = make([]int, len(a))
	for i := range m {
		m[i] = -1
	}
	p := 0
	for p < len(a) && p < len(b) && a[p] == b[p] {
		m[p] = p
		p++
	}
	s := 0
	for s < len(a)-p && s < len(b)-p && a[len(a)-1-s] == b[len(b)-1-s] {
		m[len(a)-1-s] = len(b) - 1 - s
		s++
	}
	ma, mb := a[p:len(a)-s], b[p:len(b)-s]
	n, k := len(ma), len(mb)
	if n == 0 || k == 0 {
		return m, true
	}
	if (n+1)*(k+1) > maxMergeCells {
		return nil, false
	}
	w := k + 1
	dp := make([]int32, (n+1)*w)
	for i := n - 1; i >= 0; i-- {
		for j := k - 1; j >= 0; j-- {
			if ma[i] == mb[j] {
				dp[i*w+j] = dp[(i+1)*w+j+1] + 1
			} else {
				dp[i*w+j] = max(dp[(i+1)*w+j], dp[i*w+j+1])
			}
		}
	}
	for i, j := 0, 0; i < n && j < k; {
		switch {
		case ma[i] == mb[j]:
			m[p+i] = p + j
			i++
			j++
		case dp[(i+1)*w+j] >= dp[i*w+j+1]:
			i++
		default:
			j++
		}
	}
	return m, true
}

// mergeInto tries to apply change row r to a file that moved since the agent wrote it: the proposal's base version
// is the common ancestor, the file now is ours, the base with the change is theirs. On success it sets f to apply
// the merged text and fills m; false means nothing can be merged and the change is outdated.
func (v *review) mergeInto(ctx context.Context, r *row, f *fit, m *gen.ProposalMerge) bool {
	if r.BaseBlob == "" || !f.exists {
		return false
	}
	baseRaw, ok := v.baseBlob(ctx, r)
	if !ok {
		return false
	}
	norm := func(b []byte) string { return strings.ReplaceAll(string(b), "\r\n", "\n") }
	base, ours := norm(baseRaw), norm(f.current)
	var theirs string
	if r.Payload.NewContent != nil {
		theirs = strings.ReplaceAll(*r.Payload.NewContent, "\r\n", "\n")
	} else {
		hs, err := parsePatch(r.Payload.Patch)
		if err != nil {
			return false
		}
		if theirs, err = applyPatch(base, hs); err != nil {
			return false
		}
	}
	text, changed, conflicts, ok := Merge(base, ours, theirs)
	if !ok || conflicts > 0 {
		return false
	}
	if bytes.Contains(f.current, []byte("\r\n")) {
		text = strings.ReplaceAll(text, "\n", "\r\n")
	}
	f.applies, f.result = true, []byte(text)
	m.Outcome = gen.ProposalMergeOutcomeMerged
	switch changed {
	case 0:
		m.Note = "Plumb merged your proposal with the changes made to the file since."
	case 1:
		m.Note = "Plumb merged your proposal with the 1 line that changed since."
	default:
		m.Note = fmt.Sprintf("Plumb merged your proposal with the %d lines that changed since.", changed)
	}
	return true
}
