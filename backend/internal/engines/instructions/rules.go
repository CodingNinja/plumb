package instructions

import "plumb.app/backend/internal/engines/engine"

// RuleStack is the rule id of the INSTRUCTS edges this engine writes (relationships.rule_id). It is an edge-only
// rule: no finding carries it, so it has no catalogue entry and appears only in the engine's Spec.Rules.
var RuleStack = engine.MustRuleID("instructions.stack@1")

// The thresholds of the engine.
const (
	// BytesPerToken is the token estimate: tokens_est = ceil(bytes / 3.6).
	BytesPerToken = 3.6
	// MaxImportDepth is how deep @imports are followed (Claude Code follows five hops).
	MaxImportDepth = 5
)

// The origins of a directive (directives.origin).
const (
	OriginHuman   = "human"
	OriginAgent   = "agent"
	OriginUnknown = "unknown"
)
