package changereport

import (
	"cmp"
	"math/bits"
	"slices"
)

// Section is the part of a parsed section the engine needs.
type Section struct {
	Ordinal    int    `json:"ordinal"`
	Level      int    `json:"level"`
	Heading    string `json:"heading"`
	Anchor     string `json:"anchor"`
	Path       string `json:"path"`
	WordCount  int    `json:"word_count"`
	BodySHA256 string `json:"body_sha256"`
	// SimHash is meaningful only when HasSimHash.
	SimHash      uint64 `json:"-"`
	HasSimHash   bool   `json:"-"`
	TasksTotal   int    `json:"-"`
	TasksChecked int    `json:"-"`
}

// Change is how a section changed.
type Change string

// The section changes.
const (
	Unchanged Change = "unchanged"
	Modified  Change = "modified"
	Moved     Change = "moved"
	Renamed   Change = "renamed"
	Added     Change = "added"
	Removed   Change = "removed"
)

// Pair is one entry of an alignment. Old is -1 for an added section and New is -1 for a removed one (ordinals).
type Pair struct {
	Change Change `json:"change"`
	Old    int    `json:"old"`
	New    int    `json:"new"`
	// Path is the new path (the old one for a removed section).
	Path string `json:"path"`
	// BodyChanged is set for a moved or renamed section whose body also changed.
	BodyChanged bool `json:"body_changed,omitempty"`
}

// Alignment is the pairing of two section lists, ordered by new ordinal (removed ones by old ordinal at the end).
type Alignment struct {
	Pairs []Pair `json:"pairs"`
}

// Hamming returns the number of differing bits.
func Hamming(a, b uint64) int { return bits.OnesCount64(a ^ b) }

// Align pairs the sections of two versions: equal path first (the n-th of equal paths with the n-th), then equal
// anchor and level, then equal body hash and level, then the same level with SimHash Hamming <= MaxHamming (closest
// first); what is left is added or removed. Equal body_sha256 means unchanged. The result is deterministic.
func Align(a, b []Section) Alignment {
	oldTaken := make([]bool, len(a))
	newTaken := make([]bool, len(b))
	newToOld := make([]int, len(b)) // index into a, or -1
	for i := range newToOld {
		newToOld[i] = -1
	}
	link := func(i, j int) { oldTaken[i], newTaken[j], newToOld[j] = true, true, i }

	// 1. equal path, in order of occurrence.
	byPath := map[string][]int{}
	for i := range a {
		byPath[a[i].Path] = append(byPath[a[i].Path], i)
	}
	for j := range b {
		q := byPath[b[j].Path]
		if len(q) > 0 {
			link(q[0], j)
			byPath[b[j].Path] = q[1:]
		}
	}
	// 2. equal anchor and level, then 3. equal body hash and level.
	pass := func(key func(*Section) (string, bool)) {
		idx := map[string][]int{}
		for i := range a {
			if k, ok := key(&a[i]); ok && !oldTaken[i] {
				idx[k] = append(idx[k], i)
			}
		}
		for j := range b {
			if newTaken[j] {
				continue
			}
			k, ok := key(&b[j])
			if !ok {
				continue
			}
			if q := idx[k]; len(q) > 0 {
				link(q[0], j)
				idx[k] = q[1:]
			}
		}
	}
	pass(func(s *Section) (string, bool) {
		return string(rune('0'+s.Level)) + "\x00" + s.Anchor, s.Anchor != ""
	})
	pass(func(s *Section) (string, bool) {
		return string(rune('0'+s.Level)) + "\x00" + s.BodySHA256, s.BodySHA256 != "" && s.WordCount > 0
	})
	// 4. SimHash among the leftovers.
	var lo, ln []int
	for i := range a {
		if !oldTaken[i] && a[i].HasSimHash {
			lo = append(lo, i)
		}
	}
	for j := range b {
		if !newTaken[j] && b[j].HasSimHash {
			ln = append(ln, j)
		}
	}
	if len(lo)*len(ln) <= MaxSimPairs {
		type cand struct{ d, i, j int }
		var cs []cand
		for _, i := range lo {
			for _, j := range ln {
				if a[i].Level == b[j].Level {
					if d := Hamming(a[i].SimHash, b[j].SimHash); d <= MaxHamming {
						cs = append(cs, cand{d, i, j})
					}
				}
			}
		}
		slices.SortFunc(cs, func(x, y cand) int {
			return cmp.Or(cmp.Compare(x.d, y.d), cmp.Compare(x.i, y.i), cmp.Compare(x.j, y.j))
		})
		for _, c := range cs {
			if !oldTaken[c.i] && !newTaken[c.j] {
				link(c.i, c.j)
			}
		}
	}

	out := Alignment{Pairs: make([]Pair, 0, len(a)+len(b))}
	for j := range b {
		i := newToOld[j]
		if i < 0 {
			out.Pairs = append(out.Pairs, Pair{Change: Added, Old: -1, New: b[j].Ordinal, Path: b[j].Path})
			continue
		}
		same := a[i].BodySHA256 == b[j].BodySHA256
		p := Pair{Old: a[i].Ordinal, New: b[j].Ordinal, Path: b[j].Path}
		switch {
		case a[i].Path == b[j].Path && same:
			p.Change = Unchanged
		case a[i].Path == b[j].Path:
			p.Change = Modified
		case a[i].Heading != b[j].Heading:
			p.Change, p.BodyChanged = Renamed, !same
		default:
			p.Change, p.BodyChanged = Moved, !same
		}
		out.Pairs = append(out.Pairs, p)
	}
	for i := range a {
		if !oldTaken[i] {
			out.Pairs = append(out.Pairs, Pair{Change: Removed, Old: a[i].Ordinal, New: -1, Path: a[i].Path})
		}
	}
	return out
}
