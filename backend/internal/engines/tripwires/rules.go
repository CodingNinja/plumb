package tripwires

import "plumb.app/backend/internal/engines/engine"

// RuleTripwireHit is the rule id.
var RuleTripwireHit = engine.MustRuleID("decision.tripwire_hit@1")

// Tripwire kinds (the decision_tripwires.kind CHECK).
const (
	KindPackage  = "package"
	KindImport   = "import"
	KindKeyword  = "keyword"
	KindPathGlob = "path_glob"
)

// Source kinds of a hit.
const (
	SourceDependency = "dependency"
	SourceImport     = "import"
	SourceDoc        = "doc"
	SourceProposal   = "proposal"
	SourcePath       = "path"
	SourceSymbol     = "symbol"
)

// Thresholds and limits.
const (
	// MaxSuggestions is how many patterns Suggest returns per option.
	MaxSuggestions = 3
	// MinKeywordLen is the shortest keyword taken from an option's subject tokens.
	MinKeywordLen = 5
	// MinTermLen is the shortest title word that is a term by its shape: it has a digit, a hyphen or an underscore,
	// or a capital letter after its first letter ("http3", "gap-filler", "VPS", "TimescaleDB").
	MinTermLen = 3
	// MinNameLen is the shortest title word that is a name by its capital letter mid-sentence ("Rust"), or by being
	// one of the only words of a short title ("Dagster").
	MinNameLen = 4
	// MaxShortTitleTokens is the most words a title may have for each of its words to count as the option's name.
	MaxShortTitleTokens = 2
	// CommonWordMinDocs and CommonWordPercent say when a suggested keyword is a word the repository uses everywhere:
	// it is in more than max(CommonWordMinDocs, ceil(CommonWordPercent% of the documents)) documents. Such a watch is
	// dropped (CommonWordLimit).
	CommonWordMinDocs = 3
	CommonWordPercent = 10
	// MaxTextBytes bounds the bytes matched per text (scale rule: bounded work per document).
	MaxTextBytes = 1 << 20
	// MaxHitsPerTripwire bounds the hits one tripwire reports in one check.
	MaxHitsPerTripwire = 20
	// MaxHitsPerDecision bounds the hits one decision reports in one snapshot, over all its watches, so thousands of
	// suggested watches never flood the findings.
	MaxHitsPerDecision = 50
	// MaxPatternLen bounds a pattern; longer ones are ignored.
	MaxPatternLen = 200
)

// CommonWordLimit is the most documents a suggested keyword may be in and still be kept, for a snapshot of docs
// documents: max(CommonWordMinDocs, ceil(CommonWordPercent% of docs)).
func CommonWordLimit(docs int) int {
	return max(CommonWordMinDocs, (docs*CommonWordPercent+99)/100)
}

const (
	title   = "{doc_name} matches {pattern}, which decision {decision} rejected or deferred"
	summary = "`{path}` {where}. Decision {decision} turned this option down or put it off, and its reasoning may still " +
		"apply. Someone who does not know that may reopen a settled question or repeat an old mistake.\n" +
		"Read the decision. If circumstances have changed, record a new decision that replaces it. This is only a " +
		"reminder, and it closes by itself when the match is gone."
	fix = "{path} matches the {kind} tripwire {pattern} of decision {decision}. Read the original reasoning before " +
		"you proceed; if the circumstances changed, record a new decision that supersedes {decision}. This is an " +
		"informational reminder and closes automatically when the match is gone."
)

// where says in plain words how a file matched a tripwire, by the kind of source (a format with the pattern).
var where = map[string]string{
	SourceDependency: "lists %s as a dependency",
	SourceImport:     "imports %s",
	SourceDoc:        "mentions %s",
	SourceSymbol:     "defines %s",
	SourcePath:       "has a path that matches %s",
}

// Rules is the engine's catalogue contribution. The severity is info: a hit is a reminder, never a defect.
func Rules() []engine.Rule {
	return []engine.Rule{{
		ID: RuleTripwireHit, Label: "Mention of something a decision ruled out", Description: "A document mentions something a decision rejected or put off, a sign the decision may no longer hold.", Pack: engine.PackCore, Category: engine.CategoryDecision,
		DefaultSeverity: engine.Info, Basis: engine.Observed,
		TitleTemplate: title, SummaryTemplate: summary, FixPromptTemplate: fix,
	}}
}
