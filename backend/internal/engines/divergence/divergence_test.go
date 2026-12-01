package divergence

import (
	"testing"

	"plumb.app/backend/internal/engines/engine"
)

func side(oid string, cs ...Claim) Side { return Side{Path: "docs/a.md", ContentOID: oid, Claims: cs} }

func TestBothModified(t *testing.T) {
	cs, err := Findings(&Input{Snapshot: "feature/x", Docs: []Doc{
		{UID: "d1", BaseContentOID: "b", Default: side("h"), Snapshot: side("s")},
		{UID: "d2", BaseContentOID: "b", Default: side("b"), Snapshot: side("s")}, // only the branch changed
		{UID: "d3", Default: side("h"), Snapshot: side("s")},                      // base unknown
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(cs) != 1 || cs[0].SubjectKey != "d1" || cs[0].Basis != engine.Observed || cs[0].Severity != engine.Medium {
		t.Fatalf("got %+v", cs)
	}
	if len(cs[0].Evidence) == 0 {
		t.Error("no evidence")
	}
}

func TestClaimValueConflict(t *testing.T) {
	cs, err := Findings(&Input{Snapshot: "refs/heads/feature/can-decoder", Docs: []Doc{{
		UID: "d1", BaseContentOID: "b",
		Default:  side("b", Claim{Key: "k1", Signature: "100", Text: "timeout 100 ms", Line: 7}, Claim{Key: "k2", Signature: "x"}),
		Snapshot: side("s", Claim{Key: "k1", Signature: "50", Text: "timeout 50 ms", Line: 7}, Claim{Key: "k2", Signature: "x"}, Claim{Key: "k3", Signature: "n"}),
	}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(cs) != 1 || cs[0].Basis != engine.Inferred || cs[0].Subject.Line != 7 {
		t.Fatalf("got %+v", cs)
	}
}

func TestSameContentAndRuleValid(t *testing.T) {
	cs, _ := Findings(&Input{Docs: []Doc{{UID: "d", Default: side("a", Claim{Key: "k", Signature: "1"}), Snapshot: side("a", Claim{Key: "k", Signature: "2"})}}})
	if len(cs) != 0 {
		t.Errorf("same content must give nothing: %v", cs)
	}
	if len(Rules()) != 1 {
		t.Error("one rule")
	}
}
