// Package attribution is the one shared rule that decides whether a link Plumb made (a document belongs to a
// system, a claim points at a file, this paragraph describes Weather) is shown as fact, shown as "not sure", or
// left out (design/ideas.ai-curator.md section 1). Screens and engines ask Decide; none of them applies its own
// threshold, so no screen can show a guess as fact.
//
// The rule: a person's choice (the curation file) beats everything; AI suggests, but only with quotes that are
// really in the evidence it cites; every guess must clear its kind's bar (bars.go). Below the bar the answer is
// "not sure" in plain words, and it never carries the guessed value. Pure functions, no IO.
package attribution

import (
	"fmt"
	"math"
	"strings"
)

// Kind is what sort of link an attribution is (doc.system, system.summary...). Open: see bars.go.
type Kind string

// Source is who made an attribution.
type Source string

const (
	// Heuristic: Plumb's own matching (names, folders, text overlap, scores).
	Heuristic Source = "heuristic"
	// AI: a model's suggestion; it counts only with quotes that pass the evidence check.
	AI Source = "ai"
	// Person: a person chose it (an entry in .plumb/curation.json). It beats everything.
	Person Source = "person"
)

// Ref names one thing: a document, system, file, claim, finding or decision.
type Ref struct {
	// ID is the thing's stable id in the index ("doc:<uid>", "system:weather", "file:src/a.go").
	ID string `json:"id"`
	// Name is how a screen names it ("Weather", "README.md"); the ID is used when it is empty.
	Name string `json:"name,omitempty"`
}

func (r Ref) label() string {
	if n := strings.TrimSpace(r.Name); n != "" {
		return n
	}
	if id := strings.TrimSpace(r.ID); id != "" {
		return id
	}
	return "this"
}

// Evidence is one piece of what an attribution rests on.
type Evidence struct {
	// Ref is where it comes from in the index ("doc:<uid>#S3", "file:src/a.go#L12").
	Ref string `json:"ref"`
	// Quote is the exact words relied on. An AI attribution needs one on every item.
	Quote string `json:"quote,omitempty"`
	// Text is what the index holds at Ref; the quote must be found in it.
	Text string `json:"text,omitempty"`
}

// Attribution is one link Plumb would like to show: Subject is attributed to Target.
type Attribution struct {
	Kind    Kind `json:"kind"`
	Subject Ref  `json:"subject"`
	// Target is the attributed value. Empty means there is no candidate (or, from a person, "none": no summary,
	// no system).
	Target Ref `json:"target"`
	// Confidence (0 to 1) is how sure the source is of Target.
	Confidence float64 `json:"confidence"`
	// Margin (0 to 1) is Target's lead over the next-best candidate; equal to Confidence when there is no other.
	Margin   float64    `json:"margin"`
	Evidence []Evidence `json:"evidence,omitempty"`
	Source   Source     `json:"source"`
}

// Verdict is what a screen does with an attribution.
type Verdict string

const (
	// Show it as fact.
	Show Verdict = "show"
	// NotSure: show the Reason in place of a value; counts that depend on it say they are partial.
	NotSure Verdict = "not_sure"
	// Hide: there is nothing to show (no candidate, or a person said "none"); show the Reason if anything.
	Hide Verdict = "hide"
)

// The next steps a "not sure" offers (design section 1: "Ask AI to check").
const (
	NextAskAI  = "Ask AI to Check"
	NextChoose = "Choose the Right One"
)

// Decision is the rule's answer. Target is set only when Verdict is Show: a "not sure" never carries the guess.
type Decision struct {
	Verdict Verdict `json:"verdict"`
	Target  *Ref    `json:"target,omitempty"`
	// Reason is one plain-words sentence a screen can print ("Not sure which document describes Weather.").
	// Empty when Verdict is Show from a heuristic or AI.
	Reason string `json:"reason,omitempty"`
	// Why says, in plain words, what fell short (for a Why? popover); empty when shown.
	Why string `json:"why,omitempty"`
	// Next is the button a "not sure" offers; empty otherwise.
	Next string `json:"next,omitempty"`
}

// Decide applies the shared rule to one attribution.
func Decide(a Attribution) Decision {
	name := a.Subject.label()
	hasTarget := strings.TrimSpace(a.Target.ID) != ""

	if a.Source == Person {
		if !hasTarget {
			return Decision{Verdict: Hide, Reason: fmt.Sprintf("You chose to leave this out for %s.", name)}
		}
		t := a.Target
		return Decision{Verdict: Show, Target: &t, Reason: "You chose this."}
	}

	bar, known := BarFor(a.Kind)
	if !known {
		return notSure(fmt.Sprintf("Not sure about this link for %s.", name),
			"Plumb has no rule yet for this kind of link, so it won't show it as fact.", NextChoose)
	}
	unsure := fmt.Sprintf(bar.Unsure, name)

	switch a.Source {
	case Heuristic:
		if !hasTarget {
			return Decision{Verdict: Hide, Reason: fmt.Sprintf(bar.Missing, name)}
		}
	case AI:
		if !hasTarget {
			// "Not sure" is a valid AI answer and stays "not sure".
			return notSure(unsure, "The AI looked and wasn't sure either.", NextChoose)
		}
		if why := checkQuotes(a.Evidence); why != "" {
			return notSure(unsure, why, NextChoose)
		}
	default:
		return notSure(unsure, "Plumb doesn't know where this guess came from.", NextAskAI)
	}

	next := NextAskAI
	if a.Source == AI {
		next = NextChoose
	}
	switch {
	case !unit(a.Confidence) || !unit(a.Margin):
		return notSure(unsure, "The match score is not a usable number.", next)
	case len(a.Evidence) == 0:
		return notSure(unsure, "Plumb can't point to anything that supports this match.", next)
	case a.Confidence < bar.MinConfidence:
		return notSure(unsure, "The match is too weak to be sure of.", next)
	case a.Margin < bar.MinMargin:
		return notSure(unsure, "More than one fits about equally well.", next)
	}
	t := a.Target
	return Decision{Verdict: Show, Target: &t}
}

// Settle decides among every attribution made for one subject and kind: a person's choice wins outright (the
// last one, as the curation file is read in order); otherwise the shown ones must agree on the target, or the
// answer is "not sure". It returns the attribution the decision rests on (zero when there were none).
func Settle(as []Attribution) (Attribution, Decision) {
	for i := len(as) - 1; i >= 0; i-- {
		if as[i].Source == Person {
			return as[i], Decide(as[i])
		}
	}
	var best, firstUnsure, firstHidden *Attribution
	var bestD, unsureD, hiddenD Decision
	for i := range as {
		d := Decide(as[i])
		switch d.Verdict {
		case Show:
			if best != nil && best.Target.ID != as[i].Target.ID {
				bar, _ := BarFor(as[i].Kind)
				return Attribution{Kind: as[i].Kind, Subject: as[i].Subject},
					notSure(fmt.Sprintf(bar.Unsure, as[i].Subject.label()),
						"Plumb's own match and the AI point at different answers.", NextChoose)
			}
			if best == nil || as[i].Confidence > best.Confidence {
				best, bestD = &as[i], d
			}
		case NotSure:
			if firstUnsure == nil {
				firstUnsure, unsureD = &as[i], d
			}
		case Hide:
			if firstHidden == nil {
				firstHidden, hiddenD = &as[i], d
			}
		}
	}
	switch {
	case best != nil:
		return *best, bestD
	case firstUnsure != nil:
		return *firstUnsure, unsureD
	case firstHidden != nil:
		return *firstHidden, hiddenD
	}
	return Attribution{}, Decision{Verdict: Hide}
}

func notSure(reason, why, next string) Decision {
	return Decision{Verdict: NotSure, Reason: reason, Why: why, Next: next}
}

func unit(f float64) bool { return !math.IsNaN(f) && f >= 0 && f <= 1 }

// checkQuotes is the evidence check for an AI attribution: at least one item, and every item quotes words that
// are really in its text. It mirrors intelligence.quotes / normQuote (validate.go), which are unexported; keep the
// two in step. It returns a plain-words reason when the check fails, "" when it passes.
func checkQuotes(ev []Evidence) string {
	if len(ev) == 0 {
		return "The AI didn't quote anything that supports its answer."
	}
	for _, e := range ev {
		q := normQuote(strings.Trim(e.Quote, `"'“”‘’ `))
		if q == "" {
			return "The AI didn't quote the words its answer rests on."
		}
		if !strings.Contains(normQuote(e.Text), q) {
			return "The AI quoted words that aren't in the document it pointed to."
		}
	}
	return ""
}

// normQuote folds case, curly quotes and whitespace so a quote matches the text it was copied from.
func normQuote(s string) string {
	r := strings.NewReplacer("“", `"`, "”", `"`, "‘", "'", "’", "'")
	return strings.Join(strings.Fields(strings.ToLower(r.Replace(s))), " ")
}
