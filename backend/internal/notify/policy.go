// Package notify is the daemon's notification policy (APP_DESIGN 4.12, anti-noise): it decides which events may
// interrupt the person and when the daily summary goes out. The app only delivers what the daemon posts.
//
// The rules, in the order Offer applies them:
//   - nothing while the master switch is off, for a muted repository, or for a category the person turned off;
//   - nothing for an item the attention engine filed under "later" or held back for a repository's quiet start;
//   - nothing for a hypothesis alone: a broken source of truth alerts only with observed evidence;
//   - no real-time alerts in a repository's first 7 days (its quiet start), except a broken source of truth;
//   - at most 1 alert per rule per repository per hour, 2 per repository per local day and 4 in all per local day.
//
// An alert refused by the quiet start, the hourly limit or a cap rolls into the next daily summary. Interruption
// is passive, except a broken source of truth (active); never time-sensitive. The daily counts live in the ledger
// (attention_budget), so a restart does not reset them; the daemon posts each event once, so the budget is one
// across all devices.
package notify

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"

	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/engines/attention"
	"plumb.app/backend/internal/protocol/gen"
)

// The fixed caps of APP_DESIGN 4.12. They are a promise shown in Settings, not settings.
const (
	CapPerRepoDay = 2
	CapOverallDay = 4
	RuleInterval  = time.Hour
)

// Budget keeps the daily counts. The ledger's AttentionBudget implements it.
type Budget interface {
	// Realtime returns the real-time notifications posted on a local day ("YYYY-MM-DD"), by repository id.
	Realtime(ctx context.Context, day string) (map[string]int, error)
	// AddRealtime counts one more real-time notification for a repository on a local day.
	AddRealtime(ctx context.Context, repoID, day string) error
	// SummaryDone reports whether the daily summary of a local day was settled (posted or skipped).
	SummaryDone(ctx context.Context, day string) (bool, error)
	// MarkSummaryDone records that the daily summary of a local day was settled.
	MarkSummaryDone(ctx context.Context, day string) error
}

// Candidate is an event that may become a real-time notification.
type Candidate struct {
	Category gen.NotificationCategory
	RepoID   string
	// Rule is the rule (with version) that produced the event; the hourly limit is per rule per repository.
	Rule string
	// Observed is true when the evidence was observed, not inferred.
	Observed bool
	Title    string
	Body     string
	// Target is where clicking the notification goes; empty means the repository's Today.
	Target gen.DeepLink
	// List is the attention engine's filing of the item ("needs_you" or "later"); empty when the event is not a
	// Today item.
	List string
	// Held is true when the attention engine held the item back for the repository's quiet start.
	Held bool
	// QuietUntil is when the repository's quiet start ends (zero: none).
	QuietUntil time.Time
}

// Reason says why a candidate was not posted.
type Reason string

// The reasons. Rolls says which of them roll the alert into the daily summary.
const (
	ReasonOff        Reason = "notifications are off"
	ReasonMuted      Reason = "repository is muted"
	ReasonCategory   Reason = "this kind of alert is off"
	ReasonLater      Reason = "filed under later"
	ReasonHeld       Reason = "held for the quiet start"
	ReasonHypothesis Reason = "not observed, only inferred"
	ReasonQuietStart Reason = "repository is in its quiet start"
	ReasonRuleHour   Reason = "this rule already alerted in the last hour"
	ReasonRepoCap    Reason = "2 alerts for this repository today already"
	ReasonOverallCap Reason = "4 alerts today already"
	ReasonUnknown    Reason = "not a real-time category"
)

// Rolls reports whether an alert refused for r waits for the daily summary.
func (r Reason) Rolls() bool {
	switch r {
	case ReasonQuietStart, ReasonRuleHour, ReasonRepoCap, ReasonOverallCap:
		return true
	}
	return false
}

// Decision is the outcome of Offer: Posted, or the Reason it was deferred.
type Decision struct {
	Posted *gen.NotificationPosted
	Reason Reason
}

// Policy applies APP_DESIGN 4.12. It is safe for concurrent use.
type Policy struct {
	settings func(context.Context) (Settings, error)
	clock    clock.Clock
	budget   Budget
	activity Activity
	loc      *time.Location

	mu       sync.Mutex
	lastRule map[string]time.Time           // repo|rule -> last real-time post (in memory: see decisions/nt-01-policy.md)
	rolled   map[string]map[string]struct{} // repo -> distinct events (category|rule|target) rolled into the next summary
}

// Config is what a Policy needs.
type Config struct {
	// Settings returns the current notification settings; it is read on every Offer and Due, so changes apply at once.
	Settings func(context.Context) (Settings, error)
	Clock    clock.Clock
	Budget   Budget
	// Activity counts what changed for the daily summary.
	Activity Activity
	// Location is the person's time zone for local days and the summary time; nil means time.Local.
	Location *time.Location
}

// New returns the policy of cfg.
func New(cfg Config) (*Policy, error) {
	if cfg.Settings == nil || cfg.Clock == nil || cfg.Budget == nil || cfg.Activity == nil {
		return nil, errors.New("notify: a policy needs settings, a clock, a budget and an activity source")
	}
	loc := cfg.Location
	if loc == nil {
		loc = time.Local
	}
	return &Policy{
		settings: cfg.Settings, clock: cfg.Clock, budget: cfg.Budget, activity: cfg.Activity, loc: loc,
		lastRule: map[string]time.Time{}, rolled: map[string]map[string]struct{}{},
	}, nil
}

// day is the local day of t.
func (p *Policy) day(t time.Time) string { return t.In(p.loc).Format("2006-01-02") }

// Offer decides whether c is posted now. A posted notification is counted in the budget before it is returned.
func (p *Policy) Offer(ctx context.Context, c *Candidate) (Decision, error) {
	s, err := p.settings(ctx)
	if err != nil {
		return Decision{}, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.clock.Now()
	r, err := p.check(ctx, &s, c, now)
	if err != nil {
		return Decision{}, err
	}
	if r != "" {
		if r.Rolls() {
			if p.rolled[c.RepoID] == nil {
				p.rolled[c.RepoID] = map[string]struct{}{}
			}
			// One event offered again on every tick still counts once.
			p.rolled[c.RepoID][string(c.Category)+"|"+c.Rule+"|"+c.Target.URL] = struct{}{}
		}
		return Decision{Reason: r}, nil
	}
	if err := p.budget.AddRealtime(ctx, c.RepoID, p.day(now)); err != nil {
		return Decision{}, err
	}
	p.lastRule[c.RepoID+"|"+c.Rule] = now
	level := gen.InterruptionPassive
	if c.Category == gen.NotificationCategorySourceOfTruthBroken {
		level = gen.InterruptionActive
	}
	target := c.Target
	if target.URL == "" {
		target = repoToday(c.RepoID)
	}
	return Decision{Posted: &gen.NotificationPosted{
		NotificationID: notificationID(string(c.Category), c.RepoID, c.Rule, target.URL, strconv.FormatInt(now.UnixMilli(), 10)),
		Category:       c.Category, Interruption: level, Title: c.Title, Body: c.Body, Target: target, RepoID: c.RepoID,
		PostedAt: now.UTC(),
	}}, nil
}

// check returns why c may not be posted at now, or "" when it may.
func (p *Policy) check(ctx context.Context, s *Settings, c *Candidate, now time.Time) (Reason, error) {
	if _, ok := alertKeys[c.Category]; !ok {
		return ReasonUnknown, nil
	}
	switch {
	case !s.Enabled:
		return ReasonOff, nil
	case s.Muted[c.RepoID]:
		return ReasonMuted, nil
	case !s.alertOn(c.Category):
		return ReasonCategory, nil
	case c.List == attention.ListLater && !sotObserved(c):
		return ReasonLater, nil
	case c.Held && !sotObserved(c):
		return ReasonHeld, nil
	case c.Category == gen.NotificationCategorySourceOfTruthBroken && !c.Observed:
		return ReasonHypothesis, nil
	case now.Before(c.QuietUntil) && c.Category != gen.NotificationCategorySourceOfTruthBroken:
		return ReasonQuietStart, nil
	}
	if at, seen := p.lastRule[c.RepoID+"|"+c.Rule]; seen && now.Sub(at) < RuleInterval {
		return ReasonRuleHour, nil
	}
	counts, err := p.budget.Realtime(ctx, p.day(now))
	if err != nil {
		return "", err
	}
	if counts[c.RepoID] >= CapPerRepoDay {
		return ReasonRepoCap, nil
	}
	total := 0
	for _, n := range counts {
		total += n
	}
	if total >= CapOverallDay {
		return ReasonOverallCap, nil
	}
	return "", nil
}

func repoToday(repoID string) gen.DeepLink {
	if repoID == "" {
		return gen.DeepLink{URL: "plumb://today"}
	}
	return gen.DeepLink{URL: "plumb://repo/" + repoID + "/today", RepoID: repoID}
}

// notificationID is deterministic, so every device sees the same id for one event.
func notificationID(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return "n_" + hex.EncodeToString(sum[:8])
}

// sotObserved reports whether c is an observed source_of_truth_broken alert, which 4.12 exempts from the quiet
// start and which the attention engine may still mark held or later.
func sotObserved(c *Candidate) bool {
	return c.Category == gen.NotificationCategorySourceOfTruthBroken && c.Observed
}
