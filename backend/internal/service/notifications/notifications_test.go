package notifications_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	cs "plumb.app/backend/internal/core/settings"
	"plumb.app/backend/internal/daemon"
	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/protocol/dispatch"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/protocol/session"
	"plumb.app/backend/internal/service/findings"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/service/notifications"
	"plumb.app/backend/internal/store/infra"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport"
)

// TestNotificationsTopicOnTheRealDaemon subscribes to notifications on the real daemon, through a session: the
// snapshot is today's list, and a notification.posted.v1 follows for each trigger kind and the daily summary, which
// carries the alert the quiet start held back and the NEEDS YOU count of the findings area.
func TestNotificationsTopicOnTheRealDaemon(t *testing.T) {
	root := repoWithScript(t)
	cfg := daemontest.Config(t, testsupport.DataDir(t))
	cfg.Location, cfg.NotificationEvery = time.UTC, time.Hour
	clk, ok := cfg.Clock.(*storetest.Clock)
	if !ok {
		t.Fatalf("clock %T", cfg.Clock)
	}
	d := daemontest.OpenDaemon(t, cfg)
	rt, err := d.Register(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	daemontest.WaitIdle(t, rt)
	set(t, d, cs.NotificationsSummaryTime, "18:00")
	set(t, d, cs.NotificationsEnabled, true)

	var contribs []kit.Contribution
	for _, f := range slices.Concat(notifications.Contributions(), findings.Contributions()) {
		contribs = append(contribs, f())
	}
	cat, err := kit.NewCatalogue(d, contribs...)
	if err != nil {
		t.Fatal(err)
	}
	cl := serve(t, cat)
	f := cl.subscribe("s1", string(gen.TopicNotifications), `{}`)
	if today, _ := f.Result["snapshot"].(map[string]any)["today"].([]any); len(today) != 0 {
		t.Fatalf("snapshot before anything happened: %v", f.Result)
	}
	sub, _ := f.Result["sub"].(string)
	id := rt.ID().String()

	// 1: the instruction file names a script a commit deleted.
	git(t, root, "rm", "-q", "tools/check.sh")
	git(t, root, "commit", "-q", "-m", "drop the check script")
	if _, err := rt.Reconcile(t.Context()); err != nil {
		t.Fatal(err)
	}
	daemontest.WaitIdle(t, rt)
	ev := cl.waitEvent(sub)
	if ev.Params.Data["category"] != string(gen.NotificationCategorySourceOfTruthBroken) || ev.Params.Data["repo_id"] != id {
		t.Fatalf("broken instruction: %v", ev.Params.Data)
	}

	// 2 in the quiet start rolls into the summary; at 18:00 the summary says so, with what needs the person.
	seedGate(t, d, id, "s1", clk.Now())
	d.CheckNotifications(t.Context())
	clk.Advance(9 * time.Hour)
	d.CheckNotifications(t.Context())
	ev = cl.waitEvent(sub)
	body, _ := ev.Params.Data["body"].(string)
	if ev.Params.Data["category"] != string(gen.NotificationCategoryDailySummary) ||
		!strings.Contains(body, "1 alert waited for this summary") || !strings.Contains(body, "1 needs you") {
		t.Fatalf("summary: %v", ev.Params.Data)
	}

	// A new subscriber's snapshot is today's list, oldest first.
	f = cl.subscribe("s2", string(gen.TopicNotifications), `{}`)
	var snap gen.NotificationsSnapshot
	raw, _ := json.Marshal(f.Result["snapshot"])
	if err := json.Unmarshal(raw, &snap); err != nil {
		t.Fatal(err)
	}
	if err := snap.Validate(); err != nil {
		t.Fatal(err)
	}
	if len(snap.Today) != 2 || snap.Today[0].Category != gen.NotificationCategorySourceOfTruthBroken ||
		snap.Today[1].Category != gen.NotificationCategoryDailySummary {
		t.Fatalf("snapshot: %+v", snap.Today)
	}

	// 3 and 2 after the quiet start.
	clk.Advance(8 * 24 * time.Hour)
	d.CheckNotifications(t.Context()) // that day's summary, if anything changed, goes first
	seedProposal(t, d, id, "p1", clk.Now())
	d.CheckNotifications(t.Context())
	seedGate(t, d, id, "s2", clk.Now())
	d.CheckNotifications(t.Context())
	var got []string
	for len(got) < 2 {
		ev = cl.waitEvent(sub)
		if c, _ := ev.Params.Data["category"].(string); c != string(gen.NotificationCategoryDailySummary) {
			got = append(got, c)
		}
	}
	if want := []string{string(gen.NotificationCategoryDejaVu), string(gen.NotificationCategorySessionDocDebt)}; !slices.Equal(got, want) {
		t.Fatalf("after the quiet start: %v, want %v", got, want)
	}
}

func set(t *testing.T, d *daemon.Daemon, key string, value any) {
	t.Helper()
	v, err := d.Settings(t.Context(), cs.ScopeService, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.UpdateSettings(t.Context(), cs.ScopeService, "", []cs.Change{{Key: key, Value: value}}, v.Revision); err != nil {
		t.Fatal(err)
	}
}

// seedGate stores a doc-debt gate result as the documentation gate does when a session ends.
func seedGate(t *testing.T, d *daemon.Daemon, repoID, session string, at time.Time) {
	t.Helper()
	if err := d.Files().Ledger().Update(t.Context(), func(tx *infra.Tx) error {
		_, err := tx.Exec(`INSERT INTO gate_results (repo_id, session_id, at, status, source_changed, docs_changed, impacted_docs)
			VALUES (?, ?, ?, 'warn', 6, 0, '[]')`, repoID, session, at.UnixMilli())
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

// seedProposal stores an agent proposal that resembles a rejected decision, as the knowledge write tools do.
func seedProposal(t *testing.T, d *daemon.Daemon, repoID, id string, at time.Time) {
	t.Helper()
	prior := `[{"kind":"decision","id":"d2","status":"rejected","title":"Use GraphQL","similarity":0.8,"original_reasoning":"too slow","sources":[],"match_basis":"lexical","guidance":"g"}]`
	if err := d.Files().Ledger().Update(t.Context(), func(tx *infra.Tx) error {
		_, err := tx.Exec(`INSERT INTO proposals (id, repo_id, session_id, origin, kind, payload, payload_sha256, prior_matches,
			status, created_at, org_id) VALUES (?, ?, 's9', 'agent', 'decision', '{"title":"Switch to GraphQL"}', 'x', ?, 'pending', ?, 'local')`,
			id, repoID, prior, at.UnixMilli())
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

// repoWithScript is a git repository whose agent instruction file names a script.
func repoWithScript(t *testing.T) string {
	t.Helper()
	root := daemontest.PlainFolder(t)
	for rel, text := range map[string]string{
		"CLAUDE.md":      "# Agent instructions\n\nBefore you commit, run `tools/check.sh`.\n",
		"tools/check.sh": "#!/bin/sh\nexit 0\n",
	} {
		p := filepath.Join(root, filepath.FromSlash(rel))
		//plumblint:ignore repowrite a test writing its own t.TempDir() folder, never a user repository
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		//plumblint:ignore repowrite a test writing its own t.TempDir() folder, never a user repository
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git(t, root, "init", "-q", "-b", "main")
	git(t, root, "add", ".")
	git(t, root, "commit", "-q", "-m", "first")
	return root
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// The session harness: an in-memory connection to a session serving the catalogue's topics.

type conn struct {
	in     chan session.Frame
	out    chan []byte
	closed chan struct{}
	once   sync.Once
}

var errClosed = errors.New("closed")

func (c *conn) Read(ctx context.Context) (session.Frame, error) {
	select {
	case f := <-c.in:
		return f, nil
	case <-c.closed:
		return session.Frame{}, errClosed
	case <-ctx.Done():
		return session.Frame{}, ctx.Err()
	}
}

func (c *conn) Write(ctx context.Context, data []byte) error {
	select {
	case c.out <- data:
		return nil
	case <-c.closed:
		return errClosed
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (*conn) Ping(context.Context) error { return nil }

func (c *conn) Close(gen.CloseCode, string) error {
	c.once.Do(func() { close(c.closed) })
	return nil
}

func (c *conn) Abort() error { return c.Close(0, "") }

type frame struct {
	ID     string         `json:"id"`
	Method string         `json:"method"`
	Result map[string]any `json:"result"`
	Params struct {
		Sub  string         `json:"sub"`
		Kind string         `json:"kind"`
		Data map[string]any `json:"data"`
	} `json:"params"`
	Error map[string]any `json:"error"`
}

type client struct {
	t *testing.T
	c *conn
}

const helloMsg = `{"jsonrpc":"2.0","id":"h","method":"session.hello","params":{"client":{"name":"t","version":"1","platform":"t","build":"1"},"auth":{"kind":"peer"},"want":{"ops_version":"plumb.v1.0","features":[]},"capabilities":[]}}`

func serve(t *testing.T, cat *kit.Catalogue) *client {
	t.Helper()
	cfg := &session.Config{
		Server:     gen.ServerInfo{Version: "t", Build: "t", Protocol: gen.ProtocolVersion},
		AuthKind:   gen.AuthKindPeer,
		Principal:  gen.Principal{SubjectID: "user:local", Kind: gen.PrincipalKindUser, Display: "t", OrgID: "local"},
		Account:    gen.Account{SubjectID: "user:local", Display: "t", Org: gen.AccountOrg{ID: "local", Name: "Personal", Plan: "unlimited"}, BillingState: gen.BillingStateNone},
		Authorizer: dispatch.LocalOwner{SubjectID: "user:local", OrgID: "local"},
		Topics:     cat.Topics(),
	}
	c := &conn{in: make(chan session.Frame), out: make(chan []byte, 256), closed: make(chan struct{})}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		session.Run(ctx, cfg, c)
	}()
	t.Cleanup(func() {
		cancel()
		_ = c.Close(0, "")
		<-done
	})
	cl := &client{t: t, c: c}
	cl.send(helloMsg)
	if f := cl.recv(); f.Result == nil {
		t.Fatalf("hello: %+v", f)
	}
	return cl
}

func (cl *client) send(msg string) {
	cl.t.Helper()
	select {
	case cl.c.in <- session.Frame{Data: []byte(msg)}:
	case <-time.After(daemontest.WaitDeadline):
		cl.t.Fatalf("send %s: not read", msg)
	}
}

func (cl *client) recv() frame {
	cl.t.Helper()
	select {
	case data := <-cl.c.out:
		var f frame
		if err := json.Unmarshal(data, &f); err != nil {
			cl.t.Fatalf("decode %s: %v", data, err)
		}
		return f
	case <-time.After(daemontest.WaitDeadline):
		cl.t.Fatal("no frame from the server within the deadline")
		return frame{}
	}
}

func (cl *client) subscribe(id, topic, params string) frame {
	cl.t.Helper()
	cl.send(`{"jsonrpc":"2.0","id":"` + id + `","method":"subscribe","params":{"topic":"` + topic + `","params":` + params + `}}`)
	for {
		f := cl.recv()
		if f.ID == id {
			if f.Result == nil {
				cl.t.Fatalf("subscribe %s: %+v", topic, f)
			}
			return f
		}
	}
}

// waitEvent returns the next notification.posted.v1 of sub; events of other subscriptions are skipped.
func (cl *client) waitEvent(sub string) frame {
	cl.t.Helper()
	for {
		f := cl.recv()
		if f.Method == gen.MethodSubEvent && f.Params.Sub == sub {
			if f.Params.Kind != string(gen.EventKindNotificationPostedV1) {
				cl.t.Fatalf("event kind %s", f.Params.Kind)
			}
			return f
		}
	}
}
