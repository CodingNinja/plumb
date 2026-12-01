package claimrules

import (
	"testing"

	"plumb.app/backend/internal/engines/engine"
)

func TestRulesCatalogue(t *testing.T) {
	rs, err := engine.NewRuleSet(Rules())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := rs.Lookup(RuleCertaintyEscal); !ok {
		t.Fatal("escalation rule missing")
	}
}

func rate(doc, path, val string) Claim {
	return Claim{Doc: doc, Path: path, ContentOID: "c-" + doc, ClaimKey: "k", Text: "CAN id 0x1F201 is broadcast at " + val + ".",
		ValueSignature: val, Tokens: []Token{{"hex", "0x1F201"}, {"number_unit", val}}, Assertion: AssertAsserted, StartByte: 10}
}

func TestValueConflictBothWays(t *testing.T) {
	in := &Input{Claims: []Claim{rate("d1", "docs/can/rates.md", "10 Hz"), rate("d2", "docs/bench/g.md", "20 Hz"), rate("d3", "docs/x.md", "10 Hz")},
		LineStarts: map[string][]int{"d1": {0, 5, 9}}}
	cands, err := Findings(in)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	for _, c := range cands {
		if c.Rule == RuleValueConflict {
			got[c.Subject.Path]++
			if c.Severity != engine.Medium || c.Basis != engine.Observed {
				t.Errorf("%+v", c)
			}
		}
	}
	if got["docs/can/rates.md"] != 1 || got["docs/bench/g.md"] != 1 || got["docs/x.md"] != 1 {
		t.Errorf("got %v", got)
	}
	if cands[0].Subject.Line != 3 {
		t.Errorf("line %d", cands[0].Subject.Line)
	}
}

func TestValueNoConflictSameValueOrOtherSubject(t *testing.T) {
	other := rate("d2", "b.md", "20 Hz")
	other.Tokens[0].Value = "0x2"
	other.Text = "CAN id 0x2 is broadcast at 20 Hz."
	other.ClaimKey = "k2"
	if cands, _ := Findings(&Input{Claims: []Claim{rate("d1", "a.md", "10 Hz"), other, rate("d3", "c.md", "10 Hz")}}); len(cands) != 0 {
		t.Errorf("%d candidates", len(cands))
	}
}

func TestLostEvidenceSeverity(t *testing.T) {
	a, b := rate("d1", "a.md", "10 Hz"), rate("d2", "b.md", "10 Hz")
	a.State, a.Verified = StateContradicted, true
	b.State = StateDrifted
	cands, err := Findings(&Input{Claims: []Claim{a, b}})
	if err != nil {
		t.Fatal(err)
	}
	if len(cands) != 2 || cands[0].Severity != engine.High || cands[1].Severity != engine.Medium {
		t.Errorf("%+v", cands)
	}
}

func esc() (Claim, Claim) {
	o := Claim{Doc: "d1", Path: "inv.md", Text: "The uxdbwabr image is S12X, nearest relative of our binnacle.", Assertion: AssertHedged,
		Label: "INFERRED", Tokens: []Token{{"identifier", "uxdbwabr"}, {"identifier", "S12X"}}, CreatedMs: 1}
	l := Claim{Doc: "d2", Path: "sum.md", Text: "The uxdbwab image is S12X, nearest relative of our binnacle.", Assertion: AssertAsserted,
		Tokens: []Token{{"identifier", "uxdbwab"}, {"identifier", "S12X"}}, Authority: LabelCurrent, CreatedMs: 2}
	return o, l
}

func TestEscalation(t *testing.T) {
	o, l := esc()
	if !Escalation([]Pair{{o, l}})[0] {
		t.Fatal("pair should escalate")
	}
	v := l
	v.State = StateVerified
	w := l
	w.Authority = "proposal" // working notes may hold the later claim (decisions/fp-27c-keys.md); a proposal may not
	x := o
	x.CreatedMs = 9
	y := o
	y.Assertion = AssertAsserted
	for name, p := range map[string]Pair{"verified": {o, v}, "low authority": {o, w}, "origin newer": {x, l}, "origin asserted": {y, l}} {
		if Escalation([]Pair{p})[0] {
			t.Errorf("%s should not escalate", name)
		}
	}
}

func TestEscalationFinding(t *testing.T) {
	o, l := esc()
	cands, err := Findings(&Input{Claims: []Claim{o, l}})
	if err != nil {
		t.Fatal(err)
	}
	if len(cands) != 1 || cands[0].Rule != RuleCertaintyEscal || cands[0].Basis != engine.Inferred || cands[0].Subject.Path != "sum.md" ||
		len(cands[0].Evidence) != 2 {
		t.Errorf("%+v", cands)
	}
}
