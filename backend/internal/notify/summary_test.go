package notify_test

import (
	"testing"
	"time"

	"plumb.app/backend/internal/notify"
	"plumb.app/backend/internal/protocol/gen"
)

func TestSummaryText(t *testing.T) {
	t.Parallel()
	telltale := notify.RepoActivity{RepoID: "r1", Name: "telltale", DocsChanged: 6, AgentSessions: 2, NewConflicts: 1, Resolved: 9, NeedYou: 3}
	for _, tc := range []struct {
		name   string
		acts   []notify.RepoActivity
		rolled int
		want   string
	}{
		{"the spec's example", []notify.RepoActivity{telltale}, 0,
			"telltale · 6 docs changed, 2 agent sessions, 1 new conflict, 9 resolved. 3 need you."},
		{"combined across repositories in name order, zero counts left out", []notify.RepoActivity{
			{RepoID: "r2", Name: "fish-mfd", DocsChanged: 1, NewConflicts: 2, NeedYou: 1}, telltale,
			{RepoID: "r3", Name: "quiet-one", NeedYou: 0},
		}, 0, "fish-mfd · 1 doc changed, 2 new conflicts; telltale · 6 docs changed, 2 agent sessions, 1 new conflict, 9 resolved. 4 need you."},
		{"alerts that rolled into the summary", []notify.RepoActivity{{RepoID: "r1", Name: "telltale", AgentSessions: 1, NeedYou: 1}}, 2,
			"telltale · 1 agent session. 2 alerts waited for this summary. 1 needs you."},
		{"nothing changed", nil, 0, "Nothing changed since the last summary. Nothing needs you."},
		{"one rolled alert, nothing else", nil, 1, "Nothing changed since the last summary. 1 alert waited for this summary. Nothing needs you."},
	} {
		if got := notify.SummaryText(tc.acts, tc.rolled); got != tc.want {
			t.Errorf("%s:\n got %q\nwant %q", tc.name, got, tc.want)
		}
	}
}

// The summary goes out once a local day at the configured time, only if something changed (when that setting is
// on), with muted repositories left out and the alerts the caps refused rolled in.
func TestSummaryDue(t *testing.T) {
	t.Parallel()
	syd, err := time.LoadLocation("Australia/Sydney")
	if err != nil {
		t.Fatal(err)
	}
	at := func(d, hh, mm int) time.Time { return time.Date(2026, 6, d, hh, mm, 0, 0, syd) }
	changed := []notify.RepoActivity{{RepoID: "r1", Name: "telltale", DocsChanged: 6, NeedYou: 3}}

	t.Run("at the configured local time, once a day", func(t *testing.T) {
		t.Parallel()
		h := newHarness(t, syd, at(10, 7, 29))
		h.set.SummaryTime = "07:30"
		h.acts = changed
		if n := h.due(); n != nil {
			t.Fatalf("07:29: got a summary %q, want none before the summary time", n.Body)
		}
		h.clock.Set(at(10, 7, 30))
		n := h.due()
		if n == nil {
			t.Fatal("07:30: want the summary")
		}
		if n.Category != gen.NotificationCategoryDailySummary || n.Interruption != gen.InterruptionPassive ||
			n.Title != notify.SummaryTitle || n.Body != "telltale · 6 docs changed. 3 need you." || n.Target.URL != "plumb://today" {
			t.Fatalf("summary = %+v", n)
		}
		if want := at(9, 7, 30); !h.since.Equal(want) {
			t.Fatalf("activity asked since %s, want the previous summary time %s", h.since, want)
		}
		h.clock.Set(at(10, 22, 0))
		if n := h.due(); n != nil {
			t.Fatalf("second summary the same day: %q", n.Body)
		}
		h.restart(syd)
		if n := h.due(); n != nil {
			t.Fatalf("second summary the same day after a restart: %q", n.Body)
		}
		h.clock.Set(at(11, 7, 31))
		if n := h.due(); n == nil {
			t.Fatal("next day: want the summary")
		}
	})

	t.Run("only if something changed", func(t *testing.T) {
		t.Parallel()
		h := newHarness(t, syd, at(10, 9, 0))
		h.acts = []notify.RepoActivity{{RepoID: "r1", Name: "telltale", NeedYou: 3}} // needs you is not a change
		if n := h.due(); n != nil {
			t.Fatalf("nothing changed: got %q", n.Body)
		}
		h.acts = changed
		h.clock.Set(at(10, 15, 0))
		if n := h.due(); n != nil {
			t.Fatalf("the day's summary was settled at 09:00; a change at 15:00 must wait for tomorrow, got %q", n.Body)
		}
	})

	t.Run("setting off: a summary even when nothing changed", func(t *testing.T) {
		t.Parallel()
		h := newHarness(t, syd, at(10, 9, 0))
		h.set.SummaryOnlyIfChanged = false
		h.acts = []notify.RepoActivity{{RepoID: "r1", Name: "telltale", NeedYou: 3}}
		n := h.due()
		if n == nil || n.Body != "Nothing changed since the last summary. 3 need you." {
			t.Fatalf("got %+v", n)
		}
	})

	t.Run("excess rolls into the summary", func(t *testing.T) {
		t.Parallel()
		h := newHarness(t, syd, at(10, 8, 0))
		h.offer(cand(debt, "r1", "a@1"))
		h.offer(cand(debt, "r1", "b@1"))
		if d := h.offer(cand(debt, "r1", "c@1")); d.Reason != notify.ReasonRepoCap {
			t.Fatalf("third alert: %q", d.Reason)
		}
		c := cand(debt, "r2", "a@1")
		c.QuietUntil = at(17, 0, 0)
		h.offer(c) // quiet start: rolls too
		h.offer(cand(debt, "r3", "a@1"))
		h.set.Muted["r3"] = true
		h.offer(cand(debt, "r3", "b@1")) // muted: waits in Today, not in the summary
		h.clock.Set(at(10, 9, 0))
		n := h.due() // nothing else changed: the rolled alerts alone are a change
		if n == nil || n.Body != "Nothing changed since the last summary. 2 alerts waited for this summary. Nothing needs you." {
			t.Fatalf("got %+v", n)
		}
		h.clock.Set(at(11, 9, 0))
		if n := h.due(); n != nil {
			t.Fatalf("the rolled alerts were reported; next day got %q", n.Body)
		}
	})

	t.Run("the same event offered again rolls once", func(t *testing.T) {
		t.Parallel()
		h := newHarness(t, syd, at(10, 8, 0))
		h.offer(cand(debt, "r1", "a@1"))
		h.offer(cand(debt, "r1", "b@1"))
		for range 5 {
			if d := h.offer(cand(debt, "r1", "c@1")); d.Reason != notify.ReasonRepoCap {
				t.Fatalf("re-offered alert: %q", d.Reason)
			}
		}
		h.clock.Set(at(10, 9, 0))
		n := h.due()
		if n == nil || n.Body != "Nothing changed since the last summary. 1 alert waited for this summary. Nothing needs you." {
			t.Fatalf("got %+v", n)
		}
	})

	t.Run("muted repositories are left out", func(t *testing.T) {
		t.Parallel()
		h := newHarness(t, syd, at(10, 9, 0))
		h.set.Muted["r1"] = true
		h.acts = append(changed, notify.RepoActivity{RepoID: "r2", Name: "fish-mfd", Resolved: 1})
		n := h.due()
		if n == nil || n.Body != "fish-mfd · 1 resolved. Nothing needs you." {
			t.Fatalf("got %+v", n)
		}
	})

	t.Run("master off posts nothing", func(t *testing.T) {
		t.Parallel()
		h := newHarness(t, syd, at(10, 9, 0))
		h.set.Enabled = false
		h.acts = changed
		if n := h.due(); n != nil {
			t.Fatalf("got %q", n.Body)
		}
	})
}

// The summary time is local wall-clock time, also on the days clocks change (Sydney: 5 April 2026 has 25 hours,
// 4 October 2026 has 23).
func TestSummaryLocalTimeAcrossDST(t *testing.T) {
	t.Parallel()
	syd, err := time.LoadLocation("Australia/Sydney")
	if err != nil {
		t.Fatal(err)
	}
	for _, day := range []time.Time{
		time.Date(2026, 4, 4, 0, 0, 0, 0, syd), time.Date(2026, 4, 5, 0, 0, 0, 0, syd), time.Date(2026, 4, 6, 0, 0, 0, 0, syd),
		time.Date(2026, 10, 3, 0, 0, 0, 0, syd), time.Date(2026, 10, 4, 0, 0, 0, 0, syd), time.Date(2026, 10, 5, 0, 0, 0, 0, syd),
	} {
		h := newHarness(t, syd, time.Date(day.Year(), day.Month(), day.Day(), 8, 59, 0, 0, syd))
		h.acts = []notify.RepoActivity{{RepoID: "r1", Name: "telltale", DocsChanged: 1}}
		if n := h.due(); n != nil {
			t.Fatalf("%s 08:59 local (%s UTC): summary too early", day.Format("2 Jan"), h.clock.Now().UTC().Format("15:04"))
		}
		h.clock.Set(time.Date(day.Year(), day.Month(), day.Day(), 9, 0, 0, 0, syd))
		if n := h.due(); n == nil {
			t.Fatalf("%s 09:00 local (%s UTC): want the summary", day.Format("2 Jan"), h.clock.Now().UTC().Format("15:04"))
		}
		if want := time.Date(day.Year(), day.Month(), day.Day()-1, 9, 0, 0, 0, syd); !h.since.Equal(want) {
			t.Fatalf("%s: since %s, want %s", day.Format("2 Jan"), h.since, want)
		}
	}
}
