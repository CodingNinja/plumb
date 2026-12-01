// Package fuzzy is the name matcher of knowledge.search (decisions/b2-33-fuzzy-search.md): Alfred-style subsequence
// matching of a query against a short name (a title, a heading, a path), scored so that word starts, camelCase,
// underscore and slash boundaries, initials, contiguous runs and short names win, with light typo tolerance (one
// swapped pair of letters, or one extra or wrong letter) for words of four letters or more.
//
// Each query word must match on its own, in any order; the first letter of every word must land on a word start
// (so "ppl" does not find "apple", as in Alfred). Matching is on lower-cased runes; offsets are rune offsets.
package fuzzy

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Range is matched runes [Start, End) of a target.
type Range struct{ Start, End int }

// How a match was made, best first. Strong kinds rank above Fuzzy and Typo (see Strong).
type How uint8

const (
	// Prefix: every word is the start of the name or of one of its words ("palet" → "Palette").
	Prefix How = iota
	// Initials: the letters hit word starts, as an acronym ("apds" → "APP_DESIGN", "sysp" → "System page").
	Initials
	// Fuzzy: the letters are in order, with gaps inside words.
	Fuzzy
	// Typo: a word matched only after swapping two letters or dropping one.
	Typo
)

// Strong reports whether h ranks with the exact text matches (prefix and initials) rather than after them.
func (h How) Strong() bool { return h <= Initials }

// String is the plain-words name used in why.match.
func (h How) String() string {
	switch h {
	case Prefix:
		return "word start"
	case Initials:
		return "initials"
	case Fuzzy:
		return "letters in order"
	default:
		return "close spelling"
	}
}

// Result is one match.
type Result struct {
	Score  int
	How    How
	Ranges []Range
}

// Scoring constants (in the spirit of fzf's): a matched letter is worth scoreMatch plus the bonus of its position;
// the first letter of a word counts its bonus twice; a gap costs gapStart plus gapExtend per skipped letter.
const (
	scoreMatch       = 16
	bonusStart       = 10 // the first rune of the target
	bonusSlash       = 10 // after '/'
	bonusBoundary    = 9  // after a space, '_', '-', '.', or other punctuation
	bonusCamel       = 8  // a capital after a lower-case letter, a digit after a letter
	bonusConsecutive = 5
	gapStart         = 3
	gapExtend        = 1 // align relies on this being 1
	typoPenalty      = 24

	// MaxTarget and MaxWord bound the work per name: longer targets are matched on their first MaxTarget runes,
	// longer words are cut.
	MaxTarget = 256
	MaxWord   = 32
	// MinTypo is the shortest word that gets typo tolerance.
	MinTypo = 4
)

// Query is a parsed query, reusable across targets. It is not safe for concurrent use (it holds scratch space).
type Query struct {
	Words [][]rune
	// Mask is the set of letter classes the words need (see CharMask); StartMask the classes of their first letters.
	Mask, StartMask uint64
	words           []string
	// Typos lets a word of MinTypo letters or more match with one swapped pair or one extra or wrong letter.
	Typos bool

	// scratch
	t     []rune
	lower []rune
	bonus []int
	score []int
	back  []int
}

// Parse splits text into lower-cased words on spaces, with typo tolerance on. Characters other than letters, digits and the separators
// _ - . / are dropped. An empty result means nothing to match.
func Parse(text string) *Query {
	q := &Query{Typos: true}
	for _, f := range strings.Fields(strings.ToLower(text)) {
		var w []rune
		for _, r := range f {
			if unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("_-./", r) {
				w = append(w, r)
			}
		}
		if len(w) == 0 {
			continue
		}
		if len(w) > MaxWord {
			w = w[:MaxWord]
		}
		q.Words = append(q.Words, w)
		q.words = append(q.words, string(w))
		q.StartMask |= runeBit(w[0])
		for _, r := range w {
			q.Mask |= runeBit(r)
		}
	}
	return q
}

// Clone returns a copy with its own scratch space (for another goroutine), with typo tolerance set to typos.
func (q *Query) Clone(typos bool) *Query {
	return &Query{Words: q.Words, Mask: q.Mask, StartMask: q.StartMask, words: q.words, Typos: typos}
}

// Terms returns the query's words.
func (q *Query) Terms() []string { return q.words }

// Empty reports a query without words.
func (q *Query) Empty() bool { return len(q.Words) == 0 }

func runeBit(r rune) uint64 {
	switch {
	case r >= 'a' && r <= 'z':
		return 1 << (r - 'a')
	case r >= '0' && r <= '9':
		return 1 << (26 + r - '0')
	case r < utf8.RuneSelf:
		return 1 << 36 // punctuation shares one bit
	default:
		return 1 << (37 + uint(r)%27)
	}
}

// CharMask returns the classes of the lower-cased runes of s, and the classes of the runes that start a word: the
// prefilter of a name index (a name can match only if it has every class the query needs, and a word start for
// each word's first letter).
func CharMask(s string) (all, starts uint64) {
	prev := rune(0)
	i := 0
	for _, r := range s {
		if i == MaxTarget {
			break
		}
		lr := unicode.ToLower(r)
		all |= runeBit(lr)
		if boundaryBonus(prev, r, i) > 0 {
			starts |= runeBit(lr)
		}
		prev = r
		i++
	}
	return all, starts
}

func isSep(r rune) bool {
	return !unicode.IsLetter(r) && !unicode.IsDigit(r)
}

func boundaryBonus(prev, cur rune, i int) int {
	if isSep(cur) {
		return 0
	}
	switch {
	case i == 0:
		return bonusStart
	case prev == '/':
		return bonusSlash
	case isSep(prev):
		return bonusBoundary
	case unicode.IsLower(prev) && unicode.IsUpper(cur):
		return bonusCamel
	case unicode.IsLetter(prev) && unicode.IsDigit(cur):
		return bonusCamel
	}
	return 0
}

// Match scores q against target. ok is false when some word does not match even with one typo.
func (q *Query) Match(target string) (res Result, ok bool) {
	if q.Empty() {
		return Result{}, false
	}
	q.load(target)
	if len(q.t) == 0 {
		return Result{}, false
	}
	res.How = Prefix
	for _, w := range q.Words {
		s, how, rs, found := q.word(w)
		if !found {
			return Result{}, false
		}
		res.Score += s
		res.How = max(res.How, how)
		res.Ranges = append(res.Ranges, rs...)
	}
	res.Ranges = Merge(res.Ranges)
	// Shorter names win between equals: a small cost per rune that no word matched.
	matched := 0
	for _, r := range res.Ranges {
		matched += r.End - r.Start
	}
	res.Score -= (len(q.t) - matched) / 4
	return res, true
}

func (q *Query) load(target string) {
	q.t = q.t[:0]
	for _, r := range target {
		if len(q.t) == MaxTarget {
			break
		}
		q.t = append(q.t, r)
	}
	n := len(q.t)
	q.lower = grow(q.lower, n)
	q.bonus = growInt(q.bonus, n)
	prev := rune(0)
	for i, r := range q.t {
		q.lower[i] = unicode.ToLower(r)
		q.bonus[i] = boundaryBonus(prev, r, i)
		prev = r
	}
}

func grow(s []rune, n int) []rune {
	if cap(s) < n {
		return make([]rune, n)
	}
	return s[:n]
}

func growInt(s []int, n int) []int {
	if cap(s) < n {
		return make([]int, n)
	}
	return s[:n]
}

// word matches one word: exactly, else (for long enough words) with one swap or one dropped letter.
func (q *Query) word(w []rune) (int, How, []Range, bool) {
	if s, rs, ok := q.align(w); ok {
		return s, classify(rs, q.bonus, len(w)), rs, true
	}
	if !q.Typos || len(w) < MinTypo {
		return 0, 0, nil, false
	}
	best, bestRs, found := 0, []Range(nil), false
	v := make([]rune, len(w))
	try := func(c []rune) {
		if s, rs, ok := q.align(c); ok && (!found || s > best) {
			best, bestRs, found = s, rs, true
		}
	}
	for i := 0; i+1 < len(w); i++ { // swapped pair
		if w[i] == w[i+1] {
			continue
		}
		copy(v, w)
		v[i], v[i+1] = v[i+1], v[i]
		try(v)
	}
	for i := range w { // one extra or wrong letter
		c := append(append(make([]rune, 0, len(w)-1), w[:i]...), w[i+1:]...)
		try(c)
	}
	if !found {
		return 0, 0, nil, false
	}
	return best - typoPenalty, Typo, bestRs, true
}

// classify names how a word matched from its ranges: one run at a word start is a prefix; runs that each start at a
// word start (the last one may end inside a word: "apds" → APP_DESIGN) are initials; anything else is fuzzy.
func classify(rs []Range, bonus []int, n int) How {
	for i, r := range rs {
		if bonus[r.Start] == 0 && (i < len(rs)-1 || r.End-r.Start > 1) {
			return Fuzzy
		}
	}
	if len(rs) == 1 && rs[0].End-rs[0].Start == n {
		return Prefix
	}
	return Initials
}

// align is the best alignment of w (lower-cased) as a subsequence of the loaded target whose first letter is on a
// word start: a dynamic programme over (word letter, target rune) with a back pointer per cell for the ranges.
func (q *Query) align(w []rune) (int, []Range, bool) {
	n, m := len(w), len(q.t)
	if n > m {
		return 0, nil, false
	}
	// Quick reject: w must be a subsequence at all.
	j := 0
	for i := 0; i < m && j < n; i++ {
		if q.lower[i] == w[j] {
			j++
		}
	}
	if j < n {
		return 0, nil, false
	}
	const none = -1 << 30
	q.score = growInt(q.score, n*m)
	q.back = growInt(q.back, n*m)
	for i := 0; i < n; i++ {
		bestPrev, bestPrevAt := none, -1 // max over k <= j-2 of score[i-1][k] + k
		for j := 0; j < m; j++ {
			c := i*m + j
			q.score[c], q.back[c] = none, -1
			if i > 0 && j >= 2 {
				if s := q.score[(i-1)*m+j-2]; s != none && s+(j-2) > bestPrev {
					bestPrev, bestPrevAt = s+(j-2), j-2
				}
			}
			if q.lower[j] != w[i] {
				continue
			}
			b := q.bonus[j]
			if i == 0 {
				if b == 0 {
					continue // a word starts on a word start
				}
				q.score[c] = scoreMatch + 2*b
				continue
			}
			best, from := none, -1
			if j >= 1 {
				if s := q.score[(i-1)*m+j-1]; s != none {
					cb := max(b, bonusConsecutive, q.runBonus(i-1, j-1, m))
					best, from = s+scoreMatch+cb, j-1
				}
			}
			if bestPrev != none {
				// A gap of g = j-k-1 runes costs gapStart + (g-1)*gapExtend; with gapExtend 1 that is
				// score[k] + k - j + 2 - gapStart, so the best k is the running maximum of score[k] + k.
				s := bestPrev - j + 2 - gapStart + scoreMatch + b
				if s > best {
					best, from = s, bestPrevAt
				}
			}
			q.score[c], q.back[c] = best, from
		}
	}
	best, at := none, -1
	for j := 0; j < m; j++ {
		if s := q.score[(n-1)*m+j]; s > best {
			best, at = s, j
		}
	}
	if at < 0 {
		return 0, nil, false
	}
	pos := make([]int, n)
	for i := n - 1; i >= 0; i-- {
		pos[i] = at
		at = q.back[i*m+at]
	}
	var rs []Range
	for _, p := range pos {
		if len(rs) > 0 && rs[len(rs)-1].End == p {
			rs[len(rs)-1].End++
			continue
		}
		rs = append(rs, Range{p, p + 1})
	}
	return best, rs, true
}

// runBonus is the bonus of the start of the consecutive run that ends at (i, j): a run that starts on a word start
// keeps that bonus for every letter of it.
func (q *Query) runBonus(i, j, m int) int {
	for i > 0 && q.back[i*m+j] == j-1 {
		i, j = i-1, j-1
	}
	return q.bonus[j]
}

// Merge sorts ranges and joins overlapping or touching ones.
func Merge(rs []Range) []Range {
	if len(rs) < 2 {
		return rs
	}
	for i := 1; i < len(rs); i++ { // insertion sort: a handful of ranges
		for j := i; j > 0 && rs[j].Start < rs[j-1].Start; j-- {
			rs[j], rs[j-1] = rs[j-1], rs[j]
		}
	}
	out := rs[:1]
	for _, r := range rs[1:] {
		last := &out[len(out)-1]
		if r.Start <= last.End {
			last.End = max(last.End, r.End)
			continue
		}
		out = append(out, r)
	}
	return out
}
