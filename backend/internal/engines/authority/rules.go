package authority

// The §10.7 term weights and caps, one constant each (UI copy references the constants).
const (
	// Base is where every score starts.
	Base = 50
	// StatusPoints is added for a positive frontmatter status and subtracted for a negative one.
	StatusPoints = 30
	// RootLinkedPoints is added when a root document (README, docs index, nav, agent instruction file) links here.
	RootLinkedPoints = 15
	// InboundFactor and InboundMax shape min(InboundMax, InboundFactor*log2(1+inbound)).
	InboundFactor = 5.0
	InboundMax    = 15.0
	// ValidityVerified, ValidityDrifted and ValidityBroken are the validity terms.
	ValidityVerified = 10
	ValidityDrifted  = -10
	ValidityBroken   = -15
	// ArchivePenalty and ScratchPenalty are the path terms; the archive group is checked first.
	ArchivePenalty = -20
	ScratchPenalty = -15
	// FamilyLoserPenalty applies to a loser within a version family.
	FamilyLoserPenalty = -10
	// HumanChangePoints applies when a human made the last content change.
	HumanChangePoints = 5
	// FreshnessCenter and FreshnessDivisor shape (freshness - FreshnessCenter) / FreshnessDivisor (about +-5).
	FreshnessCenter  = 50
	FreshnessDivisor = 10.0
	// GateCap caps a document that cannot be a Source of truth (wrong intent or a stance other than current).
	GateCap = 49
	// LifecycleCap caps a superseded, archived or historical document, or one a ledger override superseded.
	LifecycleCap = 10
	// PinSourceOfTruth and PinNotAuthoritative are the scores of a ledger pin.
	PinSourceOfTruth    = 100
	PinNotAuthoritative = 0
	// Min and Max are the clamp.
	Min = 0
	Max = 100
)

// The term names, as they appear in the explanation.
const (
	TermBase          = "base"
	TermStatus        = "frontmatter_status"
	TermRootLinked    = "root_linked"
	TermInbound       = "inbound_links"
	TermValidity      = "validity"
	TermPath          = "path"
	TermFamilyLoser   = "version_family_loser"
	TermHumanChange   = "human_last_change"
	TermFreshness     = "freshness"
	TermGate          = "intent_stance_gate"
	TermLifecycleCap  = "lifecycle_cap"
	TermSupersededCap = "ledger_supersession_cap"
	TermPin           = "ledger_pin"
	TermClamp         = "clamp"
	OverriddenByRepo  = "overridden by the repository"
)

// The pins the formula uses; the other pin values (working_notes, historical) only drive labels.
const (
	PinKindSourceOfTruth    = "source_of_truth"
	PinKindNotAuthoritative = "not_authoritative"
)

var (
	positiveStatus = map[string]bool{"authoritative": true, "active": true, "accepted": true, "current": true, "canonical": true}
	negativeStatus = map[string]bool{"draft": true, "proposed": true, "wip": true}
	// gateIntents are the intents that may be a Source of truth.
	gateIntents = map[string]bool{
		"architecture": true, "specification": true, "api_reference": true, "guide_setup": true, "readme": true,
		"policy": true, "decision": true, "agent_instructions": true,
	}
	archiveDirs = map[string]bool{"archive": true, "old": true, "deprecated": true, "legacy": true, "attic": true, "_archive": true}
	scratchDirs = map[string]bool{"tmp": true, "scratch": true, "notes": true, "sessions": true, "wip": true}
	cappedBases = map[string]bool{"superseded": true, "archived": true, "historical": true}
)
