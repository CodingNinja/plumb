package query

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"plumb.app/backend/internal/engines/capsule"
)

const (
	maskToken = "ghp_aB3dE5fG7hJ9kL1mN3pQ5rS7tU9vW1xY3zA5"
	maskWant  = "⟦REDACTED:github_token#1⟧"
)

// A key quoted in a document never reaches a capsule: the constraint shows the placeholder, and the same value
// keeps its number in every section.
func TestMaskCapsuleInputsHidesKeys(t *testing.T) {
	in := capsule.Inputs{
		Identity:    capsule.Identity{Name: "deploy", Snapshot: "main a83f21d", AsOf: "2026-11-29T10:00Z"},
		Constraints: []capsule.Constraint{{Text: "CI pushes with " + maskToken, Source: "docs/ci.md#push", State: "supported", Assertion: "asserted"}},
		Directives:  []capsule.Directive{{Path: "AGENTS.md", Text: "Never print " + maskToken, Modality: "must"}},
	}
	MaskCapsuleInputs(&in)
	c := capsule.Build(&in, 1500)
	if strings.Contains(c.Markdown, maskToken) || strings.Contains(string(c.JSON), maskToken) {
		t.Fatalf("capsule carries the key:\n%s", c.Markdown)
	}
	if in.Constraints[0].Text != "CI pushes with "+maskWant || in.Directives[0].Text != "Never print "+maskWant {
		t.Fatalf("inputs %+v %+v", in.Constraints, in.Directives)
	}
}

// A key pasted with a refusal is never echoed in any part of the analysis.
func TestMaskRefusalNeverEchoesPastedKey(t *testing.T) {
	s := &Service{}
	for _, text := range []string{
		"The table is for a different board, not compatible with your token " + maskToken + ".",
		"The command failed: permission denied using " + maskToken + " with curl.",
	} {
		a, err := s.Analyse(context.Background(), text)
		if err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprintf("%+v %+v", a, a.Premise); strings.Contains(got, maskToken) {
			t.Fatalf("analysis echoes the key: %s", got)
		}
	}
}
