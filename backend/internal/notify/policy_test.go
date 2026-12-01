package notify_test

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"
	_ "time/tzdata" // the DST tests need named zones on any machine

	"plumb.app/backend/internal/core/settings"
	"plumb.app/backend/internal/engines/attention"
	"plumb.app/backend/internal/notify"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/store/infra"
	recledger "plumb.app/backend/internal/store/records/ledger"
	schema "plumb.app/backend/internal/store/schema/ledger"
)

// clk is a settable clock.
type clk struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clk) Now() time.Time          { c.mu.Lock(); defer c.mu.Unlock(); return c.now }
func (c *clk) Set(t time.Time)         { c.mu.Lock(); defer c.mu.Unlock(); c.now = t }
func (c *clk) Advance(d time.Duration) { c.mu.Lock(); defer c.mu.Unlock(); c.now = c.now.Add(d) }

// budgetAt opens (or reopens) the real ledger budget at path.
func budgetAt(t *testing.T, path string, c *clk) (*recledger.AttentionBudget, func()) {
	t.Helper()
	db, err := infra.OpenDB(t.Context(), path, infra.KindLedger,
		infra.OpenOptions{Clock: c, Migrator: schema.Migrate, Lane: infra.LaneOptions{Window: time.Millisecond}})
	if err != nil {
		t.Fatalf("OpenDB: %v", err)
	}
	l, err := recledger.New(db)
	if err != nil {
		t.Fatalf("ledger.New: %v", err)
	}
	b, err := recledger.NewAttentionBudget(l)
	if err != nil {
		t.Fatalf("NewAttentionBudget: %v", err)
	}
	return b, func() { _ = db.Close() }
}

// harness is a policy over a fresh ledger with settable settings, clock and activity.
type harness struct {
	t      *testing.T
	clock  *clk
	path   string
	mu     sync.Mutex
	set    notify.Settings
	acts   []notify.RepoActivity
	since  time.Time
	policy *notify.Policy
	close  func()
}

func defaults() notify.Settings {
	s := notify.SettingsFrom(map[string]any{settings.NotificationsEnabled: true}, nil)
	return s
}

func newHarness(t *testing.T, loc *time.Location, start time.Time) *harness {
	t.Helper()
	h := &harness{t: t, clock: &clk{now: start}, path: filepath.Join(t.TempDir(), "ledger.sqlite"), set: defaults()}
	h.open(loc)
	t.Cleanup(func() { h.close() })
	return h
}

// open builds the policy over the ledger file (again, after a restart).
func (h *harness) open(loc *time.Location) {
	b, closeDB := budgetAt(h.t, h.path, h.clock)
	p, err := notify.New(notify.Config{
		Settings: func(context.Context) (notify.Settings, error) {
			h.mu.Lock()
			defer h.mu.Unlock()
			return h.set, nil
		},
		Clock: h.clock, Budget: b, Location: loc,
		Activity: func(_ context.Context, since, _ time.Time) ([]notify.RepoActivity, error) {
			h.mu.Lock()
			defer h.mu.Unlock()
			h.since = since
			return h.acts, nil
		},
	})
	if err != nil {
		h.t.Fatalf("notify.New: %v", err)
	}
	h.policy, h.close = p, closeDB
}

func (h *harness) restart(loc *time.Location) {
	h.close()
	h.open(loc)
}

func (h *harness) offer(c notify.Candidate) notify.Decision {
	h.t.Helper()
	d, err := h.policy.Offer(h.t.Context(), &c)
	if err != nil {
		h.t.Fatalf("Offer: %v", err)
	}
	if (d.Posted == nil) == (d.Reason == "") {
		h.t.Fatalf("Offer returned %+v: want exactly one of Posted and Reason", d)
	}
	return d
}

func (h *harness) due() *gen.NotificationPosted {
	h.t.Helper()
	n, err := h.policy.Due(h.t.Context())
	if err != nil {
		h.t.Fatalf("Due: %v", err)
	}
	return n
}

const (
	sot   = gen.NotificationCategorySourceOfTruthBroken
	debt  = gen.NotificationCategorySessionDocDebt
	dejaV = gen.NotificationCategoryDejaVu
)

func cand(cat gen.NotificationCategory, repo, rule string) notify.Candidate {
	return notify.Candidate{Category: cat, RepoID: repo, Rule: rule, Observed: true, Title: repo + " " + rule, Body: "body"}
}

type step struct {
	after time.Duration // advance the clock first
	c     notify.Candidate
	want  notify.Reason // "" = posted
}

var noon = time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC)

// TestPolicyCaps walks the 4.12 rules one table row at a time, each over a fresh ledger with an injected clock.
func TestPolicyCaps(t *testing.T) {
	t.Parallel()
	quiet := func(c notify.Candidate) notify.Candidate { c.QuietUntil = noon.Add(7 * 24 * time.Hour); return c }
	unobserved := func(c notify.Candidate) notify.Candidate { c.Observed = false; return c }
	later := func(c notify.Candidate) notify.Candidate { c.List = attention.ListLater; return c }
	needs := func(c notify.Candidate) notify.Candidate { c.List = attention.ListNeedsYou; return c }
	held := func(c notify.Candidate) notify.Candidate { c.Held = true; return c }
	for _, tc := range []struct {
		name  string
		set   func(*notify.Settings)
		steps []step
	}{
		{name: "2 per repository per day", steps: []step{
			{0, cand(debt, "r1", "a@1"), ""},
			{time.Minute, cand(dejaV, "r1", "b@1"), ""},
			{time.Minute, cand(sot, "r1", "c@1"), notify.ReasonRepoCap},
			{time.Minute, cand(debt, "r2", "a@1"), ""},
		}},
		{name: "4 overall per day", steps: []step{
			{0, cand(debt, "r1", "a@1"), ""},
			{0, cand(debt, "r1", "b@1"), ""},
			{0, cand(debt, "r2", "a@1"), ""},
			{0, cand(debt, "r2", "b@1"), ""},
			{0, cand(sot, "r3", "a@1"), notify.ReasonOverallCap},
			{11 * time.Hour, cand(sot, "r3", "a@1"), notify.ReasonOverallCap}, // 23:00 UTC, same day
			{time.Hour, cand(sot, "r3", "a@1"), ""},                           // next day: the caps start again
		}},
		{name: "1 per rule per repository per hour", steps: []step{
			{0, cand(debt, "r1", "a@1"), ""},
			{30 * time.Minute, cand(debt, "r1", "a@1"), notify.ReasonRuleHour},
			{0, cand(debt, "r2", "a@1"), ""}, // same rule, other repository
			{30 * time.Minute, cand(debt, "r1", "a@1"), ""},
		}},
		{name: "quiet start lets only an observed broken source of truth through", steps: []step{
			{0, quiet(cand(debt, "r1", "a@1")), notify.ReasonQuietStart},
			{0, quiet(cand(dejaV, "r1", "b@1")), notify.ReasonQuietStart},
			{0, quiet(unobserved(cand(sot, "r1", "c@1"))), notify.ReasonHypothesis},
			{0, quiet(cand(sot, "r1", "c@1")), ""},
			{7 * 24 * time.Hour, quiet(cand(debt, "r1", "a@1")), ""}, // day 8: the quiet start is over
		}},
		{name: "a hypothesis alone never alerts", steps: []step{
			{0, unobserved(cand(sot, "r1", "a@1")), notify.ReasonHypothesis},
			{0, unobserved(cand(debt, "r1", "b@1")), ""}, // observed only matters for category 1
		}},
		{name: "master off posts nothing", set: func(s *notify.Settings) { s.Enabled = false }, steps: []step{
			{0, cand(sot, "r1", "a@1"), notify.ReasonOff},
			{0, cand(debt, "r1", "b@1"), notify.ReasonOff},
		}},
		{name: "category toggles", set: func(s *notify.Settings) { s.Alerts[debt] = false }, steps: []step{
			{0, cand(debt, "r1", "a@1"), notify.ReasonCategory},
			{0, cand(dejaV, "r1", "b@1"), ""},
			{0, cand(sot, "r2", "c@1"), ""},
		}},
		{name: "muted repository", set: func(s *notify.Settings) { s.Muted["r1"] = true }, steps: []step{
			{0, cand(sot, "r1", "a@1"), notify.ReasonMuted},
			{0, cand(sot, "r2", "a@1"), ""},
		}},
		{name: "later and held items never alert", steps: []step{
			{0, later(unobserved(cand(sot, "r1", "a@1"))), notify.ReasonLater},
			{0, held(unobserved(cand(sot, "r1", "b@1"))), notify.ReasonHeld},
			{0, needs(cand(sot, "r1", "c@1")), ""},
		}},
		{name: "held observed source of truth in quiet start posts", steps: []step{
			{0, held(quiet(cand(sot, "r1", "a@1"))), ""},
			{0, later(quiet(cand(sot, "r2", "a@1"))), ""},
		}},
		{name: "unknown category", steps: []step{
			{0, cand(gen.NotificationCategoryDailySummary, "r1", "a@1"), notify.ReasonUnknown},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t, time.UTC, noon)
			if tc.set != nil {
				tc.set(&h.set)
			}
			for i, s := range tc.steps {
				h.clock.Advance(s.after)
				d := h.offer(s.c)
				if d.Reason != s.want {
					t.Fatalf("step %d (%s %s %s at %s): got reason %q, want %q", i, s.c.Category, s.c.RepoID, s.c.Rule,
						h.clock.Now().Format(time.RFC3339), d.Reason, s.want)
				}
			}
		})
	}
}

// Interruption is passive except a broken source of truth; never time-sensitive. The target defaults to the
// repository's Today, and the id is deterministic.
func TestPolicyPostedNotification(t *testing.T) {
	t.Parallel()
	h := newHarness(t, time.UTC, noon)
	a := h.offer(cand(sot, "r1", "a@1")).Posted
	if a.Interruption != gen.InterruptionActive || a.Category != sot || a.RepoID != "r1" || a.Title != "r1 a@1" || a.Body != "body" {
		t.Fatalf("source of truth alert = %+v", a)
	}
	if a.Target.URL != "plumb://repo/r1/today" || !a.PostedAt.Equal(noon) {
		t.Fatalf("default target / time = %+v / %s", a.Target, a.PostedAt)
	}
	c := cand(debt, "r1", "b@1")
	c.Target = gen.DeepLink{URL: "plumb://repo/r1/today/item-9", RepoID: "r1", ItemID: "item-9"}
	b := h.offer(c).Posted
	if b.Interruption != gen.InterruptionPassive || b.Target.ItemID != "item-9" {
		t.Fatalf("doc debt alert = %+v", b)
	}
	if a.NotificationID == b.NotificationID || a.NotificationID == "" {
		t.Fatalf("ids %q and %q must be set and distinct", a.NotificationID, b.NotificationID)
	}
}

// The caps live in the ledger: a restart of the daemon does not reset them.
func TestPolicyCapsSurviveRestart(t *testing.T) {
	t.Parallel()
	h := newHarness(t, time.UTC, noon)
	h.offer(cand(debt, "r1", "a@1"))
	h.offer(cand(debt, "r1", "b@1"))
	h.offer(cand(debt, "r2", "a@1"))
	h.offer(cand(debt, "r2", "b@1"))
	h.restart(time.UTC)
	h.clock.Advance(2 * time.Hour)
	if d := h.offer(cand(debt, "r1", "c@1")); d.Reason != notify.ReasonRepoCap {
		t.Fatalf("after restart: got %q, want the repository cap", d.Reason)
	}
	if d := h.offer(cand(debt, "r3", "c@1")); d.Reason != notify.ReasonOverallCap {
		t.Fatalf("after restart: got %q, want the overall cap", d.Reason)
	}
}

// Days are the person's local days, also on the days clocks change (New York: 8 March 2026 has 23 hours,
// 1 November 2026 has 25).
func TestPolicyCapLocalDayAcrossDST(t *testing.T) {
	t.Parallel()
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name       string
		start, end time.Time // first and last minute of one local day
	}{
		{"spring forward", time.Date(2026, 3, 8, 0, 1, 0, 0, ny), time.Date(2026, 3, 8, 23, 59, 0, 0, ny)},
		{"fall back", time.Date(2026, 11, 1, 0, 1, 0, 0, ny), time.Date(2026, 11, 1, 23, 59, 0, 0, ny)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t, ny, tc.start.Add(-2*time.Minute)) // 23:59 the local day before
			h.offer(cand(debt, "r1", "a@1"))
			h.offer(cand(debt, "r1", "b@1"))
			h.clock.Set(tc.start)
			if d := h.offer(cand(debt, "r1", "c@1")); d.Posted == nil {
				t.Fatalf("00:01 local: got %q, want posted (a new local day)", d.Reason)
			}
			h.offer(cand(debt, "r1", "d@1"))
			h.clock.Set(tc.end)
			if d := h.offer(cand(debt, "r1", "e@1")); d.Reason != notify.ReasonRepoCap {
				t.Fatalf("23:59 local, same day (%s UTC): got %q, want the repository cap", tc.end.UTC().Format(time.Kitchen), d.Reason)
			}
			h.clock.Set(tc.end.Add(2 * time.Minute))
			if d := h.offer(cand(debt, "r1", "e@1")); d.Posted == nil {
				t.Fatalf("00:01 local next day: got %q, want posted", d.Reason)
			}
		})
	}
}
