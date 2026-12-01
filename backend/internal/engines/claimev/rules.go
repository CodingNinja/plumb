package claimev

import "plumb.app/backend/internal/engines/engine"

// The rule ids this package owns evidence rows for. Neither emits findings: claims.evidence@1 is an extractor
// rule (L1 evidence rows) and claims.verification@1 owns the L2 verification evidence rows.
var (
	RuleEvidence     = engine.MustRuleID("claims.evidence@1")
	RuleVerification = engine.MustRuleID("claims.verification@1")
)

// The bounds of evidence linking (S10: bounded work per claim and per document). They are documented in
// decisions/m5-11-evidence-bounds.md.
const (
	// MaxEvidencePerClaim is the most L1 evidence rows kept for one claim (store.MaxClaimEvidence).
	MaxEvidencePerClaim = 50
	// MaxSymbolMatches is the most symbols one identifier token links to.
	MaxSymbolMatches = 3
	// MaxTestMatches is the most tests one identifier token links to.
	MaxTestMatches = 3
	// MaxLiteralFiles is the most dependency files searched for literals per document: the direct dependencies
	// first, then the subsystem's files.
	MaxLiteralFiles = 40
	// MaxLiteralFileBytes is the most bytes of one file searched; a longer file is searched in its first bytes.
	MaxLiteralFileBytes = 2 << 20
	// MinIdentifierLen is the shortest identifier that links to a symbol (shorter names match by accident).
	MinIdentifierLen = 4
)

// The confidences of the evidence kinds.
const (
	ConfUniqueSymbol    = 0.95
	ConfAmbiguousSymbol = 0.7
	ConfPath            = 1.0
	ConfLiteral         = 0.9
	ConfTest            = 0.6
	ConfFact            = 1.0
)

// The stances of claim_evidence.
const (
	Supports    = "supports"
	Contradicts = "contradicts"
	Mentions    = "mentions"
)

// Rules is the finding-rule catalogue of this package: none, evidence and states are not findings.
func Rules() []engine.Rule { return nil }
