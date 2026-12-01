package factcheck

import (
	"testing"

	"plumb.app/backend/internal/engines/engine"
)

// A repository without the manifest a command is checked against (no Makefile, no package manifest) gives the
// rule nothing to stand on: no finding (injection fixture: `make check` and no Makefile).
func TestCommandWithoutManifestIsNotReported(t *testing.T) {
	in := &Input{
		Docs:     []Doc{{UID: "a", Path: "CLAUDE.md", Intent: IntentAgentInstructions}, {UID: "b", Path: "docs/setup.md", Intent: IntentGuideSetup}},
		Mentions: []Mention{{DocUID: "a", Raw: "make check", Line: 3}, {DocUID: "b", Raw: "npm run dev", Line: 8}},
	}
	got, err := Findings(in)
	if err != nil || len(got) != 0 {
		t.Fatalf("got %d (%v), want none", len(got), err)
	}
	in.Facts = []Fact{{Key: "make:build", Value: "swift build", SourcePath: "Makefile", SourceLine: 1}}
	got, err = Findings(in)
	if err != nil || len(got) != 1 || got[0].Subject.Path != "CLAUDE.md" || got[0].Subject.Line != 3 {
		t.Fatalf("with a Makefile: %+v (%v)", got, err)
	}
}

// The same wrong package manager twice in one document is one finding (small fixture manifestFacts: SETUP.md:6
// `npm install` and SETUP.md:9 `npm run dev`), with both lines as evidence, at the first line.
func TestWrongPackageManagerOncePerDoc(t *testing.T) {
	in := &Input{
		Docs:     []Doc{{UID: "s", Path: "SETUP.md", Intent: IntentGuideSetup}},
		Mentions: []Mention{{DocUID: "s", Raw: "npm run dev", Line: 9}, {DocUID: "s", Raw: "npm install", Line: 6}},
		Facts:    []Fact{{Key: "package_manager", Value: "pnpm", SourcePath: "pnpm-lock.yaml"}},
	}
	got, err := Findings(in)
	if err != nil || len(got) != 1 {
		t.Fatalf("got %d (%v), want 1", len(got), err)
	}
	c := got[0]
	if c.Subject.Line != 6 || c.Severity != engine.Medium {
		t.Errorf("subject %+v severity %s", c.Subject, c.Severity)
	}
	var lines []int
	for _, e := range c.Evidence {
		if e.Kind == engine.EvidenceLocation && e.Path == "SETUP.md" {
			lines = append(lines, e.StartLine)
		}
	}
	if len(lines) != 2 || lines[0] != 6 || lines[1] != 9 {
		t.Errorf("evidence lines %v, want [6 9]", lines)
	}
}
