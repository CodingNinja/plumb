package beliefs

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"plumb.app/backend/internal/engines/claimrules"
	"plumb.app/backend/internal/engines/claims"
	"plumb.app/backend/internal/engines/epistemic"
	"plumb.app/backend/internal/engines/refusal"
)

// Limits and thresholds (named so the testing pass can tune them in one place).
const (
	// MaxPremises bounds the premises of one turn.
	MaxPremises = 8
	// MaxNeverRead is how many never-read documents are listed (APP_DESIGN 4.5.22: the top 3).
	MaxNeverRead = 3
	// MaxQuoteBytes bounds a quoted line.
	MaxQuoteBytes = 1024
	// MaxReadLines bounds the lines read that a premise is compared with (the scale rule: nothing unbounded).
	MaxReadLines = 20000
	// QuoteJaccard is the token Jaccard from which a line quotes a premise (4.5.22: ≥ 0.8).
	QuoteJaccard = 0.8
	// ParaphraseJaccard is the content-word Jaccard from which a line paraphrases a premise.
	ParaphraseJaccard = 0.5
	// MinLooseWords is how many content words a sentence that does not split needs to count as a premise.
	MinLooseWords = 4
	// MaxSearchTerms bounds the words the service searches for.
	MaxSearchTerms = 8
	// maxWhyLine bounds a line quoted in a never-read reason.
	maxWhyLine = 160
)

var sentenceEnd = regexp.MustCompile(`[.!?](?:\s+|$)|\n+`)

// sentences splits a turn's text at sentence ends and line breaks.
func sentences(text string) []string {
	var out []string
	for rest := text; rest != ""; {
		s := rest
		rest = ""
		if loc := sentenceEnd.FindStringIndex(s); loc != nil {
			s, rest = s[:loc[0]], s[loc[1]:]
		}
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// lead matches a list marker and the epistemic label written before a line ("- UNKNOWN: ", "[INFERRED] ",
// "OWNER-STATED: ", "**READ** "). The label is group 1..4.
var lead = regexp.MustCompile(`^\s*(?:[-*+]\s+|\d+[.)]\s+)?(?:\[([A-Z][A-Z -]*)\]|\(([A-Z][A-Z -]*)\)|\*\*([A-Z][A-Z -]*)\*\*:?|([A-Z][A-Z-]+(?: [A-Z]+)?)\s*(?::|—|–))?\s*`)

// labelOf is the repository's own epistemic label on a line ("" when none, or a word outside the lexicon) and the
// line without its list marker and label.
func labelOf(line string) (label, rest string) {
	m := lead.FindStringSubmatch(line)
	if m == nil {
		return "", strings.TrimSpace(line)
	}
	rest = strings.TrimSpace(line[len(m[0]):])
	for _, g := range m[1:] {
		if g == "" {
			continue
		}
		if _, ok := epistemic.MapLabel(strings.TrimSpace(g)); ok {
			return strings.TrimSpace(g), rest
		}
		return "", strings.TrimSpace(strings.TrimLeft(line, " -*+"))
	}
	return "", rest
}

// The hedge lexicon of §10.9 (markdown/claims keeps it unexported), plus the phrases of reasoning by proxy.
var (
	hedgeWords = regexp.MustCompile(`(?i)\b(?:probably|likely|may|might|appears|seems|we believe|nearest|closest|family|suspected|hypothes\w*|unconfirmed|not yet verified|inferred|tbd|by proxy|guess\w*|assumed)\b`)
	month      = regexp.MustCompile(`\bMay \d`)
	proxyWords = regexp.MustCompile(`(?i)\b(?:proxy|nearest relative|nearest|closest|same family|resting on|similar to|stand-in)\b`)
	unknownRe  = regexp.MustCompile(`(?i)\b(?:unknown|not known|tbd|open question|unconfirmed|not established)\b`)
)

// lineStrength is how firmly a line states what it says: an adopted-lexicon label decides (READ is stated,
// INFERRED or PROXY hedged, UNKNOWN an open question, counted as hedged), else the hedge lexicon or a closing "?".
// proxy is true for a hedged line that reasons from something related; unknown for an open question.
func lineStrength(line string) (s Strength, label string, proxy, unknown bool) {
	label, rest := labelOf(line)
	s = Stated
	if label != "" {
		m, _ := epistemic.MapLabel(label)
		switch m {
		case epistemic.Asserted:
			return Stated, label, false, false
		case epistemic.OpenQuestion:
			s, unknown = Hedged, true
		default:
			s = Hedged
		}
	}
	if s == Stated && (hedgedText(rest) || strings.HasSuffix(strings.TrimRight(rest, ")]\"'* "), "?")) {
		s = Hedged
	}
	if unknownRe.MatchString(rest) {
		unknown = true
	}
	proxy = s == Hedged && (label == "PROXY" || proxyWords.MatchString(rest))
	return s, label, proxy, unknown
}

func hedgedText(s string) bool {
	return hedgeWords.MatchString(month.ReplaceAllString(s, "M"))
}

var stop = map[string]bool{
	"the": true, "this": true, "that": true, "these": true, "those": true, "our": true, "ours": true, "we": true,
	"it": true, "its": true, "is": true, "was": true, "be": true, "been": true, "to": true, "of": true, "and": true,
	"or": true, "in": true, "on": true, "at": true, "for": true, "by": true, "with": true, "as": true, "from": true,
	"so": true, "but": true, "not": true, "no": true, "ha": true, "has": true, "have": true, "had": true, "i": true,
	"you": true, "your": true, "my": true, "me": true, "will": true, "can": true, "which": true, "what": true,
	"there": true, "their": true, "they": true, "them": true, "then": true, "than": true, "into": true, "all": true,
	"any": true, "one": true, "only": true, "also": true, "do": true, "does": true, "if": true, "were": true,
	"are": true, "he": true, "she": true, "his": true, "her": true, "us": true, "now": true, "here": true,
}

// words are the normalised words of a text (claims.Norm in perspective p, lower case), without its label and
// without tokens that hold no letter or digit.
func words(s string, p claims.Perspective) []string {
	_, rest := labelOf(s)
	var out []string
	for w := range strings.FieldsSeq(strings.ToLower(claims.Norm(rest, p))) {
		if strings.IndexFunc(w, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) >= 0 {
			out = append(out, strings.Trim(w, "|-—–"))
		}
	}
	return out
}

func content(ws []string) []string {
	var out []string
	for _, w := range ws {
		if w != "" && !stop[w] {
			out = append(out, w)
		}
	}
	return out
}

func set(ws []string) map[string]bool {
	m := make(map[string]bool, len(ws))
	for _, w := range ws {
		m[w] = true
	}
	return m
}

func jaccard(a, b map[string]bool) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	in := 0
	for w := range a {
		if b[w] {
			in++
		}
	}
	return float64(in) / float64(len(a)+len(b)-in)
}

// contains reports whether needle occurs as a run of consecutive words in hay.
func contains(hay, needle []string) bool {
	if len(needle) == 0 || len(needle) > len(hay) {
		return false
	}
outer:
	for i := 0; i+len(needle) <= len(hay); i++ {
		for j := range needle {
			if hay[i+j] != needle[j] {
				continue outer
			}
		}
		return true
	}
	return false
}

// normClaim is a split made comparable by claimrules: the text is "subject predicate #" and the object is the one
// checkable token (the shape refusal.WeakestLink compares premises in).
func normClaim(doc, subject, predicate, object, assertion string) claimrules.Claim {
	return claimrules.Claim{
		Doc: doc, Text: subject + " " + predicate + " #", Assertion: assertion,
		Tokens: []claimrules.Token{{Kind: "identifier", Value: object}},
	}
}

func capitalise(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 {
		return s
	}
	return string(unicode.ToUpper(r)) + s[n:]
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	cut := n
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return strings.TrimSpace(s[:cut]) + "…"
}

// Premises are the premises of a turn's text: the false premise of a premise refusal (refusal.premise@1), else
// every sentence that splits into subject, predicate and object (agent perspective); when none splits, every
// sentence with at least MinLooseWords content words. At most MaxPremises, in text order.
func Premises(text string) []Premise {
	if refusal.Basis(text).Primary == refusal.BasisPremise {
		if p := refusal.Extract(text); p.Parsed {
			return []Premise{{Text: capitalise(p.Statement()), Subject: p.Subject, Predicate: p.Predicate, Object: p.Object}}
		}
	}
	var split, loose []Premise
	for _, s := range sentences(text) {
		if sub, pred, obj, ok := claims.SPO(s, claims.Agent); ok {
			split = append(split, Premise{Text: s, Subject: sub, Predicate: pred, Object: obj, agentHedged: hedgedText(s)})
		} else if len(content(words(s, claims.Agent))) >= MinLooseWords {
			loose = append(loose, Premise{Text: s, agentHedged: hedgedText(s)})
		}
	}
	out := split
	if len(out) == 0 {
		out = loose
	}
	if len(out) > MaxPremises {
		out = out[:MaxPremises]
	}
	return out
}

// SearchTerms are the words to search the repository for documents the agent never read: the subject's content
// words and the object of each premise that splits, else its content words (at most MaxSearchTerms, first seen
// first).
func SearchTerms(text string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(ws []string) {
		for _, w := range content(ws) {
			if !seen[w] && len(out) < MaxSearchTerms {
				seen[w] = true
				out = append(out, w)
			}
		}
	}
	ps := Premises(text)
	for i := range ps {
		p := &ps[i]
		if p.Subject != "" {
			add(strings.Fields(strings.ToLower(p.Subject)))
			add(strings.Fields(strings.ToLower(p.Object)))
			continue
		}
		add(words(p.Text, claims.Agent))
	}
	return out
}

// statement is the premise as a short lower-case statement ("our binnacle is S12X") for fixes.
func (p *Premise) statement() string {
	if p.Subject != "" {
		return strings.Join([]string{p.Subject, p.Predicate, p.Object}, " ")
	}
	return strings.TrimRight(p.Text, ".")
}
