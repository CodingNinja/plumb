package daemon_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/change"
	"plumb.app/backend/internal/daemon"
	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/testsupport"
	"plumb.app/backend/internal/testsupport/m3env"
	"plumb.app/backend/internal/testsupport/perfwarn"
)

const fixture = "entropy-small/telltale"

// coldBudget is §16's cold-index budget for all docs parsed and links resolved (5k docs: 20 s); telltale is far
// smaller, so this only warns (PO rule 2026-11-25).
const coldBudget = 20 * time.Second

func defaultDocuments(t *testing.T, r kit.Repo) []store.SnapshotDocumentRecord {
	t.Helper()
	snap, err := kit.ResolveScope(t.Context(), r, gen.Scope{RepoID: r.ID().String(), Kind: gen.ScopeKindDefault})
	if err != nil {
		t.Fatalf("resolve default scope: %v", err)
	}
	docs, _, err := r.Readers().Documents.SnapshotDocuments(t.Context(), snap.Key, store.Page{Limit: store.MaxLimit})
	if err != nil {
		t.Fatalf("SnapshotDocuments: %v", err)
	}
	return docs
}

func readme(t *testing.T) core.RepoPath {
	t.Helper()
	p, err := core.ParseRepoPath("README.md")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestColdIndexReachesIdleWithDocuments(t *testing.T) {
	env := daemontest.Open(t, fixture)
	perfwarn.Check(t, "daemon.cold-index-telltale", env.Elapsed, coldBudget)
	st := env.Repo.Status()
	if st.State != kit.StateIdle || st.IndexedAt.IsZero() || st.LastError != "" {
		t.Fatalf("status after cold index = %+v, want idle with IndexedAt", st)
	}
	if c := env.Repo.Counters(); c.Runs != 1 || c.Failed != 0 {
		t.Fatalf("pipeline counters = %+v, want one completed run", c)
	}
	if n := len(defaultDocuments(t, env.Repo)); n == 0 {
		t.Fatal("no documents in the default snapshot after the cold index")
	}
	// The runtime serves the repository through kit.Runtime.
	var rt kit.Runtime = env.Daemon
	repos, _, err := rt.Repos(t.Context(), store.Page{})
	if err != nil || len(repos) != 1 || repos[0].ID() != env.Repo.ID() {
		t.Fatalf("Repos = %d repos, %v; want the registered one", len(repos), err)
	}
	got, err := rt.Repo(t.Context(), env.Repo.ID().String())
	if err != nil || got.Record().RootPath != env.Root {
		t.Fatalf("Repo = %v, %v; want root %s", got, err, env.Root)
	}
	if _, err := rt.Repo(t.Context(), "not-an-id"); !errors.Is(err, kit.ErrRepoMissing) {
		t.Fatalf("Repo(bad id) err = %v, want ErrRepoMissing", err)
	}
	if _, _, err := env.Repo.Source().ReadFile(t.Context(), env.Root, readme(t)); err != nil {
		t.Fatalf("Source().ReadFile(README.md): %v", err)
	}
	// Registering the same folder again (also through a symlink) returns the running runtime.
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(env.Root, link); err != nil {
		t.Fatal(err)
	}
	again, err := env.Daemon.Register(t.Context(), link)
	if err != nil || again != env.Repo {
		t.Fatalf("Register(same path) = %p, %v; want the running runtime %p", again, err, env.Repo)
	}
	if repos, _, _ := rt.Repos(t.Context(), store.Page{}); len(repos) != 1 {
		t.Fatalf("Repos after re-registering = %d, want 1", len(repos))
	}
}

func TestReopenDoesNotRerunCold(t *testing.T) {
	env := daemontest.OpenWith(t, fixture, daemontest.Options{Selector: m3env.NewFakeSelector()})
	before := len(defaultDocuments(t, env.Repo))
	again := env.Reopen(t)
	if c := again.Repo.Counters(); c.Runs != 0 || c.Failed != 0 {
		t.Fatalf("pipeline counters after reopen = %+v, want no run (cold index not repeated)", c)
	}
	if st := again.Repo.Status(); st.State != kit.StateIdle {
		t.Fatalf("status after reopen = %+v, want idle", st)
	}
	if after := len(defaultDocuments(t, again.Repo)); after != before {
		t.Fatalf("documents after reopen = %d, want %d", after, before)
	}
	// A reconcile job runs on the queue and leaves the index as it was.
	id, err := again.Repo.Reconcile(t.Context())
	if err != nil || id == "" {
		t.Fatalf("Reconcile = %q, %v", id, err)
	}
	daemontest.WaitIdle(t, again.Repo)
	if c := again.Repo.Counters(); c.Runs != 1 {
		t.Fatalf("pipeline counters after reconcile = %+v, want one run", c)
	}
	if err := again.Repo.SetWatching(t.Context(), true); !errors.Is(err, daemon.ErrNoWatcher) {
		t.Fatalf("SetWatching without live updates err = %v, want ErrNoWatcher", err)
	}
}

func TestDataDirInsideRepoRefused(t *testing.T) {
	root := daemontest.SandboxCopy(t, fixture)
	// Register refuses a repository that contains the data directory.
	d := daemontest.OpenDaemon(t, daemontest.Config(t, filepath.Join(root, "plumb-data")))
	if _, err := d.Register(t.Context(), root); !errors.Is(err, daemon.ErrDataDirInRepo) {
		t.Fatalf("Register(repo containing the data dir) err = %v, want ErrDataDirInRepo", err)
	}
	if repos, _, _ := d.Repos(t.Context(), store.Page{}); len(repos) != 0 {
		t.Fatalf("Repos = %d, want none registered", len(repos))
	}
	// Open refuses a data directory that was moved into a registered repository.
	outside := testsupport.DataDir(t)
	cfg := daemontest.Config(t, outside)
	cfg.Selector = m3env.NewFakeSelector()
	d2 := daemontest.OpenDaemon(t, cfg)
	if _, err := d2.Register(t.Context(), root); err != nil {
		t.Fatalf("Register: %v", err)
	}
	if err := d2.Close(); err != nil {
		t.Fatal(err)
	}
	inside := filepath.Join(root, "moved-data")
	if err := os.Rename(outside, inside); err != nil {
		t.Fatal(err)
	}
	cfg.DataDir = inside
	if d3, err := daemon.Open(t.Context(), cfg); !errors.Is(err, daemon.ErrDataDirInRepo) {
		if d3 != nil {
			_ = d3.Close()
		}
		t.Fatalf("Open(data dir inside a registered repo) err = %v, want ErrDataDirInRepo", err)
	}
}

func TestCloseWithRunningJobReturns(t *testing.T) {
	root := daemontest.SandboxCopy(t, fixture)
	sel := m3env.NewFakeSelector()
	started := make(chan struct{})
	var once sync.Once
	sel.Adapter.OnExtract = func(ctx context.Context, _ core.RepoPath) {
		once.Do(func() { close(started) })
		<-ctx.Done() // hold the cold index until Close cancels it
	}
	cfg := daemontest.Config(t, testsupport.DataDir(t))
	cfg.Selector = sel
	d, err := daemon.Open(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	rt, err := d.Register(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(daemontest.IndexDeadline):
		t.Fatalf("the cold index did not reach extraction within %s (status %+v)", daemontest.IndexDeadline, rt.Status())
	}
	if st := rt.Status(); st.State != kit.StateIndexing {
		t.Fatalf("status while extracting = %+v, want indexing", st)
	}
	var jobErr error
	jobDone := make(chan struct{})
	if _, err := rt.Enqueue(t.Context(), change.Job{Kind: change.Deep, Lane: change.P2}, func(err error) { jobErr = err; close(jobDone) }); err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	closed := make(chan error, 1)
	go func() { closed <- d.Close() }()
	select {
	case err := <-closed:
		if err != nil {
			t.Fatalf("Close: %v", err)
		}
	case <-time.After(daemontest.WaitDeadline):
		t.Fatalf("Close with a running job did not return within %s", daemontest.WaitDeadline)
	}
	<-jobDone
	if !errors.Is(jobErr, daemon.ErrClosed) {
		t.Fatalf("queued job outcome = %v, want ErrClosed", jobErr)
	}
	if _, err := rt.Reconcile(t.Context()); !errors.Is(err, daemon.ErrClosed) {
		t.Fatalf("Reconcile after Close err = %v, want ErrClosed", err)
	}
	if _, err := d.Register(t.Context(), root); !errors.Is(err, daemon.ErrClosed) {
		t.Fatalf("Register after Close err = %v, want ErrClosed", err)
	}
}

func TestOfflineRepository(t *testing.T) {
	root := daemontest.SandboxCopy(t, fixture)
	cfg := daemontest.Config(t, testsupport.DataDir(t))
	cfg.Selector = m3env.NewFakeSelector()
	d := daemontest.OpenDaemon(t, cfg)
	rt, err := d.Register(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	daemontest.WaitIdle(t, rt)
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}
	d2 := daemontest.OpenDaemon(t, cfg)
	rt2 := d2.Runtime(rt.ID())
	ctx, cancel := context.WithTimeout(t.Context(), daemontest.IndexDeadline)
	defer cancel()
	st, err := rt2.Wait(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if st.State != kit.StateOffline || st.LastError != daemon.ReasonRepoMissing {
		t.Fatalf("status of a deleted repository = %+v, want offline with %q", st, daemon.ReasonRepoMissing)
	}
	if _, _, err := rt2.Source().ReadFile(t.Context(), root, readme(t)); !errors.Is(err, kit.ErrRepoMissing) {
		t.Fatalf("offline Source().ReadFile err = %v, want ErrRepoMissing", err)
	}
	// The index still serves what was indexed.
	if n := len(defaultDocuments(t, rt2)); n == 0 {
		t.Fatal("offline repository's index serves no documents")
	}
}

// A cold index of a daemon repository runs progressively: the cold job leaves the source tiers as queued jobs of their
// own, Wait covers them, and the versions are recorded only after the last one (so a reopen runs nothing).
func TestColdIndexIsProgressiveAndTheSymbolTiersFollow(t *testing.T) {
	env := daemontest.Open(t, fixture)
	c := env.Repo.Counters()
	if c.Runs != 1 || c.SymbolTiers == 0 || c.Publishes < 3 {
		t.Fatalf("counters = %+v, want one run, symbol tiers after it and several publishes (stages)", c)
	}
	if again := env.Reopen(t); again.Repo.Counters().Runs != 0 || again.Repo.Counters().SymbolTiers != 0 {
		t.Fatalf("a reopen after the last tier ran %+v, want no cold index", again.Repo.Counters())
	}
}

// The index is not idle while source tiers are pending: exactly one idle event, after the last tier.
func TestIdleIsAnnouncedOnlyAfterTheLastSymbolTier(t *testing.T) {
	root := daemontest.SandboxCopy(t, fixture)
	d := daemontest.OpenDaemon(t, daemontest.Config(t, testsupport.DataDir(t)))
	rt, err := d.Register(t.Context(), root)
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	l := d.Events().Listen(gen.TopicIndexProgress, rt.ID().String())
	defer l.Close()
	daemontest.WaitIdle(t, rt)
	if c := rt.Counters(); c.SymbolTiers == 0 {
		t.Fatalf("counters = %+v, want symbol tiers after the cold run", c)
	}
	idle := 0
	for drained := false; !drained; {
		select {
		case ev := <-l.C():
			if ev.Kind == gen.EventKindIndexIdleV1 {
				idle++
			}
		default:
			drained = true
		}
	}
	if idle != 1 {
		t.Fatalf("%d idle events, want exactly one after the last symbol tier", idle)
	}
}
