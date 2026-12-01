package findings

import (
	"testing"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/store"
)

// The sidebar's Findings count is the open total, split into the ones that need a look (confirmed) and the ones only
// possible (suspected): the two numbers the Findings and Agents pages show as "N need a look · M possible".
func TestTallySplitsOpenFindingsIntoNeedALookAndPossible(t *testing.T) {
	agent := &store.FindingRecord{Category: engine.CategoryAgent}
	other := &store.FindingRecord{Category: engine.CategoryStaleness}
	cases := []struct {
		name  string
		rec   *store.FindingRecord
		state gen.FindingState
		want  tally
	}{
		{"confirmed needs a look", other, gen.FindingStateConfirmed, tally{open: 1}},
		{"suspected is only possible", other, gen.FindingStateSuspected, tally{open: 1, possible: 1}},
		{"resolved is left out", other, gen.FindingStateResolved, tally{}},
		{"dismissed is left out", other, gen.FindingStateDismissed, tally{}},
		{"a check turned off is suppressed, left out", other, gen.FindingStateSuppressed, tally{}},
		{"confirmed agent problem", agent, gen.FindingStateConfirmed, tally{open: 1, agent: 1}},
		{"suspected agent problem is only possible", agent, gen.FindingStateSuspected, tally{open: 1, possible: 1}},
	}
	for _, c := range cases {
		var got tally
		got.add(c.rec, c.state)
		if got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}
