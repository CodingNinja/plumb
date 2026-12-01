// Package sanitize is the pure agent-text sanitiser (APP_DESIGN §12.7, §10.16, invariant #16). Every repository- or
// user-controlled string interpolated into agent-facing text (SessionStart briefing, capsule headers, hook reasons)
// goes through it: a path or name must match ^[A-Za-z0-9._/-]{1,120}$. Failing paths are dropped and counted; a
// failing repository or branch name is replaced by a fallback ("this repository" or the short HEAD hash).
//
// The templates of the agent-text are constants here (AM1: this replaces PlumbCore/AgentText for the Go core).
// Decisions: decisions/m5-26-sanitiser.md.
package sanitize

import "strconv"

// MaxLen is the longest accepted path or name, in bytes (all accepted bytes are ASCII).
const MaxLen = 120

// Constant agent-text templates.
const (
	// UnusualNamesFormat renders the count of dropped paths; use Count.
	UnusualNamesFormat = "+%d docs with unusual names"
	// RepositoryFallback replaces a repository name that fails the sanitiser.
	RepositoryFallback = "this repository"
)

// Valid reports whether s matches ^[A-Za-z0-9._/-]{1,120}$.
func Valid(s string) bool {
	if len(s) == 0 || len(s) > MaxLen {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9',
			c == '.', c == '_', c == '/', c == '-':
		default:
			return false
		}
	}
	return true
}

// Paths keeps the valid paths in input order and counts the dropped ones.
func Paths(paths []string) (kept []string, dropped int) {
	kept = make([]string, 0, len(paths))
	for _, p := range paths {
		if Valid(p) {
			kept = append(kept, p)
		} else {
			dropped++
		}
	}
	return kept, dropped
}

// Name returns name when valid, else fallback (the fallback is a constant or a short hash: never sanitised again).
func Name(name, fallback string) string {
	if Valid(name) {
		return name
	}
	return fallback
}

// Count renders the dropped-path line ("+2 docs with unusual names"), or "" when nothing was dropped.
func Count(dropped int) string {
	if dropped <= 0 {
		return ""
	}
	return "+" + strconv.Itoa(dropped) + UnusualNamesFormat[len("+%d"):]
}
