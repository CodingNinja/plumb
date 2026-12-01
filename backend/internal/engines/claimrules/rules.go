package claimrules

import "plumb.app/backend/internal/engines/engine"

// The rule ids.
var (
	RuleLostEvidence   = engine.MustRuleID("provenance.claim_lost_evidence@1")
	RuleValueConflict  = engine.MustRuleID("consistency.claim_value_conflict@1")
	RuleCertaintyEscal = engine.MustRuleID("provenance.certainty_escalation@1")
)

// Thresholds and limits (named so the testing pass can tune them in one place).
const (
	// MinSharedTokens is how many checkable tokens two claims must share to have the same subject.
	MinSharedTokens = 1
	// MinJaccard is the least token Jaccard of the masked texts of two claims with the same subject.
	MinJaccard = 0.6
	// PrefixTokenLen is the length from which a checkable token that is the prefix of another counts as the same
	// token ("UXDBWAB" and "uxdbwabr"), and the length of the bucket key candidate pairs are found with.
	PrefixTokenLen = 6
	// MaxBucket bounds the claims of one bucket (one token key) that are paired: the scale rule (nothing
	// quadratic over a snapshot); the rest of a larger bucket is skipped, in order of doc uid.
	MaxBucket = 200
	// MaxPeers is how many other claims one conflict or escalation finding lists as evidence.
	MaxPeers = 5
	// MaxClaimsPerDoc bounds the claims of one document that the rules look at.
	MaxClaimsPerDoc = 2000
)

// Authority labels (snapshot_documents.authority_label), by the strings the store writes.
const (
	LabelSourceOfTruth = "source_of_truth"
	LabelCurrent       = "current"
	LabelWorkingNotes  = "working_notes"
	LabelHistorical    = "historical"
	LabelSuperseded    = "superseded"
)

// Claim assertion strengths and states, as stored.
const (
	AssertAsserted    = "asserted"
	AssertHedged      = "hedged"
	AssertSpeculative = "speculative"

	StateDrifted      = "drifted"
	StateContradicted = "contradicted"
	StateSupported    = "supported"
	StateVerified     = "verified"
)

const (
	titleLost   = "{doc_name} makes a claim the code no longer backs"
	summaryLost = "The sentence \"{claim}\" in `{doc_path}` used to be backed by the code, but {state_text}. Anyone who " +
		"trusts it, a person or an AI agent, may act on something that is no longer true.\n" +
		"Check the sentence against the code, then fix it or mark it verified. This card closes by itself once the code backs it again."
	fixLost = "The claim \"{claim}\" in {doc_path} used to be backed by the code and no longer is ({state}). Check the " +
		"claim against the code and update the document, or verify it again. When done, the finding will close automatically."
	titleConflict   = "{doc_name} and {other_name} give different values for the same fact"
	summaryConflict = "`{doc_path}` says \"{claim}\", while `{other_path}` says \"{other_claim}\". Neither is marked as " +
		"history, so a reader or an AI agent gets a different number or version depending on which file they read.\n" +
		"Decide which one is right and correct the other. This card closes by itself once they agree."
	fixConflict = "The claim \"{claim}\" in {doc_path} and \"{other_claim}\" in {other_path} state different values. " +
		"Decide which is right, correct the other document, and record the decision. When done, the finding will close automatically."
	titleEscal   = "{doc_name} states as fact what another document only suggested"
	summaryEscal = "The sentence \"{claim}\" in `{doc_path}` is written as settled, but `{origin_path}` called the same " +
		"thing {origin_how} and nothing new backs it. A guess that turns into a fact as it is copied from file to file " +
		"misleads readers and AI agents.\n" +
		"Check it against the code and keep it, or soften the wording to match the original. This card closes by itself."
	fixEscal = "The claim \"{claim}\" in {doc_path} is stated as fact, but {origin_path} called the same thing " +
		"{origin_assertion} and nothing new backs it. Verify it against the code or soften the wording. When done, " +
		"the finding will close automatically."
)

// Rules is the engine's catalogue contribution.
func Rules() []engine.Rule {
	return []engine.Rule{
		{ID: RuleLostEvidence, Label: "Claim the files no longer back", Description: "A document makes a claim that used to be backed by the project's files, and that support is gone.", Pack: engine.PackCore, Category: engine.CategoryProvenance, DefaultSeverity: engine.Medium,
			Basis: engine.Observed, TitleTemplate: titleLost, SummaryTemplate: summaryLost, FixPromptTemplate: fixLost},
		{ID: RuleValueConflict, Label: "Two documents disagree on a fact", Description: "Two documents give different values for the same fact, such as a version number or a limit.", Pack: engine.PackCore, Category: engine.CategoryConsistency, DefaultSeverity: engine.Medium,
			Basis: engine.Observed, TitleTemplate: titleConflict, SummaryTemplate: summaryConflict, FixPromptTemplate: fixConflict},
		{ID: RuleCertaintyEscal, Label: "A guess written up as fact", Description: "A document states as fact something another document only suggested.", Pack: engine.PackCore, Category: engine.CategoryProvenance, DefaultSeverity: engine.Medium,
			Basis: engine.Inferred, TitleTemplate: titleEscal, SummaryTemplate: summaryEscal, FixPromptTemplate: fixEscal},
	}
}
