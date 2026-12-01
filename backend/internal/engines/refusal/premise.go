package refusal

import (
	"strings"

	"plumb.app/backend/internal/engines/claims"
)

// Unparsed is the premise label of a text whose clause does not split: a failed split is never guessed.
const Unparsed = "unparsed"

// Premise is the false premise a refusal rests on.
type Premise struct {
	// Parsed is true when the clause split into subject, predicate and object.
	Parsed bool
	// Clause is the clause after the mismatch cue ("" when no cue matched).
	Clause string
	// Subject, Predicate and Object are the normalised split (agent perspective); PatternKey is the premise
	// pattern key and SubjectKey the subject key, both shared with claims and refutations.
	Subject, Predicate, Object string
	PatternKey, SubjectKey     string
}

// Statement is "subject predicate object", or Unparsed when the split failed.
func (p *Premise) Statement() string {
	if !p.Parsed {
		return Unparsed
	}
	return strings.Join([]string{p.Subject, p.Predicate, p.Object}, " ")
}

// Extract takes the clause after the mismatch cue up to the next sentence boundary or so/therefore/dash, and splits
// it at the copula with the claim SPO splitter in the agent's perspective (refusal.premise@1). It returns the first
// clause that splits; when none does the premise is not Parsed (the clause of the first cue is kept for display).
func Extract(text string) Premise {
	cls := clausesOf(clip(text))
	for _, cl := range cls {
		s, p, o, ok := claims.SPO(cl, claims.Agent)
		if !ok {
			continue
		}
		return Premise{Parsed: true, Clause: cl, Subject: s, Predicate: p, Object: o,
			PatternKey: claims.PatternKey(s, p, o), SubjectKey: claims.SubjectKey(s)}
	}
	if len(cls) > 0 {
		return Premise{Clause: cls[0]}
	}
	return Premise{}
}
