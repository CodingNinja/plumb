package timeline

import (
	"bytes"
	"context"
	"strconv"
	"strings"

	"fmt"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

const (
	diffContext = 3       // unchanged lines shown around each change
	maxDiffCell = 4 << 20 // bound on the exact-diff table; a larger changed middle is shown as replaced
)

func diffOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.DocumentsDiffParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	r, snap, err := call.Scope(ctx, p.Scope)
	if err != nil {
		return nil, err
	}
	page, err := call.Page(p.Cursor, p.Limit)
	if err != nil {
		return nil, err
	}
	start := 0
	if page.Cursor != "" {
		if start, err = strconv.Atoi(string(page.Cursor)); err != nil || start < 0 {
			return nil, fmt.Errorf("%w: cursor", gen.ErrInvalidParams)
		}
	}
	pr, err := resolvePair(ctx, r, p.DocUID, p.FromCommit, p.ToCommit)
	if err != nil {
		return nil, err
	}
	all, err := lineDiffOf(ctx, pr)
	if err != nil {
		return nil, err
	}
	var added, removed int64
	for i := range all {
		switch all[i].Kind {
		case gen.LineChangeKindAdded:
			added++
		case gen.LineChangeKindRemoved:
			removed++
		case gen.LineChangeKindContext:
		}
	}
	end := min(len(all), start+page.Limit)
	start = min(start, len(all))
	var next string
	if end < len(all) {
		next = call.Next(store.Cursor(strconv.Itoa(end)))
	}
	meta, err := kit.MetaOf(ctx, r, &snap)
	if err != nil {
		return nil, err
	}
	lines := all[start:end]
	if lines == nil {
		lines = []gen.LineChange{}
	}
	return &gen.DocumentDiff{
		FromCommit: p.FromCommit, ToCommit: p.ToCommit, Lines: lines, LinesAdded: added, LinesRemoved: removed,
		NextCursor: next, Meta: meta,
	}, nil
}

// lineDiffOf is the whole line diff of the pair, in document order, with a few lines of context round each change.
func lineDiffOf(ctx context.Context, pr *pair) ([]gen.LineChange, error) {
	oldB, err := pr.bytes(ctx, false)
	if err != nil {
		return nil, err
	}
	newB, err := pr.bytes(ctx, true)
	if err != nil {
		return nil, err
	}
	return diffLines(splitLines(oldB), splitLines(newB)), nil
}

func (p *pair) bytes(ctx context.Context, later bool) ([]byte, error) {
	oid, path := p.oldOID, p.oldPath
	if later {
		oid, path = p.newOID, p.newPath
	}
	b, avail, err := p.ex.Bytes(ctx, oid, path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	if avail != repo.Present {
		return nil, fmt.Errorf("%w: that version of %s is not available on this Mac", store.ErrNotFound, path)
	}
	return b, nil
}

func splitLines(b []byte) []string {
	if len(b) == 0 {
		return nil
	}
	b = bytes.TrimSuffix(b, []byte("\n"))
	ls := strings.Split(string(b), "\n")
	for i := range ls {
		ls[i] = strings.TrimSuffix(ls[i], "\r")
	}
	return ls
}

// diffLines is a line diff: the common start and end are trimmed, the middle is solved exactly (longest common
// subsequence) while it is small enough, else shown as replaced. Unchanged lines far from a change are left out.
func diffLines(a, b []string) []gen.LineChange {
	pre := 0
	for pre < len(a) && pre < len(b) && a[pre] == b[pre] {
		pre++
	}
	suf := 0
	for suf < len(a)-pre && suf < len(b)-pre && a[len(a)-1-suf] == b[len(b)-1-suf] {
		suf++
	}
	am, bm := a[pre:len(a)-suf], b[pre:len(b)-suf]
	var all []gen.LineChange
	for i := 0; i < pre; i++ {
		all = append(all, gen.LineChange{Kind: gen.LineChangeKindContext, OldLine: int64(i + 1), NewLine: int64(i + 1), Text: a[i]})
	}
	all = append(all, middle(am, bm, pre)...)
	for i := 0; i < suf; i++ {
		oi, ni := len(a)-suf+i, len(b)-suf+i
		all = append(all, gen.LineChange{Kind: gen.LineChangeKindContext, OldLine: int64(oi + 1), NewLine: int64(ni + 1), Text: a[oi]})
	}
	// Keep only the changes and diffContext lines round them.
	keep := make([]bool, len(all))
	for i := range all {
		if all[i].Kind == gen.LineChangeKindContext {
			continue
		}
		for j := max(0, i-diffContext); j <= min(len(all)-1, i+diffContext); j++ {
			keep[j] = true
		}
	}
	out := []gen.LineChange{}
	for i := range all {
		if keep[i] {
			out = append(out, all[i])
		}
	}
	return out
}

func middle(a, b []string, off int) []gen.LineChange {
	var out []gen.LineChange
	rem := func(i int) {
		out = append(out, gen.LineChange{Kind: gen.LineChangeKindRemoved, OldLine: int64(off + i + 1), Text: a[i]})
	}
	add := func(j int) {
		out = append(out, gen.LineChange{Kind: gen.LineChangeKindAdded, NewLine: int64(off + j + 1), Text: b[j]})
	}
	if len(a)*len(b) > maxDiffCell {
		for i := range a {
			rem(i)
		}
		for j := range b {
			add(j)
		}
		return out
	}
	// lcs[i][j] is the common length of a[i:] and b[j:].
	w := len(b) + 1
	lcs := make([]int32, (len(a)+1)*w)
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				lcs[i*w+j] = lcs[(i+1)*w+j+1] + 1
			} else {
				lcs[i*w+j] = max(lcs[(i+1)*w+j], lcs[i*w+j+1])
			}
		}
	}
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		switch {
		case a[i] == b[j]:
			out = append(out, gen.LineChange{Kind: gen.LineChangeKindContext, OldLine: int64(off + i + 1), NewLine: int64(off + j + 1), Text: a[i]})
			i++
			j++
		case lcs[(i+1)*w+j] >= lcs[i*w+j+1]:
			rem(i)
			i++
		default:
			add(j)
			j++
		}
	}
	for ; i < len(a); i++ {
		rem(i)
	}
	for ; j < len(b); j++ {
		add(j)
	}
	return out
}
