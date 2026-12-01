package instrules

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strconv"
	"strings"

	"plumb.app/backend/internal/engines/engine"
)

// driftPair is a block that two agent files share with some lines changed.
type driftPair struct {
	A, B         *File
	StartA, EndA int // 1-based lines in A
	StartB, EndB int
	Anchors      int
	Drifted      int // lines of the block that differ (the larger side of the gaps)
	ExcerptA     string
}

func normLine(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

type anchor struct{ a, b int } // 0-based line indexes

// drifts finds, for every pair of files that share enough distinctive lines, the blocks where the shared lines are
// close together (gaps of at most MaxDriftGap lines) and some lines between them differ. A block whose lines are
// all identical is an exact duplicate (the duplicates engine's finding), not drift. Candidate pairs come from an
// inverted index of lines that are unique in their file, so the work follows the shared lines, not the file pairs.
func drifts(files []File, st *Stats) []driftPair {
	norm := make([][]string, len(files))
	// line -> files in which it is unique, with its index there
	type occ struct{ file, idx int }
	index := map[string][]occ{}
	for i := range files {
		norm[i] = make([]string, len(files[i].Lines))
		count := map[string]int{}
		for k, l := range files[i].Lines {
			n := normLine(l)
			norm[i][k] = n
			if len(n) >= MinAnchorLen {
				count[n]++
			}
		}
		for k, n := range norm[i] {
			if len(n) >= MinAnchorLen && count[n] == 1 {
				index[n] = append(index[n], occ{i, k})
			}
		}
	}
	type fp struct{ a, b int }
	shared := map[fp][]anchor{}
	lines := make([]string, 0, len(index))
	for l := range index {
		lines = append(lines, l)
	}
	slices.Sort(lines)
	for _, l := range lines {
		os := index[l]
		if len(os) < 2 {
			continue
		}
		if len(os) > MaxLineFiles {
			st.SkippedLines++
			continue
		}
		for x := range os {
			for y := x + 1; y < len(os); y++ {
				a, b := os[x], os[y]
				if files[a.file].Path > files[b.file].Path {
					a, b = b, a
				}
				k := fp{a.file, b.file}
				shared[k] = append(shared[k], anchor{a.idx, b.idx})
			}
		}
	}
	keys := make([]fp, 0, len(shared))
	for k := range shared {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(x, y fp) int {
		return cmp.Or(cmp.Compare(files[x.a].Path, files[y.a].Path), cmp.Compare(files[x.b].Path, files[y.b].Path))
	})
	var out []driftPair
	for _, k := range keys {
		as := shared[k]
		if len(as) < MinDriftAnchors {
			continue
		}
		for _, blk := range blocks(monotone(as)) {
			spanA := blk[len(blk)-1].a - blk[0].a + 1
			spanB := blk[len(blk)-1].b - blk[0].b + 1
			span := max(spanA, spanB)
			if span < MinDriftBlockLines || len(blk) < MinDriftAnchors {
				continue
			}
			drifted := span - len(blk)
			if drifted == 0 || drifted*2 > span {
				continue
			}
			out = append(out, driftPair{
				A: &files[k.a], B: &files[k.b],
				StartA: blk[0].a + 1, EndA: blk[len(blk)-1].a + 1, StartB: blk[0].b + 1, EndB: blk[len(blk)-1].b + 1,
				Anchors: len(blk), Drifted: drifted, ExcerptA: files[k.a].Lines[blk[0].a],
			})
			if len(out) >= MaxPairsPerRule {
				st.Capped = true
				return out
			}
		}
	}
	return out
}

// monotone keeps the longest run of anchors increasing in both files (patience sorting on b after sorting by a), so
// moved lines do not tie a block together.
func monotone(as []anchor) []anchor {
	slices.SortFunc(as, func(x, y anchor) int { return cmp.Or(cmp.Compare(x.a, y.a), cmp.Compare(x.b, y.b)) })
	// longest increasing subsequence on b
	tails := []int{} // index into as of the smallest tail of each length
	prev := make([]int, len(as))
	for i := range as {
		lo, hi := 0, len(tails)
		for lo < hi {
			mid := (lo + hi) / 2
			if as[tails[mid]].b < as[i].b {
				lo = mid + 1
			} else {
				hi = mid
			}
		}
		prev[i] = -1
		if lo > 0 {
			prev[i] = tails[lo-1]
		}
		if lo == len(tails) {
			tails = append(tails, i)
		} else {
			tails[lo] = i
		}
	}
	out := make([]anchor, len(tails))
	for k, i := len(tails)-1, tails[len(tails)-1]; k >= 0; k, i = k-1, prev[i] {
		out[k] = as[i]
		if k == 0 {
			break
		}
	}
	return out
}

// blocks splits increasing anchors where the gap in either file exceeds MaxDriftGap lines.
func blocks(as []anchor) [][]anchor {
	var out [][]anchor
	var cur []anchor
	for _, a := range as {
		if len(cur) > 0 {
			last := cur[len(cur)-1]
			if a.a-last.a-1 > MaxDriftGap || a.b-last.b-1 > MaxDriftGap {
				out = append(out, cur)
				cur = nil
			}
		}
		cur = append(cur, a)
	}
	if len(cur) > 0 {
		out = append(out, cur)
	}
	return out
}

func (b builder) drift(p driftPair) (engine.Candidate, error) {
	ev := []engine.Evidence{
		{Kind: engine.EvidenceLocation, Path: p.A.Path, ContentOID: p.A.ContentOID, StartLine: p.StartA, EndLine: p.EndA,
			Excerpt: truncate(p.ExcerptA, engine.MaxExcerpt)},
		{Kind: engine.EvidenceLocation, Path: p.B.Path, ContentOID: p.B.ContentOID, StartLine: p.StartB, EndLine: p.EndB,
			Excerpt: truncate(p.B.Path+" lines "+strconv.Itoa(p.StartB)+"-"+strconv.Itoa(p.EndB), engine.MaxExcerpt)},
	}
	return b.make(RuleDuplicateDrift, docSubject(p.A.Doc, p.A.Path, p.StartA), p.A.Doc, p.B.Doc+":"+blockID(p.ExcerptA), ev,
		map[string]string{"path": p.A.Path, "line": strconv.Itoa(p.StartA), "other": p.B.Path, "drifted": strconv.Itoa(p.Drifted), "differing": strconv.Itoa(p.Drifted)},
		"Keep one copy and import or link it from the other.")
}

// blockID names a block by its first shared line, so the fingerprint survives the block moving in the file.
func blockID(first string) string {
	h := sha256.Sum256([]byte(normLine(first)))
	return hex.EncodeToString(h[:4])
}
