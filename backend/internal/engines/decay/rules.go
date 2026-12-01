package decay

// The §10.11 thresholds, one constant each.
const (
	// WindowCommits is how many commits of a doc's change count as "next": a scope change counts as followed by a
	// doc change when the doc changes in the same commit or within this many following first-parent commits.
	WindowCommits = 5
	// WindowSeconds is the alternative time window of a follow-up: 7 days.
	WindowSeconds = 7 * 24 * 3600
	// MinSamples is the fewest scope changes (n) a risk needs; below it the intent prior seeds p.
	MinSamples = 5
	// MinLift is the least lift a risk needs.
	MinLift = 1.5
	// PriorAlpha and PriorBeta are the Beta(1,3) prior: p = (k+1)/(n+4).
	PriorAlpha = 1
	PriorBeta  = 3
	// MaxWindowCommits bounds the first-parent history one run reads (scale rule: windowed, never full history).
	MaxWindowCommits = 5000
	// MaxFileScopes bounds the direct-file-dependency scopes of one document.
	MaxFileScopes = 25
)

// The scope kinds (cochange_stats.scope_kind).
const (
	ScopeSubsystem = "subsystem"
	ScopeFile      = "file"
)

// Intents with a prior for p when n < MinSamples (§10.11).
const (
	IntentPlan         = "plan"
	IntentAPIReference = "api_reference"
	IntentArchitecture = "architecture"
	IntentPolicy       = "policy"
)

// IntentPrior returns the prior p of an intent, and whether the intent has one.
func IntentPrior(intent string) (float64, bool) {
	switch intent {
	case IntentPlan:
		return 0.8, true
	case IntentAPIReference:
		return 0.6, true
	case IntentArchitecture:
		return 0.35, true
	case IntentPolicy:
		return 0.05, true
	default:
		return 0, false
	}
}

// Rule ids of the engines (no findings are emitted: decay is a ranking signal).
const (
	EngineStats  = "decay"
	EngineScores = "decay_scores"
)
