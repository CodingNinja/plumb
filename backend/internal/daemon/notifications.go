package daemon

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"maps"
	"slices"
	"sync"
	"time"

	"plumb.app/backend/internal/core/ids"
	cs "plumb.app/backend/internal/core/settings"
	"plumb.app/backend/internal/notify"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/service/notifications"
	"plumb.app/backend/internal/service/proposals"
	svcsettings "plumb.app/backend/internal/service/settings"
	"plumb.app/backend/internal/store"
	recledger "plumb.app/backend/internal/store/records/ledger"
)

// Notifications (nt-02, APP_DESIGN 4.12). The daemon decides; the app only delivers what the notifications topic
// carries. Three real-time triggers feed the policy of package notify, and a scheduler posts the daily summary:
//
//   - source_of_truth_broken: a High or Critical finding of the reference-checking families (rule categories
//     integrity and instructions: dead references, missing symbols, commands that do not work) newly settled in
//     the default snapshot on a document labelled Source of truth or an agent instruction file (notifications_triggers.go);
//   - session_doc_debt: an agent session's documentation gate warned (ledger.gate_results, status warn);
//   - deja_vu: an agent's proposal resembles an option that was rejected before (ledger.proposals.prior_matches).
//
// Every candidate goes through notify.Policy (caps, quiet start, the hourly limit per rule); a refused one rolls into
// the next daily summary. decisions/nt-02-triggers.md records the choices.

// notifyEvery is how often the notification checks run when Config.NotificationEvery is zero: the summary time is
// matched to the minute, and gate results written without a feed row are picked up within it.
const notifyEvery = time.Minute

// changeKeep is how long the settle counts of the summary are kept: a day and a bit, the longest summary window.
const changeKeep = 48 * time.Hour

// findingChange is one settle of a repository's default snapshot: the findings it added and removed.
type findingChange struct {
	at             time.Time
	added, removed int
}

// notifier is the daemon's notification state.
type notifier struct {
	d      *Daemon
	policy *notify.Policy
	loc    *time.Location
	every  time.Duration

	mu       sync.Mutex
	stopped  bool
	today    []gen.NotificationPosted                   // posted on the current local day, oldest first
	needsYou func(context.Context, string) (int, error) // the catalogue's NEEDS YOU counter (notifications.NeedsYouHost)
	// known holds, per repository, the fingerprints of the watched findings (notifications_triggers.go) in its default
	// snapshot as last settled. A repository is absent until its first settle in this run, which is the baseline:
	// what was already broken before the daemon started never alerts.
	known   map[string]map[string]bool
	changes map[string][]findingChange // per repository, the settles after the baseline

	scanMu   sync.Mutex // one check at a time; guards the marks
	gateMark int64      // the last gate_results id looked at
	propAt   int64      // the newest proposal looked at: created_at (ms), then id
	propID   string

	wake chan struct{}
	stop chan struct{}
	wg   sync.WaitGroup
}

// newNotifier builds the notifier over the daemon's ledger. The marks start at the newest rows, so a restart does
// not alert again for what an earlier run already saw.
func newNotifier(ctx context.Context, d *Daemon) (*notifier, error) {
	budget, err := recledger.NewAttentionBudget(d.ledger)
	if err != nil {
		return nil, err
	}
	n := &notifier{
		d: d, loc: cmp.Or(d.cfg.Location, time.Local), every: cmp.Or(d.cfg.NotificationEvery, notifyEvery),
		known: map[string]map[string]bool{}, changes: map[string][]findingChange{},
		wake: make(chan struct{}, 1), stop: make(chan struct{}),
	}
	if n.policy, err = notify.New(notify.Config{
		Settings: n.settings, Clock: d.clk, Budget: budget, Activity: n.activity, Location: n.loc,
	}); err != nil {
		return nil, err
	}
	db := d.files.Ledger().Readers()
	if err := db.QueryRowContext(ctx, `SELECT COALESCE(MAX(id), 0) FROM gate_results`).Scan(&n.gateMark); err != nil {
		return nil, err
	}
	err = db.QueryRowContext(ctx, `SELECT created_at, id FROM proposals ORDER BY created_at DESC, id DESC LIMIT 1`).Scan(&n.propAt, &n.propID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	return n, nil
}

// start runs the scheduler, the settings listener and the ledger feed listener until stop.
func (n *notifier) start() {
	if n == nil {
		return
	}
	n.wg.Add(3)
	go n.schedule()
	go n.followSettings()
	go n.followLedger()
}

// close stops every loop and waits for them.
func (n *notifier) close() {
	if n == nil {
		return
	}
	n.mu.Lock()
	if n.stopped {
		n.mu.Unlock()
		return
	}
	n.stopped = true
	close(n.stop)
	n.mu.Unlock()
	n.wg.Wait()
}

// poke asks the scheduler for a check now.
func (n *notifier) poke() {
	select {
	case n.wake <- struct{}{}:
	default:
	}
}

// schedule runs the checks every n.every and whenever something pokes it (a settings change, a ledger write).
func (n *notifier) schedule() {
	defer n.wg.Done()
	t := time.NewTicker(n.every)
	defer t.Stop()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		<-n.stop
		cancel()
	}()
	for {
		select {
		case <-n.stop:
			return
		case <-t.C:
		case <-n.wake:
		}
		n.check(ctx)
	}
}

// followSettings re-checks at once when settings change: a new summary time, a muted repository or notifications
// turned back on apply without waiting for the next tick.
func (n *notifier) followSettings() {
	defer n.wg.Done()
	for {
		l := n.d.events.Listen(gen.TopicSettingsChanged, svcsettings.TopicKey)
		if !n.drain(l, func(kit.Event) { n.poke() }) {
			return
		}
	}
}

// drain hands every event of l to fn until n stops (false) or l is dropped for falling behind (true: listen again).
func (n *notifier) drain(l kit.Listener, fn func(kit.Event)) bool {
	defer l.Close()
	for {
		select {
		case <-n.stop:
			return false
		case ev, ok := <-l.C():
			if !ok {
				return l.Lost()
			}
			fn(ev)
		}
	}
}

// followLedger pokes the scheduler when the ledger's change feed shows a new proposal (or any gate row, should its
// writer emit one), so déjà vu and doc debt alert at once rather than on the next tick.
func (n *notifier) followLedger() {
	defer n.wg.Done()
	feed := n.d.feed
	if feed == nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		<-n.stop
		cancel()
	}()
	cur, err := feed.Head(ctx)
	for ctx.Err() == nil {
		if err == nil {
			err = feed.Wait(ctx, cur)
		}
		var changes []store.Change
		if err == nil {
			changes, cur, err = feed.Since(ctx, store.Page{Cursor: cur})
		}
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			n.d.log.WarnContext(ctx, "daemon: notifications: ledger feed", "err", err)
			if cur, err = feed.Head(ctx); err != nil {
				return
			}
			continue
		}
		if slices.ContainsFunc(changes, func(c store.Change) bool {
			return c.EntityKind == proposals.EntityProposal || c.EntityKind == entityGateResult
		}) {
			n.poke()
		}
	}
}

// entityGateResult is the change-feed entity a gate_results writer may emit; the scheduler's tick covers a writer
// that emits none.
const entityGateResult = "gate_result"

// check scans the ledger for new doc-debt gates and déjà-vu proposals, then posts the daily summary when it is due.
func (n *notifier) check(ctx context.Context) {
	n.scanMu.Lock()
	defer n.scanMu.Unlock()
	if err := n.scanGates(ctx); err != nil && ctx.Err() == nil {
		n.d.log.WarnContext(ctx, "daemon: notifications: gate results", "err", err)
	}
	if err := n.scanProposals(ctx); err != nil && ctx.Err() == nil {
		n.d.log.WarnContext(ctx, "daemon: notifications: proposals", "err", err)
	}
	p, err := n.policy.Due(ctx)
	switch {
	case err != nil:
		if ctx.Err() == nil {
			n.d.log.WarnContext(ctx, "daemon: notifications: daily summary", "err", err)
		}
	case p != nil:
		n.post(ctx, p)
	}
}

// offer runs a candidate through the policy and posts it when allowed.
func (n *notifier) offer(ctx context.Context, c *notify.Candidate) {
	dec, err := n.policy.Offer(ctx, c)
	switch {
	case err != nil:
		n.d.log.WarnContext(ctx, "daemon: notifications: policy", "category", string(c.Category), "err", err)
	case dec.Posted == nil:
		n.d.log.DebugContext(ctx, "daemon: notification not posted", "category", string(c.Category), "repo", c.RepoID,
			"reason", string(dec.Reason), "in_summary", dec.Reason.Rolls())
	default:
		n.post(ctx, dec.Posted)
	}
}

// post keeps p in today's list and publishes it on the notifications topic.
func (n *notifier) post(ctx context.Context, p *gen.NotificationPosted) {
	n.mu.Lock()
	day := n.day(n.d.clk.Now())
	n.today = slices.DeleteFunc(n.today, func(q gen.NotificationPosted) bool { return n.day(q.PostedAt) != day })
	n.today = append(n.today, *p)
	n.mu.Unlock()
	n.d.events.Publish(ctx, kit.Event{
		Topic: gen.TopicNotifications, Key: notifications.TopicKey, Kind: gen.EventKindNotificationPostedV1, Data: p,
	})
}

func (n *notifier) day(t time.Time) string { return t.In(n.loc).Format(time.DateOnly) }

// settings are the policy's settings: the service scope's notification keys and each running repository's mute.
func (n *notifier) settings(ctx context.Context) (notify.Settings, error) {
	v, err := n.d.Settings(ctx, cs.ScopeService, "")
	if err != nil {
		return notify.Settings{}, err
	}
	repos := map[string]map[string]any{}
	for _, rt := range n.d.runtimes() {
		repos[rt.id.String()] = rt.values()
	}
	return notify.SettingsFrom(cs.Map(v.Values), repos), nil
}

// runtimes lists the running repositories by id.
func (d *Daemon) runtimes() []*RepoRuntime {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]*RepoRuntime, 0, len(d.repos))
	for _, id := range slices.SortedFunc(maps.Keys(d.repos), ids.ID.Compare) {
		out = append(out, d.repos[id])
	}
	return out
}

// NotificationsToday implements notifications.Host: what was posted on the person's current local day, oldest first.
// The list lives in memory: after a restart it starts empty (the caps, kept in the ledger, do not).
func (d *Daemon) NotificationsToday(context.Context) ([]gen.NotificationPosted, error) {
	n := d.notes
	if n == nil {
		return nil, nil
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	day := n.day(d.clk.Now())
	var out []gen.NotificationPosted
	for i := range n.today {
		if n.day(n.today[i].PostedAt) == day {
			out = append(out, n.today[i])
		}
	}
	return out, nil
}

// SetNeedsYou implements notifications.NeedsYouHost: the daily summary's NEEDS YOU count per repository.
func (d *Daemon) SetNeedsYou(count func(ctx context.Context, repoID string) (int, error)) {
	if n := d.notes; n != nil {
		n.mu.Lock()
		n.needsYou = count
		n.mu.Unlock()
	}
}

// CheckNotifications runs the notification checks now (the scheduler runs them every minute and on each ledger
// write): new doc-debt gates and déjà-vu proposals, then the daily summary when it is due.
func (d *Daemon) CheckNotifications(ctx context.Context) {
	if d.notes != nil {
		d.notes.check(ctx)
	}
}

var (
	_ notifications.Host         = (*Daemon)(nil)
	_ notifications.NeedsYouHost = (*Daemon)(nil)
)
