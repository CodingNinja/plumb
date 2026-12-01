package attention

import (
	"fmt"
	"strings"
	"testing"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/ledgerview"
)

func listOf(t *testing.T, it Item) string {
	t.Helper()
	switch {
	case strings.Contains(it.Payload, `"list":"needs_you"`):
		return ListNeedsYou
	case strings.Contains(it.Payload, `"list":"later"`):
		return ListLater
	}
	t.Fatalf("no list in %s", it.Payload)
	return ""
}

func counts(t *testing.T, items map[string]Item) (shown, later int) {
	t.Helper()
	for _, it := range items {
		if listOf(t, it) == ListNeedsYou {
			shown++
		} else {
			later++
		}
	}
	return shown, later
}

// manyFindings returns n medium findings of one day plus one critical and one high.
func manyFindings(n, dayNo int) []Finding {
	var fs []Finding
	for i := range n {
		f := finding(fmt.Sprintf("m%d-%d", dayNo, i), engine.Medium)
		f.Day = dayNo
		fs = append(fs, f)
	}
	c := finding(fmt.Sprintf("crit%d", dayNo), engine.Critical)
	c.Day, c.Observed = dayNo, true
	h := finding(fmt.Sprintf("high%d", dayNo), engine.High)
	h.Day = dayNo
	return append(fs, c, h)
}

func TestBudgetFiveNonCriticalPerDay(t *testing.T) {
	today := DayNumber(2026, 11, 20)
	in := &Input{AsOf: asOf, Ledger: ledger(t, &ledgerview.Rows{}), Today: today, Findings: manyFindings(9, today)}
	items := build(t, in)
	shown, later := counts(t, items)
	if shown != 5+2 || later != 4 {
		t.Fatalf("shown %d later %d, want 7 and 4", shown, later)
	}
	if listOf(t, items["finding:crit"+fmt.Sprint(today)]) != ListNeedsYou || listOf(t, items["finding:high"+fmt.Sprint(today)]) != ListNeedsYou {
		t.Fatal("critical and high are always shown")
	}
	if !strings.Contains(items["finding:crit"+fmt.Sprint(today)].Payload, `"day":"2026-11-20"`) {
		t.Fatalf("payload %s", items["finding:crit"+fmt.Sprint(today)].Payload)
	}
}

// A seven-day simulation: each day brings 8 new medium findings; the as_of advances one day at a time, and every
// day's partition is the same as a cold rebuild would give (no run history is read).
func TestBudgetSevenDaySimulation(t *testing.T) {
	start := DayNumber(2026, 11, 1)
	var all []Finding
	for d := range 7 {
		all = append(all, manyFindings(8, start+d)...)
	}
	for d := range 7 {
		today := start + d
		var seen []Finding
		for _, f := range all {
			if f.Day <= today {
				seen = append(seen, f)
			}
		}
		items := build(t, &Input{AsOf: asOf, Ledger: ledger(t, &ledgerview.Rows{}), Today: today, Findings: seen})
		shown, _ := counts(t, items)
		if want := (d + 1) * (5 + 2); shown != want {
			t.Fatalf("day %d: shown %d, want %d", d+1, shown, want)
		}
	}
	// An item older than the window is Later even when its own day had room.
	old := finding("old", engine.Medium)
	old.Day = start
	items := build(t, &Input{AsOf: asOf, Ledger: ledger(t, &ledgerview.Rows{}), Today: start + BudgetWindowDays, Findings: []Finding{old}})
	if listOf(t, items["finding:old"]) != ListLater {
		t.Fatal("outside the window is later")
	}
}

func TestQuietStartHoldsAllButObservedHighCritical(t *testing.T) {
	today := DayNumber(2026, 11, 3)
	fs := manyFindings(3, today) // crit is observed, high is not
	in := &Input{AsOf: asOf, Ledger: ledger(t, &ledgerview.Rows{}), Today: today, QuietDay: 2, Findings: fs}
	items, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]Item{}
	for _, it := range items {
		m[it.Key] = it
	}
	shown, later := counts(t, m)
	if shown != 1 || later != 4 {
		t.Fatalf("shown %d later %d, want 1 and 4", shown, later)
	}
	if HeldCount(items) != 4 {
		t.Fatalf("held %d", HeldCount(items))
	}
	if listOf(t, m["finding:crit"+fmt.Sprint(today)]) != ListNeedsYou {
		t.Fatal("observed critical passes")
	}
	// After the quiet start the same input shows the budgeted items.
	in.QuietDay = 0
	items, _ = Build(in)
	if HeldCount(items) != 0 {
		t.Fatal("nothing is held after the quiet start")
	}
}

func TestExtraSources(t *testing.T) {
	today := DayNumber(2026, 11, 20)
	td := finding("td", engine.Medium)
	td.Rule = "decision.tripwire_hit@1"
	rf := finding("rf", engine.Medium)
	rf.Rule = "provenance.refuted_restated@1"
	ph := finding("ph", engine.Medium)
	ph.LedgerFingerprint = "ledger-ph"
	rows := &ledgerview.Rows{FindingStates: []ledgerview.FindingState{state("ledger-ph", "historical", ledgerview.Companion, 5)}}
	in := &Input{
		AsOf: asOf, Ledger: ledger(t, rows), Today: today, Findings: []Finding{td, rf, ph},
		Docs:      []Doc{{UID: "d1", Path: "docs/a.md", Authority: 50}},
		Contested: []Contested{{Key: "c1", Label: "Engine docs", Docs: []string{"d1"}, High: true}},
	}
	m := build(t, in)
	if m["finding:td"].Kind != KindDejaVu || m["finding:rf"].Kind != KindRefutation {
		t.Fatalf("kinds %s %s", m["finding:td"].Kind, m["finding:rf"].Kind)
	}
	if m["conflict:c1"].Kind != KindConflict || listOf(t, m["conflict:c1"]) != ListNeedsYou {
		t.Fatal("contested high cluster is an always-shown conflict")
	}
	c, ok := m["confirm:ph"]
	if !ok || c.Kind != KindConfirm || !strings.Contains(c.Payload, "Mark docs/a.md Historical?") {
		t.Fatalf("confirm item %+v", c)
	}
	if _, ok := m["finding:ph"]; ok {
		t.Fatal("a phone-closed finding is not open")
	}
}

func TestDayKeyRoundTripAndDecayFactor(t *testing.T) {
	for _, d := range [][3]int{{1970, 1, 1}, {2024, 2, 29}, {2026, 12, 31}, {1999, 3, 1}} {
		if got, want := DayKey(DayNumber(d[0], d[1], d[2])), fmt.Sprintf("%04d-%02d-%02d", d[0], d[1], d[2]); got != want {
			t.Fatalf("DayKey = %s, want %s", got, want)
		}
	}
	if !near(DecayFactor(0.5), 1) || !near(DecayFactor(0), 0.5) || !near(DecayFactor(3), 1.5) {
		t.Fatal("DecayFactor")
	}
}
