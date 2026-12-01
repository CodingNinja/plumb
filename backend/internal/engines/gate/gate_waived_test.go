package gate

import (
	"testing"

	"plumb.app/backend/internal/engines/engine"
)

func TestGateWaivedOnlyWhenAnAcknowledgementHidesAWarning(t *testing.T) {
	src := []string{"a.go", "b.go", "c.go", "d.go", "e.go"}
	doc := ImpactedDoc{ID: "d", Path: "README.md", Intent: "readme", Tier: engine.Direct, Sources: src}
	for _, tc := range []struct {
		name string
		in   Input
		want bool
	}{
		{"warn", Input{Source: src, Impacted: []ImpactedDoc{doc}}, false},
		{"acknowledged", Input{Source: src, Impacted: []ImpactedDoc{doc}, Acknowledged: true, Reason: "r"}, true},
		{"doc updated", Input{Source: src, Docs: []string{"README.md"}, Impacted: []ImpactedDoc{doc}, Acknowledged: true}, false},
		{"too small", Input{Source: src[:2], Impacted: []ImpactedDoc{doc}, Acknowledged: true}, false},
	} {
		r := Evaluate(&tc.in)
		if r.Waived() != tc.want || (tc.want && r.Outcome != Pass) {
			t.Errorf("%s: waived %v outcome %s", tc.name, r.Waived(), r.Outcome)
		}
	}
}
