package instrules_test

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/instrules"
)

func TestEmptyInput(t *testing.T) {
	cs, st, err := instrules.Evaluate(instrules.Input{})
	if err != nil || len(cs) != 0 || st.Capped {
		t.Fatalf("cs=%v st=%+v err=%v", cs, st, err)
	}
}

func TestUnknownRefKindIsError(t *testing.T) {
	_, _, err := instrules.Evaluate(instrules.Input{Refs: []instrules.Ref{{Kind: "weird", Doc: "d", Path: "CLAUDE.md", Line: 1, Target: "x"}}})
	if err == nil {
		t.Fatal("expected an error for an unknown reference kind")
	}
}

func TestRuleSeverityBasisAndLanguages(t *testing.T) {
	want := map[engine.RuleID]struct {
		sev   engine.Severity
		basis engine.Basis
	}{
		instrules.RuleDeadReference:          {engine.High, engine.Observed},
		instrules.RulePointsToSuperseded:     {engine.High, engine.Inferred},
		instrules.RuleConflict:               {engine.Medium, engine.Inferred},
		instrules.RuleDuplicateDrift:         {engine.Info, engine.Observed},
		instrules.RuleAbsoluteUnscoped:       {engine.Low, engine.Observed},
		instrules.RuleAgentWrittenUnreviewed: {engine.Low, engine.Observed},
		instrules.RuleStaleVsDecision:        {engine.Medium, engine.Inferred},
		instrules.RuleNotBuiltYet:            {engine.Info, engine.Observed},
	}
	rules := instrules.Rules()
	if len(rules) != len(want) {
		t.Fatalf("%d rules", len(rules))
	}
	for _, r := range rules {
		w, ok := want[r.ID]
		if !ok || r.DefaultSeverity != w.sev || r.Basis != w.basis || !slices.Equal(r.Languages, []string{"en"}) {
			t.Errorf("%s: %+v", r.ID, r)
		}
		if r.Category != engine.CategoryInstructions {
			t.Errorf("%s category %v", r.ID, r.Category)
		}
	}
}

func TestConflictNegatives(t *testing.T) {
	same := func(a, b instrules.Directive) int {
		return len(byRule(eval(t, instrules.Input{Directives: []instrules.Directive{a, b}}), instrules.RuleConflict))
	}
	npm := tok("package_manager", "npm")
	pnpm := tok("package_manager", "pnpm")
	// same member, same modality
	if n := same(dir("A.md", 1, "Use npm", instrules.ModalityMust, npm), dir("B.md", 1, "Use npm", instrules.ModalityMust, npm)); n != 0 {
		t.Errorf("same member same modality: %d", n)
	}
	// both forbid different members
	if n := same(dir("A.md", 1, "Never npm", instrules.ModalityMustNot, npm), dir("B.md", 1, "Never pnpm", instrules.ModalityMustNot, pnpm)); n != 0 {
		t.Errorf("two prohibitions: %d", n)
	}
	// one directive names both members: "use npm or pnpm" does not conflict with "use pnpm"
	if n := same(dir("A.md", 1, "Use npm or pnpm", instrules.ModalityMust, npm, pnpm), dir("B.md", 1, "Use pnpm", instrules.ModalityMust, pnpm)); n != 0 {
		t.Errorf("superset directive: %d", n)
	}
	// different categories
	if n := same(dir("A.md", 1, "Use npm", instrules.ModalityMust, npm), dir("B.md", 1, "Use Combine", instrules.ModalityMust, tok("reactive", "Combine"))); n != 0 {
		t.Errorf("different categories: %d", n)
	}
	// tokens without a category never conflict
	if n := same(dir("A.md", 1, "Use foo", instrules.ModalityMust, tok("", "foo")), dir("B.md", 1, "Use bar", instrules.ModalityMust, tok("", "bar"))); n != 0 {
		t.Errorf("unknown tokens: %d", n)
	}
	// info modality is neither positive nor negative
	if n := same(dir("A.md", 1, "npm exists", instrules.ModalityInfo, npm), dir("B.md", 1, "Never npm", instrules.ModalityMustNot, npm)); n != 0 {
		t.Errorf("info vs must_not: %d", n)
	}
}

func TestConflictRootScopeOverlapsNested(t *testing.T) {
	root := dir("CLAUDE.md", 1, "Use npm", instrules.ModalityMust, tok("package_manager", "npm"))
	nested := dir("a/CLAUDE.md", 1, "Use pnpm", instrules.ModalityMust, tok("package_manager", "pnpm"))
	nested.ScopeGlob = "a/**"
	if n := len(byRule(eval(t, instrules.Input{Directives: []instrules.Directive{root, nested}}), instrules.RuleConflict)); n != 1 {
		t.Fatalf("root vs nested scope: %d", n)
	}
}

func TestConflictOppositeModalitySubjectIsAsker(t *testing.T) {
	ask := dir("A.md", 5, "Use Combine", instrules.ModalityShould, tok("reactive", "Combine"))
	ban := dir("B.md", 5, "Avoid Combine", instrules.ModalityAvoid, tok("reactive", "Combine"))
	got := byRule(eval(t, instrules.Input{Directives: []instrules.Directive{ban, ask}}), instrules.RuleConflict)
	if len(got) != 1 || got[0].Subject.Path != "A.md" || got[0].Evidence[1].Path != "B.md" {
		t.Fatalf("%+v", got)
	}
}

func TestConflictBucketCap(t *testing.T) {
	var ds []instrules.Directive
	for i := 0; i < instrules.MaxConflictBucket+10; i++ {
		ds = append(ds, dir(fmt.Sprintf("f%04d.md", i), 1, "Use npm", instrules.ModalityMust, tok("package_manager", "npm")))
	}
	_, st, err := instrules.Evaluate(instrules.Input{Directives: ds})
	if err != nil || st.SkippedConflicts != 10 {
		t.Fatalf("st=%+v err=%v", st, err)
	}
}

func TestStaleNegatives(t *testing.T) {
	old := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	dec := func(at time.Time) instrules.Decision {
		return instrules.Decision{Key: "adr:1", Path: "adr/1.md", Line: 1, Title: "Use Postgres", DecidedAt: at,
			Chosen: []instrules.Token{tok("database", "Postgres")}}
	}
	run := func(d instrules.Directive, dc instrules.Decision) int {
		return len(byRule(eval(t, instrules.Input{Directives: []instrules.Directive{d}, Decisions: []instrules.Decision{dc}}), instrules.RuleStaleVsDecision))
	}
	sq := dir("CLAUDE.md", 1, "SQLite only", instrules.ModalityMust, tok("database", "SQLite"))
	sq.Time = old
	if run(sq, dec(old.Add(time.Hour))) != 1 {
		t.Error("newer decision should flag")
	}
	if run(sq, dec(old.Add(-time.Hour))) != 0 {
		t.Error("older decision flagged")
	}
	if run(sq, dec(old)) != 0 {
		t.Error("same-time decision flagged")
	}
	if run(sq, dec(time.Time{})) != 0 {
		t.Error("undated decision flagged")
	}
	zero := sq
	zero.Time = time.Time{}
	if run(zero, dec(old)) != 0 {
		t.Error("untimed directive flagged")
	}
	agree := dir("CLAUDE.md", 1, "Use Postgres", instrules.ModalityMust, tok("database", "Postgres"))
	agree.Time = old
	if run(agree, dec(old.Add(time.Hour))) != 0 {
		t.Error("agreeing directive flagged")
	}
	notSQLite := dir("CLAUDE.md", 1, "Never SQLite", instrules.ModalityMustNot, tok("database", "SQLite"))
	notSQLite.Time = old
	if run(notSQLite, dec(old.Add(time.Hour))) != 0 {
		t.Error("prohibition of the unchosen member flagged")
	}
	notPG := dir("CLAUDE.md", 1, "Never Postgres", instrules.ModalityMustNot, tok("database", "Postgres"))
	notPG.Time = old
	if run(notPG, dec(old.Add(time.Hour))) != 1 {
		t.Error("prohibition of the chosen member not flagged")
	}
	other := dir("CLAUDE.md", 1, "Use Combine", instrules.ModalityMust, tok("reactive", "Combine"))
	other.Time = old
	if run(other, dec(old.Add(time.Hour))) != 0 {
		t.Error("other category flagged")
	}
}

func TestAbsoluteAndAgentNegatives(t *testing.T) {
	human := dir("CLAUDE.md", 1, "Never do X", instrules.ModalityMustNot)
	human.IsAbsolute = true
	unknown := dir("CLAUDE.md", 2, "y", instrules.ModalityMust)
	unknown.Origin = instrules.OriginUnknown
	plain := dir("CLAUDE.md", 3, "z", instrules.ModalityMust)
	agentNoCommit := dir("CLAUDE.md", 4, "w", instrules.ModalityMust)
	agentNoCommit.Origin = instrules.OriginAgent
	cs := eval(t, instrules.Input{Directives: []instrules.Directive{human, unknown, plain, agentNoCommit}})
	if n := len(byRule(cs, instrules.RuleAbsoluteUnscoped)); n != 1 {
		t.Errorf("absolute = %d", n)
	}
	aw := byRule(cs, instrules.RuleAgentWrittenUnreviewed)
	if len(aw) != 1 || aw[0].Subject.Line != 4 || len(aw[0].Evidence) != 1 {
		t.Errorf("agent_written = %+v", aw)
	}
}

func TestDriftNegatives(t *testing.T) {
	run := func(a, b []string) int {
		fa := instrules.File{Doc: "a", Path: "A.md", Lines: a}
		fb := instrules.File{Doc: "b", Path: "B.md", Lines: b}
		return len(byRule(eval(t, instrules.Input{Files: []instrules.File{fa, fb}}), instrules.RuleDuplicateDrift))
	}
	// block too short (4 shared lines, span < MinDriftBlockLines)
	if n := run(lines("short", 4, nil), lines("short", 4, map[int]string{1: "this one differs a lot"})); n != 0 {
		t.Errorf("short block: %d", n)
	}
	// too few anchors
	a := lines("sparse", 8, nil)
	b := lines("sparse", 8, map[int]string{1: "changed line one is here", 2: "changed line two is here", 4: "changed line four is here", 5: "changed line five is here", 6: "changed line six is here"})
	if n := run(a, b); n != 0 {
		t.Errorf("few anchors: %d", n)
	}
	// unrelated files
	if n := run(lines("alpha", 10, nil), lines("beta", 10, nil)); n != 0 {
		t.Errorf("unrelated: %d", n)
	}
	// drift above half the block is not reported
	if n := run(lines("half", 10, nil), lines("half", 10, map[int]string{1: "diff one is here now", 2: "diff two is here now", 4: "diff four is here now", 5: "diff five is here now", 7: "diff seven is here now", 8: "diff eight is here now"})); n != 0 {
		t.Errorf("mostly different: %d", n)
	}
	// boilerplate shorter than MinAnchorLen never anchors
	short := func() []string {
		var o []string
		for i := 0; i < 10; i++ {
			o = append(o, fmt.Sprintf("- t%d", i))
		}
		return o
	}
	b2 := short()
	b2[3] = "- different"
	if n := run(short(), b2); n != 0 {
		t.Errorf("short lines anchored: %d", n)
	}
}

func TestDriftNormalisesWhitespaceAndCase(t *testing.T) {
	a := lines("code style", 10, nil)
	b := lines("code style", 10, map[int]string{4: "totally different line four"})
	b[0] = "  CODE STYLE   rule number 00 is spelled out in full "
	fa := instrules.File{Doc: "a", Path: "A.md", Lines: a}
	fb := instrules.File{Doc: "b", Path: "B.md", Lines: b}
	got := byRule(eval(t, instrules.Input{Files: []instrules.File{fa, fb}}), instrules.RuleDuplicateDrift)
	if len(got) != 1 {
		t.Fatalf("%+v", got)
	}
}

func TestShuffledInputGivesSameOutput(t *testing.T) {
	ds := []instrules.Directive{
		dir("B.md", 1, "Use npm", instrules.ModalityMust, tok("package_manager", "npm")),
		dir("A.md", 1, "Use yarn", instrules.ModalityMust, tok("package_manager", "yarn")),
		dir("C.md", 1, "Never npm", instrules.ModalityMustNot, tok("package_manager", "npm")),
	}
	refs := []instrules.Ref{
		{Kind: instrules.RefMissing, Doc: "d", Path: "Z.md", Line: 3, Target: "x"},
		{Kind: instrules.RefMissing, Doc: "d", Path: "Y.md", Line: 9, Target: "y"},
	}
	x, _, _ := instrules.Evaluate(instrules.Input{Directives: ds, Refs: refs})
	rd := slices.Clone(ds)
	slices.Reverse(rd)
	rr := slices.Clone(refs)
	slices.Reverse(rr)
	y, _, _ := instrules.Evaluate(instrules.Input{Directives: rd, Refs: rr})
	if len(x) == 0 || fmt.Sprint(x) != fmt.Sprint(y) {
		t.Fatalf("order dependent:\n%v\n%v", x, y)
	}
	for i := 1; i < len(x); i++ {
		if x[i-1].Rule.String() > x[i].Rule.String() {
			t.Fatalf("not sorted by rule at %d", i)
		}
	}
}

// Two different paths (or commands) both asked for are not a conflict: a guide names many paths. Only the same path
// asked for and ruled out is.
func TestConflictPathsAreNotExclusive(t *testing.T) {
	a := dir("CLAUDE.md", 37, "Before committing a change under spec/messages/, run the generator.", instrules.ModalityMust, tok("path", "spec/messages/"))
	b := dir("CLAUDE.md", 274, "Use /dev/cu.*, never /dev/tty.*, on macOS.", instrules.ModalityMust, tok("path", "/dev/cu.*"), tok("path", "/dev/tty.*"))
	if got := len(byRule(eval(t, instrules.Input{Directives: []instrules.Directive{a, b}}), instrules.RuleConflict)); got != 0 {
		t.Fatalf("different paths reported as %d conflicts, want 0", got)
	}
	c := dir("AGENTS.md", 3, "Write logs to /dev/tty.*.", instrules.ModalityMust, tok("path", "/dev/tty.*"))
	if got := len(byRule(eval(t, instrules.Input{Directives: []instrules.Directive{b, c}}), instrules.RuleConflict)); got != 1 {
		t.Fatalf("same path asked for and ruled out gave %d conflicts, want 1", got)
	}
}
