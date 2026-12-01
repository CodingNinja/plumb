package decisions

import "plumb.app/backend/internal/engines/engine"

// RuleAssumptionChanged is the rule of §10.10: evidence an assumption of a decision rested on has changed.
var RuleAssumptionChanged = engine.MustRuleID("decision.assumption_changed@1")

// Thresholds, one constant each.
const (
	// MergeJaccard is the least statement token Jaccard of two candidates that may merge (§10.10).
	MergeJaccard = 0.6
	// MaxAssumptions is the most assumptions kept per decision (S10).
	MaxAssumptions = 20
	// MaxRefsPerAssumption is the most checkable tokens kept per assumption.
	MaxRefsPerAssumption = 8
	// MinTokenLen is the shortest word that counts as a statement token.
	MinTokenLen = 3
)

// Assumption states.
const (
	StateHolds   = "holds"
	StateChanged = "changed"
	StateUnknown = "unknown"
)

const (
	assumptionTitle   = "Decision {decision_title} rests on an assumption that changed"
	assumptionSummary = "The decision recorded in `{decision_path}` assumed \"{assumption}\", but {ref} {what_changed}. " +
		"If the assumption no longer holds, the decision is out of date, and people and AI agents may keep following it.\n" +
		"Check whether the decision still holds. If not, record a new decision that replaces it; if it does, mark this verified. " +
		"This card closes by itself once the decision is replaced."
	assumptionFix = "The decision {decision} rests on the assumption \"{assumption}\", but {ref} has changed since " +
		"the decision was recorded. Check whether the decision still holds: if it does, no action is needed; if " +
		"not, record a new decision that supersedes it. When done, the finding will close automatically."
)

// Rules is the engine's catalogue contribution.
func Rules() []engine.Rule {
	return []engine.Rule{{
		ID: RuleAssumptionChanged, Pack: engine.PackCore, Category: engine.CategoryDecision,
		DefaultSeverity: engine.Low, Basis: engine.Inferred,
		TitleTemplate: assumptionTitle, SummaryTemplate: assumptionSummary, FixPromptTemplate: assumptionFix,
	}}
}
