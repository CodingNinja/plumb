package judged

import (
	"fmt"
	"strings"
)

// The finding judge (design/ideas.finding-quality.md, fq-03): rules only nominate candidates; a model judges each
// one, and the verdict decides where it shows. This file is the pure part: the verdict outcomes, the states a
// candidate ends in, where each state shows, the precision gate and the plain words the app shows. The stage that
// asks a model and caches verdicts is intelligence/judge.

// Outcome is a model's answer about one candidate.
type Outcome string

// The outcomes. NotSure is a valid answer and is shown as such.
const (
	Real    Outcome = "real"
	NotReal Outcome = "not_real"
	NotSure Outcome = "not_sure"
)

// Known reports whether o is one of the three outcomes.
func (o Outcome) Known() bool { return o == Real || o == NotReal || o == NotSure }

// State is where a candidate stands after the judge stage.
type State string

// The states.
const (
	// Confirmed: the judge said real. It reaches the Briefing and the list.
	Confirmed State = "confirmed"
	// Unsure: the judge said not sure. It shows in the list, marked "Not sure", never on the Briefing.
	Unsure State = "not_sure"
	// Rejected: the judge said not real. It is hidden from the Briefing and the list and kept in the audit.
	Rejected State = "rejected"
	// Waiting: no verdict yet and the rule is not trusted to speak alone (under 90% precision or not measured).
	// It shows nowhere but the audit, and the app says how many wait and why.
	Waiting State = "waiting"
	// Unchecked: no verdict yet, but the rule is measured at 90% precision or better, so it reaches users directly.
	Unchecked State = "unchecked"
)

// StateFor returns the state of a candidate: its verdict's outcome when it has one (judged), else Unchecked for a
// trusted rule and Waiting for the rest.
func StateFor(outcome Outcome, judged, trusted bool) State {
	switch {
	case judged && outcome == Real:
		return Confirmed
	case judged && outcome == NotReal:
		return Rejected
	case judged:
		return Unsure
	case trusted:
		return Unchecked
	default:
		return Waiting
	}
}

// OnBriefing reports whether a candidate in state s may reach the Briefing: only confirmed ones, and those of a
// rule trusted to speak alone.
func OnBriefing(s State) bool { return s == Confirmed || s == Unchecked }

// InList reports whether a candidate in state s shows in the findings list.
func InList(s State) bool { return s == Confirmed || s == Unchecked || s == Unsure }

// Label is the short words the app shows beside a candidate in state s ("" for a plain confirmed finding).
func Label(s State) string {
	switch s {
	case Unsure:
		return "Not sure"
	case Rejected:
		return "Not a problem"
	case Waiting:
		return "Waiting to be checked"
	case Unchecked:
		return "Not double-checked yet"
	default:
		return ""
	}
}

// Help is the sentence that explains Label: what it means and what happens next.
func Help(s State) string {
	switch s {
	case Unsure:
		return "Plumb checked this and couldn't tell whether it's a real problem. Read the quotes and decide."
	case Rejected:
		return "Plumb checked this and found it isn't a real problem, so it's left out of the Briefing and the list."
	case Waiting:
		return "Plumb found this but hasn't checked it yet, so it isn't shown until it has."
	case Unchecked:
		return "This kind of problem is usually right, so it shows now. Plumb will double-check it when it can."
	default:
		return ""
	}
}

// Precision is one rule's measured precision on the answer key (fq-01): Real of Total labelled findings were real.
type Precision struct {
	Real, Total int
}

// TrustedPrecision is the precision a rule needs to reach users without a verdict (design point 7).
const TrustedPrecision = 0.9

// MinLabelled is how many labelled findings a measurement needs before it counts: one right finding out of one is
// not a 100% rule.
const MinLabelled = 10

// Trusted reports whether a rule measured p may reach users without a verdict.
func (p Precision) Trusted() bool {
	return p.Total >= MinLabelled && float64(p.Real) >= TrustedPrecision*float64(p.Total)
}

// AnswerKey is the precision of each rule (by rule name, no version) measured by fq-01 on fish-mfd, 2026-11-29
// (design/finding-key.md). A rule missing from the table is not measured, and so not trusted. fq-07 makes this
// table a product of the answer-key run.
var AnswerKey = map[string]Precision{
	"consistency.claim_value_conflict":      {0, 16},
	"decision.tripwire_hit":                 {0, 118},
	"instructions.absolute_unscoped":        {0, 4},
	"instructions.agent_written_unreviewed": {1, 1},
	"instructions.not_built_yet":            {0, 1},
	"integrity.broken_link":                 {0, 2},
	"integrity.missing_reference":           {1, 10},
	"orphan.no_inbound":                     {0, 154},
	"orphan.unreachable":                    {0, 155},
	"provenance.claim_lost_evidence":        {0, 2},
	"staleness.freshness":                   {0, 5},
}

// RuleName strips the "@N" version from a rule id.
func RuleName(rule string) string {
	name, _, _ := strings.Cut(rule, "@")
	return name
}

// TrustedRule reports whether rule (name or name@N) may reach users without a verdict under key.
func TrustedRule(key map[string]Precision, rule string) bool {
	return key[RuleName(rule)].Trusted()
}

// StrongRules are the rules whose candidates go to the stronger model when one is allowed: "values disagree" and
// "out of date" need more reading than the on-device model does well (design point 3).
var StrongRules = []string{"consistency.claim_value_conflict", "staleness.freshness"}

// NeedsStrongModel reports whether rule's candidates prefer the stronger model.
func NeedsStrongModel(rule string) bool {
	name := RuleName(rule)
	for _, r := range StrongRules {
		if r == name {
			return true
		}
	}
	return false
}

// Why candidates wait (the reason words a stage reports; an open set shown generically).
const (
	WaitAIOff         = "ai_off"
	WaitNoModel       = "no_worker"
	WaitModelNotReady = "model_not_ready"
	WaitFailed        = "failed"
)

// WaitingSentence is the plain sentence the app shows while n candidates wait for a verdict, with the next step.
// It is "" when none wait.
func WaitingSentence(n int, reason string) string {
	if n <= 0 {
		return ""
	}
	what := "1 possible problem is waiting to be checked"
	if n > 1 {
		what = fmt.Sprintf("%d possible problems are waiting to be checked", n)
	}
	switch reason {
	case WaitAIOff:
		return what + ". AI checking is turned off, so Plumb can't check them. Turn it on to see which ones are real."
	case WaitNoModel:
		return what + ". Plumb checks them on this Mac while the Plumb app is open."
	case WaitFailed:
		return what + ". The last check didn't finish; Plumb will try again."
	default:
		return what + ". Plumb checks them on this Mac once Apple Intelligence is ready."
	}
}

// UseAnswerKey replaces the precision table with a measured one (the answer-key run's result). Call it at start-up,
// before any judging; a rule missing from m is not measured, and so not trusted.
func UseAnswerKey(m map[string]Precision) { AnswerKey = m }
