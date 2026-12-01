package findings_test

import (
	"testing"

	cs "plumb.app/backend/internal/core/settings"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/store"
)

// Turning a check off in settings (checks.off) takes its findings out of the list and the counts, whatever their
// severity: the user decides.
func TestTurnedOffCheckRaisesNoFindings(t *testing.T) {
	h := newHarness(t)
	var hide, severe *store.FindingRecord
	recs := h.stored()
	for i := range recs {
		r := &recs[i]
		if !open(r.DefaultState) {
			continue
		}
		if r.Severity != engine.Critical && r.Severity != engine.High && hide == nil {
			hide = r
		}
		if (r.Severity == engine.Critical || r.Severity == engine.High) && severe == nil {
			severe = r
		}
	}
	if hide == nil {
		t.Skip("the fixture has no open finding below High")
	}
	before := h.list()
	turnOff := func(names ...string) {
		t.Helper()
		_, err := h.env.Daemon.UpdateSettings(t.Context(), cs.ScopeService, "",
			[]cs.Change{{Key: cs.ChecksOff, Value: names}}, "")
		if err != nil {
			t.Fatal(err)
		}
	}
	has := func(res *gen.FindingsListResult, rule, sev string) int {
		n := 0
		for i := range res.Findings {
			if res.Findings[i].RuleID == rule && string(res.Findings[i].Severity) == sev {
				n++
			}
		}
		return n
	}
	turnOff(hide.Rule.Name())
	after := h.list()
	if got := has(&after, hide.Rule.Name(), string(hide.Severity)); got != 0 {
		t.Errorf("%d findings of the turned-off check %s are still listed", got, hide.Rule.Name())
	}
	if after.Counts.Confirmed+after.Counts.Suspected >= before.Counts.Confirmed+before.Counts.Suspected {
		t.Errorf("open count %+v did not drop from %+v", after.Counts, before.Counts)
	}
	if after.Counts.Suppressed != before.Counts.Suppressed {
		t.Errorf("a turned-off check must not show up as suppressed: %+v", after.Counts)
	}
	if severe != nil {
		// A check that raises Critical or High findings can be turned off like any other.
		turnOff(hide.Rule.Name(), severe.Rule.Name())
		res := h.list()
		if got := has(&res, severe.Rule.Name(), string(severe.Severity)); got != 0 {
			t.Errorf("%d %s findings of the turned-off check %s are still listed", got, severe.Severity, severe.Rule.Name())
		}
	}
	turnOff()
	back := h.list()
	if len(back.Findings) != len(before.Findings) {
		t.Errorf("turning the check back on lists %d findings, want %d", len(back.Findings), len(before.Findings))
	}
}
