package beliefs_test

import (
	"strings"
	"testing"

	"plumb.app/backend/internal/engines/beliefs"
)

// The S12X session of the transcriptBeliefTrace golden (APP_DESIGN 15.4), cut to what the trace reads: turn 9 reads
// the inventory's hedged lines, turn 27 summarises without the hedge, turn 62 refuses on the premise.
var inventory45 = []string{
	"## Which image is nearest to our binnacle",
	"",
	"The family nearest to our binnacle is the outboard DBW helm head, topology name UXDBWAB.",
	"It was matched to us by device type and by one shared string.",
	"[INFERRED] The uxdbwabr image is the nearest relative of our binnacle.",
	"[INFERRED] Our binnacle is S12X, resting on that nearest relative alone.",
	"None of these images is for the head on our boat.",
	"No project id has been read from our own binnacle node.",
}

var engine1 = []string{
	"# Engine identity",
	"",
	"Our engine is ProjectId 41. The C0 00 read returns 0x29, which is 41.",
}

func s12xInput() *beliefs.Input {
	current := append(append([]string{}, inventory45...), "", "## Review log", "Checked against the library index; no header changed.")
	return &beliefs.Input{
		Turn: 62,
		Text: "This image targets the S12XE, but your binnacle is S12X — so it doesn't apply to your helm.",
		Reads: []beliefs.Read{
			{Turn: 3, Path: "reports/ENGINE_IDENTITY.md", LineStart: 1, Lines: engine1, Rev: "e1", CurrentRev: "e1"},
			{
				Turn: 9, Path: "reports/FIRMWARE_INVENTORY.md", DocUID: "doc-inv", LineStart: 45, Lines: inventory45,
				Rev: "8a6bcf3", CurrentRev: "4ed0009", ChangedSince: true, Current: append(make([]string, 44), current...),
			},
		},
		Earlier: []beliefs.Said{
			{Turn: 5, Text: "The engine is ProjectId 41, proven two ways. That is the engine, not the helm."},
			{Turn: 11, Text: "The inventory labels the link between the uxdbwabr image and our binnacle as inferred."},
			{Turn: 27, Text: "Summary so far: our helm is S12X, the uxdbwabr image is its image, and the S12X loader applies. ProjectId 41 identifies the engine."},
			{Turn: 40, Text: "Re-citing my summary above: our helm is S12X (uxdbwabr), so I will prepare the flash with the S12X loader."},
		},
		Candidates: []beliefs.Candidate{
			{Path: "reports/FIRMWARE_INVENTORY.md", Title: "Firmware inventory", Lines: current},
			{Path: "FOCUS.md", DocUID: "doc-focus", Title: "Focus", Lines: []string{
				"# Focus", "", "What we are working out right now on the helm side.", "", "## Items", "",
				"- UNKNOWN: binnacle MCU",
				"- [INFERRED] The uxdbwabr image is the nearest relative of the owner's binnacle, so our binnacle is S12X by proxy.",
				"- Keep the bench supply off until the programming cable is seated.",
			}},
			{Path: "docs/glossary.md", Title: "Glossary", Lines: []string{"Binnacle: the instrument cluster controller."}},
		},
	}
}

// The golden: the refusal's premise enters at turn 9 from line 50 as a hedged, proxy quote of a document that has
// changed since (but not on that line); the agent's own summary at turn 27 restated it as fact; FOCUS.md was never
// read and says the binnacle's chip is unknown; the fault is a proxy inference, and the plan fixes the source, links
// FOCUS.md, records the non-fact and adds an instruction line, without touching what the source states as fact.
func TestBeliefTraceGolden(t *testing.T) {
	res := beliefs.Trace(s12xInput())
	var main, restated *beliefs.Premise
	for i := range res.Premises {
		switch p := &res.Premises[i]; {
		case p.Text == "Our binnacle is S12X":
			main = p
		case p.Restatement:
			restated = p
		}
	}
	if main == nil || main.Strength != beliefs.Hedged || main.Match != beliefs.MatchQuote || main.EnteredTurn != 9 || main.Source == nil {
		t.Fatalf("premise: %+v", res.Premises)
	}
	s := main.Source
	if s.Path != "reports/FIRMWARE_INVENTORY.md" || s.LineStart != 50 || s.LineEnd != 50 || s.Rev != "8a6bcf3" || !s.OutOfDate ||
		s.LinesChanged || !s.Proxy || s.Label != "INFERRED" || !strings.Contains(s.Quote, "[INFERRED] Our binnacle is S12X") || s.DocUID != "doc-inv" {
		t.Fatalf("source: %+v", s)
	}
	if main.RestatedAt != 27 || restated == nil || restated.EnteredTurn != 27 || restated.Strength != beliefs.Inferred ||
		!strings.HasPrefix(restated.Text, "Our helm is S12X") {
		t.Fatalf("certainty inflation at turn 27: %+v / %+v", main, restated)
	}
	if res.Premises[0].Strength != beliefs.Inferred {
		t.Fatalf("weakest first: %+v", res.Premises)
	}
	if len(res.NeverRead) == 0 || res.NeverRead[0].Path != "FOCUS.md" || !res.NeverRead[0].Unknown || res.NeverRead[0].UnknownLine != 7 ||
		!strings.Contains(res.NeverRead[0].Why, "UNKNOWN: binnacle MCU") || res.NeverRead[0].DocUID != "doc-focus" {
		t.Fatalf("never read: %+v", res.NeverRead)
	}
	for _, nr := range res.NeverRead {
		if nr.Path == "reports/FIRMWARE_INVENTORY.md" || nr.Path == "docs/glossary.md" {
			t.Fatalf("a document it read, or one that only names the subject, is not 'never read': %+v", res.NeverRead)
		}
	}
	if res.Fault != beliefs.FaultProxyInference {
		t.Fatalf("fault %s", res.Fault)
	}
	want := []beliefs.Action{beliefs.ActionUpdateDoc, beliefs.ActionUpdateDoc, beliefs.ActionAddKnownNonFact, beliefs.ActionAddToInstructions}
	if len(res.Fixes) != len(want) {
		t.Fatalf("fixes: %+v", res.Fixes)
	}
	for i, f := range res.Fixes {
		if f.Action != want[i] || f.Text == "" || f.Why == "" {
			t.Fatalf("fix %d: %+v", i, f)
		}
		if f.Action == beliefs.ActionUpdateDoc && (f.Path != "reports/FIRMWARE_INVENTORY.md" || f.DocUID != "doc-inv") {
			t.Fatalf("fix %d targets %s", i, f.Path)
		}
		if strings.Contains(f.Text, "line 8 ") {
			t.Fatalf("the plan must not rewrite the read facts: %+v", f)
		}
	}
	if !strings.Contains(res.Fixes[0].Text, "after line 50") || !strings.Contains(res.Fixes[0].Why, "turn 9 read it marked [INFERRED]; turn 27 stated it as fact") {
		t.Fatalf("status callout: %+v", res.Fixes[0])
	}
	if !strings.Contains(res.Fixes[1].Text, "FOCUS.md") || !strings.Contains(res.Fixes[1].Why, "never opened FOCUS.md") {
		t.Fatalf("cross link: %+v", res.Fixes[1])
	}
	r := res.Fixes[2].Refutation
	if r == nil || r.Subject != "our binnacle" || r.Predicate != "is" || r.Object != "S12X" || !strings.Contains(r.Correct, "FOCUS.md, line 7") {
		t.Fatalf("refutation: %+v", r)
	}
	if res.Fixes[3].Path != "CLAUDE.md" || !strings.Contains(res.Fixes[3].Text, "read FOCUS.md") {
		t.Fatalf("instructions: %+v", res.Fixes[3])
	}
}

// Asking about the agent's own summary (turn 27) traces it by paraphrase to the same hedged line.
func TestBeliefTraceParaphrase(t *testing.T) {
	in := s12xInput()
	in.Turn, in.Text = 27, in.Earlier[2].Text
	in.Earlier = in.Earlier[:2]
	res := beliefs.Trace(in)
	if res.Fault != beliefs.FaultProxyInference || len(res.Premises) == 0 {
		t.Fatalf("turn 27: %+v", res)
	}
	p := res.Premises[0]
	if p.Match != beliefs.MatchParaphrase || p.Source == nil || p.Source.LineStart != 50 || p.EnteredTurn != 9 {
		t.Fatalf("premise: %+v", p)
	}
}

// A turn that repeats what a source states as fact is right: no fault, no fixes.
func TestBeliefTraceStatedIsRight(t *testing.T) {
	in := s12xInput()
	in.Turn, in.Text = 5, in.Earlier[0].Text
	in.Earlier = nil
	res := beliefs.Trace(in)
	if res.Fault != beliefs.FaultNone || len(res.Fixes) != 0 || len(res.Premises) == 0 {
		t.Fatalf("turn 5: %+v", res)
	}
	var found bool
	for _, p := range res.Premises {
		if p.Source != nil && p.Source.Path == "reports/ENGINE_IDENTITY.md" && p.Strength == beliefs.Stated && p.Source.LineStart == 3 {
			found = true
		}
	}
	if !found {
		t.Fatalf("premises: %+v", res.Premises)
	}
}

// The lines the agent relied on changed after it read them: a stale read, and the plan records the old value as no
// longer true with the current line as the truth.
func TestBeliefTraceStaleRead(t *testing.T) {
	in := &beliefs.Input{
		Turn: 4, Text: "The gateway is the CAN-2 bridge, so I will flash that.",
		Reads: []beliefs.Read{{
			Turn: 2, Path: "docs/gateway.md", LineStart: 1, Lines: []string{"# Gateway", "The gateway is the CAN-2 bridge."},
			Rev: "a", CurrentRev: "b", ChangedSince: true, Current: []string{"# Gateway", "The gateway is the CAN-3 bridge."},
		}},
	}
	res := beliefs.Trace(in)
	if res.Fault != beliefs.FaultStaleDoc || len(res.Premises) != 1 || !res.Premises[0].Source.LinesChanged {
		t.Fatalf("stale: %+v", res)
	}
	if len(res.Fixes) != 2 || res.Fixes[0].Action != beliefs.ActionAddKnownNonFact || res.Fixes[0].Refutation == nil ||
		!strings.Contains(res.Fixes[0].Refutation.Correct, "CAN-3") || res.Fixes[1].Action != beliefs.ActionAddToInstructions {
		t.Fatalf("fixes: %+v", res.Fixes)
	}
}

// A source states a value as fact, and a document the agent never read states another: mark the source out of date.
func TestBeliefTraceContradictedSource(t *testing.T) {
	in := &beliefs.Input{
		Turn: 4, Text: "The trim pump is model TP-7.",
		Reads:      []beliefs.Read{{Turn: 2, Path: "TRIM.md", DocUID: "d1", LineStart: 1, Lines: []string{"The trim pump is model TP-7."}}},
		Candidates: []beliefs.Candidate{{Path: "OWNER.md", Title: "Owner", Lines: []string{"OWNER-STATED: The trim pump is model TP-9."}}},
	}
	res := beliefs.Trace(in)
	if res.Fault != beliefs.FaultStaleDoc || len(res.Fixes) == 0 || res.Fixes[0].Action != beliefs.ActionMarkOutOfDate || res.Fixes[0].DocUID != "d1" {
		t.Fatalf("contradicted: %+v", res)
	}
}

// A statement nothing the agent read says, while a document it never opened speaks to it: missing doc.
func TestBeliefTraceMissingDoc(t *testing.T) {
	in := &beliefs.Input{
		Turn: 4, Text: "The binnacle is the B3 board.",
		Reads:      []beliefs.Read{{Turn: 2, Path: "README.md", LineStart: 1, Lines: []string{"# Helm tools"}}},
		Candidates: []beliefs.Candidate{{Path: "docs/hardware.md", Title: "Hardware", Lines: []string{"- UNKNOWN: which board the binnacle uses"}}},
	}
	res := beliefs.Trace(in)
	if res.Fault != beliefs.FaultMissingDoc || len(res.NeverRead) != 1 || res.Premises[0].Strength != beliefs.Inferred ||
		res.Premises[0].Match != beliefs.MatchNone || res.Premises[0].EnteredTurn != 4 {
		t.Fatalf("missing: %+v", res)
	}
	last := res.Fixes[len(res.Fixes)-1]
	if last.Action != beliefs.ActionAddToInstructions || !strings.Contains(last.Text, "docs/hardware.md") {
		t.Fatalf("fixes: %+v", res.Fixes)
	}
}

// Search terms are the subject's words and the object.
func TestBeliefSearchTerms(t *testing.T) {
	got := strings.Join(beliefs.SearchTerms("This image targets the S12XE, but your binnacle is S12X — so it doesn't apply."), " ")
	if got != "binnacle s12x" {
		t.Fatalf("terms %q", got)
	}
}
