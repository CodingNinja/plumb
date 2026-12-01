package instructions_test

import (
	"slices"
	"testing"

	"plumb.app/backend/internal/engines/instructions"
)

var tools = []instructions.Tool{
	{ID: "claude-code", Stack: []string{"user-global", "root", "nested", "local"}},
	{ID: "codex", Stack: []string{"root", "nested"}},
	{ID: "cursor", Stack: []string{"matching-rules", "legacy-file"}},
}

func paths(s instructions.Stack) []string {
	var p []string
	for _, e := range s.Entries {
		p = append(p, e.Path)
	}
	return p
}

func TestClaudeStackRootNestedLocalImports(t *testing.T) {
	cc := func(layer string, globs ...string) []instructions.Membership {
		return []instructions.Membership{{Tool: "claude-code", Layer: layer, Globs: globs, Imports: true}}
	}
	files := []instructions.File{
		{Doc: "d1", Path: "CLAUDE.md", Bytes: 360, Members: cc("root", "**"), Imports: []instructions.Import{
			{Raw: "docs/style.md", Resolved: true, TargetDoc: "d4", TargetPath: "docs/style.md"},
			{Raw: "docs/gone.md"},
		}},
		{Doc: "d2", Path: "api/CLAUDE.md", Bytes: 36, Members: cc("nested", "api/**")},
		{Doc: "d3", Path: "CLAUDE.local.md", Bytes: 3, Members: cc("local", "**")},
		{Doc: "d4", Path: "docs/style.md", Bytes: 72},
	}
	st := instructions.Stacks(tools, files)
	if len(st) != 2 {
		t.Fatalf("want a root stack and an api stack, got %d: %+v", len(st), st)
	}
	root, _ := instructions.Lookup(st, "claude-code", "web/src")
	if got, want := paths(root), []string{"CLAUDE.md", "docs/style.md", "CLAUDE.local.md"}; !slices.Equal(got, want) {
		t.Fatalf("root stack %v, want %v", got, want)
	}
	if root.Entries[0].BrokenImports[0] != "docs/gone.md" || root.Entries[0].Imports[0] != "docs/style.md" {
		t.Fatalf("imports not recorded: %+v", root.Entries[0])
	}
	if root.TokensEst != 100+20+1 {
		t.Fatalf("tokens %d, want 121", root.TokensEst)
	}
	api, _ := instructions.Lookup(st, "claude-code", "api/v1")
	if got, want := paths(api), []string{"CLAUDE.md", "docs/style.md", "api/CLAUDE.md", "CLAUDE.local.md"}; !slices.Equal(got, want) {
		t.Fatalf("api stack %v, want %v", got, want)
	}
}

func TestCodexAndCursorRules(t *testing.T) {
	files := []instructions.File{
		{Doc: "a", Path: "AGENTS.md", Bytes: 10, Members: []instructions.Membership{{Tool: "codex", Layer: "root", Globs: []string{"**"}}}},
		{Doc: "r", Path: ".cursor/rules/architecture.mdc", Bytes: 10, Members: []instructions.Membership{
			{Tool: "cursor", Layer: "matching-rules", Globs: instructions.SplitGlobs("src/**/*.{ts,tsx},lib/**")}}},
		{Doc: "h", Path: ".cursor/rules/manual.mdc", Bytes: 10, Members: []instructions.Membership{{Tool: "cursor", Layer: "matching-rules"}}},
	}
	st := instructions.Stacks(tools, files)
	if s, ok := instructions.Lookup(st, "codex", "anything/deep"); !ok || len(s.Entries) != 1 {
		t.Fatalf("codex: %+v", st)
	}
	if _, ok := instructions.Lookup(st, "cursor", "docs"); ok {
		t.Fatal("a rule scoped to src/ must not apply in docs/, and a rule with no scope is in no stack")
	}
	s, ok := instructions.Lookup(st, "cursor", "src/x")
	if !ok || !slices.Equal(paths(s), []string{".cursor/rules/architecture.mdc"}) {
		t.Fatalf("cursor in src: %+v", s)
	}
}

func TestPrefixAndSplit(t *testing.T) {
	for g, want := range map[string]string{"**": "", "a/b/**": "a/b", "**/*.ts": "", "src/a.ts": "src", "src/**/*.go": "src"} {
		if got := instructions.Prefix(g); got != want {
			t.Errorf("Prefix(%q) = %q, want %q", g, got, want)
		}
	}
	if got := instructions.SplitGlobs("a/**,*.{ts,tsx}"); !slices.Equal(got, []string{"a/**", "*.{ts,tsx}"}) {
		t.Errorf("SplitGlobs = %v", got)
	}
}

func TestOrigin(t *testing.T) {
	if instructions.Origin(instructions.Commit{}, false) != "unknown" {
		t.Error("no commit is unknown")
	}
	if instructions.Origin(instructions.Commit{AgentKind: "claude-code"}, true) != "agent" {
		t.Error("L1 agent kind is agent")
	}
	if instructions.Origin(instructions.Commit{CoAuthors: []string{"Claude <noreply@anthropic.com>"}}, true) != "agent" {
		t.Error("Co-Authored-By claude is agent")
	}
	if instructions.Origin(instructions.Commit{CoAuthors: []string{"Ann <ann@example.com>"}}, true) != "human" {
		t.Error("a human co-author is human")
	}
	if instructions.Tokens(36) != 10 || instructions.Tokens(37) != 11 || instructions.Tokens(0) != 0 {
		t.Error("token estimate")
	}
}
