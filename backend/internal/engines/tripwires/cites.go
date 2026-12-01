package tripwires

import (
	"strings"
	"unicode"
)

// A sentence that names the decision it would trip (its title, or its id) reports that decision; it is not someone
// reopening it. "... including 'Use PostgreSQL as the database' (rejected in ADR-0021) ..." mentions PostgreSQL
// because it cites the decision that rejected it. Such a sentence is never a hit, while a sentence that uses the
// watched words without naming the decision still is.

// Cites are the phrases that name a decision: its title and its key, each in the forms a sentence writes them
// (a key "adr:0012" is also written "ADR-0012", "ADR 0012" and "ADR-12"). Empty phrases and phrases too short to
// tell anything are left out. A numbered id names the decision by itself. Words (a title, or a key that is a slug
// like "use-redis") name it only when there are at least citeMinWords of them: "we use redis for caching" contains
// the title "Use Redis" and is exactly the sentence that reopens the decision.
func Cites(title, key string) []string {
	var out []string
	add := func(s string) {
		n := normCite(s)
		if len(n) < 3 {
			return
		}
		if !strings.ContainsAny(n, "0123456789") && len(strings.Fields(n)) < citeMinWords {
			return
		}
		out = append(out, " "+n+" ")
	}
	add(title)
	add(key)
	if n := normCite(key); n != "" {
		var parts []string
		changed := false
		for _, w := range strings.Fields(n) {
			if z := strings.TrimLeft(w, "0"); z != w && z != "" {
				w, changed = z, true
			}
			parts = append(parts, w)
		}
		if changed {
			add(strings.Join(parts, " "))
		}
	}
	return out
}

// citeMinWords is the fewest words a title (or a slug key) needs before a sentence that contains it is taken to cite
// the decision rather than to use its words.
const citeMinWords = 4

// normCite lower-cases s and turns every run of characters that are not letters or digits into one space.
func normCite(s string) string {
	var b strings.Builder
	space := true
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			space = false
		} else if !space {
			b.WriteByte(' ')
			space = true
		}
	}
	return strings.TrimSpace(b.String())
}

// usesWordUncited reports whether line has pat (a whole word, lower case) somewhere outside the sentences that name
// the decision (cites from Cites). With no cites it is simply whether the line has the word.
func usesWordUncited(line, pat string, cites []string) bool {
	low := strings.ToLower(line)
	if len(cites) == 0 {
		return hasWord(low, pat) >= 0
	}
	for start := 0; start < len(low); {
		end := sentenceEnd(low, start)
		sent := low[start:end]
		if hasWord(sent, pat) >= 0 && !namesDecision(sent, cites) {
			return true
		}
		start = end
	}
	return false
}

// sentenceEnd is the index where the sentence of s that starts at from ends: after a full stop, "!" or "?" that is
// followed by a space (a dot inside "v1.2" or "0012.md" does not end it), or at the end of s.
func sentenceEnd(s string, from int) int {
	for i := from; i < len(s); i++ {
		switch s[i] {
		case '.', '!', '?':
			if i+1 < len(s) && s[i+1] == ' ' {
				return i + 2
			}
		}
	}
	return len(s)
}

func namesDecision(sentence string, cites []string) bool {
	n := " " + normCite(sentence) + " "
	for _, c := range cites {
		if strings.Contains(n, c) {
			return true
		}
	}
	return false
}

// firstUncitedWord is firstWord for a decision's watch: the first line with the word that is not just a citation of
// the decision (1-based line and the line's text).
func firstUncitedWord(body, pat string, cites []string) (int, string, bool) {
	if len(body) > MaxTextBytes {
		body = strings.ToValidUTF8(body[:MaxTextBytes], "")
	}
	p := strings.ToLower(pat)
	for n, line := range strings.Split(body, "\n") {
		if usesWordUncited(line, p, cites) {
			return n + 1, strings.TrimSpace(line), true
		}
	}
	return 0, "", false
}
