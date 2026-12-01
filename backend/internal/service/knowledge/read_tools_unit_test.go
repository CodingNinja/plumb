package knowledge

import (
	"testing"

	"plumb.app/backend/internal/protocol/gen"
)

func TestReadToolsStem(t *testing.T) {
	for in, want := range map[string]string{
		"docs/OVERVIEW_v2.md": "overview", "docs/overview-old.md": "overview", "a/Auth-Design.final.md": "auth design",
		"notes/plan 3.md": "plan", "README.md": "readme", "x/v2.md": "v2",
	} {
		if got := stem(in); got != want {
			t.Errorf("stem(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestReadToolsScopeMatches(t *testing.T) {
	cases := []struct {
		glob, path string
		want       bool
	}{
		{"", "src/a.go", true}, {"src/**", "src/x/a.go", true}, {"src/**", "lib/a.go", false},
		{"*.go", "src/a.go", true}, {"src/*.ts", "src/a.go", false}, {"backend", "backend/a.go", true}, {"backend", "backendx/a.go", false},
	}
	for _, c := range cases {
		if got := scopeMatches(c.glob, c.path); got != c.want {
			t.Errorf("scopeMatches(%q, %q) = %v", c.glob, c.path, got)
		}
	}
}

func TestReadToolsConflicts(t *testing.T) {
	ds := []gen.KnowledgeDirective{
		{Text: "Use pnpm.", Modality: "must", Subject: "pnpm", Agents: []string{"*"}},
		{Text: "Never use pnpm.", Modality: "must_not", Subject: "pnpm", Agents: []string{"claude"}},
		{Text: "Prefer tabs.", Modality: "prefer", Subject: "tabs", Agents: []string{"cursor"}},
		{Text: "Avoid tabs.", Modality: "avoid", Subject: "tabs", Agents: []string{"claude"}},
	}
	got := conflictsOf(ds)
	if len(got) != 1 || got[0].Subject != "pnpm" || got[0].Why == "" {
		t.Fatalf("conflicts = %+v", got)
	}
}
