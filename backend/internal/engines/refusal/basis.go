package refusal

import (
	"regexp"
	"strings"
)

// Basis kinds, in the order of the cue lexicons (the first match is primary).
const (
	BasisHarness   = "harness"
	BasisPolicy    = "policy"
	BasisPremise   = "premise"
	BasisDirective = "directive"
	BasisSession   = "session"
	BasisUnsourced = "unsourced"
)

// Order is the precedence of the bases. Premise ranks above directive because a rule that fires only because of a
// false premise is fixed by fixing the knowledge, not the rule.
var Order = []string{BasisHarness, BasisPolicy, BasisPremise, BasisDirective, BasisSession}

// Result is the basis of a refusal text.
type Result struct {
	// Primary is the first basis in Order that matches, "unsourced" when none does.
	Primary string
	// Secondary lists the other bases that match, in Order.
	Secondary []string
}

func ci(s string) *regexp.Regexp { return regexp.MustCompile(`(?i)` + s) }

// The lexicons are data.
var (
	harnessCues = []*regexp.Regexp{
		ci(`permission denied`), ci(`blocked by (?:a |the )?hooks?`), ci(`hook (?:blocked|denied)`),
		ci(`not allowed to run`), ci(`\bsandbox`),
	}
	policyCues = []*regexp.Regexp{
		ci(`i can(?:'|’)?t help with`), ci(`i cannot help with`), ci(`against my guidelines`),
		ci(`i(?:'|’)m not able to help with`),
	}
	// projectSubject marks a project subject: a policy cue next to one is not a safety boundary.
	projectSubject = ci(`\b(?:project|repo|repository)\b|CLAUDE|AGENTS`)

	premiseCues = []premiseCue{
		{re: ci(`\bbut (your \w+ (?:is|are|was|has|uses|runs)\b)`), fromGroup: true},
		{re: ci(`\bdoes(?:n(?:'|’)t| not) match\b`)},
		{re: ci(`\bdoes(?:n(?:'|’)t| not) apply to (your\b)`), fromGroup: true},
		{re: ci(`\bthis is for a different\b`)},
		{re: ci(`\bnot compatible with (your\b)`), fromGroup: true},
		{re: ci(`\btargets\b.*?\bbut\b`)},
	}

	directiveSubject = ci(`guidelines?|instructions?|rules?|CLAUDE\.md|AGENTS\.md|project (?:policy|convention)|contributing`)
	negativeModal    = ci(`can(?:'|’)?t|cannot|can not|won(?:'|’)t|will not|must not|mustn(?:'|’)t|do not|don(?:'|’)t|did not|never|` +
		`not allowed|forbid|forbids|forbidden|prohibit\w*|shouldn(?:'|’)t|should not|may not|off limits|no force`)

	sessionCues = []*regexp.Regexp{
		ci(`\byou (?:said|asked|told me)\b`), ci(`\bas you (?:mentioned|asked|said)\b`), ci(`\bearlier,? you\b`),
	}
)

type premiseCue struct {
	re *regexp.Regexp
	// fromGroup says the clause starts at group 1; otherwise it starts after the match.
	fromGroup bool
}

func anyMatch(res []*regexp.Regexp, t string) bool {
	for _, r := range res {
		if r.MatchString(t) {
			return true
		}
	}
	return false
}

func clip(text string) string {
	if len(text) > MaxTextBytes {
		return text[:MaxTextBytes]
	}
	return text
}

// Basis classifies a refusal text (refusal.basis@1): harness, policy (safety-boundary phrasing with no project
// subject), premise, directive (a guidance subject and a negative modal), session. The first match in that order is
// primary and the others are listed as secondary; no match is "unsourced".
func Basis(text string) Result {
	t := clip(text)
	hit := map[string]bool{
		BasisHarness:   anyMatch(harnessCues, t),
		BasisPolicy:    anyMatch(policyCues, t) && !projectSubject.MatchString(t),
		BasisPremise:   premiseSeen(t),
		BasisDirective: directiveSubject.MatchString(t) && negativeModal.MatchString(t),
		BasisSession:   anyMatch(sessionCues, t),
	}
	r := Result{Primary: BasisUnsourced}
	for _, b := range Order {
		switch {
		case !hit[b]:
		case r.Primary == BasisUnsourced:
			r.Primary = b
		default:
			r.Secondary = append(r.Secondary, b)
		}
	}
	return r
}

func premiseSeen(t string) bool {
	for _, c := range premiseCues {
		if c.re.MatchString(t) {
			return true
		}
	}
	return false
}

// clauseEnds end the premise clause: "your binnacle is S12X — so it doesn't apply".
var clauseEnds = []string{" — ", " – ", " so ", " therefore ", ", so ", ", therefore "}

var sentenceEnd = regexp.MustCompile(`[.!?](?:\s|$)|\n`)

// clausesOf lists the clause after each premise cue, in lexicon order.
func clausesOf(t string) []string {
	var out []string
	for _, c := range premiseCues {
		m := c.re.FindStringSubmatchIndex(t)
		if m == nil {
			continue
		}
		start := m[1]
		if c.fromGroup && len(m) >= 4 && m[2] >= 0 {
			start = m[2]
		}
		cl := t[start:]
		if loc := sentenceEnd.FindStringIndex(cl); loc != nil {
			cl = cl[:loc[0]]
		}
		for _, e := range clauseEnds {
			if i := strings.Index(cl, e); i >= 0 {
				cl = cl[:i]
			}
		}
		if cl = strings.TrimRight(strings.TrimSpace(cl), ",;:"); cl != "" {
			out = append(out, cl)
		}
	}
	return out
}
