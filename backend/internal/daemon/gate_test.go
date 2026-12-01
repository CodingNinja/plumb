package daemon_test

import (
	"strings"
	"testing"

	"plumb.app/backend/internal/daemon"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/gate"
	"plumb.app/backend/internal/protocol/gen"
	recledger "plumb.app/backend/internal/store/records/ledger"
)

func TestGateOfSaysEachVerdictInPlainWords(t *testing.T) {
	five := []string{"src/a.go", "src/b.go", "src/c.go", "src/d.go", "src/e.go"}
	readme := gate.ImpactedDoc{ID: "d1", Path: "README.md", Intent: "readme", Lifecycle: "active", Tier: engine.Direct, Sources: five}
	for _, tc := range []struct {
		name   string
		in     gate.Input
		status string
		gate   gen.DocGateStatus
		says   []string
		docs   int
	}{
		{"warn", gate.Input{Source: five, Impacted: []gate.ImpactedDoc{readme}}, recledger.GateWarn, gen.DocGateStatusWarn,
			[]string{"This session changed 5 code files that 1 main document describes", "Update the document"}, 1},
		{"acknowledged", gate.Input{Source: five, Impacted: []gate.ImpactedDoc{readme}, Acknowledged: true, Reason: "rename only"},
			recledger.GateAcknowledged, gen.DocGateStatusPass, []string{"marked as fine", "rename only"}, 0},
		{"updated", gate.Input{Source: five, Docs: []string{"README.md"}, Impacted: []gate.ImpactedDoc{readme}}, recledger.GatePass,
			gen.DocGateStatusPass, []string{"and updated it"}, 0},
		{"no code", gate.Input{Docs: []string{"README.md"}}, recledger.GatePass, gen.DocGateStatusPass, []string{"changed no code"}, 0},
		{"small", gate.Input{Source: five[:2], Impacted: []gate.ImpactedDoc{readme}}, recledger.GatePass, gen.DocGateStatusPass,
			[]string{"from 5 changed code files"}, 0},
	} {
		res := gate.Evaluate(&tc.in)
		rec := daemon.RecordOf(&res)
		if rec.Status != tc.status {
			t.Errorf("%s: status %q, want %q", tc.name, rec.Status, tc.status)
		}
		g := daemon.GateOf(&rec, true)
		if g.Status != tc.gate || len(g.Docs) != tc.docs || g.Validate() != nil {
			t.Errorf("%s: gate %+v", tc.name, g)
		}
		for _, s := range tc.says {
			if !strings.Contains(g.Message, s) {
				t.Errorf("%s: message %q lacks %q", tc.name, g.Message, s)
			}
		}
	}
	res := gate.Evaluate(&gate.Input{Source: five, Impacted: []gate.ImpactedDoc{readme}})
	rec := daemon.RecordOf(&res)
	g := daemon.GateOf(&rec, false)
	if !strings.HasPrefix(g.Message, "These changes") || g.Docs[0].Reason != "describes src/a.go, src/b.go, src/c.go and 2 more files these changes changed" {
		t.Fatalf("non-session gate = %+v", g)
	}
}
