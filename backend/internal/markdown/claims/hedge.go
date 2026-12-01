package claims

import (
	"regexp"
	"strings"

	"plumb.app/backend/internal/markdown/doc"
)

// reHedge is the hedge lexicon (APP_DESIGN §10.9). "?" is handled separately.
var reHedge = regexp.MustCompile(`(?i)\b(?:probably|likely|may|might|appears|seems|we believe|nearest|closest|family|suspected|hypothes\w*|unconfirmed|not yet verified|inferred|tbd)\b`)

// hedgeCues returns the lower-case hedge cues of a sentence in order of first appearance,
// with "?" for a question mark that ends a clause outside code. endsWithQuestion is true when
// the sentence closes with "?".
func hedgeCues(sentence string, code []seg) (cues []string, endsWithQuestion bool) {
	type hit struct {
		pos int
		cue string
	}
	var hits []hit
	inCode := func(p int) bool {
		for _, c := range code {
			if p >= c.start && p < c.end {
				return true
			}
		}
		return false
	}
	for _, m := range reHedge.FindAllStringIndex(sentence, -1) {
		w := sentence[m[0]:m[1]]
		if inCode(m[0]) {
			continue
		}
		// "May 2026" is a month, not a hedge.
		if w == "May" && m[1] < len(sentence) && sentence[m[1]] == ' ' && m[1]+1 < len(sentence) &&
			sentence[m[1]+1] >= '0' && sentence[m[1]+1] <= '9' {
			continue
		}
		hits = append(hits, hit{m[0], strings.ToLower(w)})
	}
	for i := range len(sentence) {
		if sentence[i] != '?' || inCode(i) {
			continue
		}
		j := i + 1
		for j < len(sentence) && strings.IndexByte(")]\"'*", sentence[j]) >= 0 {
			j++
		}
		if j == len(sentence) || isSpaceByte(sentence[j]) {
			hits = append(hits, hit{i, "?"})
		}
	}
	trimmed := strings.TrimRight(sentence, ")]\"'* ")
	endsWithQuestion = strings.HasSuffix(trimmed, "?")
	seen := map[string]bool{}
	for len(hits) > 0 {
		k := 0
		for i, h := range hits {
			if h.pos < hits[k].pos {
				k = i
			}
		}
		if c := hits[k].cue; !seen[c] {
			seen[c] = true
			cues = append(cues, c)
		}
		hits = append(hits[:k], hits[k+1:]...)
	}
	return cues, endsWithQuestion
}

// assertionOf is the lexicon verdict: a closing "?" is speculative, any hedge cue hedged.
func assertionOf(cues []string, endsWithQuestion bool) doc.Assertion {
	switch {
	case endsWithQuestion:
		return doc.Speculative
	case len(cues) > 0:
		return doc.Hedged
	}
	return doc.Asserted
}

// IsSpeculationHeading reports whether a section heading names a speculation section
// (Hypothesis, Speculation, ...). The caller turns matching sections into
// Options.SpeculationSections.
func IsSpeculationHeading(heading string) bool {
	h := strings.ToLower(strings.TrimSpace(heading))
	for _, w := range []string{"hypothesis", "hypotheses", "speculation", "speculative"} {
		if strings.Contains(h, w) {
			return true
		}
	}
	return false
}
