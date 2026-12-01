package claims

import (
	"regexp"
	"slices"
	"strings"
)

// copulas are the copula and identity verbs of claims.spo@1 (§10.9), with the canonical predicate each one stores.
// "are" is "is" so a plural and a singular statement share a pattern_key (Norm makes the subject singular too).
var copulas = []struct{ verb, canon string }{
	{"is based on", "is based on"},
	{"is", "is"},
	{"are", "is"},
	{"was", "was"},
	{"=", "="},
	{"runs", "runs"},
	{"uses", "uses"},
	{"targets", "targets"},
}

// leadLabel matches the epistemic labels and lead-ins written before a statement ("[INFERRED] ", "(READ) ",
// "**READ** ", "OWNER-STATED: ", "READ — "): they say how the statement is known, not what it is about.
var leadLabel = regexp.MustCompile(`^\s*(?:(?:\[[A-Z][A-Z -]*\]|\([A-Z][A-Z -]*\)|\*\*[A-Z][A-Z -]*\*\*:?|[A-Z][A-Z-]+(?: [A-Z]+)?\s*(?::|—|–|\)))\s*)+`)

// parenthetical is an aside in brackets: "S12X (uxdbwabr)" states S12X.
var parenthetical = regexp.MustCompile(`\s*\([^()]*\)`)

// objectEnds end the object: the next clause starts there ("our binnacle is S12X, so the loader applies").
var objectEnds = []string{",", ";", " — ", " – ", " so ", " therefore ", " because ", " which ", " but "}

// subjectStarts start the subject: what comes before is an earlier clause ("After the reset, the gateway is ...").
var subjectStarts = []string{",", ";", ":", " — ", " – "}

// SPO splits a claim sentence (or a refusal premise) at a copula or identity verb into the normalised subject, the
// canonical predicate and the normalised object (claims.spo@1). Leading epistemic labels and parenthetical asides
// are dropped, the subject starts after the last clause break before the verb and the object ends at the first one
// after it, and a verb inside backticks does not count. ok is false when there is no verb or the subject or the
// object is empty after normalisation.
//
// A sentence can hold several clauses with a copula ("The image is the nearest relative of the owner's binnacle, so
// our binnacle is S12X by proxy."). The split is the first clause whose object holds an identifier (a value such as
// S12X, v2 or 10 Hz: what a refutation is about), or the first clause with a split when none does (fp-27c). Hedge
// qualifiers closing the object ("by proxy", "presumably") are dropped like the hedging adverbs of the subject: the
// hedge is the claim's assertion strength, not what it is about.
//
// It works on the claim's text as written, not on the masked claim_key text: the values (S12X, 10 Hz) are what a
// refutation is about, and §10.19 keeps identifiers verbatim (decisions/m5-07-norm-spo.md).
func SPO(text string, p Perspective) (subject, predicate, object string, ok bool) {
	t := foldCompat(text)
	t = leadLabel.ReplaceAllString(t, "")
	code := codeMask(t)
	first := -1
	var fs, fp, fo string
	for from, clauses := 0, 0; from < len(t) && clauses < maxClauses; clauses++ {
		pos, verb, canon := findCopula(t, code, from)
		if pos < 0 {
			break
		}
		subj, obj := t[from:pos], t[pos+len(verb):]
		end := len(t)
		for _, e := range objectEnds {
			if i := strings.Index(obj, e); i >= 0 && pos+len(verb)+i < end {
				end = pos + len(verb) + i
			}
		}
		obj = t[pos+len(verb) : end]
		for _, s := range subjectStarts {
			if i := strings.LastIndex(subj, s); i >= 0 {
				subj = subj[i+len(s):]
			}
		}
		obj = parenthetical.ReplaceAllString(obj, "")
		subj = parenthetical.ReplaceAllString(subj, "")
		s, o := dropTailWords(dropLeadWords(Norm(subj, p))), dropObjectTail(Norm(obj, p))
		if s != "" && o != "" {
			if hasIdentifier(o) {
				return s, canon, o, true
			}
			if first < 0 {
				first, fs, fp, fo = pos, s, canon, o
			}
		}
		from = max(end, pos+len(verb))
	}
	if first < 0 {
		return "", "", "", false
	}
	return fs, fp, fo, true
}

// maxClauses bounds the clauses SPO looks at in one sentence.
const maxClauses = 8

// hasIdentifier reports whether a normalised phrase holds an identifier word (Norm keeps those verbatim).
func hasIdentifier(phrase string) bool {
	for w := range strings.SplitSeq(phrase, " ") {
		if isIdentifier(w) {
			return true
		}
	}
	return false
}

// objectHedges are hedge qualifiers that open or close an object ("our binnacle is probably S12X", "… is S12X by
// proxy").
var objectHedges = []string{
	"by proxy", "by inference", "by analogy", "apparently", "likely", "perhaps", "presumably", "probably",
}

func dropObjectTail(s string) string {
	for changed := true; changed; {
		changed = false
		for _, h := range objectHedges {
			if rest, ok := strings.CutSuffix(s, " "+h); ok && rest != "" {
				s, changed = rest, true
			}
			if rest, ok := strings.CutPrefix(s, h+" "); ok && rest != "" {
				s, changed = rest, true
			}
		}
	}
	return s
}

// leadWords are discourse words that open a clause, not a subject ("But your binnacle is ...").
var leadWords = []string{"also", "and", "but", "hence", "however", "so", "then", "thus", "yet"}

func dropLeadWords(s string) string {
	for {
		w, rest, ok := strings.Cut(s, " ")
		if !ok || !slices.Contains(leadWords, w) {
			return s
		}
		s = rest
	}
}

// tailWords are adverbs between the subject and the verb ("the gateway probably runs"): the hedge is the claim's
// assertion strength, not part of what it is about.
var tailWords = []string{
	"actually", "almost", "already", "also", "always", "apparently", "certainly", "clearly", "currently", "likely",
	"now", "possibly", "presumably", "probably", "really", "still", "usually",
}

func dropTailWords(s string) string {
	for {
		i := strings.LastIndexByte(s, ' ')
		if i < 0 || !slices.Contains(tailWords, s[i+1:]) {
			return s
		}
		s = s[:i]
	}
}

// findCopula returns the byte position, the verb as matched and the canonical predicate of the first copula in t at
// or after from that is outside backticks (code is codeMask(t)) and stands as a word; at one position the longest
// verb wins. pos is -1 for none.
func findCopula(t string, code []bool, from int) (pos int, verb, canon string) {
	lower := strings.ToLower(t)
	pos = -1
	for _, c := range copulas {
		for at := from; at < len(lower); {
			i := strings.Index(lower[at:], c.verb)
			if i < 0 {
				break
			}
			i += at
			at = i + 1
			if code[i] || !standsAlone(lower, i, len(c.verb)) {
				continue
			}
			if pos < 0 || i < pos || (i == pos && len(c.verb) > len(verb)) {
				pos, verb, canon = i, t[i:i+len(c.verb)], c.canon
			}
			break
		}
	}
	return pos, verb, canon
}

// standsAlone reports whether s[i:i+n] is a whole word ("is" not in "this"), or for "=" an assignment and not part
// of ==, !=, <=, >= or =>.
func standsAlone(s string, i, n int) bool {
	before, after := byte(' '), byte(' ')
	if i > 0 {
		before = s[i-1]
	}
	if i+n < len(s) {
		after = s[i+n]
	}
	if s[i] == '=' {
		return !strings.ContainsRune("=!<>", rune(before)) && !strings.ContainsRune("=>", rune(after))
	}
	return !isWordChar(before) && !isWordChar(after)
}

func isWordChar(c byte) bool {
	return c == '_' || c == '-' || c == '\'' || c >= 0x80 || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
		(c >= '0' && c <= '9')
}

// codeMask marks the bytes of t inside backtick code spans.
func codeMask(t string) []bool {
	m := make([]bool, len(t)+1)
	in := false
	for i := 0; i < len(t); i++ {
		if t[i] == '`' {
			in = !in
		}
		m[i] = in || t[i] == '`'
	}
	return m
}
