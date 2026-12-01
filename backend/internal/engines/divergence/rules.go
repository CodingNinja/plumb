package divergence

import "plumb.app/backend/internal/engines/engine"

// RuleDocDivergence is the rule id.
var RuleDocDivergence = engine.MustRuleID("consistency.doc_divergence@1")

// Evidence keys (the kind of divergence); claim divergences append the claim key.
const (
	KindBothModified = "both_modified"
	KindClaimValue   = "claim_value"
)

// Limits (scale rule: bounded work per document and per snapshot).
const (
	// MaxClaimConflictsPerDoc bounds the claim findings of one document.
	MaxClaimConflictsPerDoc = 20
	// MaxExcerpt bounds the claim text kept in evidence.
	MaxExcerpt = 200
)

const (
	titleBoth   = "{doc_name} was changed on both {snapshot} and the default branch"
	summaryBoth = "Since the two last shared a version, `{doc_path}` was edited on {snapshot} and also on the default " +
		"branch. Until they are brought together, readers and AI agents get a different document depending on which " +
		"one they are on, and merging may clash.\n" +
		"Decide which edits to keep and bring the other side in line. This card closes by itself once the two agree."
	titleClaim   = "{doc_name} says something different on {snapshot} than on the default branch"
	summaryClaim = "On {snapshot}, `{doc_path}` says \"{snapshot_text}\", but on the default branch it says " +
		"\"{default_text}\". Readers and AI agents get a different answer depending on which one they are on.\n" +
		"Decide which is right and bring the other in line. This card closes by itself once the two agree."
	fix = "{doc_path} differs between {snapshot} and the default branch ({kind}). Decide which side is right and " +
		"bring the other in line, then merge. When done, the finding will close automatically."
)

// Rules is the engine's catalogue contribution. The rule is observed (a document modified on both sides is a fact);
// the claim-value findings are emitted as inferred.
func Rules() []engine.Rule {
	return []engine.Rule{{
		ID: RuleDocDivergence, Label: "Document changed in two places", Description: "A document was changed on a branch and on the default branch, so the two copies no longer match.", Pack: engine.PackCore, Category: engine.CategoryConsistency,
		DefaultSeverity: engine.Medium, Basis: engine.Observed,
		TitleTemplate: titleBoth, SummaryTemplate: summaryBoth, FixPromptTemplate: fix,
	}}
}
