package attention

import (
	"math"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/intent"
)

// Item kinds (attention_items.kind) and the item key prefixes (index.sql comment, plus ReattachKeyPrefix).
const (
	KindFinding  = "finding"
	KindNewDoc   = "newdoc"
	KindChange   = "change"
	KindReattach = "reattach"

	// ReattachKeyPrefix is the key form of a re-attachment tie: "reattach:<alias>" (new in M4; the index.sql comment
	// lists the other forms).
	ReattachKeyPrefix = "reattach:"
)

// The severity weights of the priority formula (§10.12 names the factor, not the values).
const (
	WeightCritical = 8.0
	WeightHigh     = 4.0
	WeightMedium   = 2.0
	WeightLow      = 1.0
	WeightInfo     = 0.5
)

// The weights of the items that carry no severity.
const (
	WeightNewDoc = 1.5
	WeightChange = 2.5
	WeightTie    = 3.0
)

// SeverityWeight returns the weight of a severity; an unknown severity weighs as Info.
func SeverityWeight(s engine.Severity) float64 {
	switch s {
	case engine.Critical:
		return WeightCritical
	case engine.High:
		return WeightHigh
	case engine.Medium:
		return WeightMedium
	case engine.Low:
		return WeightLow
	case engine.Info:
		return WeightInfo
	default:
		return WeightInfo
	}
}

// The recency factor halves every RecencyHalfLifeDays and never falls below RecencyFloor, so an old open finding
// still outranks nothing but never vanishes.
const (
	RecencyHalfLifeDays = 14.0
	RecencyFloor        = 0.1
)

// DecayNeutral is the decay sensitivity every item has until M5's decay statistics replace it.
const DecayNeutral = 1.0

// DefaultAuthority is the authority of a document the scores do not know (the base of the authority formula).
const DefaultAuthority = 50

// Recency returns the recency factor of an item whose commit is at commitMs, as of asOfMs (Unix ms UTC). A zero
// commit time (no commit, for example a folder snapshot) counts as fresh; a commit after as_of is clamped to now.
func Recency(commitMs, asOfMs int64) float64 {
	if commitMs <= 0 {
		return 1
	}
	days := float64(asOfMs-commitMs) / 86_400_000
	if days <= 0 {
		return 1
	}
	return math.Max(RecencyFloor, math.Pow(0.5, days/RecencyHalfLifeDays))
}

// AuthorityFactor is authority/100 + 0.5 (50 gives 1.0).
func AuthorityFactor(authority int) float64 { return float64(authority)/100 + 0.5 }

// IntentSensitivity returns the §10.11 sensitivity of an intent: agent_instructions 1.3, api_reference and
// specification 1.2, architecture 1.1, guide 1.0, plan 0.6, changelog and session_notes 0.2. The spec lists no
// other intent, so every other one (and an unknown or empty one) is 1.0, the guide value.
func IntentSensitivity(in string) float64 {
	switch intent.Intent(in) {
	case intent.AgentInstructions:
		return 1.3
	case intent.APIReference, intent.Specification:
		return 1.2
	case intent.Architecture:
		return 1.1
	case intent.Plan:
		return 0.6
	case intent.Changelog, intent.SessionNotes:
		return 0.2
	default:
		return 1.0
	}
}

// Priority is weight × (authority/100 + 0.5) × intent sensitivity × decay sensitivity × recency.
func Priority(weight float64, authority int, intentName string, decay, recency float64) float64 {
	return weight * AuthorityFactor(authority) * IntentSensitivity(intentName) * decay * recency
}

// The kinds of the remaining sources (§10.12, §10.19) and their key prefixes.
const (
	KindDejaVu     = "dejavu"     // a tripwire hit: an agent proposed a previously rejected option
	KindRefutation = "refutation" // a refuted inference was restated (re-derived)
	KindConflict   = "conflict"   // a contested topic cluster
	KindConfirm    = "confirm"    // Confirm-from-iPhone: a phone "historical" on a finding awaits a Mac confirmation
	KindSession    = "session"    // an agent session receipt (producers arrive with M8)
	ConflictPrefix = "conflict:"  // conflict:<cluster>
	ConfirmPrefix  = "confirm:"   // confirm:<fingerprint>
	ruleTripwire   = "decision.tripwire_hit"
	ruleRestated   = "provenance.refuted_restated"
)

// The weights of the remaining sources.
const (
	WeightConflict     = 3.5
	WeightConflictHigh = 5.0
	WeightConfirm      = 2.0
)

// The budget constants (§10.12).
const (
	// BudgetNonCritical is the most new non-critical, non-high items one local day shows.
	BudgetNonCritical = 5
	// BudgetWindowDays is how many local days back an item still counts as new (today and the six days before);
	// older items are Later. The window keeps a cold rebuild bounded and independent of run history.
	BudgetWindowDays = 7
	// QuietStartDays is the length of the quiet start.
	QuietStartDays = 7
)

// The two lists of the partition (attention_items.payload "list"; M7a's Today client reads them by name).
const (
	ListNeedsYou = "needs_you"
	ListLater    = "later"
)

// DecayFactor turns a decay sensitivity p (0..1, the highest p over the document's scopes or its intent prior)
// into the priority factor 0.5 + p: a document that is rarely updated after its code changes (p near 0) ranks at
// half, one that nearly always follows (p near 1) at 1.5, and a document with no statistics stays at DecayNeutral.
func DecayFactor(p float64) float64 { return 0.5 + min(max(p, 0), 1) }
