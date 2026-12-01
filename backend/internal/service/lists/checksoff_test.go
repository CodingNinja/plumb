package lists_test

import (
	"testing"

	cs "plumb.app/backend/internal/core/settings"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/lists"
	"plumb.app/backend/internal/store"
)

func finding(rule string, s engine.Severity) *store.FindingRecord {
	return &store.FindingRecord{Rule: engine.MustRuleID(rule), Severity: s}
}

// The open count leaves out findings of a turned-off check, whatever their severity: the user decides.
func TestOpenCountHonoursChecksOff(t *testing.T) {
	recs := []*store.FindingRecord{
		finding("integrity.broken_link@1", engine.Medium),
		finding("integrity.broken_link@1", engine.High),
		finding("staleness.old@1", engine.Medium),
		finding("staleness.old@1", engine.Critical),
	}
	for _, c := range []struct {
		off  []string
		want int
	}{
		{nil, 4},
		{[]string{"integrity.broken_link"}, 2},
		{[]string{"integrity.broken_link", "staleness.old"}, 0},
		{[]string{"unrelated.rule"}, 4},
	} {
		if got := lists.OpenCountOf(recs, c.off); got != c.want {
			t.Errorf("off %v: counted %d, want %d", c.off, got, c.want)
		}
	}
}

// Systems count every severity the Findings list counts: a Low or Info finding is open like a Critical one. The open
// definition is the list's: confirmed or suspected, and a suppression match closes a finding nobody judged.
func TestSystemsOpenIsTheFindingsListsOpen(t *testing.T) {
	for _, s := range []engine.Severity{engine.Info, engine.Low, engine.Medium, engine.High, engine.Critical} {
		for _, c := range []struct {
			state      string
			suppressed bool
			want       bool
		}{{"confirmed", false, true}, {"suspected", false, true}, {"dismissed", false, false}, {"confirmed", true, false}} {
			rec := &store.FindingRecord{Rule: engine.MustRuleID("integrity.broken_link@1"), Severity: s, DefaultState: c.state}
			if got := lists.IsOpen(rec, c.suppressed); got != c.want {
				t.Errorf("%s finding, state %s, suppressed %v: open = %v, want %v", s, c.state, c.suppressed, got, c.want)
			}
		}
	}
}

// The facts of a system are cached with the snapshot table, so the switch must never be stored in them: the same
// cached facts give a different row when checks.off changes, with no reload. (The fixture's systems have no open
// findings, so the end-to-end test below skips there.)
func TestCachedFactsFollowChecksOff(t *testing.T) {
	hits := []*store.FindingRecord{
		finding("integrity.broken_link@1", engine.Medium),
		finding("integrity.broken_link@1", engine.Medium),
		finding("integrity.broken_link@1", engine.High),
		finding("staleness.old@1", engine.Medium),
	}
	for _, c := range []struct {
		off  []string
		want int64
	}{{nil, 4}, {[]string{"integrity.broken_link"}, 1}, {nil, 4}, {[]string{"staleness.old"}, 3}} {
		if got := lists.RowOfFacts(hits, c.off).OpenFindings; got != c.want {
			t.Errorf("off %v: row says %d open, want %d", c.off, got, c.want)
		}
	}
}

// Turning checks off in Settings changes the Systems counts at once: the snapshot table is cached, so the switch is
// applied on every request, not stored in the table. Turning them back on restores the counts with no re-index.
func TestSystemsOpenFindingsHonourChecksOff(t *testing.T) {
	env, cat := newCatalogue(t)
	read := func() (sum int64, rows map[string]int64) {
		t.Helper()
		var sys gen.SystemsListResult
		if err := call(t, env, cat, gen.MethodSystemsList, map[string]any{"limit": 200}, &sys); err != nil {
			t.Fatal(err)
		}
		rows = map[string]int64{}
		for _, s := range sys.Systems {
			sum += s.OpenFindings
			rows[s.Key] = s.OpenFindings
		}
		return sum, rows
	}
	turnOff := func(names []string) {
		t.Helper()
		if _, err := env.Daemon.UpdateSettings(t.Context(), cs.ScopeService, "", []cs.Change{{Key: cs.ChecksOff, Value: names}}, ""); err != nil {
			t.Fatal(err)
		}
	}
	before, rowsBefore := read()
	if before == 0 {
		t.Skip("the fixture's systems have no open findings")
	}
	var all []string
	seen := map[string]bool{}
	for _, r := range derive.FindingRules() {
		if n := r.ID.Name(); !seen[n] {
			seen[n] = true
			all = append(all, n)
		}
	}
	turnOff(all)
	off, rowsOff := read()
	if off > before {
		t.Fatalf("turning every check off raised the count from %d to %d", before, off)
	}
	t.Logf("open findings across systems: %d, with every check off: %d", before, off)
	// A system page shows the same number as its row.
	for key := range rowsBefore {
		var page gen.SystemsGetResult
		if err := call(t, env, cat, gen.MethodSystemsGet, map[string]any{"key": key}, &page); err != nil {
			t.Fatal(err)
		}
		if page.System.OpenFindings != rowsOff[key] {
			t.Errorf("system %s: page says %d open, list says %d", key, page.System.OpenFindings, rowsOff[key])
		}
	}
	turnOff(nil)
	if back, _ := read(); back != before {
		t.Errorf("with every check back on the count is %d, want %d", back, before)
	}
}
