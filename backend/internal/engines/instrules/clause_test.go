package instrules_test

import (
	"testing"

	"plumb.app/backend/internal/engines/instrules"
)

// The directive extractor gives "Use Observation; Combine is banned." the modality of its first cue (should): the
// clause naming Combine still rules Combine out, so "Use Combine" elsewhere conflicts with it (small fixture
// agentInstructions), and the two members of the one sentence never conflict with each other.
func TestConflictClausePolarity(t *testing.T) {
	cursor := dir(".cursor/rules/architecture.mdc", 9, "Use Combine for state in view models.", instrules.ModalityShould, tok("reactive", "Combine"))
	claude := dir("CLAUDE.md", 28, "Use Observation; Combine is banned.", instrules.ModalityShould,
		tok("reactive", "Observation"), tok("reactive", "Combine"))
	got := byRule(eval(t, instrules.Input{Directives: []instrules.Directive{claude, cursor}}), instrules.RuleConflict)
	if len(got) != 1 || got[0].Subject.Path != ".cursor/rules/architecture.mdc" {
		t.Fatalf("conflicts %+v, want one on the cursor rule", got)
	}
	// Order of the input does not change the result.
	again := byRule(eval(t, instrules.Input{Directives: []instrules.Directive{cursor, claude}}), instrules.RuleConflict)
	if len(again) != 1 || again[0].Subject.Path != got[0].Subject.Path || again[0].EvidenceKey != got[0].EvidenceKey {
		t.Fatalf("order changed the result: %+v", again)
	}
	// Without the ban clause the sentence asks for both: no conflict with "Use Combine" (it names Combine too).
	both := dir("CLAUDE.md", 28, "Use Observation and Combine.", instrules.ModalityShould,
		tok("reactive", "Observation"), tok("reactive", "Combine"))
	if got := byRule(eval(t, instrules.Input{Directives: []instrules.Directive{both, cursor}}), instrules.RuleConflict); len(got) != 0 {
		t.Fatalf("no ban, no conflict: %+v", got)
	}
	// A "never" clause bans its member too.
	never := dir("AGENTS.md", 3, "Prefer pnpm, never npm.", instrules.ModalityPrefer, tok("package_manager", "pnpm"), tok("package_manager", "npm"))
	npm := dir("SETUP.md", 4, "Use npm to install.", instrules.ModalityMust, tok("package_manager", "npm"))
	if got := byRule(eval(t, instrules.Input{Directives: []instrules.Directive{never, npm}}), instrules.RuleConflict); len(got) != 1 || got[0].Subject.Path != "SETUP.md" {
		t.Fatalf("never-clause conflict %+v", got)
	}
}
