package prior

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"unicode"
)

// Doc is one corpus entry: a rejected decision, an option of it, or an idea. Text is everything searchable about it
// (title, question, reasoning, option titles); Title is counted twice.
type Doc struct {
	Key   string
	Title string
	Text  string
}

// Query is the proposal. Paths add matching terms but never dilute the score (see Rank).
type Query struct {
	Text  string
	Paths []string
}

// Ranked is one result. Score is normalised to 0..1. Tripwire is the tripwire pattern that hit, if any, and then the
// entry is returned even below Threshold. Semantic is the embedding part, always zero in M5.
type Ranked struct {
	Key      string
	Score    float64
	Tripwire string
	Semantic float64
}

// Rank scores docs against q and returns at most MaxMatches results: those with Score >= Threshold, or with a hit in
// tripwires (doc key -> pattern), best first, ties by key. Among the results, the first doc of each tripwire pattern
// comes before a second doc of a pattern already listed, so one subject that many decisions turned down does not
// crowd out another subject the proposal also names.
//
// Score is the larger of two similarities, each 0..1:
//   - the BM25 sum over the query's unique text terms, divided by the score an ideal document would get (each term
//     once, length = the query's length, same corpus statistics); capped at 1. Query terms absent from the corpus
//     count against the match, so a proposal that shares one word with a rejected decision does not pass. Path
//     terms add to the numerator only.
//   - the title overlap: the Dice coefficient of the query's text terms and the doc title's terms (twice the shared
//     terms over the sum of both counts). It does not depend on how long the doc's text is, so a decision written up
//     at length is found by its title as easily as a short one, and a title that shares one word with a longer
//     proposal stays below Threshold.
func Rank(q Query, docs []Doc, tripwires map[string]string) []Ranked {
	qt := uniq(Tokens(q.Text))
	if len(docs) == 0 {
		return nil
	}
	pt := uniq(pathTokens(q.Paths))
	tokens := make([][]string, len(docs))
	df := map[string]int{}
	total := 0
	for i, d := range docs {
		tokens[i] = Tokens(d.Title + " " + d.Title + " " + d.Text)
		total += len(tokens[i])
		seen := map[string]bool{}
		for _, t := range tokens[i] {
			if !seen[t] {
				seen[t] = true
				df[t]++
			}
		}
	}
	n := float64(len(docs))
	avg := math.Max(1, float64(total)/n)
	idf := func(t string) float64 {
		f := float64(df[t])
		return math.Log(1 + (n-f+0.5)/(f+0.5))
	}
	denom := 0.0
	ideal := (BM25K1 + 1) / (1 + BM25K1*(1-BM25B+BM25B*float64(len(qt))/avg))
	for _, t := range qt {
		denom += idf(t) * ideal
	}
	var out []Ranked
	for i, d := range docs {
		tf := map[string]int{}
		for _, t := range tokens[i] {
			tf[t]++
		}
		dl := float64(len(tokens[i]))
		sum := 0.0
		for _, t := range slices.Concat(qt, pt) {
			f := float64(tf[t])
			if f == 0 {
				continue
			}
			sum += idf(t) * f * (BM25K1 + 1) / (f + BM25K1*(1-BM25B+BM25B*dl/avg))
		}
		score := 0.0
		if denom > 0 {
			score = math.Min(1, sum/denom)
		}
		score = math.Max(score, dice(qt, uniq(Tokens(d.Title))))
		hit := tripwires[d.Key]
		if score >= Threshold || hit != "" {
			out = append(out, Ranked{Key: d.Key, Score: score, Tripwire: hit})
		}
	}
	slices.SortFunc(out, func(a, b Ranked) int {
		return cmp.Or(cmp.Compare(b.Score, a.Score), cmp.Compare(a.Key, b.Key))
	})
	listed := map[string]bool{}
	var firsts, repeats []Ranked
	for _, r := range out {
		p := strings.ToLower(r.Tripwire)
		if p != "" && listed[p] {
			repeats = append(repeats, r)
			continue
		}
		listed[p] = p != ""
		firsts = append(firsts, r)
	}
	out = append(firsts, repeats...)
	if len(out) > MaxMatches {
		out = out[:MaxMatches]
	}
	return out
}

// dice is the Dice coefficient of two term sets (each without repeats): 2|a and b| / (|a| + |b|), 0 when either is
// empty.
func dice(a, b []string) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	in := make(map[string]bool, len(a))
	for _, t := range a {
		in[t] = true
	}
	shared := 0
	for _, t := range b {
		if in[t] {
			shared++
		}
	}
	return 2 * float64(shared) / float64(len(a)+len(b))
}

// Ordinary reports whether word is too general to name what a decision turned down: a stop word, a word shorter
// than MinTokenLen, or one of the everyday words of software plans ("data", "store", "file", "table", ...). A
// proposal that shares only such a word with a rejected option is not about that option.
func Ordinary(word string) bool {
	for _, t := range Tokens(word) {
		if !ordinary[t] {
			return false
		}
	}
	return true
}

// ordinary are the everyday words of software plans, as Tokens returns them (lowercase, suffix stripped).
var ordinary = map[string]bool{
	"data": true, "store": true, "stor": true, "storage": true, "file": true, "table": true, "record": true,
	"database": true, "server": true, "service": true, "system": true, "app": true, "application": true,
	"code": true, "tool": true, "page": true, "model": true, "layer": true, "value": true, "change": true,
	"update": true, "test": true, "user": true, "time": true, "date": true, "list": true, "item": true, "plan": true,
	"step": true, "one": true, "new": true, "old": true, "first": true, "more": true, "less": true, "other": true,
	"another": true, "option": true, "way": true, "thing": true, "work": true, "run": true, "make": true,
	"build": true, "keep": true, "write": true, "read": true, "get": true, "set": true, "all": true, "each": true,
	"every": true, "no": true, "not": true, "now": true, "later": true, "simple": true, "custom": true,
	"manual": true, "default": true,
}

var stop = map[string]bool{
	"the": true, "and": true, "for": true, "with": true, "use": true, "using": true, "to": true, "of": true, "in": true,
	"on": true, "is": true, "are": true, "we": true, "it": true, "an": true, "by": true, "as": true, "at": true,
	"be": true, "this": true, "that": true, "from": true, "or": true, "add": true,
}

// Tokens splits s into lowercase terms: runs of letters and digits, camelCase and snake_case split, stop words
// dropped, a plural or -ing/-ed suffix stripped. Deterministic and order-preserving.
func Tokens(s string) []string {
	var out []string
	var cur []rune
	flush := func() {
		if len(cur) == 0 {
			return
		}
		w := stem(strings.ToLower(string(cur)))
		cur = cur[:0]
		if len([]rune(w)) >= MinTokenLen && !stop[w] {
			out = append(out, w)
		}
	}
	rs := []rune(s)
	for i, r := range rs {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			flush()
			continue
		}
		if len(cur) > 0 && unicode.IsUpper(r) {
			prev := rs[i-1]
			nextLower := i+1 < len(rs) && unicode.IsLower(rs[i+1])
			if unicode.IsLower(prev) || unicode.IsDigit(prev) || (unicode.IsUpper(prev) && nextLower) {
				flush()
			}
		}
		cur = append(cur, r)
	}
	flush()
	return out
}

func stem(w string) string {
	switch {
	case len(w) > 5 && strings.HasSuffix(w, "ing"):
		return w[:len(w)-3]
	case len(w) > 4 && strings.HasSuffix(w, "ed"):
		return w[:len(w)-2]
	case len(w) > 3 && strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss"):
		return w[:len(w)-1]
	}
	return w
}

// pathTokens takes the file name (without extension) and the parent directory of each path.
func pathTokens(paths []string) []string {
	var out []string
	for _, p := range paths {
		parts := strings.Split(strings.Trim(p, "/"), "/")
		last := parts[len(parts)-1]
		if i := strings.LastIndexByte(last, '.'); i > 0 {
			last = last[:i]
		}
		out = append(out, Tokens(last)...)
		if len(parts) > 1 {
			out = append(out, Tokens(parts[len(parts)-2])...)
		}
	}
	return out
}

func uniq(ts []string) []string {
	seen := map[string]bool{}
	out := ts[:0:0]
	for _, t := range ts {
		if !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	return out
}
