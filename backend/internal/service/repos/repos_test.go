package repos_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/daemon"
	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/protocol/dispatch"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/protocol/session"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/service/repos"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/testsupport"
)

const fixture = "entropy-small/telltale"

// deadline bounds waits for something that must happen; waits return as soon as it did (lessons rule 9).
// deadline is a hang deadline, not a timing budget: a cold index with real derive under -race takes about 85 s on a
// loaded machine.
const deadline = 5 * time.Minute

type harness struct {
	t   *testing.T
	env *daemontest.Env
	cat *kit.Catalogue
}

func catalogue(t *testing.T, d *daemon.Daemon, extra ...kit.Contribution) *kit.Catalogue {
	t.Helper()
	var contribs []kit.Contribution
	for _, f := range repos.Contributions() {
		contribs = append(contribs, f())
	}
	cat, err := kit.NewCatalogue(d, append(contribs, extra...)...)
	if err != nil {
		t.Fatal(err)
	}
	return cat
}

func newHarness(t *testing.T, extra ...kit.Contribution) *harness {
	t.Helper()
	env := daemontest.Open(t, fixture)
	return &harness{t: t, env: env, cat: catalogue(t, env.Daemon, extra...)}
}

// call runs one op and decodes its result into out; it also checks that the result validates against the types.
func (h *harness) call(method string, params map[string]any, out interface{ Validate() error }) error {
	h.t.Helper()
	raw, err := json.Marshal(params)
	if err != nil {
		h.t.Fatal(err)
	}
	res, err := h.cat.Ops()[method](h.t.Context(), &gen.Principal{}, func(v any) error { return json.Unmarshal(raw, v) })
	if err != nil {
		return err
	}
	b, err := json.Marshal(res)
	if err != nil {
		h.t.Fatal(err)
	}
	if err := json.Unmarshal(b, out); err != nil {
		h.t.Fatalf("%s result: %v", method, err)
	}
	if err := out.Validate(); err != nil {
		h.t.Fatalf("%s result does not validate: %v", method, err)
	}
	return nil
}

func (h *harness) id() string { return h.env.Repo.ID().String() }

func (h *harness) list() gen.ReposListResult {
	h.t.Helper()
	var res gen.ReposListResult
	if err := h.call(gen.MethodReposList, map[string]any{}, &res); err != nil {
		h.t.Fatalf("repos.list: %v", err)
	}
	return res
}

func (h *harness) summary(kind string) gen.ReposSummary {
	h.t.Helper()
	var res gen.ReposSummary
	scope := map[string]any{"repo_id": h.id(), "kind": kind}
	if err := h.call(gen.MethodReposSummary, map[string]any{"scope": scope}, &res); err != nil {
		h.t.Fatalf("repos.summary: %v", err)
	}
	return res
}

func (h *harness) scopes(query string) gen.ScopesListResult {
	h.t.Helper()
	var res gen.ScopesListResult
	if err := h.call(gen.MethodScopesList, map[string]any{"repo_id": h.id(), "query": query}, &res); err != nil {
		h.t.Fatalf("scopes.list: %v", err)
	}
	return res
}

func (h *harness) git(dir string, args ...string) {
	h.t.Helper()
	full := append([]string{"-c", "user.name=Test Author", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false"}, args...)
	cmd := exec.CommandContext( //nolint:gosec // G204: the test's own git binary and fixed arguments
		h.t.Context(), h.env.Config.Git.Path, full...)
	cmd.Dir = dir
	cmd.Env = h.env.Config.GitEnviron()
	if out, err := cmd.CombinedOutput(); err != nil {
		h.t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

// documents counts the documents of the default snapshot straight from the index.
func (h *harness) documents(key store.SnapshotKey) int64 {
	h.t.Helper()
	var n int64
	for page := (store.Page{}).Normalize(); ; {
		rows, next, err := h.env.Repo.Readers().Documents.SnapshotDocuments(h.t.Context(), key, page)
		if err != nil {
			h.t.Fatal(err)
		}
		n += int64(len(rows))
		if next == "" {
			return n
		}
		page.Cursor = next
	}
}

func (h *harness) defaultKey() store.SnapshotKey {
	h.t.Helper()
	snaps, _, err := h.env.Repo.Index().Snapshots(h.t.Context(), store.Page{})
	if err != nil {
		h.t.Fatal(err)
	}
	for i := range snaps {
		if snaps[i].Default {
			return snaps[i].Key
		}
	}
	h.t.Fatal("no default snapshot")
	return store.SnapshotKey{}
}

func TestListAndSummaryCountsEqualTheIndex(t *testing.T) {
	h := newHarness(t)
	res := h.list()
	if len(res.Repos) != 1 {
		t.Fatalf("repos = %d, want 1", len(res.Repos))
	}
	row := res.Repos[0]
	want := h.documents(h.defaultKey())
	if want == 0 {
		t.Fatal("the fixture has no documents")
	}
	if row.RepoID != h.id() || row.Name != h.env.Repo.Record().DisplayName || row.LocalRoot != h.env.Root {
		t.Errorf("row identity = %+v", row)
	}
	if row.State != gen.RepoStateReady || row.Health != gen.RepoHealthUnknown || row.DefaultBranch == "" || row.LastIndexedAt.IsZero() {
		t.Errorf("row = %+v, want ready, unknown health, a default branch and an indexed time", row)
	}
	if row.TopItem != nil || row.LiveSession != nil || !slices.Equal(row.NotComputed, []string{"needs_you_count"}) {
		t.Errorf("row engine fields = %+v, want absent and needs_you_count not computed", row)
	}

	for _, kind := range []string{"default", "working_tree"} {
		s := h.summary(kind)
		if s.Counts.Documents != want || s.MenuBar.Documents != want {
			t.Errorf("%s: documents = %d / %d, want %d (the index's)", kind, s.Counts.Documents, s.MenuBar.Documents, want)
		}
		if s.Index.Activity != gen.IndexActivityIdle || s.WatchingPaused || s.CompanionConnected {
			t.Errorf("%s: footer %+v paused %v companion %v", kind, s.Index, s.WatchingPaused, s.CompanionConnected)
		}
		for _, name := range []string{"today", "findings", "conflicts", "agents_live"} {
			if !slices.Contains(s.Counts.NotComputed, name) {
				t.Errorf("%s: %s not named in counts.not_computed %v", kind, name, s.Counts.NotComputed)
			}
		}
		if slices.Contains(s.Counts.NotComputed, "documents") || slices.Contains(s.MenuBar.NotComputed, "documents") {
			t.Errorf("%s: documents is computed but named not computed", kind)
		}
	}
}

// counter is a SummaryCounter standing in for the engines.
type counter struct{ kit.Provider }

func (counter) CountSummary(_ context.Context, _ kit.Repo, _ store.Snapshot, s *gen.ReposSummary) error { //nolint:gocritic // hugeParam: the SummaryCounter interface passes the snapshot by value.
	s.Counts.Today, s.Counts.Findings = 4, 9
	s.Counts.NotComputed = slices.DeleteFunc(s.Counts.NotComputed, func(n string) bool { return n == "today" || n == "findings" })
	return nil
}

func (counter) CountRow(_ context.Context, _ kit.Repo, row *gen.RepoRow) error {
	row.NeedsYouCount, row.Health = 4, gen.RepoHealthNeedsYou
	row.NotComputed = nil
	return nil
}

func TestSummaryCounterFillsWhatItCounts(t *testing.T) {
	h := newHarness(t, counter{kit.Provider{Pack: kit.CorePack, Version: "1", Kind: kit.KindSummaryCounter, ID: "test"}})
	row := h.list().Repos[0]
	if row.NeedsYouCount != 4 || row.Health != gen.RepoHealthNeedsYou || len(row.NotComputed) != 0 {
		t.Errorf("row = %+v, want the counter's", row)
	}
	s := h.summary("default")
	if s.Counts.Today != 4 || s.Counts.Findings != 9 || slices.Contains(s.Counts.NotComputed, "today") || !slices.Contains(s.Counts.NotComputed, "conflicts") {
		t.Errorf("counts = %+v", s.Counts)
	}
}

func TestScopesListShowsDefaultBranchAndWorktree(t *testing.T) {
	// The default policy (index.worktrees=recent) leaves out a worktree whose last commit is older than 14 days by the
	// daemon's clock, and the test clock is fixed (storetest.Epoch): ask for every worktree, which is what this tests.
	t.Setenv("PLUMB_SETTING_INDEX_WORKTREES", "all")
	h := newHarness(t)
	base := h.scopes("")
	if base.DefaultBranch == "" || base.Current.Kind != gen.ScopeKindDefault || base.Current.Name != base.DefaultBranch {
		t.Fatalf("current %+v default %q", base.Current, base.DefaultBranch)
	}
	if len(base.Scopes) == 0 || base.Scopes[0].Scope.Kind != gen.ScopeKindDefault || base.Scopes[0].NotInMain != nil {
		t.Fatalf("scopes = %+v, want the default first, with nothing Not yet in main", base.Scopes)
	}

	wt := filepath.Join(filepath.Dir(h.env.Root), "telltale-feature")
	h.git(h.env.Root, "worktree", "add", "-b", "wt-branch", wt)
	if err := os.WriteFile(filepath.Join(wt, "docs-feature-note.md"), []byte("# Feature note\n\nOnly in the worktree.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := h.env.Repo.Reconcile(t.Context()); err != nil {
		t.Fatal(err)
	}
	daemontest.WaitIdle(t, h.env.Repo)

	res := h.scopes("")
	var found *gen.ScopeRow
	for i := range res.Scopes {
		if res.Scopes[i].Scope.Kind == gen.ScopeKindWorktree {
			found = &res.Scopes[i]
		}
	}
	if found == nil {
		t.Fatalf("no worktree scope in %+v", res.Scopes)
	}
	if found.Label != "telltale-feature" || found.NotInMain == nil || found.NotInMain.Docs < 1 || found.HeadCommit == "" {
		t.Fatalf("worktree row = %+v (not in main %+v)", found, found.NotInMain)
	}
	if !slices.Contains(found.NotInMain.NotComputed, "findings") {
		t.Errorf("not_in_main.not_computed = %v, want findings named", found.NotInMain.NotComputed)
	}
	if q := h.scopes("telltale-feat"); len(q.Scopes) != 1 || q.Scopes[0].Label != "telltale-feature" {
		t.Errorf("query by name = %+v", q.Scopes)
	}
	if q := h.scopes("zzz-nothing"); len(q.Scopes) != 0 {
		t.Errorf("query without match = %+v", q.Scopes)
	}
	// The worktree scope resolves to a snapshot whose summary counts its documents.
	var s gen.ReposSummary
	scope := map[string]any{"repo_id": h.id(), "kind": "worktree", "name": found.Scope.Name}
	if err := h.call(gen.MethodReposSummary, map[string]any{"scope": scope}, &s); err != nil {
		t.Fatalf("repos.summary of the worktree: %v", err)
	}
	if s.Counts.Documents < found.NotInMain.Docs {
		t.Errorf("worktree documents %d < not in main %d", s.Counts.Documents, found.NotInMain.Docs)
	}
}

func TestScopesPaging(t *testing.T) {
	h := newHarness(t)
	h.git(h.env.Root, "branch", "other")
	if _, err := h.env.Repo.Reconcile(t.Context()); err != nil {
		t.Fatal(err)
	}
	daemontest.WaitIdle(t, h.env.Repo)
	var seen []string
	cursor := ""
	for range 10 {
		var res gen.ScopesListResult
		params := map[string]any{"repo_id": h.id(), "limit": 1}
		if cursor != "" {
			params["cursor"] = cursor
		}
		if err := h.call(gen.MethodScopesList, params, &res); err != nil {
			t.Fatal(err)
		}
		for _, s := range res.Scopes {
			seen = append(seen, s.Label)
		}
		if cursor = res.NextCursor; cursor == "" {
			break
		}
	}
	all := h.scopes("")
	if len(seen) != len(all.Scopes) || len(seen) == 0 {
		t.Errorf("paged %v, whole list has %d scopes", seen, len(all.Scopes))
	}
	var bad gen.ScopesListResult
	if err := h.call(gen.MethodScopesList, map[string]any{"repo_id": h.id(), "cursor": "nonsense"}, &bad); err == nil {
		t.Error("a foreign cursor was accepted")
	}
}

func TestErrors(t *testing.T) {
	h := newHarness(t)
	var s gen.ReposSummary
	err := h.call(gen.MethodReposSummary, map[string]any{"scope": map[string]any{"repo_id": "no-such-repo", "kind": "default"}}, &s)
	var rpc *gen.RPCError
	if !errors.As(err, &rpc) || rpc.Data == nil || rpc.Data.PlumbCode != gen.PlumbCodeRepoMissing {
		t.Errorf("unknown repo: %v, want repo_missing", err)
	}
	err = h.call(gen.MethodReposSummary, map[string]any{"scope": map[string]any{"repo_id": h.id(), "kind": "commit", "commit": "abc"}}, &s)
	if err == nil {
		t.Error("scope commit was served")
	}
	var w gen.ReconcileResult
	if err := h.call(gen.MethodReposReconcile, map[string]any{"repo_id": "no-such-repo", "_meta": map[string]any{"idempotency_key": "k"}}, &w); err == nil {
		t.Error("reconcile of an unknown repo succeeded")
	}
}

func TestReconcileQueuesAJobAndRepeatsAreIdempotent(t *testing.T) {
	h := newHarness(t)
	params := map[string]any{"repo_id": h.id(), "_meta": map[string]any{"idempotency_key": "rec-1"}}
	var a, b gen.ReconcileResult
	if err := h.call(gen.MethodReposReconcile, params, &a); err != nil {
		t.Fatal(err)
	}
	if err := h.call(gen.MethodReposReconcile, params, &b); err != nil {
		t.Fatal(err)
	}
	if a.JobID == "" || a != b {
		t.Errorf("job ids %q and %q, want the same (idempotency key)", a.JobID, b.JobID)
	}
	daemontest.WaitIdle(t, h.env.Repo)
}

// liveHarness is a harness whose daemon watches (so watching can be paused) and whose catalogue can be rebuilt over
// a reopened daemon.
func liveHarness(t *testing.T) *harness {
	t.Helper()
	root := daemontest.SandboxCopy(t, fixture)
	cfg := daemontest.Config(t, testsupport.DataDir(t))
	cfg.Watch = daemon.Live(daemon.LiveOptions{Clock: clock.System{}})
	d := daemontest.OpenDaemon(t, cfg)
	rt, err := d.Register(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	daemontest.WaitIdle(t, rt)
	env := &daemontest.Env{Daemon: d, Repo: rt, Root: root, Config: cfg}
	return &harness{t: t, env: env, cat: catalogue(t, d)}
}

func (h *harness) setWatching(paused bool, repoID, key string) (gen.WatchingResult, error) {
	h.t.Helper()
	params := map[string]any{"paused": paused, "_meta": map[string]any{"idempotency_key": key}}
	if repoID != "" {
		params["repo_id"] = repoID
	}
	var res gen.WatchingResult
	err := h.call(gen.MethodReposSetWatching, params, &res)
	return res, err
}

func TestPauseAndResumeRoundTripAndSurviveAReopen(t *testing.T) {
	h := liveHarness(t)
	res, err := h.setWatching(true, h.id(), "p1")
	if err != nil || !res.Paused || !slices.Equal(res.RepoIds, []string{h.id()}) {
		t.Fatalf("pause = %+v, %v", res, err)
	}
	row := h.list().Repos[0]
	if row.State != gen.RepoStatePaused || row.Health != gen.RepoHealthPaused {
		t.Errorf("row after pause = %+v", row)
	}
	if s := h.summary("default"); !s.WatchingPaused || s.Index.Activity != gen.IndexActivityPaused {
		t.Errorf("summary after pause: paused %v, footer %+v", s.WatchingPaused, s.Index)
	}

	// Reopen without daemontest's idle wait: the repository is paused, not idle.
	if err := h.env.Daemon.Close(); err != nil {
		t.Fatal(err)
	}
	d := daemontest.OpenDaemon(t, h.env.Config)
	rt := d.Runtime(h.env.Repo.ID())
	if rt == nil {
		t.Fatal("repository not running after the reopen")
	}
	ctx, cancel := context.WithTimeout(t.Context(), daemontest.IndexDeadline)
	defer cancel()
	if st, err := rt.Wait(ctx); err != nil || st.State != kit.StatePaused {
		t.Fatalf("status after the reopen = %+v, %v; want paused", st, err)
	}
	env := &daemontest.Env{Daemon: d, Repo: rt, Root: h.env.Root, Config: h.env.Config}
	h2 := &harness{t: t, env: env, cat: catalogue(t, env.Daemon)}
	if row := h2.list().Repos[0]; row.State != gen.RepoStatePaused {
		t.Fatalf("row after a reopen = %+v, want paused (the state is kept)", row)
	}

	// All repositories at once (no repo_id) resumes the same way.
	res, err = h2.setWatching(false, "", "r1")
	if err != nil || res.Paused || !slices.Equal(res.RepoIds, []string{h2.id()}) {
		t.Fatalf("resume = %+v, %v", res, err)
	}
	daemontest.WaitIdle(t, h2.env.Repo)
	if row := h2.list().Repos[0]; row.State != gen.RepoStateReady {
		t.Errorf("row after resume = %+v", row)
	}
}

func TestSetWatchingWithoutLiveUpdatesIsUnavailable(t *testing.T) {
	h := newHarness(t)
	_, err := h.setWatching(true, h.id(), "x")
	var rpc *gen.RPCError
	if !errors.As(err, &rpc) || rpc.Data == nil || rpc.Data.PlumbCode != gen.PlumbCodeUnavailable {
		t.Errorf("err = %v, want unavailable", err)
	}
}

// conn is an in-memory session connection.
type conn struct {
	in     chan session.Frame
	out    chan []byte
	closed chan struct{}
	once   sync.Once
}

func newConn() *conn {
	return &conn{in: make(chan session.Frame), out: make(chan []byte, 256), closed: make(chan struct{})}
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
		Kind string         `json:"kind"`
		Data map[string]any `json:"data"`
	} `json:"params"`
	Error map[string]any `json:"error"`
}

func (c *conn) send(t *testing.T, msg string) {
	t.Helper()
	select {
	case c.in <- session.Frame{Data: []byte(msg)}:
	case <-c.closed:
		t.Fatalf("send: connection closed")
	case <-time.After(deadline):
		t.Fatalf("send: not read within %s", deadline)
	}
}

func (c *conn) recv(t *testing.T) frame {
	t.Helper()
	select {
	case data := <-c.out:
		var f frame
		if err := json.Unmarshal(data, &f); err != nil {
			t.Fatalf("decode %s: %v", data, err)
		}
		return f
	case <-time.After(deadline):
		t.Fatalf("no frame within %s", deadline)
		return frame{}
	}
}

// serve runs a session over the catalogue's topics and completes the handshake.
func (h *harness) serve() *conn {
	t := h.t
	t.Helper()
	cfg := &session.Config{
		Server:     gen.ServerInfo{Version: "t", Build: "t", Protocol: gen.ProtocolVersion},
		AuthKind:   gen.AuthKindPeer,
		Principal:  gen.Principal{SubjectID: "user:local", Kind: gen.PrincipalKindUser, Display: "t", OrgID: "local"},
		Account:    gen.Account{SubjectID: "user:local", Display: "t", Org: gen.AccountOrg{ID: "local", Name: "Personal", Plan: "unlimited"}, BillingState: gen.BillingStateNone},
		Authorizer: dispatch.LocalOwner{SubjectID: "user:local", OrgID: "local"},
		Topics:     h.cat.Topics(),
	}
	c := newConn()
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
	c.send(t, `{"jsonrpc":"2.0","id":"h","method":"session.hello","params":{"client":{"name":"t","version":"1","platform":"t","build":"1"},"auth":{"kind":"peer"},"want":{"ops_version":"plumb.v1.0","features":[]},"capabilities":[]}}`)
	if f := c.recv(t); f.Result == nil {
		t.Fatalf("hello: %+v", f)
	}
	return c
}

// subscribe subscribes to topic and returns the snapshot.
func subscribe(t *testing.T, c *conn, id, topic, params string) map[string]any {
	t.Helper()
	c.send(t, fmt.Sprintf(`{"jsonrpc":"2.0","id":%q,"method":"subscribe","params":{"topic":%q,"params":%s}}`, id, topic, params))
	f := c.recv(t)
	if f.ID != id || f.Result == nil {
		t.Fatalf("subscribe %s: %+v", topic, f)
	}
	snap, ok := f.Result["snapshot"].(map[string]any)
	if !ok {
		t.Fatalf("subscribe %s: no snapshot in %+v", topic, f.Result)
	}
	return snap
}

// await receives frames until every wanted event has arrived (events of two subscriptions come in no fixed order):
// want maps an event kind to what its data must satisfy.
func await(t *testing.T, c *conn, want map[string]func(map[string]any) bool) {
	t.Helper()
	for len(want) > 0 {
		f := c.recv(t)
		if f.Method != gen.MethodSubEvent {
			continue
		}
		if match, ok := want[f.Params.Kind]; ok && match(f.Params.Data) {
			delete(want, f.Params.Kind)
		}
	}
}

func TestTopicsFollowAReconcileAndAPause(t *testing.T) {
	h := liveHarness(t)
	id := h.id()
	c := h.serve()

	snap := subscribe(t, c, "s1", "repos", `{}`)
	if rows, _ := snap["repos"].([]any); len(rows) != 1 {
		t.Fatalf("repos snapshot = %+v", snap)
	}
	sum := subscribe(t, c, "s2", "repos.summary", fmt.Sprintf(`{"scope":{"repo_id":%q,"kind":"default"}}`, id))
	if counts, _ := sum["counts"].(map[string]any); counts["documents"] == nil {
		t.Fatalf("repos.summary snapshot = %+v", sum)
	}
	if run := subscribe(t, c, "s3", "index.progress", `{}`); len(run["running"].([]any)) != 0 {
		t.Fatalf("index.progress snapshot = %+v, want nothing running", run)
	}

	var rec gen.ReconcileResult
	if err := h.call(gen.MethodReposReconcile, map[string]any{"repo_id": id, "_meta": map[string]any{"idempotency_key": "t1"}}, &rec); err != nil {
		t.Fatal(err)
	}
	isRepo := func(d map[string]any) bool { return d["repo_id"] == id }
	await(t, c, map[string]func(map[string]any) bool{"index.progress.v1": isRepo, "index.idle.v1": isRepo})
	daemontest.WaitIdle(t, h.env.Repo)

	if _, err := h.setWatching(true, id, "t2"); err != nil {
		t.Fatal(err)
	}
	await(t, c, map[string]func(map[string]any) bool{
		"repo.updated.v1":         func(d map[string]any) bool { return d["repo_id"] == id && d["state"] == "paused" },
		"repo.summary.updated.v1": func(d map[string]any) bool { return d["watching_paused"] == true },
	})
}

// A merged, clean worktree is not indexed (lead-85), but the Scope menu still lists it, after the normal rows, as
// "merged" with nothing new, so it does not silently vanish (a worktree with its own documents stays a normal row:
// TestScopesListShowsDefaultBranchAndWorktree).
func TestScopesListShowsMergedCleanWorktreeAsMerged(t *testing.T) {
	// The default policy (index.worktrees=recent) leaves out a worktree whose last commit is older than 14 days by the
	// daemon's clock, and the test clock is fixed (storetest.Epoch): ask for every worktree, which is what this tests.
	t.Setenv("PLUMB_SETTING_INDEX_WORKTREES", "all")
	h := newHarness(t)
	parent := filepath.Dir(h.env.Root)
	clean := filepath.Join(parent, "telltale-merged")
	h.git(h.env.Root, "worktree", "add", "-b", "merged-branch", clean)
	if _, err := h.env.Repo.Reconcile(t.Context()); err != nil {
		t.Fatal(err)
	}
	daemontest.WaitIdle(t, h.env.Repo)

	res := h.scopes("")
	var merged []gen.ScopeRow
	last := -1
	for i, row := range res.Scopes {
		switch {
		case row.State == gen.ScopeRowStateMerged:
			merged = append(merged, row)
			if last < 0 {
				last = i
			}
		case row.Scope.Kind == gen.ScopeKindWorktree:
			t.Errorf("unexpected normal worktree row %+v", row)
		}
	}
	if len(merged) != 1 || merged[0].Label != "telltale-merged" || merged[0].Scope.Kind != gen.ScopeKindWorktree || merged[0].NotInMain != nil {
		t.Fatalf("merged rows = %+v, want the one clean worktree, nothing new", merged)
	}
	// Merged rows come after every indexed row; only the branches and worktrees Plumb has not indexed (not_indexed, on
	// demand, b2-31) may follow them.
	for i, row := range res.Scopes {
		if i < last && row.State == gen.ScopeRowStateNotIndexed {
			t.Errorf("a not-indexed row (%s) sits before the merged row", row.Label)
		}
		if i > last && row.State != gen.ScopeRowStateNotIndexed {
			t.Errorf("row %d (%s, state %s) follows the merged row: want only not-indexed rows after it", i, row.Label, row.State)
		}
	}
	if q := h.scopes("telltale-merged"); len(q.Scopes) != 1 || q.Scopes[0].State != gen.ScopeRowStateMerged {
		t.Errorf("query by name = %+v", q.Scopes)
	}
}

// With the main checkout on a feature branch, repos.scopes says the checked-out scope is the working copy and
// names the branch; on the default branch the current scope is the default branch, as before.
func TestScopesListNamesTheCheckedOutBranch(t *testing.T) {
	h := newHarness(t)
	def := h.scopes("")
	if def.Current.Kind != gen.ScopeKindDefault {
		t.Fatalf("on the default branch current = %+v", def.Current)
	}
	h.git(h.env.Root, "checkout", "-b", "feature/x")
	if _, err := h.env.Repo.Reconcile(t.Context()); err != nil {
		t.Fatal(err)
	}
	daemontest.WaitIdle(t, h.env.Repo)
	res := h.scopes("")
	if res.Current.Kind != gen.ScopeKindWorkingTree || res.Current.Name != "feature/x" {
		t.Fatalf("on feature/x current = %+v, want the working copy named feature/x", res.Current)
	}
	if res.DefaultBranch != def.DefaultBranch {
		t.Errorf("default branch changed from %q to %q", def.DefaultBranch, res.DefaultBranch)
	}
}
