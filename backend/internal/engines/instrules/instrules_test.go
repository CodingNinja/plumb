package instrules_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/instrules"
)

func byRule(cs []engine.Candidate, id engine.RuleID) []engine.Candidate {
	var out []engine.Candidate
	for _, c := range cs {
		if c.Rule == id {
			out = append(out, c)
		}
	}
	return out
}

func eval(t *testing.T, in instrules.Input) []engine.Candidate {
	t.Helper()
	cs, _, err := instrules.Evaluate(in)
	if err != nil {
		t.Fatal(err)
	}
	rs, err := engine.NewRuleSet(instrules.Rules())
	if err != nil {
		t.Fatal(err)
	}
	for i := range cs {
		if err := cs[i].Validate(rs); err != nil {
			t.Fatalf("candidate %d invalid: %v", i, err)
		}
	}
	return cs
}

func tok(cat, v string) instrules.Token { return instrules.Token{Kind: "framework", Value: v, Category: cat} }

func dir(path string, line int, text, modality string, toks ...instrules.Token) instrules.Directive {
	return instrules.Directive{
		Doc: "doc:" + path, Path: path, Line: line, Key: fmt.Sprintf("%s:%d", path, line), Text: text,
		Modality: modality, Tokens: toks, Origin: instrules.OriginHuman,
	}
}

func TestRulesCatalogue(t *testing.T) {
	if _, err := engine.NewRuleSet(instrules.Rules()); err != nil {
		t.Fatal(err)
	}
}

func TestRefs(t *testing.T) {
	cs := eval(t, instrules.Input{Refs: []instrules.Ref{
		{Kind: instrules.RefMissing, Doc: "d1", Path: "CLAUDE.md", Line: 12, Target: "src/legacy/auth.ts", RenamedTo: "src/auth.ts"},
		{Kind: instrules.RefSuperseded, Doc: "d1", Path: "CLAUDE.md", Line: 14, Target: "docs/adr/0001.md", Successor: "docs/adr/0004.md"},
	}})
	dead := byRule(cs, instrules.RuleDeadReference)
	if len(dead) != 1 || dead[0].Subject.Line != 12 || !strings.Contains(dead[0].FixPrompt, "src/auth.ts") {
		t.Fatalf("dead = %+v", dead)
	}
	if len(byRule(cs, instrules.RulePointsToSuperseded)) != 1 {
		t.Fatalf("superseded missing: %+v", cs)
	}
}

func TestConflict(t *testing.T) {
	cursor := dir(".cursor/rules/architecture.mdc", 9, "Use Combine for state", instrules.ModalityMust, tok("reactive", "Combine"))
	claude := dir("CLAUDE.md", 20, "Use Observation; Combine is banned", instrules.ModalityMustNot,
		tok("reactive", "Observation"), tok("reactive", "Combine"))
	npm := dir("CLAUDE.md", 21, "Use npm", instrules.ModalityMust, tok("package_manager", "npm"))
	pnpm := dir("AGENTS.md", 3, "Use pnpm", instrules.ModalityMust, tok("package_manager", "pnpm"))
	style := dir("AGENTS.md", 10, "Use two spaces for indentation", instrules.ModalityMust)
	cs := eval(t, instrules.Input{Directives: []instrules.Directive{claude, cursor, npm, pnpm, style}})
	got := byRule(cs, instrules.RuleConflict)
	if len(got) != 2 {
		t.Fatalf("conflicts = %d: %+v", len(got), got)
	}
	var paths []string
	for _, c := range got {
		paths = append(paths, c.Subject.Path)
		if len(c.Evidence) != 2 || c.Basis != engine.Inferred {
			t.Errorf("evidence/basis: %+v", c)
		}
	}
	if !strings.Contains(strings.Join(paths, ","), ".cursor/rules/architecture.mdc") {
		t.Errorf("subject paths %v: the directive asking for the banned member is the subject", paths)
	}
}

func TestConflictScopesDoNotOverlap(t *testing.T) {
	a := dir("a/CLAUDE.md", 1, "Use npm", instrules.ModalityMust, tok("package_manager", "npm"))
	a.ScopeGlob = "a/**"
	b := dir("b/CLAUDE.md", 1, "Use pnpm", instrules.ModalityMust, tok("package_manager", "pnpm"))
	b.ScopeGlob = "b/**"
	if got := byRule(eval(t, instrules.Input{Directives: []instrules.Directive{a, b}}), instrules.RuleConflict); len(got) != 0 {
		t.Fatalf("separate scopes conflicted: %+v", got)
	}
}

func TestAbsoluteAndAgentWritten(t *testing.T) {
	d := dir("CLAUDE.md", 36, "Never add database migrations without asking first", instrules.ModalityMustNot)
	d.IsAbsolute, d.Origin, d.OriginCommit = true, instrules.OriginAgent, "abc123"
	scoped := dir("CLAUDE.md", 40, "Never touch vendor/ in this directory", instrules.ModalityMustNot)
	scoped.IsAbsolute, scoped.ScopeGlob = true, "vendor/**"
	cs := eval(t, instrules.Input{Directives: []instrules.Directive{d, scoped}})
	if n := len(byRule(cs, instrules.RuleAbsoluteUnscoped)); n != 1 {
		t.Errorf("absolute_unscoped = %d", n)
	}
	aw := byRule(cs, instrules.RuleAgentWrittenUnreviewed)
	if len(aw) != 1 || aw[0].Subject.Line != 36 || aw[0].Evidence[0].CommitOID != "abc123" {
		t.Errorf("agent_written = %+v", aw)
	}
}

func TestAgentWrittenOneCardPerFile(t *testing.T) {
	mk := func(path string, line int, oid string) instrules.Directive {
		d := dir(path, line, "Use tabs", instrules.ModalityMust)
		d.Origin, d.OriginCommit, d.ContentOID = instrules.OriginAgent, "abc123", oid
		return d
	}
	var ds []instrules.Directive
	for i := 14; i >= 1; i-- { // 14 lines, out of order
		ds = append(ds, mk("CLAUDE.md", i*2, "oid-claude"))
	}
	ds = append(ds, mk("AGENTS.md", 3, "oid-agents"))
	cs := eval(t, instrules.Input{Directives: ds})
	aw := byRule(cs, instrules.RuleAgentWrittenUnreviewed)
	if len(aw) != 2 {
		t.Fatalf("agent_written = %d cards, want 2 (one per file)", len(aw))
	}
	var claude, agents engine.Candidate
	for _, c := range aw {
		if c.Subject.Path == "CLAUDE.md" {
			claude = c
		} else {
			agents = c
		}
	}
	if want := "CLAUDE.md has 14 rules written by an AI agent that nobody has reviewed"; claude.Title != want {
		t.Errorf("title %q, want %q", claude.Title, want)
	}
	if !strings.Contains(claude.Explanation.Summary, "14 lines of `CLAUDE.md` were last written by an agent") ||
		!strings.Contains(claude.Explanation.Summary, "(lines 2, 4, 6, 8, 10, 12, 14, 16, 18, 20 and 4 more)") ||
		strings.Contains(claude.Explanation.Summary, "22") {
		t.Errorf("summary %q", claude.Explanation.Summary)
	}
	if len(claude.Evidence) != 14 || claude.Evidence[0].StartLine != 2 || claude.EvidenceKey != "oid-claude" || claude.Subject.Kind != engine.NodeDoc {
		t.Errorf("evidence/key/subject: %d rows, first line %d, key %q, kind %v", len(claude.Evidence), claude.Evidence[0].StartLine, claude.EvidenceKey, claude.Subject.Kind)
	}
	if want := "AGENTS.md has a rule written by an AI agent that nobody has reviewed, on line 3"; agents.Title != want {
		t.Errorf("singular title %q, want %q", agents.Title, want)
	}
	// Evidence is capped at 20 rows.
	var many []instrules.Directive
	for i := 1; i <= 25; i++ {
		many = append(many, mk("CLAUDE.md", i, "o"))
	}
	if got := byRule(eval(t, instrules.Input{Directives: many}), instrules.RuleAgentWrittenUnreviewed); len(got) != 1 || len(got[0].Evidence) != 20 {
		t.Errorf("cap: %+v", got)
	}
}

func TestStaleVsDecision(t *testing.T) {
	sqlite := dir("CLAUDE.md", 32, "SQLite only for storage", instrules.ModalityMust, tok("database", "SQLite"))
	sqlite.Time = time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	newer := dir("CLAUDE.md", 33, "Use Postgres", instrules.ModalityMust, tok("database", "Postgres"))
	newer.Time = time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	dec := instrules.Decision{Key: "adr:0012", Path: "docs/adr/0012.md", Line: 1, Title: "Use Postgres",
		DecidedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), Chosen: []instrules.Token{tok("database", "Postgres")}}
	cs := eval(t, instrules.Input{Directives: []instrules.Directive{sqlite, newer}, Decisions: []instrules.Decision{dec}})
	got := byRule(cs, instrules.RuleStaleVsDecision)
	if len(got) != 1 || got[0].Subject.Line != 32 {
		t.Fatalf("stale = %+v", got)
	}
}

func lines(prefix string, n int, change map[int]string) []string {
	var out []string
	for i := 0; i < n; i++ {
		s := fmt.Sprintf("%s rule number %02d is spelled out in full", prefix, i)
		if c, ok := change[i]; ok {
			s = c
		}
		out = append(out, s)
	}
	return out
}

func TestDuplicateDrift(t *testing.T) {
	a := instrules.File{Doc: "a", Path: "AGENTS.md", Lines: append([]string{"# Agents", "intro that is unique to agents"}, lines("code style", 12, nil)...)}
	b := instrules.File{Doc: "b", Path: "CLAUDE.md", Lines: append([]string{"# Claude"}, lines("code style", 12,
		map[int]string{3: "changed line three here", 6: "changed line six here now", 9: "changed line nine is here"})...)}
	cs := eval(t, instrules.Input{Files: []instrules.File{b, a}})
	got := byRule(cs, instrules.RuleDuplicateDrift)
	if len(got) != 1 || got[0].Subject.Path != "AGENTS.md" || !strings.Contains(got[0].Explanation.Summary, "3 of its lines no longer match") {
		t.Fatalf("drift = %+v", got)
	}
	// identical copies are the duplicates engine's finding, not drift
	c := instrules.File{Doc: "c", Path: "COPY.md", Lines: a.Lines}
	if got := byRule(eval(t, instrules.Input{Files: []instrules.File{a, c}}), instrules.RuleDuplicateDrift); len(got) != 0 {
		t.Fatalf("exact copy reported as drift: %+v", got)
	}
}

func TestDeterministic(t *testing.T) {
	in := instrules.Input{Directives: []instrules.Directive{
		dir("B.md", 1, "Use npm", instrules.ModalityMust, tok("package_manager", "npm")),
		dir("A.md", 1, "Use yarn", instrules.ModalityMust, tok("package_manager", "yarn")),
		dir("C.md", 1, "Use pnpm", instrules.ModalityMust, tok("package_manager", "pnpm")),
	}}
	x, _, _ := instrules.Evaluate(in)
	y, _, _ := instrules.Evaluate(in)
	if fmt.Sprint(x) != fmt.Sprint(y) || len(x) != 3 {
		t.Fatalf("len %d; not deterministic", len(x))
	}
}
