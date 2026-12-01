// Package agentkind is Plumb's one vocabulary of coding-agent kinds: the values of ledger agent_sessions.agent
// (claude-code | codex | cursor | copilot | gemini | unknown) and of every agent_kind Plumb writes from M3b on
// (decisions/m3b-01-agent-kinds.md).
package agentkind

// Kind names a coding agent. The zero value "" means "no agent evidence" (a human commit); it is not Valid.
type Kind string

// The canonical kinds, spelled as in the ledger schema.
const (
	ClaudeCode Kind = "claude-code"
	Codex      Kind = "codex"
	Cursor     Kind = "cursor"
	Copilot    Kind = "copilot"
	Gemini     Kind = "gemini"
	Unknown    Kind = "unknown"
)

// All returns the canonical kinds in a fixed order (a new slice on each call).
func All() []Kind { return []Kind{ClaudeCode, Codex, Cursor, Copilot, Gemini, Unknown} }

// Valid reports whether k is one of the canonical kinds.
func (k Kind) Valid() bool {
	switch k {
	case ClaudeCode, Codex, Cursor, Copilot, Gemini, Unknown:
		return true
	default:
		return false
	}
}

// String returns the canonical spelling.
func (k Kind) String() string { return string(k) }

// Parse maps s to a canonical kind. Besides the canonical spellings it accepts the two older spellings of Claude
// Code: "claude" (M2's git/history) and "claude_code" (the entropy fixtures). Matching is exact (case-sensitive);
// anything else returns ("", false).
func Parse(s string) (Kind, bool) {
	switch s {
	case "claude", "claude_code":
		return ClaudeCode, true
	}
	if k := Kind(s); k.Valid() {
		return k, true
	}
	return "", false
}
