package query

import (
	"path"
	"slices"
	"strings"
	"unicode"

	"plumb.app/backend/internal/store"
)

// The ways a refusal can match an agent instruction rule, best first (labels of RefusalSource.match).
const (
	MatchQuote        = "quote"
	MatchCloseWording = "close_wording"
	MatchSameSubject  = "same_subject"
)

// Bounds of the instruction comparison (S10): the rules compared and the matches returned.
const (
	MaxRefusalRules   = 2000
	MaxRefusalMatches = 5
	// minQuoteTokens is the fewest content words a rule needs for its wording to count as quoted.
	minQuoteTokens = 4
)

// DirectiveMatch is one instruction rule the refusal text matches.
type DirectiveMatch struct {
	Rule  *store.DirectiveRecord
	Match string
	// Overlap is the share of the rule's content words found in the refusal, 0 to 1.
	Overlap float64
}

// MatchDirectives compares a pasted refusal with agent instruction rules, deterministically (no AI, no embeddings):
//
//   - quote: the rule's normalised wording occurs in the refusal as written;
//   - close_wording: at least 60% of the rule's content words (and at least three) are in the refusal;
//   - same_subject: the rule's subject words are all in the refusal and the rule is a must, must-not or avoid rule.
//
// Rules scoped to a folder that cannot contain workPath (when given) are left out. Results are best first, then by
// path order of the input, and bounded by MaxRefusalMatches. It returns the number of rules compared.
func MatchDirectives(text, workPath string, rules []store.DirectiveRecord) ([]DirectiveMatch, int) {
	norm := " " + strings.Join(words(text), " ") + " "
	have := map[string]bool{}
	for _, w := range words(text) {
		have[stem(w)] = true
	}
	var out []DirectiveMatch
	compared := 0
	for i := range rules {
		r := &rules[i]
		if !scopeApplies(r.ScopeGlob, workPath) {
			continue
		}
		compared++
		if m, ok := matchRule(r, norm, have); ok {
			out = append(out, m)
		}
	}
	rank := map[string]int{MatchQuote: 0, MatchCloseWording: 1, MatchSameSubject: 2}
	slices.SortStableFunc(out, func(a, b DirectiveMatch) int {
		if a.Match != b.Match {
			return rank[a.Match] - rank[b.Match]
		}
		switch {
		case a.Overlap > b.Overlap:
			return -1
		case a.Overlap < b.Overlap:
			return 1
		}
		return 0
	})
	if len(out) > MaxRefusalMatches {
		out = out[:MaxRefusalMatches]
	}
	return out, compared
}

func matchRule(r *store.DirectiveRecord, norm string, have map[string]bool) (DirectiveMatch, bool) {
	rw := words(r.Text)
	content := contentWords(rw)
	if len(content) == 0 {
		return DirectiveMatch{}, false
	}
	shared := 0
	for _, w := range content {
		if have[stem(w)] {
			shared++
		}
	}
	overlap := float64(shared) / float64(len(content))
	m := DirectiveMatch{Rule: r, Overlap: overlap}
	switch {
	case len(content) >= minQuoteTokens && strings.Contains(norm, " "+strings.Join(rw, " ")+" "):
		m.Match = MatchQuote
	case shared >= 3 && overlap >= 0.6:
		m.Match = MatchCloseWording
	case sameSubject(r, have):
		m.Match = MatchSameSubject
	default:
		return DirectiveMatch{}, false
	}
	return m, true
}

// sameSubject holds when the rule forbids or requires something and every content word of its subject is in the
// refusal.
func sameSubject(r *store.DirectiveRecord, have map[string]bool) bool {
	switch r.Modality {
	case store.ModalityMust, store.ModalityMustNot, store.ModalityAvoid:
	default:
		return false
	}
	sub := contentWords(words(r.Subject))
	if len(sub) == 0 {
		return false
	}
	for _, w := range sub {
		if !have[stem(w)] {
			return false
		}
	}
	return true
}

// scopeApplies reports whether a rule limited to glob can apply to work at workPath. A rule with no scope, or a
// refusal with no path, always applies.
func scopeApplies(glob, workPath string) bool {
	glob, workPath = strings.Trim(glob, "/"), strings.Trim(workPath, "/")
	if glob == "" || workPath == "" {
		return true
	}
	if !strings.ContainsAny(glob, "*?[") {
		return workPath == glob || strings.HasPrefix(workPath, glob+"/") || strings.HasPrefix(glob, workPath+"/")
	}
	if ok, _ := path.Match(glob, workPath); ok {
		return true
	}
	ok, _ := path.Match(glob, path.Base(workPath))
	return ok
}

// words lowercases s and splits it into letter and digit runs.
func words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

var stopWords = map[string]bool{"a": true, "an": true, "the": true, "and": true, "or": true, "of": true, "to": true, "in": true,
	"on": true, "for": true, "with": true, "is": true, "are": true, "be": true, "it": true, "this": true, "that": true,
	"i": true, "you": true, "we": true, "can": true, "cannot": true, "not": true, "no": true, "do": true, "does": true,
	"don": true, "t": true, "s": true, "as": true, "at": true, "by": true, "from": true, "my": true, "your": true,
	"without": true, "first": true, "any": true, "all": true, "should": true, "must": true, "never": true, "always": true,
	"please": true, "but": true, "so": true, "if": true, "will": true, "would": true, "have": true, "has": true}

func contentWords(ws []string) []string {
	out := make([]string, 0, len(ws))
	for _, w := range ws {
		if !stopWords[w] && len(w) > 1 {
			out = append(out, w)
		}
	}
	return out
}

// stem folds a plural so "migrations" and "migration" compare equal; nothing cleverer is attempted.
func stem(w string) string {
	if len(w) > 3 && strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") {
		return w[:len(w)-1]
	}
	return w
}
