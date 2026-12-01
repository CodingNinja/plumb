package refutation

import "plumb.app/backend/internal/engines/engine"

// The rule ids. refutation.match@1 writes claim_refutations (no finding); refuted_restated is the finding.
var (
	RuleMatch    = engine.MustRuleID("refutation.match@1")
	RuleRestated = engine.MustRuleID("provenance.refuted_restated@1")
)

const (
	titleRestated   = "{doc_name} repeats a statement a person marked as wrong"
	summaryRestated = "The sentence \"{claim}\" in `{doc_path}` repeats \"{statement}\", which a person recorded as wrong " +
		"(reason: {reason}). {correct? \"The correct version they recorded is: {correct}. \" : \"\"}Anyone who trusts the " +
		"sentence, a person or an AI agent, acts on something already shown to be false.\n" +
		"Rewrite or remove the sentence. This card closes by itself once it no longer repeats the statement."
	fixRestated = "The claim \"{claim}\" in {doc_path} restates an inference a human recorded as refuted: " +
		"\"{statement}\" (reason: {reason}). {origin? \"Restore the hedge: {origin_path} said it as \\\"{origin_quote}\\\" " +
		"({origin_assertion}); quote that wording instead of stating it as fact.\" : \"Restore the hedge or remove the claim.\"} " +
		"{correct? \"The recorded correct statement is: {correct}. \" : \"\"}When done, the finding will close automatically."
)

// Rules is the engine's catalogue contribution (the finding rule; refutation.match@1 has no finding).
func Rules() []engine.Rule {
	return []engine.Rule{
		{ID: RuleRestated, Label: "Repeats a statement marked wrong", Description: "A document repeats a statement that a person already marked as wrong.", Pack: engine.PackCore, Category: engine.CategoryProvenance, DefaultSeverity: engine.Medium,
			Basis: engine.Inferred, TitleTemplate: titleRestated, SummaryTemplate: summaryRestated, FixPromptTemplate: fixRestated},
	}
}
