package agentinstr

import "testing"

func TestMatchGlob(t *testing.T) {
	cases := []struct {
		pat, p string
		want   bool
	}{
		{"**/CLAUDE.md", "CLAUDE.md", true},
		{"**/CLAUDE.md", "a/b/CLAUDE.md", true},
		{"**/CLAUDE.md", "a/XCLAUDE.md", false},
		{".cursor/rules/**/*.mdc", ".cursor/rules/a.mdc", true},
		{".cursor/rules/**/*.mdc", ".cursor/rules/a/b/c.mdc", true},
		{".cursor/rules/**/*.mdc", ".cursor/other/a.mdc", false},
		{"*.instructions.md", "a.instructions.md", true},
		{"*.instructions.md", ".instructions.md", true},
		{"*.instructions.md", "a.md", false},
		{"a*a", "a", false},
		{"a/**", "a", true},
		{"a/*", "a/b/c", false},
	}
	for _, c := range cases {
		if got := matchGlob(c.pat, c.p); got != c.want {
			t.Errorf("matchGlob(%q, %q) = %v", c.pat, c.p, got)
		}
	}
}
