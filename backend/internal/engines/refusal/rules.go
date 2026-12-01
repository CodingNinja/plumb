package refusal

import "plumb.app/backend/internal/engines/engine"

// The rule ids. Both are on-demand extractors: they produce no findings.
var (
	RuleBasis   = engine.MustRuleID("refusal.basis@1")
	RulePremise = engine.MustRuleID("refusal.premise@1")
)

// RuleIDs lists the rules of the engine.
func RuleIDs() []engine.RuleID { return []engine.RuleID{RuleBasis, RulePremise} }

// Languages is what the lexicons cover.
var Languages = []string{"en"}

// Limits (named so the testing pass can tune them in one place).
const (
	// MaxTextBytes bounds the text read; the rest is ignored.
	MaxTextBytes = 64 << 10
	// MaxStated bounds the claims WeakestLink looks at (the scale rule: nothing quadratic beyond it).
	MaxStated = 200
)
