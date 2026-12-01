package decisions

import (
	"cmp"
	"slices"
	"strings"
	"unicode"
)

// Candidate is one decision as an extractor found it, reduced to what the merge needs.
type Candidate struct {
	// Key is the decision key ("adr:0007", "commit:<oid>", ...).
	Key string
	// Source is the source kind ("adr", "doc_section", "commit_trailer", "code_comment", "commit_pattern").
	Source string
	// Observed is true for basis observed, false for inferred.
	Observed bool
	// Statement is the decision's title and text; its tokens are compared.
	Statement string
	// Subsystem is "" when unknown, which matches any subsystem.
	Subsystem string
	// Path is where the decision was found (a document or source path, or "" for a commit).
	Path string
	// Links are the keys and paths the source links to; Touches are the paths a commit changed.
	Links, Touches []string
	// DecidedMs is the decision time in Unix ms, 0 when unknown.
	DecidedMs int64
}

// Merged is one decision after the merge: the winning candidate and the keys of the candidates folded into it.
type Merged struct {
	Winner Candidate
	// Absorbed are the keys of the other members, in key order.
	Absorbed []string
	// DecidedMs is the earliest known time among the members, 0 when none is known.
	DecidedMs int64
}

// Tokens returns the statement tokens of s: lower-case words of at least MinTokenLen letters or digits, without
// stop words, sorted and unique.
func Tokens(s string) []string {
	words := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	out := words[:0]
	for _, w := range words {
		if len([]rune(w)) >= MinTokenLen && !stop[w] {
			out = append(out, w)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

var stop = map[string]bool{
	"the": true, "and": true, "for": true, "that": true, "this": true, "with": true, "from": true, "are": true,
	"was": true, "will": true, "use": true, "using": true, "not": true, "but": true, "its": true, "our": true,
	"has": true, "have": true, "been": true, "into": true, "than": true, "then": true, "decision": true,
}

// Jaccard returns |a ∩ b| / |a ∪ b| of two sorted unique token lists; two empty lists give 0.
func Jaccard(a, b []string) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	i, j, both := 0, 0, 0
	for i < len(a) && j < len(b) {
		switch c := strings.Compare(a[i], b[j]); {
		case c == 0:
			both++
			i++
			j++
		case c < 0:
			i++
		default:
			j++
		}
	}
	return float64(both) / float64(len(a)+len(b)-both)
}

// sourceRank orders sources by how authoritative they are as the winner of a merge (lower wins).
func sourceRank(s string) int {
	switch s {
	case "adr":
		return 0
	case "doc_section":
		return 1
	case "commit_trailer":
		return 2
	case "code_comment":
		return 3
	case "commit_pattern":
		return 4
	}
	return 5
}

// Merge merges the candidates that describe the same decision, deterministically (the order of cands is
// irrelevant). Two candidates merge when they share a subsystem (an unknown one matches any), their statement tokens
// have Jaccard >= MergeJaccard, and one links to or touches the other (its key or path is among the other's Links or
// Touches). Merging is transitive through such pairs. Everything else stays apart. The pair search goes through the
// link targets, so it is linear in the links, never quadratic in the candidates. The result is ordered by winner key.
func Merge(cands []Candidate) []Merged {
	cs := slices.Clone(cands)
	slices.SortFunc(cs, func(a, b Candidate) int { return cmp.Compare(a.Key, b.Key) })
	cs = slices.CompactFunc(cs, func(a, b Candidate) bool { return a.Key == b.Key })
	toks := make([][]string, len(cs))
	byTarget := map[string][]int{}
	for i := range cs {
		toks[i] = Tokens(cs[i].Statement)
		byTarget[cs[i].Key] = append(byTarget[cs[i].Key], i)
		if cs[i].Path != "" {
			byTarget[cs[i].Path] = append(byTarget[cs[i].Path], i)
		}
	}
	parent := make([]int, len(cs))
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(x int) int {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	for i := range cs {
		for _, ref := range slices.Concat(cs[i].Links, cs[i].Touches) {
			for _, j := range byTarget[ref] {
				if j == i || !sameSubsystem(cs[i].Subsystem, cs[j].Subsystem) || Jaccard(toks[i], toks[j]) < MergeJaccard {
					continue
				}
				if a, b := find(i), find(j); a != b {
					parent[max(a, b)] = min(a, b) // the lower index (lower key) is the root: deterministic
				}
			}
		}
	}
	groups := map[int][]int{}
	for i := range cs {
		r := find(i)
		groups[r] = append(groups[r], i)
	}
	out := make([]Merged, 0, len(groups))
	for _, g := range groups {
		out = append(out, mergeGroup(cs, g))
	}
	slices.SortFunc(out, func(a, b Merged) int { return cmp.Compare(a.Winner.Key, b.Winner.Key) })
	return out
}

func sameSubsystem(a, b string) bool { return a == "" || b == "" || a == b }

func mergeGroup(cs []Candidate, g []int) Merged {
	best := g[0]
	for _, i := range g[1:] {
		a, b := &cs[i], &cs[best]
		if ra, rb := sourceRank(a.Source), sourceRank(b.Source); ra != rb {
			if ra < rb {
				best = i
			}
			continue
		}
		if a.Observed != b.Observed {
			if a.Observed {
				best = i
			}
			continue
		}
		// equal rank and basis: the lower key stays (g is in key order)
	}
	m := Merged{Winner: cs[best]}
	for _, i := range g {
		if i != best {
			m.Absorbed = append(m.Absorbed, cs[i].Key)
		}
		if t := cs[i].DecidedMs; t > 0 && (m.DecidedMs == 0 || t < m.DecidedMs) {
			m.DecidedMs = t
		}
	}
	slices.Sort(m.Absorbed)
	return m
}
