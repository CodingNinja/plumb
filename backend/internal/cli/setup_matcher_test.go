package cli

import (
	"regexp"
	"testing"
)

func postToolUseMatcher(t *testing.T) string {
	t.Helper()
	for _, ev := range hookEvents {
		if ev.name == "PostToolUse" {
			return ev.matcher
		}
	}
	t.Fatal("no PostToolUse event")
	return ""
}

func TestHookMatcherExact(t *testing.T) {
	const want = "Read|Write|Edit|MultiEdit|NotebookEdit|mcp__plumb__.*"
	if got := postToolUseMatcher(t); got != want {
		t.Fatalf("matcher = %q, want %q", got, want)
	}
}

// Claude Code matches the whole tool name, so anchor the pattern the same way.
func TestHookMatcherMCP(t *testing.T) {
	re := regexp.MustCompile("^(?:" + postToolUseMatcher(t) + ")$")
	for _, name := range []string{"mcp__plumb__search", "mcp__plumb__get_context", "Read", "Write", "Edit"} {
		if !re.MatchString(name) {
			t.Errorf("matcher should match %q", name)
		}
	}
	for _, name := range []string{"Bash", "Grep", "mcp__other__search"} {
		if re.MatchString(name) {
			t.Errorf("matcher should not match %q", name)
		}
	}
}
