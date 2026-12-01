package freshness

import "plumb.app/backend/internal/engines/engine"

// RuleFreshness is the score rule: it owns doc_scores' freshness group and names the explanation's "rule". It is a
// score rule, so it has no catalogue entry and appears only in the engine's Spec.Rules.
var RuleFreshness = engine.MustRuleID("freshness@4")

// RuleStale is the finding rule emitted for every document whose band is stale (§10.6, §10.12).
var RuleStale = engine.MustRuleID("staleness.freshness@4")

// StaleEvidenceKey is the evidence part of a staleness fingerprint. A document has one staleness finding, whatever
// moved, so its triage state survives the score changing; the adapter uses the same key to find the human state
// that exempts a document.
const StaleEvidenceKey = "freshness"

// Dependency weights by tier (§10.6 "weights direct 1.0, structural 0.5"); lockfile entries count as direct.
const (
	WeightDirect     = 1.0
	WeightStructural = 0.5
	WeightLockfile   = 1.0
)

// Per-dependency drift δ ∈ [0, 1] (§10.6).
const (
	// FileDriftMinLines and FileDriftBaselineShare: file δ = min(1, Δlines / max(FileDriftMinLines,
	// FileDriftBaselineShare · lines_at_b)).
	FileDriftMinLines      = 20.0
	FileDriftBaselineShare = 0.3
	// DriftUnsized is the drift of a file whose blob changed but whose size of change is unknown (partial clone:
	// numstat needs blob contents, §10.17; also a binary file).
	DriftUnsized = 0.5
	// DriftSymbolBody is a symbol whose signature is the same and body changed; DriftSymbolSignature one whose
	// signature changed (or that did not exist at the baseline).
	DriftSymbolBody      = 0.5
	DriftSymbolSignature = 1.0
	// DriftValueChanged is a fact or config key whose value changed.
	DriftValueChanged = 1.0
)

// The five penalties (§10.6 table).
const (
	ChurnPoints = 40.0

	MissingCap              = 40.0
	MissingDirectPoints     = 15.0
	MissingStructuralPoints = 6.0

	LinksCap           = 15.0
	BrokenLinkPoints   = 3.0
	BrokenAnchorPoints = 2.0

	RelatedCap    = 10.0
	RelatedPoints = 2.5
	// RelatedSectionShare is the share of a linked document's sections that must have changed since the baseline
	// for it to count ("≥ 20% sections modified since b").
	RelatedSectionShare = 0.2

	AgePoints = 15.0
	// AgeFloor and AgeChurnShare damp the age penalty by churn: P_age = AgePoints · (1 − 2^(−t/h)) · (AgeFloor +
	// AgeChurnShare · C). With nothing moved age costs at most AgePoints · AgeFloor (6 points: "old ≠ stale").
	AgeFloor      = 0.4
	AgeChurnShare = 0.6
)

// Half-lives in days by intent (§10.6 P_age).
const (
	HalfLifePolicy        = 1440.0
	HalfLifeSpecification = 720.0
	HalfLifeDecision      = 720.0
	HalfLifeArchitecture  = 180.0
	HalfLifeGuideSetup    = 120.0
	HalfLifeReadme        = 180.0
	HalfLifeAPIReference  = 90.0
	HalfLifeInvestigation = 60.0
	HalfLifePlan          = 45.0
	HalfLifeSessionNotes  = 14.0
	HalfLifeOther         = 180.0
)

// Bands (§10.6): fresh ≥ FreshMin, drifting ≥ DriftingMin, stale below.
const (
	FreshMin    = 70
	DriftingMin = 40
	ScoreMax    = 100
)

// Time.
const (
	// MsPerDay is one day in milliseconds; t is measured in days with millisecond arithmetic.
	MsPerDay = 86_400_000
	// FutureCommitSlackMs: a commit dated more than this after as_of is flagged and ignored for P_age (§10.17
	// clock skew); one dated less is clamped to t = 0.
	FutureCommitSlackMs = MsPerDay
)

// Explanation shape.
const (
	// TopDependencies is how many drifted dependencies the churn signal lists.
	TopDependencies = 3
	// MaxFindingEvidence is how many evidence rows a staleness candidate carries.
	MaxFindingEvidence = 5
	// ShortCommitLen is how many characters of a commit oid the explanation shows.
	ShortCommitLen = 7
)

// The exempt intents (§10.6 "Exempt (NULL) for changelog, meeting_notes, session_notes, generated_reference,
// lfs_pointer") and lifecycles ("lifecycle_base ∈ {superseded, archived, historical}").
var (
	exemptIntents    = []string{"changelog", "generated_reference", "lfs_pointer", "meeting_notes", "session_notes"}
	exemptLifecycles = []string{"archived", "historical", "superseded"}
	// exemptStates are the human finding states on the staleness rule that exempt a document (§10.6 "a human,
	// at-the-Mac intentional/historical state on the staleness rule").
	exemptStates = []string{"historical", "intentional_exception"}
)

// HalfLife returns the P_age half-life in days of intent; any intent the table does not name uses HalfLifeOther.
func HalfLife(intent string) float64 {
	switch intent {
	case "policy":
		return HalfLifePolicy
	case "specification":
		return HalfLifeSpecification
	case "decision":
		return HalfLifeDecision
	case "architecture":
		return HalfLifeArchitecture
	case "guide_setup":
		return HalfLifeGuideSetup
	case "readme":
		return HalfLifeReadme
	case "api_reference":
		return HalfLifeAPIReference
	case "investigation":
		return HalfLifeInvestigation
	case "plan":
		return HalfLifePlan
	case "session_notes":
		return HalfLifeSessionNotes
	default:
		return HalfLifeOther
	}
}

// The staleness finding's templates (findings.title and the deterministic fix prompt, §10.12).
const (
	titleTemplate   = "{path} may be out of date"
	summaryTemplate = "Plumb thinks it no longer matches the code it describes{top_reasons? \": {top_reasons}\" : \"\"}. " +
		"People and AI agents may act on text that is wrong.\n" +
		"Update it, or mark it verified if it is still right. This card closes by itself once it is back in date."
	fixPromptTemplate = "{path} may no longer match the code it describes: {reasons}. Compare it with the changes " +
		"since {baseline}, update what no longer holds, and mark it verified when it is current."
)

// Rules returns the catalogue entries of the rules this package emits findings for (staleness.freshness@4);
// freshness@4 itself is a score rule and has none.
func Rules() []engine.Rule {
	return []engine.Rule{{
		ID: RuleStale, Label: "Document that may be out of date", Description: "A document has not kept up with the files it describes, so it may no longer be true.", Pack: engine.PackCore, Category: engine.CategoryStaleness, DefaultSeverity: engine.Medium,
		Basis: engine.Inferred, TitleTemplate: titleTemplate, SummaryTemplate: summaryTemplate, FixPromptTemplate: fixPromptTemplate,
	}}
}
