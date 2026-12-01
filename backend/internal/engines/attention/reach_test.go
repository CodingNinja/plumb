package attention

import (
	"encoding/json/v2"
	"testing"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/ledgerview"
)

// Reach says how much depends on a document (pp-11): 1 for a document nothing needs, more as other documents,
// a root document or agents lean on it, never above 100.
func TestReachTable(t *testing.T) {
	cases := []struct {
		name string
		doc  *Doc
		want int
	}{
		{"unknown document has no reach", nil, 0},
		{"known document nothing depends on", &Doc{}, 1},
		{"negative inbound counts as none", &Doc{Inbound: -5}, 1},
		{"one document links here", &Doc{Inbound: 1}, 9},
		{"three link here", &Doc{Inbound: 3}, 17},
		{"seven link here", &Doc{Inbound: 7}, 25},
		{"thirty-one link here", &Doc{Inbound: 31}, 41},
		{"inbound term is capped at 40", &Doc{Inbound: 1_000_000}, 41},
		{"a root document links here", &Doc{RootLinked: true}, 26},
		{"agent instruction file", &Doc{Intent: IntentAgentInstructions}, 35},
		{"other intents add nothing", &Doc{Intent: "specification"}, 1},
		{"all terms add up", &Doc{Inbound: 7, RootLinked: true, Intent: IntentAgentInstructions}, 84},
		{"one other system depends on its system", &Doc{SystemDependents: 1}, 7},
		{"three systems depend on its system", &Doc{SystemDependents: 3}, 13},
		{"system term is capped at 15", &Doc{SystemDependents: 1_000}, 16},
		{"negative dependents count as none", &Doc{SystemDependents: -2}, 1},
		{"named in the briefing", &Doc{InBriefing: true}, 13},
		{"agent instruction file in the briefing counts once", &Doc{Intent: IntentAgentInstructions, InBriefing: true}, 35},
		{"briefing and central system", &Doc{InBriefing: true, SystemDependents: 3}, 25},
		{"a leaf in the briefing stays below a doc nine others link to", &Doc{InBriefing: true}, 13},
		{"clamped at 100", &Doc{Inbound: 1_000_000, RootLinked: true, Intent: IntentAgentInstructions}, 100},
	}
	for _, c := range cases {
		if got := Reach(c.doc); got != c.want {
			t.Errorf("%s: Reach = %d, want %d", c.name, got, c.want)
		}
	}
}

func TestReachNeverLeavesRange(t *testing.T) {
	prev := 0
	for in := 0; in <= 5000; in += 7 {
		for _, root := range []bool{false, true} {
			r := Reach(&Doc{Inbound: in, RootLinked: root})
			if r < 1 || r > ReachMax {
				t.Fatalf("Reach(%d,%v) = %d outside 1..%d", in, root, r, ReachMax)
			}
			if !root {
				if r < prev {
					t.Fatalf("Reach fell from %d to %d as inbound grew to %d", prev, r, in)
				}
				prev = r
			}
		}
	}
}

// The reach is carried in the item payload, for a document item and for a finding on a document.
func TestPayloadCarriesReach(t *testing.T) {
	f := finding(fpOpen, engine.High)
	docs := []Doc{
		{UID: "d1", Path: "docs/a.md", ContentOID: "c1", Intent: "specification", Authority: 80, Inbound: 7, RootLinked: true},
		{UID: "d2", Path: "docs/b.md", ContentOID: "c2", Intent: "guide_setup", Authority: 50},
	}
	got := build(t, &Input{AsOf: asOf, Ledger: ledger(t, &ledgerview.Rows{}), Findings: []Finding{f}, Docs: docs})

	var fp findingPayload
	if err := json.Unmarshal([]byte(got["finding:"+fpOpen].Payload), &fp); err != nil {
		t.Fatal(err)
	}
	if fp.Reach != 50 {
		t.Errorf("finding payload reach = %d, want 50", fp.Reach)
	}
	var dp docPayload
	if err := json.Unmarshal([]byte(got["newdoc:d1@c1"].Payload), &dp); err != nil {
		t.Fatal(err)
	}
	if dp.Reach != 50 {
		t.Errorf("new document payload reach = %d, want 50", dp.Reach)
	}
	if err := json.Unmarshal([]byte(got["newdoc:d2@c2"].Payload), &dp); err != nil {
		t.Fatal(err)
	}
	if dp.Reach != 1 {
		t.Errorf("unlinked document payload reach = %d, want 1", dp.Reach)
	}
}

// A finding with no known document has no reach: the field is left out rather than claiming 1.
func TestFindingWithoutDocumentHasNoReach(t *testing.T) {
	f := finding(fpOpen, engine.High)
	f.DocID = "ghost"
	got := build(t, &Input{AsOf: asOf, Ledger: ledger(t, &ledgerview.Rows{}), Findings: []Finding{f}})
	it := got["finding:"+fpOpen]
	var m map[string]any
	if err := json.Unmarshal([]byte(it.Payload), &m); err != nil {
		t.Fatal(err)
	}
	if _, has := m["reach"]; has {
		t.Errorf("payload has reach for an unknown document: %s", it.Payload)
	}
}
