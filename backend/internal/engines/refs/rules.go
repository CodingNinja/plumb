package refs

import "plumb.app/backend/internal/engines/engine"

// RuleLinks is the rule id of every edge this engine writes (relationships.rule_id). It is an edge-only rule, so
// it has no catalogue entry and appears only in the engine's Spec.Rules.
var RuleLinks = engine.MustRuleID("links@1")

// The edge confidences. They are the weights the freshness engine reads for the two tiers (direct 1.0,
// structural 0.5, §10.6): the engine never mixes other values in.
const (
	ConfidenceDirect     = 1.0
	ConfidenceStructural = 0.5
)

// The depth limit of a README root: README* counts as a root when its directory is at most this many levels below
// the repository root (README.md is depth 0, docs/README.md depth 1, a/b/README.md depth 2).
const MaxReadmeDepth = 2

// MatchDetail values, stored in the evidence detail ({"match": ...}) so a reader can tell why an edge has its tier.
const (
	MatchExplicit  = "explicit"  // a link the author wrote
	MatchExact     = "exact"     // a path mention naming the file's full repository path, or a symbol mention naming one symbol
	MatchSuffix    = "suffix"    // a path mention that matched the end of one file's path
	MatchDirectory = "directory" // a link or mention that names a directory
	MatchAmbiguous = "ambiguous" // a symbol mention that several symbols answer to
)
