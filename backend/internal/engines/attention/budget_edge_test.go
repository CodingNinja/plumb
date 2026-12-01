package attention

import (
	"fmt"
	"slices"
	"testing"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/ledgerview"
)

func partition(t *testing.T, in *Input) map[string]string {
	t.Helper()
	out := map[string]string{}
	for k, it := range build(t, in) {
		out[k] = listOf(t, it) + "|" + it.Payload
	}
	return out
}

// The partition depends only on the inputs, not on their order: a shuffled (reversed) finding list gives the same
// result byte for byte (cold rebuild equals incremental run).
func TestBudgetDeterministicUnderInputOrder(t *testing.T) {
	today := DayNumber(2026, 11, 20)
	fs := manyFindings(12, today)
	rev := slices.Clone(fs)
	slices.Reverse(rev)
	a := partition(t, &Input{AsOf: asOf, Ledger: ledger(t, &ledgerview.Rows{}), Today: today, Findings: fs})
	b := partition(t, &Input{AsOf: asOf, Ledger: ledger(t, &ledgerview.Rows{}), Today: today, Findings: rev})
	if len(a) != len(b) {
		t.Fatalf("sizes %d %d", len(a), len(b))
	}
	for k, v := range a {
		if b[k] != v {
			t.Fatalf("%s differs:\n%s\n%s", k, v, b[k])
		}
	}
}

// Each local day has its own budget of five.
func TestBudgetIsPerDay(t *testing.T) {
	today := DayNumber(2026, 11, 20)
	var fs []Finding
	for d := range 3 {
		for i := range 6 {
			f := finding(fmt.Sprintf("x%d-%d", d, i), engine.Medium)
			f.Day = today - d
			fs = append(fs, f)
		}
	}
	shown, later := counts(t, build(t, &Input{AsOf: asOf, Ledger: ledger(t, &ledgerview.Rows{}), Today: today, Findings: fs}))
	if shown != 15 || later != 3 {
		t.Fatalf("shown %d later %d, want 15 and 3", shown, later)
	}
}

// An unknown (0) or future day counts as today.
func TestBudgetUnknownAndFutureDayCountAsToday(t *testing.T) {
	today := DayNumber(2026, 11, 20)
	var fs []Finding
	for i := range 4 {
		f := finding(fmt.Sprintf("u%d", i), engine.Medium)
		fs = append(fs, f) // Day 0
		g := finding(fmt.Sprintf("f%d", i), engine.Medium)
		g.Day = today + 5
		fs = append(fs, g)
	}
	items := build(t, &Input{AsOf: asOf, Ledger: ledger(t, &ledgerview.Rows{}), Today: today, Findings: fs})
	shown, later := counts(t, items)
	if shown != 5 || later != 3 {
		t.Fatalf("shown %d later %d, want 5 and 3", shown, later)
	}
	for _, it := range items {
		if it.Day != today {
			t.Fatalf("%s day %d", it.Key, it.Day)
		}
	}
}

// The highest-priority items win the five places.
func TestBudgetKeepsHighestPriority(t *testing.T) {
	today := DayNumber(2026, 11, 20)
	var fs []Finding
	for i := range 8 {
		f := finding(fmt.Sprintf("p%d", i), engine.Medium)
		f.Day = today
		fs = append(fs, f)
	}
	items := build(t, &Input{AsOf: asOf, Ledger: ledger(t, &ledgerview.Rows{}), Today: today, Findings: fs})
	minShown, maxLater := 1e18, -1e18
	for _, it := range items {
		if listOf(t, it) == ListNeedsYou {
			minShown = min(minShown, it.Priority)
		} else {
			maxLater = max(maxLater, it.Priority)
		}
	}
	if minShown < maxLater {
		t.Fatalf("a later item (%v) outranks a shown one (%v)", maxLater, minShown)
	}
}

// Quiet start: a high that is not observed, conflicts and confirms are held; the held payload says so.
func TestQuietStartHoldsExtraSources(t *testing.T) {
	today := DayNumber(2026, 11, 3)
	ph := finding("ph", engine.Medium)
	ph.LedgerFingerprint = "ledger-ph"
	rows := &ledgerview.Rows{FindingStates: []ledgerview.FindingState{state("ledger-ph", "historical", ledgerview.Companion, 5)}}
	in := &Input{
		AsOf: asOf, Ledger: ledger(t, rows), Today: today, QuietDay: 1, Findings: []Finding{ph},
		Docs:      []Doc{{UID: "d1", Path: "docs/a.md", Authority: 50}},
		Contested: []Contested{{Key: "c1", Label: "L", Docs: []string{"d1"}, High: true}},
	}
	items, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) == 0 {
		t.Fatal("no items")
	}
	for _, it := range items {
		if it.Kind == KindSession {
			continue
		}
		if listOf(t, it) != ListLater {
			t.Fatalf("%s shown during quiet start", it.Key)
		}
	}
	if HeldCount(items) != len(items) {
		t.Fatalf("held %d of %d", HeldCount(items), len(items))
	}
}

// Confirm-from-iPhone is not raised once a human has a state for the finding.
func TestConfirmSuppressedByHumanState(t *testing.T) {
	today := DayNumber(2026, 11, 20)
	ph := finding("ph", engine.Medium)
	ph.LedgerFingerprint = "ledger-ph"
	rows := &ledgerview.Rows{FindingStates: []ledgerview.FindingState{
		state("ledger-ph", "historical", ledgerview.Companion, 5),
		state("ledger-ph", "confirmed", ledgerview.Human, 9),
	}}
	m := build(t, &Input{AsOf: asOf, Ledger: ledger(t, rows), Today: today, Findings: []Finding{ph},
		Docs: []Doc{{UID: "d1", Path: "docs/a.md", Authority: 50}}})
	if _, ok := m["confirm:ph"]; ok {
		t.Fatal("confirm item despite a human state")
	}
}

// A non-high contested cluster is a medium conflict, budgeted like other items.
func TestNonHighConflictIsMediumAndBudgeted(t *testing.T) {
	today := DayNumber(2026, 11, 20)
	m := build(t, &Input{AsOf: asOf, Ledger: ledger(t, &ledgerview.Rows{}), Today: today,
		Contested: []Contested{{Key: "c2", Label: "L", Docs: []string{"d1"}}}})
	c := m["conflict:c2"]
	if c.Severity != engine.Medium || c.Kind != KindConflict {
		t.Fatalf("%+v", c)
	}
}

func TestDecayFactorClampsAndDayKeyBeforeEpoch(t *testing.T) {
	if !near(DecayFactor(-3), 0.5) || !near(DecayFactor(9), 1.5) {
		t.Fatal("DecayFactor clamps to 0..1")
	}
	if got := DayKey(-1); got != "1969-12-31" {
		t.Fatalf("DayKey(-1) = %s", got)
	}
	if DayNumber(2026, 3, 1)-DayNumber(2026, 2, 28) != 1 || DayNumber(2024, 3, 1)-DayNumber(2024, 2, 28) != 2 {
		t.Fatal("leap handling")
	}
}
