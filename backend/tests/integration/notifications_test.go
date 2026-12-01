package integration

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	cs "plumb.app/backend/internal/core/settings"
	"plumb.app/backend/internal/daemon"
	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport"
)

// These tests drive the real daemon (the notifier over the real policy and the real ledger budget) through a
// simulated day with the daemon's fake clock and days in UTC. Notifications are off by default, so each test turns
// them on the way a person does, through the settings.

const ntScripts = 5

type ntEnv struct {
	d     *daemon.Daemon
	rt    *daemon.RepoRuntime
	root  string
	clock *storetest.Clock
	ev    kit.Listener
}

func ntGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func ntWrite(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	//plumblint:ignore repowrite a test writing its own t.TempDir() folder, never a user repository
	storetest.NoErr(t, os.MkdirAll(filepath.Dir(p), 0o750), "mkdir")
	//plumblint:ignore repowrite a test writing its own t.TempDir() folder, never a user repository
	storetest.NoErr(t, os.WriteFile(p, []byte(content), 0o600), "write")
}

// openNT opens a daemon on a plain git folder whose agent instruction file names five scripts, with the summary at
// 18:00 so the quiet start does not use it up. enabled is the master switch the person has set.
func openNT(t *testing.T, enabled bool) *ntEnv {
	t.Helper()
	root := daemontest.PlainFolder(t)
	var b strings.Builder
	b.WriteString("# Agent instructions\n\nBefore you commit, run these checks.\n\n")
	for i := 1; i <= ntScripts; i++ {
		fmt.Fprintf(&b, "- Run `tools/check%d.sh`.\n", i)
		ntWrite(t, root, fmt.Sprintf("tools/check%d.sh", i), "#!/bin/sh\nexit 0\n")
	}
	ntWrite(t, root, "CLAUDE.md", b.String())
	ntGit(t, root, "init", "-q", "-b", "main")
	ntGit(t, root, "add", ".")
	ntGit(t, root, "commit", "-q", "-m", "first")
	cfg := daemontest.Config(t, testsupport.DataDir(t))
	cfg.Location = time.UTC
	cfg.NotificationEvery = time.Hour // the test runs the checks itself
	d := daemontest.OpenDaemon(t, cfg)
	rt, err := d.Register(t.Context(), root)
	storetest.NoErr(t, err, "Register")
	daemontest.WaitIdle(t, rt)
	clk, ok := cfg.Clock.(*storetest.Clock)
	if !ok {
		t.Fatalf("clock %T", cfg.Clock)
	}
	e := &ntEnv{d: d, rt: rt, root: root, clock: clk, ev: d.Events().Listen(gen.TopicNotifications, "")}
	t.Cleanup(e.ev.Close)
	e.set(t, cs.ScopeService, "", cs.NotificationsSummaryTime, "18:00")
	e.set(t, cs.ScopeService, "", cs.NotificationsEnabled, enabled)
	return e
}

func (e *ntEnv) set(t *testing.T, scope cs.Scope, repoID, key string, value any) {
	t.Helper()
	v, err := e.d.Settings(t.Context(), scope, repoID)
	storetest.NoErr(t, err, "Settings")
	_, err = e.d.UpdateSettings(t.Context(), scope, repoID, []cs.Change{{Key: key, Value: value}}, v.Revision)
	storetest.NoErr(t, err, "UpdateSettings")
}

// breakScript removes script n in a commit and re-checks the repository, so the instruction file's reference to it
// is dead (one new High finding).
func (e *ntEnv) breakScript(t *testing.T, n int) {
	t.Helper()
	ntGit(t, e.root, "rm", "-q", fmt.Sprintf("tools/check%d.sh", n))
	ntGit(t, e.root, "commit", "-q", "-m", fmt.Sprintf("drop check %d", n))
	_, err := e.rt.Reconcile(t.Context())
	storetest.NoErr(t, err, "Reconcile")
	daemontest.WaitIdle(t, e.rt)
}

func (e *ntEnv) next(t *testing.T) *gen.NotificationPosted {
	t.Helper()
	select {
	case ev, ok := <-e.ev.C():
		if !ok {
			t.Fatal("notifications listener closed")
		}
		p, ok := ev.Data.(*gen.NotificationPosted)
		if !ok {
			t.Fatalf("event %s %T", ev.Kind, ev.Data)
		}
		storetest.NoErr(t, p.Validate(), "posted notification")
		return p
	case <-time.After(daemontest.WaitDeadline):
		t.Fatal("no notification within the deadline")
		return nil
	}
}

func (e *ntEnv) none(t *testing.T) {
	t.Helper()
	select {
	case ev := <-e.ev.C():
		p, _ := ev.Data.(*gen.NotificationPosted)
		t.Fatalf("unexpected notification %+v", p)
	default:
	}
}

func (e *ntEnv) today(t *testing.T) []gen.NotificationPosted {
	t.Helper()
	got, err := e.d.NotificationsToday(t.Context())
	storetest.NoErr(t, err, "NotificationsToday")
	return got
}

// TestNotificationsCapsHoldAcrossADay: five source-of-truth breaks an hour or more apart in one repository post two
// alerts (the per-repository daily limit); the other three wait and the 18:00 summary says so, once.
func TestNotificationsCapsHoldAcrossADay(t *testing.T) {
	e := openNT(t, true)
	for n := 1; n <= 2; n++ {
		e.clock.Advance(70 * time.Minute) // clear of the one-alert-per-rule-per-hour limit
		e.breakScript(t, n)
		p := e.next(t)
		if p.Category != gen.NotificationCategorySourceOfTruthBroken || p.Interruption != gen.InterruptionActive || p.RepoID != e.rt.ID().String() {
			t.Fatalf("break %d: %+v", n, p)
		}
		e.none(t)
	}
	for n := 3; n <= ntScripts; n++ {
		e.clock.Advance(70 * time.Minute)
		e.breakScript(t, n)
		e.d.CheckNotifications(t.Context())
		e.none(t) // over the day's limit for this repository: nothing is posted
	}
	if got := e.today(t); len(got) != 2 {
		t.Fatalf("today holds %d notifications, want the 2 alerts: %+v", len(got), got)
	}

	// Move to the summary time (18:00 UTC) on the same day.
	now := e.clock.Now().UTC()
	at := time.Date(now.Year(), now.Month(), now.Day(), 18, 0, 0, 0, time.UTC)
	if at.After(now) {
		e.clock.Advance(at.Sub(now))
	} else if now.Hour() >= 18 {
		t.Skipf("the simulated day passed 18:00 (%s): the five breaks do not fit one day", now)
	}
	e.d.CheckNotifications(t.Context())
	p := e.next(t)
	if p.Category != gen.NotificationCategoryDailySummary || p.Interruption != gen.InterruptionPassive {
		t.Fatalf("want the daily summary, got %+v", p)
	}
	if !strings.Contains(p.Body, "3 alerts waited for this summary") {
		t.Fatalf("the summary does not carry the three held-back alerts: %q", p.Body)
	}
	e.d.CheckNotifications(t.Context()) // one summary a day
	e.none(t)
}

// TestNotificationsOffAndMuted: with the master switch off nothing is posted (not even the summary); with it on, a
// muted repository posts nothing and its day is not summarised.
func TestNotificationsOffAndMuted(t *testing.T) {
	e := openNT(t, false)
	e.clock.Advance(2 * time.Hour)
	e.breakScript(t, 1)
	e.d.CheckNotifications(t.Context())
	e.clock.Advance(9 * time.Hour)
	e.d.CheckNotifications(t.Context())
	e.none(t)
	if got := e.today(t); len(got) != 0 {
		t.Fatalf("master switch off, today: %+v", got)
	}

	// Mute first: turning notifications on re-checks at once, and a due summary would include the repository.
	e.set(t, cs.ScopeRepo, e.rt.ID().String(), cs.NotificationsMuted, true)
	e.set(t, cs.ScopeService, "", cs.NotificationsEnabled, true)
	e.clock.Advance(26 * time.Hour)
	e.breakScript(t, 2)
	e.d.CheckNotifications(t.Context())
	e.none(t)
	if got := e.today(t); len(got) != 0 {
		t.Fatalf("muted repository, today: %+v", got)
	}
}

// TestNotificationsActivitySeesHookSession: the activity topic's source shows a session from the hook's first event
// and moves it to ended on the last.
func TestNotificationsActivitySeesHookSession(t *testing.T) {
	env := daemontest.OpenPlain(t)
	spool := filepath.Join(env.Config.DataDir, "spool")
	storetest.NoErr(t, os.MkdirAll(spool, 0o700), "spool dir")
	now := env.Daemon.Clock().Now().UnixMilli()
	write := func(at int64, body string) {
		line := fmt.Sprintf(`{"v":1,"t":%d,"event":{"session_id":"nt-1","cwd":%q,%s}}`+"\n", at, env.Root, body)
		f, err := os.OpenFile(filepath.Join(spool, "2026-11-28.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		storetest.NoErr(t, err, "open spool")
		defer f.Close()
		_, err = f.WriteString(line)
		storetest.NoErr(t, err, "write spool")
	}
	write(now-2000, `"hook_event_name":"SessionStart"`)
	live, _, err := env.Daemon.AgentActivity(t.Context(), "", nil)
	if err != nil || len(live) != 1 || live[0].SessionID != "nt-1" || !live[0].Live {
		t.Fatalf("after the start hook: %+v %v", live, err)
	}
	write(now-1000, `"hook_event_name":"SessionEnd","reason":"clear"`)
	live, ended, err := env.Daemon.AgentActivity(t.Context(), "", []string{"nt-1"})
	if err != nil || len(live) != 0 || len(ended) != 1 || ended[0].Live || ended[0].EndedAt.IsZero() {
		t.Fatalf("after the end hook: live=%+v ended=%+v %v", live, ended, err)
	}
}
