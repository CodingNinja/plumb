package instrules_test

import (
	"fmt"
	"strings"
	"testing"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/instrules"
)

// A new project's CLAUDE.md names the files it is about to create. History never saw them, so none is "no longer
// exists": the file gets one quiet card that lists them (greenfield report D2, WP2 2e).
func TestNotBuiltYet(t *testing.T) {
	lines := []string{
		"# Rules",
		"",
		"Put the unit checks in `core/units.py` and the routes in `api/routes.py`.",
		"Design tokens live in `web/src/tokens.ts`; `core/units.py` is the only place for conversions.",
		"Downloads are kept under `data/raw/` (git-ignored).",
		"Name notes like `notes/2026-01-01-topic.md`, e.g. one per day.",
		"Follow `docs/old/setup.md` for the first run.",
		"The job writes `output.json`.",
		"The vendored copy is in another repository (`vendor/lib/x.c`).",
	}
	ref := func(line int, target string, gone bool) instrules.Ref {
		return instrules.Ref{Kind: instrules.RefMissing, Doc: "d", Path: "CLAUDE.md", ContentOID: "c0de", Line: line,
			Target: target, Excerpt: "`" + target + "`", Gone: gone}
	}
	in := instrules.Input{
		Files: []instrules.File{{Doc: "d", Path: "CLAUDE.md", ContentOID: "c0de", Lines: lines}},
		Refs: []instrules.Ref{
			ref(3, "core/units.py", false), ref(3, "api/routes.py", false), ref(4, "web/src/tokens.ts", false),
			ref(4, "core/units.py", false), ref(5, "data/raw/", false), ref(6, "notes/2026-01-01-topic.md", false),
			ref(7, "docs/old/setup.md", true), ref(8, "output.json", false), ref(9, "vendor/lib/x.c", false),
		},
	}
	cs := eval(t, in)

	dead := byRule(cs, instrules.RuleDeadReference)
	if len(dead) != 1 || dead[0].EvidenceKey != "docs/old/setup.md" {
		t.Errorf("dead references = %+v, want only docs/old/setup.md", dead)
	}
	nb := byRule(cs, instrules.RuleNotBuiltYet)
	if len(nb) != 1 {
		t.Fatalf("not built = %d cards, want 1: %+v", len(nb), nb)
	}
	c := nb[0]
	if c.Severity != engine.Info || c.Basis != engine.Observed || c.Subject.Kind != engine.NodeDoc || c.Subject.ID != "d" ||
		c.Subject.Path != "CLAUDE.md" || c.SubjectKey != "d" {
		t.Errorf("card = %+v", c)
	}
	if want := "CLAUDE.md names 3 files that are not in the repository yet"; c.Title != want {
		t.Errorf("title %q, want %q", c.Title, want)
	}
	if want := "c0de:api/routes.py,core/units.py,web/src/tokens.ts"; c.EvidenceKey != want {
		t.Errorf("evidence key %q, want %q", c.EvidenceKey, want)
	}
	for _, want := range []string{
		"`CLAUDE.md` tells agents to use `api/routes.py`, `core/units.py`, `web/src/tokens.ts`. None of them is in the repository, and none ever was.\n",
		"If they are planned, there is nothing to do: this card closes by itself as they are created.",
	} {
		if !strings.Contains(c.Explanation.Summary, want) {
			t.Errorf("summary %q lacks %q", c.Explanation.Summary, want)
		}
	}
	if want := "`CLAUDE.md` names files that are not in the repository yet: `api/routes.py`, `core/units.py`, `web/src/tokens.ts`. For each one, either create it as planned or correct the path."; !strings.HasPrefix(c.FixPrompt, want) {
		t.Errorf("fix prompt %q", c.FixPrompt)
	}
	// One evidence row per mention, in file order: core/units.py is named twice.
	var rows []string
	for _, e := range c.Evidence {
		rows = append(rows, fmt.Sprintf("%d:%s", e.StartLine, e.Excerpt))
	}
	if got, want := strings.Join(rows, " "), "3:`core/units.py` 3:`api/routes.py` 4:`web/src/tokens.ts` 4:`core/units.py`"; got != want {
		t.Errorf("evidence %s, want %s", got, want)
	}
}

func TestNotBuiltYetWording(t *testing.T) {
	one := eval(t, instrules.Input{Refs: []instrules.Ref{
		{Kind: instrules.RefMissing, Doc: "d", Path: "AGENTS.md", Line: 2, Target: "core/units.py", Excerpt: "`core/units.py`"},
	}})
	c := byRule(one, instrules.RuleNotBuiltYet)
	if len(c) != 1 {
		t.Fatalf("got %+v", one)
	}
	if want := "AGENTS.md names a file that is not in the repository yet: core/units.py"; c[0].Title != want {
		t.Errorf("title %q, want %q", c[0].Title, want)
	}
	if want := "`AGENTS.md` tells agents to use `core/units.py`. It is not in the repository, and it never was.\nIf it is planned"; !strings.HasPrefix(c[0].Explanation.Summary, want) {
		t.Errorf("summary %q", c[0].Explanation.Summary)
	}

	// Seven targets: five named, "and 2 more"; two files: two cards.
	var refs []instrules.Ref
	for i := range 7 {
		p := fmt.Sprintf("src/m%d.go", i)
		refs = append(refs, instrules.Ref{Kind: instrules.RefMissing, Doc: "d", Path: "CLAUDE.md", Line: i + 1, Target: p, Excerpt: "`" + p + "`"})
	}
	refs = append(refs, instrules.Ref{Kind: instrules.RefMissing, Doc: "e", Path: "AGENTS.md", Line: 1, Target: "docs/plan.md", Excerpt: "`docs/plan.md`"})
	cs := byRule(eval(t, instrules.Input{Refs: refs}), instrules.RuleNotBuiltYet)
	if len(cs) != 2 {
		t.Fatalf("cards = %d, want one per file", len(cs))
	}
	var many engine.Candidate
	for _, x := range cs {
		if x.Subject.Path == "CLAUDE.md" {
			many = x
		}
	}
	if want := "`CLAUDE.md` tells agents to use `src/m0.go`, `src/m1.go`, `src/m2.go`, `src/m3.go`, `src/m4.go` and 2 more."; !strings.HasPrefix(many.Explanation.Summary, want) {
		t.Errorf("summary %q", many.Explanation.Summary)
	}
	if many.Title != "CLAUDE.md names 7 files that are not in the repository yet" || len(many.Evidence) != 7 {
		t.Errorf("title %q, %d evidence rows", many.Title, len(many.Evidence))
	}
}

// A file that names more than MaxNotBuiltEvidence planned files keeps the evidence bounded.
func TestNotBuiltYetEvidenceIsCapped(t *testing.T) {
	var refs []instrules.Ref
	for i := range instrules.MaxNotBuiltEvidence + 5 {
		p := fmt.Sprintf("src/m%02d.go", i)
		refs = append(refs, instrules.Ref{Kind: instrules.RefMissing, Doc: "d", Path: "CLAUDE.md", Line: i + 1, Target: p, Excerpt: "`" + p + "`"})
	}
	cs := byRule(eval(t, instrules.Input{Refs: refs}), instrules.RuleNotBuiltYet)
	if len(cs) != 1 || len(cs[0].Evidence) != instrules.MaxNotBuiltEvidence {
		t.Fatalf("cards %d, evidence %d", len(cs), len(cs[0].Evidence))
	}
}
