package daemon_test

import (
	"context"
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
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport"
)

// notifyEnv is a daemon on a plain folder whose agent instruction file names a script, with the notification checks
// left to the test (the scheduler's tick is an hour) and days in UTC.
type notifyEnv struct {
	d     *daemon.Daemon
	rt    *daemon.RepoRuntime
	root  string
	clock *storetest.Clock
	ev    kit.Listener
}

const instructions = "# Agent instructions\n\nBefore you commit, run `tools/check.sh`. Read the [guide](docs/guide.md) first.\n"

func openNotify(t *testing.T) *notifyEnv {
	t.Helper()
	root := daemontest.PlainFolder(t)
	writeFile(t, root, "CLAUDE.md", instructions)
	writeFile(t, root, "tools/check.sh", "#!/bin/sh\nexit 0\n")
	notifyGit(t, root, "init", "-q", "-b", "main")
	notifyGit(t, root, "add", ".")
	notifyGit(t, root, "commit", "-q", "-m", "first")
	cfg := daemontest.Config(t, testsupport.DataDir(t))
	cfg.Location = time.UTC
	cfg.NotificationEvery = time.Hour
	d := daemontest.OpenDaemon(t, cfg)
	rt, err := d.Register(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	daemontest.WaitIdle(t, rt)
	clk, ok := cfg.Clock.(*storetest.Clock)
	if !ok {
		t.Fatalf("clock %T", cfg.Clock)
	}
	e := &notifyEnv{d: d, rt: rt, root: root, clock: clk, ev: d.Events().Listen(gen.TopicNotifications, "")}
	t.Cleanup(e.ev.Close)
	e.set(t, cs.ScopeService, "", cs.NotificationsSummaryTime, "18:00")
	e.set(t, cs.ScopeService, "", cs.NotificationsEnabled, true) // off until the person allows notifications
	return e
}

func (e *notifyEnv) set(t *testing.T, scope cs.Scope, repoID, key string, value any) {
	t.Helper()
	v, err := e.d.Settings(t.Context(), scope, repoID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.d.UpdateSettings(t.Context(), scope, repoID, []cs.Change{{Key: key, Value: value}}, v.Revision); err != nil {
		t.Fatal(err)
	}
}

func writeFile(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	//plumblint:ignore repowrite a test writing its own t.TempDir() folder, never a user repository
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	//plumblint:ignore repowrite a test writing its own t.TempDir() folder, never a user repository
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// next returns the next notification posted, failing after the deadline.
func (e *notifyEnv) next(t *testing.T) *gen.NotificationPosted {
	t.Helper()
	select {
	case ev, ok := <-e.ev.C():
		if !ok {
			t.Fatal("notifications listener closed")
		}
		p, ok := ev.Data.(*gen.NotificationPosted)
		if !ok || ev.Kind != gen.EventKindNotificationPostedV1 {
			t.Fatalf("event %s %T", ev.Kind, ev.Data)
		}
		if err := p.Validate(); err != nil {
			t.Fatalf("posted notification is invalid: %v", err)
		}
		return p
	case <-time.After(daemontest.WaitDeadline):
		t.Fatal("no notification within the deadline")
		return nil
	}
}

// none checks that nothing more was posted.
func (e *notifyEnv) none(t *testing.T) {
	t.Helper()
	select {
	case ev := <-e.ev.C():
		p, _ := ev.Data.(*gen.NotificationPosted)
		t.Fatalf("unexpected notification %+v", p)
	default:
	}
}

// gitIn runs git in dir with an isolated configuration.
func notifyGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// breakReference deletes, in a commit, the script the instruction file names, and re-checks the repository.
func (e *notifyEnv) breakReference(t *testing.T) {
	t.Helper()
	notifyGit(t, e.root, "rm", "-q", "tools/check.sh")
	notifyGit(t, e.root, "commit", "-q", "-m", "drop the check script")
	if _, err := e.rt.Reconcile(t.Context()); err != nil {
		t.Fatal(err)
	}
	daemontest.WaitIdle(t, e.rt)
}

// seedGate stores a gate result as the documentation gate does when a session ends (as-03 writes these rows).
func (e *notifyEnv) seedGate(t *testing.T, session, status, impacted string) {
	t.Helper()
	at := e.clock.Now().UnixMilli()
	if err := e.d.Files().Ledger().Update(t.Context(), func(tx *infra.Tx) error {
		_, err := tx.Exec(`INSERT INTO gate_results (repo_id, session_id, at, status, source_changed, docs_changed, impacted_docs)
			VALUES (?, ?, ?, ?, 6, 0, ?)`, e.rt.ID().String(), session, at, status, impacted)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

// seedProposal stores an agent proposal with its prior matches, as the knowledge write tools do.
func (e *notifyEnv) seedProposal(t *testing.T, id, title, prior string) {
	t.Helper()
	if err := e.d.Files().Ledger().Update(t.Context(), func(tx *infra.Tx) error {
		_, err := tx.Exec(`INSERT INTO proposals (id, repo_id, session_id, origin, kind, payload, payload_sha256, prior_matches,
			status, created_at, org_id) VALUES (?, ?, 's9', 'agent', 'decision', ?, 'x', ?, 'pending', ?, 'local')`,
			id, e.rt.ID().String(), `{"title":"`+title+`"}`, prior, e.clock.Now().UnixMilli())
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func (e *notifyEnv) guideUID(t *testing.T) string {
	t.Helper()
	snap, err := kit.ResolveScope(t.Context(), e.rt, gen.Scope{RepoID: e.rt.ID().String(), Kind: gen.ScopeKindDefault})
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"docs/guide.md"} {
		docs, _, err := e.rt.Readers().Documents.SnapshotDocuments(t.Context(), snap.Key, store.Page{Limit: store.MaxLimit})
		if err != nil {
			t.Fatal(err)
		}
		for i := range docs {
			if docs[i].Path.String() == rel {
				return docs[i].Doc.String()
			}
		}
	}
	t.Fatal("docs/guide.md is not indexed")
	return ""
}

func today(t *testing.T, d *daemon.Daemon) []gen.NotificationPosted {
	t.Helper()
	got, err := d.NotificationsToday(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// TestNotificationTriggersPolicyAndSummary drives the three real-time categories and the daily summary through the
// real daemon: a broken agent instruction alerts even in the quiet start; doc debt in the quiet start waits for the
// summary, which says so; after the quiet start déjà vu and doc debt alert, and the hourly limit per rule holds the
// next doc debt back for the following summary.
func TestNotificationTriggersPolicyAndSummary(t *testing.T) {
	e := openNotify(t)
	id := e.rt.ID().String()

	// Category 1: the instruction file now names a script that is gone (observed, High): active, even in the quiet
	// start, linked to the Today item of the finding.
	e.breakReference(t)
	p := e.next(t)
	if p.Category != gen.NotificationCategorySourceOfTruthBroken || p.Interruption != gen.InterruptionActive || p.RepoID != id {
		t.Fatalf("broken instruction: %+v", p)
	}
	if !strings.Contains(p.Body, "CLAUDE.md") || p.Target.FindingID == "" || !strings.HasPrefix(p.Target.URL, "plumb://repo/"+id+"/today/finding:") {
		t.Fatalf("broken instruction body/target: %q %+v", p.Body, p.Target)
	}
	e.none(t)

	// Category 2 in the quiet start: refused, it rolls into the summary. A pass gate never alerts. At the summary
	// time (18:00 local) the summary says an alert waited for it.
	e.seedGate(t, "s1", "pass", `[]`)
	e.seedGate(t, "s2", "warn", `[{"doc_id":"`+e.guideUID(t)+`","via_paths":["src/main.go"]}]`)
	e.d.CheckNotifications(t.Context())
	e.none(t)
	e.clock.Advance(9 * time.Hour)
	e.d.CheckNotifications(t.Context())
	p = e.next(t)
	if p.Category != gen.NotificationCategoryDailySummary || p.Interruption != gen.InterruptionPassive {
		t.Fatalf("want the daily summary, got %+v", p)
	}
	if !strings.Contains(p.Body, "1 alert waited for this summary") {
		t.Fatalf("summary does not carry the alert the quiet start held back: %q", p.Body)
	}
	e.none(t)
	if got := today(t, e.d); len(got) != 2 || got[0].Category != gen.NotificationCategorySourceOfTruthBroken {
		t.Fatalf("today: %+v", got)
	}
	e.d.CheckNotifications(t.Context()) // once a day: nothing more
	e.none(t)

	// After the quiet start: déjà vu and doc debt alert (passive).
	e.clock.Advance(8 * 24 * time.Hour)
	e.d.CheckNotifications(t.Context()) // that day's summary (or its skip) first
	for {
		select {
		case ev := <-e.ev.C():
			if q, _ := ev.Data.(*gen.NotificationPosted); q == nil || q.Category != gen.NotificationCategoryDailySummary {
				t.Fatalf("want only a summary, got %+v", ev.Data)
			}
			continue
		default:
		}
		break
	}
	e.seedProposal(t, "p_other", "Keep REST", `[{"kind":"decision","id":"d1","status":"superseded","title":"Old","similarity":0.9,"original_reasoning":"x","sources":[],"match_basis":"lexical","guidance":"g"}]`)
	e.seedProposal(t, "p_again", "Switch to GraphQL", `[{"kind":"decision","id":"d2","status":"rejected","title":"Use GraphQL","similarity":0.8,"original_reasoning":"too slow","sources":[],"match_basis":"lexical","guidance":"g"}]`)
	e.d.CheckNotifications(t.Context())
	p = e.next(t)
	if p.Category != gen.NotificationCategoryDejaVu || p.Interruption != gen.InterruptionPassive || p.Target.URL != "plumb://proposal/p_again" {
		t.Fatalf("deja vu: %+v", p)
	}
	if !strings.Contains(p.Body, "Use GraphQL") || !strings.Contains(p.Body, "Switch to GraphQL") {
		t.Fatalf("deja vu body: %q", p.Body)
	}
	e.none(t)

	e.seedGate(t, "s3", "warn", `[{"doc_id":"`+e.guideUID(t)+`","via_paths":["src/main.go"]}]`)
	e.d.CheckNotifications(t.Context())
	p = e.next(t)
	if p.Category != gen.NotificationCategorySessionDocDebt || p.Interruption != gen.InterruptionPassive {
		t.Fatalf("doc debt: %+v", p)
	}
	if !strings.Contains(p.Body, "docs/guide.md") {
		t.Fatalf("doc debt body does not name the document: %q", p.Body)
	}

	// The same rule within the hour: held back, and the next day's summary carries it.
	e.seedGate(t, "s4", "warn", `[]`)
	e.d.CheckNotifications(t.Context())
	e.none(t)
	e.clock.Advance(24 * time.Hour)
	e.d.CheckNotifications(t.Context())
	p = e.next(t)
	if p.Category != gen.NotificationCategoryDailySummary || !strings.Contains(p.Body, "1 alert waited for this summary") {
		t.Fatalf("next summary: %+v", p)
	}
	if got := today(t, e.d); len(got) != 1 {
		t.Fatalf("today after midnight holds only that day's: %+v", got)
	}
}

// TestNotificationOffAndMutedRepository: with the master switch off nothing is posted, not even the summary; a muted
// repository's alerts wait in Today and are left out of the summary, so a day with nothing else is not summarised.
func TestNotificationOffAndMutedRepository(t *testing.T) {
	e := openNotify(t)
	id := e.rt.ID().String()
	e.set(t, cs.ScopeService, "", cs.NotificationsEnabled, false)
	e.breakReference(t)
	e.d.CheckNotifications(t.Context())
	e.none(t)

	e.set(t, cs.ScopeService, "", cs.NotificationsEnabled, true)
	e.set(t, cs.ScopeRepo, id, cs.NotificationsMuted, true)
	e.clock.Advance(8 * 24 * time.Hour)
	e.seedGate(t, "s1", "warn", `[]`)
	e.d.CheckNotifications(t.Context())
	e.none(t)
	if got := today(t, e.d); len(got) != 0 {
		t.Fatalf("today: %+v", got)
	}
}
