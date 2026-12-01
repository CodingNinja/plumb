package islands

import "plumb.app/backend/internal/engines/engine"

// RuleIsland is the one finding rule of the engine: an isolated cluster of documents.
var RuleIsland = engine.MustRuleID("orphan.island@1")

// Thresholds, one constant each (UI copy references the constants).
const (
	// MinDocs is the smallest number of documents a component needs to be an island.
	MinDocs = 2
	// LabelTerms is the number of heading terms in an island's label.
	LabelTerms = 2
	// MinTermLen is the shortest heading word that counts as a label term.
	MinTermLen = 3
	// RecencyHalfLifeDays is the age at which an island's recency weight has halved (weight = 0.5^(age/half-life)).
	RecencyHalfLifeDays = 180.0
)

// stopWords are the heading words that never label an island (a small fixed list).
var stopWords = map[string]bool{
	"the": true, "and": true, "for": true, "with": true, "from": true, "into": true, "this": true, "that": true,
	"about": true, "your": true, "our": true, "are": true, "how": true, "what": true, "why": true, "when": true,
	"overview": true, "introduction": true, "notes": true, "readme": true, "todo": true, "draft": true,
}

const (
	islandTitle   = "{doc_count} documents only link to each other: {label}"
	islandSummary = "{members} link only to each other. Nothing else in the repository links to them, so readers and AI " +
		"agents are unlikely to find them.{age? \" The most recent change was {age} days before this check.\" : \"\"}\n" +
		"Link the group from a page reachable from the README, or archive them together. This card closes by itself."
	islandFix = "These {doc_count} documents ({members}) link only to each other: nothing else in the repository " +
		"links to them and they link to nothing outside the group. Decide whether they are still needed. If they are, " +
		"link the group from a document that is reachable from the README or the docs index. If they are obsolete, " +
		"archive or delete them together. Don't change their content. When done, the finding will close automatically."
)

// Rules is the engine's catalogue entry.
func Rules() []engine.Rule {
	return []engine.Rule{{
		ID: RuleIsland, Label: "Documents that only link to each other", Description: "A group of documents link to each other, but nothing outside the group links in, so readers may never find them.", Pack: engine.PackCore, Category: engine.CategoryOrphan, DefaultSeverity: engine.Info,
		Basis: engine.Observed, TitleTemplate: islandTitle, SummaryTemplate: islandSummary, FixPromptTemplate: islandFix,
	}}
}
