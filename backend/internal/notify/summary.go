package notify

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"plumb.app/backend/internal/core/settings"
	"plumb.app/backend/internal/protocol/gen"
)

// RepoActivity is what changed in one repository since the last summary, and what needs the person now.
type RepoActivity struct {
	RepoID        string
	Name          string
	DocsChanged   int
	AgentSessions int
	NewConflicts  int
	Resolved      int
	// NeedYou is how many Today items need the person now (not a change: it never posts a summary by itself).
	NeedYou int
}

func (a *RepoActivity) changed() bool {
	return a.DocsChanged+a.AgentSessions+a.NewConflicts+a.Resolved > 0
}

// Activity returns the activity of every repository in [since, until).
type Activity func(ctx context.Context, since, until time.Time) ([]RepoActivity, error)

// SummaryTitle is the daily summary's title.
const SummaryTitle = "Daily summary"

const defaultSummaryTime = "09:00"

// slot is the summary time on the local day of t.
func (p *Policy) slot(t time.Time, hhmm string) time.Time {
	v, ok := settings.ParseTime(hhmm)
	if !ok {
		v = defaultSummaryTime
	}
	var h, m int
	_, _ = fmt.Sscanf(v, "%d:%d", &h, &m)
	t = t.In(p.loc)
	return time.Date(t.Year(), t.Month(), t.Day(), h, m, 0, 0, p.loc)
}

// Due returns the daily summary to post now, or nil. It is meant to be called on every tick: it posts once per local
// day, at or after the person's summary time, and only when something changed if they asked for that. Alerts that
// rolled into the summary count as a change. Muted repositories are left out.
func (p *Policy) Due(ctx context.Context) (*gen.NotificationPosted, error) {
	s, err := p.settings(ctx)
	if err != nil {
		return nil, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !s.Enabled {
		return nil, nil
	}
	now := p.clock.Now()
	slot := p.slot(now, s.SummaryTime)
	if now.Before(slot) {
		return nil, nil
	}
	today := p.day(now)
	if done, err := p.budget.SummaryDone(ctx, today); err != nil || done {
		return nil, err
	}
	local := now.In(p.loc)
	since := p.slot(time.Date(local.Year(), local.Month(), local.Day()-1, 12, 0, 0, 0, p.loc), s.SummaryTime)
	acts, err := p.activity(ctx, since, now)
	if err != nil {
		return nil, err
	}
	acts = slices.DeleteFunc(slices.Clone(acts), func(a RepoActivity) bool { return s.Muted[a.RepoID] })
	rolled := 0
	for id, n := range p.rolled {
		if !s.Muted[id] {
			rolled += len(n)
		}
	}
	changed := rolled > 0 || slices.ContainsFunc(acts, func(a RepoActivity) bool { return a.changed() })
	if !changed && s.SummaryOnlyIfChanged {
		return nil, p.budget.MarkSummaryDone(ctx, today)
	}
	if err := p.budget.MarkSummaryDone(ctx, today); err != nil {
		return nil, err
	}
	clear(p.rolled)
	return &gen.NotificationPosted{
		NotificationID: notificationID("daily_summary", today), Category: gen.NotificationCategoryDailySummary,
		Interruption: gen.InterruptionPassive, Title: SummaryTitle, Body: SummaryText(acts, rolled),
		Target: repoToday(""), PostedAt: now.UTC(),
	}, nil
}

// SummaryText is the deterministic body of the daily summary, combined across repositories in name order:
// "telltale · 6 docs changed, 2 agent sessions, 1 new conflict, 9 resolved. 3 need you." A repository with no change
// is left out; rolled says how many alerts waited for the summary.
func SummaryText(acts []RepoActivity, rolled int) string {
	acts = slices.Clone(acts)
	slices.SortFunc(acts, func(a, b RepoActivity) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.RepoID, b.RepoID))
	})
	var repos []string
	need := 0
	for i := range acts {
		a := &acts[i]
		need += a.NeedYou
		var parts []string
		add := func(n int, one, many string) {
			if n > 0 {
				parts = append(parts, fmt.Sprintf("%d %s", n, plural(n, one, many)))
			}
		}
		add(a.DocsChanged, "doc changed", "docs changed")
		add(a.AgentSessions, "agent session", "agent sessions")
		add(a.NewConflicts, "new conflict", "new conflicts")
		add(a.Resolved, "resolved", "resolved")
		if len(parts) > 0 {
			name := a.Name
			if name == "" {
				name = a.RepoID
			}
			repos = append(repos, name+" · "+strings.Join(parts, ", "))
		}
	}
	var b strings.Builder
	if len(repos) == 0 {
		b.WriteString("Nothing changed since the last summary.")
	} else {
		b.WriteString(strings.Join(repos, "; ") + ".")
	}
	if rolled > 0 {
		fmt.Fprintf(&b, " %d %s for this summary.", rolled, plural(rolled, "alert waited", "alerts waited"))
	}
	switch need {
	case 0:
		b.WriteString(" Nothing needs you.")
	default:
		fmt.Fprintf(&b, " %d %s you.", need, plural(need, "needs", "need"))
	}
	return b.String()
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
