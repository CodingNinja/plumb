package shell

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"plumb.app/backend/internal/demo/world"
	"plumb.app/backend/internal/protocol/gen"
)

// The notification policy of APP_DESIGN 4.12, applied by the daemon (the app only delivers): at most 2 real-time
// notifications per repository per day, at most 4 overall, one per rule per repository per hour, one digest a
// day, and never time-sensitive. The first seven days of a repository only let category 1 through. Days are the
// demo clock's UTC days, so a demo that runs for weeks never exceeds them. Refused real-time notifications roll
// into the digest.
const (
	capPerRepoDay = 2
	capOverallDay = 4
	digestHour    = 9
)

// candidate is a real-time notification the demo may post.
type candidate struct {
	category gen.NotificationCategory
	repoID   string
	rule     string
	title    string
	body     string
	itemID   string
	needsEnd bool // only after the live session ended (category 2)
}

// ledger counts what was posted.
type ledger struct {
	history  []world.Notification // before as_of: what snapshots show for "today" and what the caps already count
	posted   []gen.NotificationPosted
	realtime map[string]int       // day -> real-time posted
	perRepo  map[string]int       // day|repo -> real-time posted
	lastRule map[string]time.Time // repo|rule -> last real-time post
	digests  map[string]bool      // day -> digest posted
	rolled   int                  // refused real-time notifications since the last digest
	refused  map[string]int       // day -> candidates refused that day (they roll into a digest)
	attempts int
	pending  []world.Notification // world notifications at as_of, posted on the first steps
}

func day(t time.Time) string { return t.UTC().Format("2006-01-02") }

func categoryOf(c string) gen.NotificationCategory {
	if c == world.NoteSourceOfTruth {
		return gen.NotificationCategorySourceOfTruthBroken
	}
	return gen.NotificationCategory(c)
}

func (a *Area) newLedger() ledger {
	l := ledger{realtime: map[string]int{}, perRepo: map[string]int{}, lastRule: map[string]time.Time{}, digests: map[string]bool{}, refused: map[string]int{}}
	asOf := a.w.Manifest.AsOf
	for i := range a.w.Notifications {
		n := a.w.Notifications[i]
		if !n.At.Before(asOf) {
			l.pending = append(l.pending, n)
			continue
		}
		l.history = append(l.history, n)
		if n.Category == world.NoteDailySummary {
			l.digests[day(n.At)] = true
			continue
		}
		l.realtime[day(n.At)]++
		l.perRepo[day(n.At)+"|"+n.RepoID]++
		l.lastRule[n.RepoID+"|"+ruleOf(&n)] = n.At
	}
	return l
}

func ruleOf(n *world.Notification) string {
	if n.RuleKey != "" {
		return n.RuleKey
	}
	return n.Category + "@1"
}

// candidates is the order the demo tries real-time notifications in: the session that ended with doc debt (its
// condition is the live session ending), a source of truth that broke in a repository still in its quiet start
// (the one category it lets through), the same in the others, a déjà vu, and finally a doc-debt notification in
// the quiet-start repository, which the policy refuses so that it rolls into the digest.
func (a *Area) candidates() []candidate {
	var debt, quietBroken, broken, dejaVu, quietDebt []candidate
	quiet := func(repoID string) bool {
		r, ok := a.w.Repo(repoID)
		return ok && r.QuietStart != nil && !r.QuietStart.Over
	}
	for i := range a.w.Notifications {
		n := &a.w.Notifications[i]
		c := candidate{category: categoryOf(n.Category), repoID: n.RepoID, rule: ruleOf(n), title: n.Title, body: n.Body, itemID: n.ItemID}
		switch n.Category {
		case world.NoteDocDebt:
			c.needsEnd = true
			debt = append(debt, c)
		case world.NoteSourceOfTruth:
			if quiet(n.RepoID) {
				quietBroken = append(quietBroken, c)
			} else {
				broken = append(broken, c)
			}
		case world.NoteDejaVu:
			dejaVu = append(dejaVu, c)
		}
	}
	for i := range a.w.Repos {
		if r := &a.w.Repos[i]; quiet(r.ID) {
			quietDebt = append(quietDebt, candidate{
				category: gen.NotificationCategorySessionDocDebt, repoID: r.ID, rule: "agent.source_without_docs@1",
				title: r.Name + " · an agent session ended with doc debt", body: "Docs that reference the changed code were not updated (gate: warn).",
			})
		}
	}
	return slices.Concat(debt, quietBroken, broken, dejaVu, quietDebt)
}

// allowed applies the policy to a real-time notification at now; the reason says why not.
func (a *Area) allowed(c *candidate, now time.Time) (ok bool, reason string) {
	l := &a.st.ledger
	d := day(now)
	if r, found := a.w.Repo(c.repoID); found && r.QuietStart != nil {
		if _, ended := a.quietNow(r); !ended && c.category != gen.NotificationCategorySourceOfTruthBroken {
			return false, "quiet start"
		}
	}
	switch {
	case l.realtime[d] >= capOverallDay:
		return false, "overall cap"
	case l.perRepo[d+"|"+c.repoID] >= capPerRepoDay:
		return false, "repository cap"
	}
	if at, seen := l.lastRule[c.repoID+"|"+c.rule]; seen && now.Sub(at) < time.Hour {
		return false, "rule rate"
	}
	return true, ""
}

func (a *Area) post(n *gen.NotificationPosted) {
	a.st.ledger.posted = append(a.st.ledger.posted, *n)
	a.emit(gen.TopicNotifications, "", gen.EventKindNotificationPostedV1, n)
}

func notificationID(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return "n_" + hex.EncodeToString(sum[:6])
}

func (a *Area) stepNotify() {
	l := &a.st.ledger
	now := a.now()
	for len(l.pending) > 0 {
		n := l.pending[0]
		l.pending = l.pending[1:]
		l.digests[day(now)] = true
		a.post(new(a.posted(&n, now)))
	}
	if now.Hour() >= digestHour && !l.digests[day(now)] && (l.rolled > 0 || a.st.script.changes > 0) {
		l.digests[day(now)] = true
		a.post(new(a.digest(now)))
		l.rolled, a.st.script.changes = 0, 0
	}
	if a.st.script.steps%notifyEvery != 0 {
		return
	}
	cands := a.candidates()
	if len(cands) == 0 {
		return
	}
	c := cands[l.attempts%len(cands)]
	if c.needsEnd && !a.st.script.ended {
		return // nothing to say yet: the condition has not happened
	}
	l.attempts++
	ok, _ := a.allowed(&c, now)
	if !ok {
		l.rolled++
		l.refused[day(now)]++
		return
	}
	d := day(now)
	l.realtime[d]++
	l.perRepo[d+"|"+c.repoID]++
	l.lastRule[c.repoID+"|"+c.rule] = now
	level := gen.InterruptionPassive
	if c.category == gen.NotificationCategorySourceOfTruthBroken {
		level = gen.InterruptionActive
	}
	a.post(&gen.NotificationPosted{
		NotificationID: notificationID(c.repoID, c.rule, strconv.Itoa(l.attempts)), Category: c.category, Interruption: level,
		Title: c.title, Body: c.body, Target: a.target(c.repoID, c.itemID), RepoID: c.repoID, PostedAt: now,
	})
}

func (a *Area) target(repoID, itemID string) gen.DeepLink {
	u := "plumb://today"
	if repoID != "" {
		u = "plumb://repo/" + repoID + "/today"
	}
	if itemID != "" {
		u += "/" + itemID
	}
	return gen.DeepLink{URL: u, RepoID: repoID, ItemID: itemID}
}

func (a *Area) posted(n *world.Notification, now time.Time) gen.NotificationPosted {
	level := gen.InterruptionPassive
	if n.Level == "active" {
		level = gen.InterruptionActive
	}
	return gen.NotificationPosted{
		NotificationID: n.ID, Category: categoryOf(n.Category), Interruption: level, Title: n.Title, Body: n.Body,
		Target: a.target(n.RepoID, n.ItemID), RepoID: n.RepoID, PostedAt: now,
	}
}

// digest is the one daily summary: deterministic text from the counts.
func (a *Area) digest(now time.Time) gen.NotificationPosted {
	var names []string
	for i := range a.w.Repos {
		if r := &a.w.Repos[i]; r.Access == world.AccessOK && r.IndexState != world.IndexEmpty {
			names = append(names, r.Name)
		}
	}
	needs := a.needsYou("")
	body := fmt.Sprintf("%s · %d %s since the last summary, %d %s into this summary. %d %s you.", strings.Join(names, ", "),
		a.st.script.changes, plural(a.st.script.changes, "change", "changes"), a.st.ledger.rolled, plural(a.st.ledger.rolled, "notification rolled", "notifications rolled"),
		needs, plural(needs, "needs", "need"))
	return gen.NotificationPosted{
		NotificationID: notificationID("digest", day(now)), Category: gen.NotificationCategoryDailySummary,
		Interruption: gen.InterruptionPassive, Title: "Plumb · daily summary", Body: body, Target: a.target("", ""), PostedAt: now,
	}
}

// notificationsSnapshot is what was posted on the demo clock's current day.
func (a *Area) notificationsSnapshot() *gen.NotificationsSnapshot {
	snap := &gen.NotificationsSnapshot{Today: []gen.NotificationPosted{}}
	today := day(a.now())
	for i := range a.st.ledger.history {
		n := &a.st.ledger.history[i]
		if day(n.At) == today {
			snap.Today = append(snap.Today, a.posted(n, n.At))
			snap.Today[len(snap.Today)-1].PostedAt = n.At.UTC()
		}
	}
	for i := range a.st.ledger.posted {
		if n := &a.st.ledger.posted[i]; day(n.PostedAt) == today {
			snap.Today = append(snap.Today, *n)
		}
	}
	return snap
}
