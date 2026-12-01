package authority_test

import (
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/engines/authority"
)

// base is a document that passes the gate and triggers no term: A = 50.
func base() authority.Input {
	return authority.Input{Path: "docs/a.md", Intent: "architecture", Stance: "current", LifecycleBase: "active"}
}

func termOf(r authority.Result, name string) (authority.Term, bool) {
	for _, t := range r.Terms {
		if t.Name == name {
			return t, true
		}
	}
	return authority.Term{}, false
}

func TestBaseIs50(t *testing.T) {
	r := authority.Score(&[]authority.Input{base()}[0])
	if r.A != 50 || len(r.Terms) != 1 || r.Terms[0].Name != authority.TermBase {
		t.Fatalf("result = %+v", r)
	}
}

func TestEachTerm(t *testing.T) {
	fresh := func(n int) *int { return &n }
	cases := []struct {
		name string
		mod  func(*authority.Input)
		term string
		want int
		pts  float64
	}{
		{"status positive", func(i *authority.Input) { i.Status = "Accepted" }, authority.TermStatus, 80, 30},
		{"status negative", func(i *authority.Input) { i.Status = "wip" }, authority.TermStatus, 20, -30},
		{"status unknown word", func(i *authority.Input) { i.Status = "reviewing" }, "", 50, 0},
		{"root linked", func(i *authority.Input) { i.RootLinked = true }, authority.TermRootLinked, 65, 15},
		{"inbound 1", func(i *authority.Input) { i.Inbound = 1 }, authority.TermInbound, 55, 5},
		{"inbound 3", func(i *authority.Input) { i.Inbound = 3 }, authority.TermInbound, 60, 10},
		{"inbound capped", func(i *authority.Input) { i.Inbound = 1000 }, authority.TermInbound, 65, 15},
		{"validity verified", func(i *authority.Input) { i.Validity = "verified_current" }, authority.TermValidity, 60, 10},
		{"validity drifted", func(i *authority.Input) { i.Validity = "drifted" }, authority.TermValidity, 40, -10},
		{"validity broken", func(i *authority.Input) { i.Validity = "evidence_broken" }, authority.TermValidity, 35, -15},
		{"validity unknown", func(i *authority.Input) { i.Validity = "unknown" }, "", 50, 0},
		{"path archive", func(i *authority.Input) { i.Path = "docs/Legacy/a.md" }, authority.TermPath, 30, -20},
		{"path scratch", func(i *authority.Input) { i.Path = "notes/a.md" }, authority.TermPath, 35, -15},
		{"path file name only", func(i *authority.Input) { i.Path = "docs/old.md" }, "", 50, 0},
		{"family loser", func(i *authority.Input) { i.FamilyLoser = true }, authority.TermFamilyLoser, 40, -10},
		{"human change", func(i *authority.Input) { i.HumanLastChange = true }, authority.TermHumanChange, 55, 5},
		{"freshness high", func(i *authority.Input) { i.Freshness = fresh(100) }, authority.TermFreshness, 55, 5},
		{"freshness low", func(i *authority.Input) { i.Freshness = fresh(0) }, authority.TermFreshness, 45, -5},
		{"freshness mid", func(i *authority.Input) { i.Freshness = fresh(36) }, authority.TermFreshness, 49, -1.4},
		{"freshness not applicable", func(i *authority.Input) { i.Freshness = nil }, "", 50, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := base()
			c.mod(&in)
			r := authority.Score(&in)
			if r.A != c.want {
				t.Fatalf("A = %d, want %d (%+v)", r.A, c.want, r.Terms)
			}
			if c.term == "" {
				if len(r.Terms) != 1 {
					t.Fatalf("terms = %+v", r.Terms)
				}
				return
			}
			tm, ok := termOf(r, c.term)
			if !ok || tm.Points != c.pts || tm.Detail == "" {
				t.Fatalf("term %s = %+v, ok %v", c.term, tm, ok)
			}
		})
	}
}

func TestGate(t *testing.T) {
	for _, intent := range []string{"plan", "investigation", "other", "changelog", ""} {
		in := base()
		in.Intent, in.Status, in.RootLinked = intent, "active", true
		r := authority.Score(&in)
		if r.A != authority.GateCap {
			t.Fatalf("intent %q: A = %d, want 49", intent, r.A)
		}
		if _, ok := termOf(r, authority.TermGate); !ok {
			t.Fatalf("intent %q: gate term missing", intent)
		}
	}
	for _, intent := range []string{"architecture", "specification", "api_reference", "guide_setup", "readme", "policy", "decision", "agent_instructions"} {
		in := base()
		in.Intent, in.Status = intent, "active"
		if r := authority.Score(&in); r.A != 80 {
			t.Fatalf("intent %q: A = %d, want 80", intent, r.A)
		}
	}
	for _, stance := range []string{"future", "past", "mixed"} {
		in := base()
		in.Stance, in.Status = stance, "active"
		if r := authority.Score(&in); r.A != authority.GateCap {
			t.Fatalf("stance %q: A = %d", stance, r.A)
		}
	}
	in := base()
	in.Intent = "plan"
	if r := authority.Score(&in); r.A != 50-1 {
		t.Fatalf("a score of 50 gates to 49, got %d", r.A)
	}
	in = base()
	in.Intent, in.Validity = "plan", "drifted"
	if r := authority.Score(&in); r.A != 40 {
		t.Fatalf("a score under the cap is untouched, got %d", r.A)
	}
}

func TestLifecycleCap(t *testing.T) {
	for _, lc := range []string{"superseded", "archived", "historical"} {
		in := base()
		in.LifecycleBase, in.Status, in.RootLinked = lc, "active", true
		r := authority.Score(&in)
		if r.A != authority.LifecycleCap {
			t.Fatalf("%s: A = %d", lc, r.A)
		}
		if _, ok := termOf(r, authority.TermLifecycleCap); !ok {
			t.Fatalf("%s: cap term missing", lc)
		}
	}
	for _, lc := range []string{"active", "completed"} {
		in := base()
		in.LifecycleBase = lc
		if r := authority.Score(&in); r.A != 50 {
			t.Fatalf("%s: A = %d", lc, r.A)
		}
	}
}

func TestLedgerSupersessionCap(t *testing.T) {
	in := base()
	in.Status = "active"
	in.Superseded = authority.Override{Present: true, AtMs: 100}
	r := authority.Score(&in)
	if r.A != authority.LifecycleCap {
		t.Fatalf("A = %d", r.A)
	}
	if _, ok := termOf(r, authority.TermSupersededCap); !ok {
		t.Fatal("ledger cap term missing")
	}
}

func TestPins(t *testing.T) {
	in := base()
	in.Intent, in.Stance, in.LifecycleBase = "plan", "future", "archived"
	in.Pin, in.PinAtMs = "source_of_truth", 5
	r := authority.Score(&in)
	if r.A != 100 {
		t.Fatalf("source_of_truth pin: A = %d (a pin beats the caps)", r.A)
	}
	if tm, ok := termOf(r, authority.TermPin); !ok || !strings.Contains(tm.Detail, "source_of_truth") {
		t.Fatalf("pin term = %+v", tm)
	}
	in = base()
	in.Status, in.RootLinked, in.Pin = "active", true, "not_authoritative"
	if r := authority.Score(&in); r.A != 0 {
		t.Fatalf("not_authoritative pin: A = %d", r.A)
	}
	in = base()
	in.Pin = "working_notes"
	r = authority.Score(&in)
	if r.A != 50 || len(r.Terms) != 1 {
		t.Fatalf("a label-only pin changes nothing: %+v", r)
	}
}

func TestP2RepositoryBeatsLedger(t *testing.T) {
	// The human pinned and superseded at 100 ms; the repository then declared a status (change at 200 ms).
	in := base()
	in.Status, in.LastChangeMs = "draft", 200
	in.Pin, in.PinAtMs = "source_of_truth", 100
	in.Superseded = authority.Override{Present: true, AtMs: 100}
	r := authority.Score(&in)
	if r.A != 20 {
		t.Fatalf("A = %d, want 20 (formula only): %+v", r.A, r.Terms)
	}
	if _, ok := termOf(r, authority.TermSupersededCap); ok {
		t.Fatal("the superseded cap applied against a later repository declaration")
	}
	tm, ok := termOf(r, authority.TermPin)
	if !ok || tm.Points != 0 || !strings.Contains(tm.Detail, "overridden by the repository") {
		t.Fatalf("pin term = %+v", tm)
	}
	// The override made after the declaration wins.
	in.PinAtMs, in.Superseded.AtMs = 300, 300
	if r := authority.Score(&in); r.A != 100 {
		t.Fatalf("later ledger pin: A = %d", r.A)
	}
	// With no declaration there is nothing to override the ledger.
	in.Status, in.PinAtMs = "", 100
	if r := authority.Score(&in); r.A != 100 {
		t.Fatalf("no declaration: A = %d", r.A)
	}
}

func TestClamp(t *testing.T) {
	in := base()
	in.Status, in.RootLinked, in.Inbound, in.Validity, in.HumanLastChange = "current", true, 1000, "verified_current", true
	f := 100
	in.Freshness = &f
	r := authority.Score(&in)
	if r.A != 100 {
		t.Fatalf("A = %d", r.A)
	}
	tm, ok := termOf(r, authority.TermClamp)
	if !ok || tm.Points != -30 {
		t.Fatalf("clamp = %+v", tm)
	}
	in = base()
	in.Status, in.Validity, in.Path, in.FamilyLoser, in.Intent = "wip", "evidence_broken", "archive/a.md", true, "other"
	f = 0
	in.Freshness = &f
	r = authority.Score(&in)
	if r.A != 0 {
		t.Fatalf("A = %d (%+v)", r.A, r.Terms)
	}
	if _, ok := termOf(r, authority.TermClamp); !ok {
		t.Fatal("clamp term missing")
	}
}

func TestExplanationNamesEveryTermInFormulaOrder(t *testing.T) {
	f := 90
	in := base()
	in.Status, in.RootLinked, in.Inbound, in.Validity = "active", true, 3, "verified_current"
	in.Path, in.FamilyLoser, in.HumanLastChange, in.Freshness = "docs/old/a.md", true, true, &f
	r := authority.Score(&in)
	var names []string
	for _, tm := range r.Terms {
		names = append(names, tm.Name)
	}
	want := []string{"base", "frontmatter_status", "root_linked", "inbound_links", "validity", "path", "version_family_loser", "human_last_change", "freshness"}
	if !slices.Equal(names, want) {
		t.Fatalf("terms = %v", names)
	}
	// The terms add up: 50 + 30 + 15 + 10 + 10 - 20 - 10 + 5 + 4 = 94.
	if r.A != 94 {
		t.Fatalf("A = %d", r.A)
	}
}
