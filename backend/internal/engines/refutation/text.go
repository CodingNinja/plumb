package refutation

import (
	"regexp"
	"slices"
	"strings"

	"plumb.app/backend/internal/engines/claims"
)

// Guidance is the static text returned with every refuted match (§12.4): it informs and never blocks.
const Guidance = "A human recorded this inference as refuted. Don't state it as fact unless you have new evidence; if you do, cite it in the rationale."

// Limits of the text matcher: agent texts are bounded input.
const (
	MaxTextBytes = 64 << 10
	MaxSentences = 400
)

// TextMatch is one refutation a free text restates (the refuted_matches entry of the write tools).
type TextMatch struct {
	RefutationID string
	// Statement is the refutation as recorded; Reason its reason; At its time (Unix ms); By is always "human".
	Statement string
	Reason    string
	Correct   string
	At        int64
	By        string
	Kind      string
	// Sentence is the sentence of the text that matched.
	Sentence string
}

var sentenceBreak = regexp.MustCompile(`[.!?]+\s+|[\n;]+|,\s+(?:but|and|so|yet|however)\s+|\s+[—–]\s+`)

// MatchText splits text into sentences, reads each with claims.SPO from the agent's side (your -> our) and matches
// it like a claim. Each refutation is returned once, in id order. refs should come from Active.
func MatchText(text string, refs []Refutation) []TextMatch {
	if len(refs) == 0 || strings.TrimSpace(text) == "" {
		return nil
	}
	if len(text) > MaxTextBytes {
		text = text[:MaxTextBytes]
	}
	var cs []Claim
	for _, s := range sentenceBreak.Split(text, -1) {
		s = strings.TrimLeft(strings.TrimSpace(s), "-*#>+ \t0123456789.)")
		if s == "" {
			continue
		}
		subj, pred, obj, ok := claims.SPO(s, claims.Agent)
		if !ok {
			continue
		}
		cs = append(cs, Claim{Text: s, Subject: subj, Predicate: pred, Object: obj, PatternKey: claims.PatternKey(subj, pred, obj)})
		if len(cs) == MaxSentences {
			break
		}
	}
	var out []TextMatch
	done := map[int]bool{}
	for _, m := range MatchClaims(cs, refs) {
		if done[m.Ref] {
			continue
		}
		done[m.Ref] = true
		r := &refs[m.Ref]
		out = append(out, TextMatch{RefutationID: r.ID, Statement: r.Statement(), Reason: r.Reason, Correct: r.CorrectStatement,
			At: r.At, By: "human", Kind: m.Kind, Sentence: cs[m.Claim].Text})
	}
	slices.SortFunc(out, func(a, b TextMatch) int { return strings.Compare(a.RefutationID, b.RefutationID) })
	return out
}
