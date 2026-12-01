package instrules

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"plumb.app/backend/internal/engines/engine"
)

// conflictPair is two directives that give opposite instructions about one lexicon category; Subject is the one
// the finding is about.
type conflictPair struct {
	Subject, Other *Directive
	Category       string
	Why            string
}

// scopeDir returns the literal directory prefix of a scope glob ("" for the whole repository): everything before the
// first wildcard, cut at the last slash.
func scopeDir(glob string) string {
	if i := strings.IndexAny(glob, "*?[{"); i >= 0 {
		glob = glob[:i]
	}
	glob = strings.TrimPrefix(glob, "/")
	if glob != "" && !strings.HasSuffix(glob, "/") {
		if i := strings.LastIndex(glob, "/"); i >= 0 {
			glob = glob[:i+1]
		} else {
			glob = ""
		}
	}
	return glob
}

// scopesOverlap reports whether two directives can apply to the same file: one scope's directory contains the
// other's (the whole repository contains everything).
func scopesOverlap(a, b string) bool {
	da, db := scopeDir(a), scopeDir(b)
	return strings.HasPrefix(da, db) || strings.HasPrefix(db, da)
}

func tokensOf(d *Directive, category string) []Token {
	var out []Token
	for _, t := range d.Tokens {
		if t.Category == category {
			out = append(out, t)
		}
	}
	return out
}

func hasValue(ts []Token, v string) bool {
	return slices.ContainsFunc(ts, func(t Token) bool { return t.Value == v })
}

// negativeCues mark a clause that rules its subject out ("Combine is banned", "never use npm").
var negativeCues = []string{"is banned", "are banned", "must not", "should not", "do not", "don't", "never", "avoid", "is forbidden", "not allowed"}

// polarity is +1 when directive d asks for the token value v, -1 when it rules v out and 0 when it does neither.
// A directive's modality covers the whole sentence, but one sentence can ask for one member and ban another
// ("Use Observation; Combine is banned."): the clause (split at ';' and ',') that names v decides when it carries
// a negative cue, otherwise the modality does.
func polarity(d *Directive, v string) int {
	low, val := strings.ToLower(d.Text), strings.ToLower(v)
	for clause := range strings.FieldsFuncSeq(low, func(r rune) bool { return r == ';' || r == ',' }) {
		if !hasWord(clause, val) {
			continue
		}
		if inCondition(clause, val) {
			// "Before committing a change under spec/messages/, run ...": spec/messages/ says when the
			// instruction applies; the sentence does not ask for it.
			return 0
		}
		if slices.ContainsFunc(negativeCues, func(c string) bool { return strings.Contains(clause, c) }) {
			return -1
		}
		break
	}
	switch {
	case d.positive():
		return 1
	case d.negative():
		return -1
	}
	return 0
}

// conditionWords introduce the condition of an instruction ("when X", "before X", "under X"): what follows says when
// or where the instruction applies and is not itself asked for or ruled out.
var conditionWords = []string{"before", "after", "when", "whenever", "if", "unless", "once", "while", "until", "under"}

// inCondition reports whether the clause (lowercase) names val only as part of a condition: the clause opens with a
// condition word, or a condition word comes before the first mention of val.
func inCondition(clause, val string) bool {
	at := -1
	for i := 0; ; {
		j := strings.Index(clause[i:], val)
		if j < 0 {
			break
		}
		a, b := i+j, i+j+len(val)
		if (a == 0 || !wordByte(clause[a-1])) && (b == len(clause) || !wordByte(clause[b])) {
			at = a
			break
		}
		i = a + 1
	}
	if at < 0 {
		return false
	}
	for w := range strings.FieldsSeq(clause[:at]) {
		if slices.Contains(conditionWords, strings.Trim(w, `"'(`)) {
			return true
		}
	}
	return false
}

// hasWord reports whether text contains v as a whole word ("pnpm" does not contain the word "npm").
func hasWord(text, v string) bool {
	for i := 0; ; {
		j := strings.Index(text[i:], v)
		if j < 0 {
			return false
		}
		a, b := i+j, i+j+len(v)
		if (a == 0 || !wordByte(text[a-1])) && (b == len(text) || !wordByte(text[b])) {
			return true
		}
		i = a + 1
	}
}

func wordByte(c byte) bool {
	return c == '_' || c == '-' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// exclusive reports whether a project normally picks one member of the category, so two directives asking for
// different members disagree ("use npm" against "use pnpm"). Paths and commands are not: a guide names many of
// each ("run X under spec/messages/" and "use /dev/cu.*" are both fine), so they conflict only when one directive
// asks for the very path or command the other rules out.
func exclusive(category string) bool {
	switch category {
	case "path", "command":
		return false
	}
	return true
}

// conflictOf compares two directives in one category. Same member asked for by one and ruled out by the other
// ("Use Combine" against "Combine is banned") conflicts; different members both asked for ("use npm", "use pnpm")
// conflict unless one directive names both; anything else needs a reader (M9) and is not reported.
func conflictOf(a, b *Directive, category string) (conflictPair, bool) {
	ta, tb := tokensOf(a, category), tokensOf(b, category)
	for _, x := range ta {
		for _, y := range tb {
			px, py := polarity(a, x.Value), polarity(b, y.Value)
			switch {
			case x.Value == y.Value && px*py == -1:
				p, n := a, b
				if px < 0 {
					p, n = b, a
				}
				return conflictPair{Subject: p, Other: n, Category: category,
					Why: fmt.Sprintf("%s asks for %s, %s rules it out", p.Path, x.Value, n.Path)}, true
			case x.Value != y.Value && px > 0 && py > 0 && exclusive(category) &&
				!hasValue(ta, y.Value) && !hasValue(tb, x.Value):
				s, o := a, b
				if cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line)) > 0 {
					s, o = b, a
				}
				return conflictPair{Subject: s, Other: o, Category: category,
					Why: fmt.Sprintf("%s asks for %s, %s asks for %s", a.Path, x.Value, b.Path, y.Value)}, true
			}
		}
	}
	return conflictPair{}, false
}

// conflicts finds the conflicting pairs, at most one per pair of directives, by category bucket (so the work is
// bounded by MaxConflictBucket squared per category, never by the number of directives squared).
func conflicts(ds []Directive, st *Stats) []conflictPair {
	buckets := map[string][]*Directive{}
	for i := range ds {
		d := &ds[i]
		if d.Subject == "" && len(d.Tokens) == 0 {
			continue
		}
		seen := map[string]bool{}
		for _, t := range d.Tokens {
			if t.Category != "" && !seen[t.Category] {
				seen[t.Category] = true
				buckets[t.Category] = append(buckets[t.Category], d)
			}
		}
	}
	cats := make([]string, 0, len(buckets))
	for c := range buckets {
		cats = append(cats, c)
	}
	slices.Sort(cats)
	var out []conflictPair
	done := map[string]bool{}
	for _, c := range cats {
		b := buckets[c]
		slices.SortFunc(b, func(x, y *Directive) int {
			return cmp.Or(cmp.Compare(x.Path, y.Path), cmp.Compare(x.Line, y.Line), cmp.Compare(x.Key, y.Key))
		})
		if len(b) > MaxConflictBucket {
			st.SkippedConflicts += len(b) - MaxConflictBucket
			b = b[:MaxConflictBucket]
		}
		for i := range b {
			for j := i + 1; j < len(b); j++ {
				x, y := b[i], b[j]
				if x.Key == y.Key || !scopesOverlap(x.ScopeGlob, y.ScopeGlob) {
					continue
				}
				pk := x.Key + "\x00" + y.Key
				if done[pk] {
					continue
				}
				if p, ok := conflictOf(x, y, c); ok {
					done[pk] = true
					out = append(out, p)
					if len(out) >= MaxPairsPerRule {
						st.Capped = true
						return out
					}
				}
			}
		}
	}
	return out
}

func (b builder) conflict(p conflictPair) (engine.Candidate, error) {
	s, o := p.Subject, p.Other
	ev := []engine.Evidence{
		lineOf(s.Path, s.ContentOID, s.Line, s.Text, engine.EvidenceLocation),
		lineOf(o.Path, o.ContentOID, o.Line, o.Text, engine.EvidenceLocation),
	}
	return b.make(RuleConflict, docSubject(s.Doc, s.Path, s.Line), s.Doc, s.Key+"|"+o.Key, ev,
		map[string]string{
			"path": s.Path, "line": strconv.Itoa(s.Line), "other": o.Path, "other_line": strconv.Itoa(o.Line),
			"category": strings.ReplaceAll(p.Category, "_", " "), "why": p.Why,
		}, "Decide which instruction is right and fix the other.")
}
