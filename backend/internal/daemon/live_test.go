package daemon_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/daemon"
	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
	"plumb.app/backend/internal/testsupport"
	"plumb.app/backend/internal/watch"
)

// liveRepo makes a small git repository with two markdown files and one commit, outside any data directory.
func liveRepo(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	write(t, root, "README.md", "# Live\n\nThe first version.\n")
	write(t, root, "docs/guide.md", "# Guide\n\nHow to use it.\n")
	testsupport.ScratchGit(t, root, "init", "-q", "-b", "main")
	testsupport.ScratchGit(t, root, "add", ".")
	testsupport.ScratchGit(t, root, "-c", "user.name=T", "-c", "user.email=t@example.com", "-c", "core.fsmonitor=false",
		"commit", "-q", "-m", "first")
	return root
}

func write(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	//plumblint:ignore repowrite the test edits its own sandbox repository, as a user would
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// liveEnv runs a daemon with live updates over a fresh liveRepo and waits until the cold index and the launch
// reconcile are done.
func liveEnv(t *testing.T) *daemontest.Env {
	t.Helper()
	if err := watch.Default().Available(); err != nil {
		t.Skipf("no watch backend in this build: %v", err)
	}
	root := liveRepo(t)
	cfg := daemontest.Config(t, testsupport.DataDir(t))
	// The stores keep the fixed test clock; the planner's debounce needs time that moves.
	cfg.Watch = daemon.Live(daemon.LiveOptions{Clock: clock.System{}})
	d := daemontest.OpenDaemon(t, cfg)
	rt, err := d.Register(t.Context(), root)
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	daemontest.WaitIdle(t, rt)
	return &daemontest.Env{Daemon: d, Repo: rt, Root: root, Config: cfg}
}

// head is the index feed's head.
func head(t *testing.T, rt kit.Repo) store.Cursor {
	t.Helper()
	c, err := rt.Readers().Feed.Head(t.Context())
	if err != nil {
		t.Fatalf("feed head: %v", err)
	}
	return c
}

// waitContent waits (daemontest.WaitDeadline, returning as soon as it arrives) for the index feed to record new
// extracted content after from: the sign that an edited file was re-indexed. The feed's Wait wakes it.
func waitContent(t *testing.T, rt kit.Repo, from store.Cursor) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), daemontest.WaitDeadline)
	defer cancel()
	feed := rt.Readers().Feed
	cur := from
	for {
		if err := feed.Wait(ctx, cur); err != nil {
			t.Fatalf("no re-indexed content in the feed within %s: %v", daemontest.WaitDeadline, err)
		}
		changes, next, err := feed.Since(ctx, store.Page{Cursor: cur, Limit: store.MaxLimit})
		if err != nil {
			t.Fatalf("feed Since: %v", err)
		}
		for i := range changes {
			if changes[i].EntityKind == recindex.EntityContent && changes[i].Op == store.OpUpsert {
				return
			}
		}
		cur = next
	}
}

func checkpoint(t *testing.T, rt kit.Repo) uint64 {
	t.Helper()
	cp, _, err := rt.Index().Checkpoint(t.Context())
	if err != nil {
		t.Fatalf("Checkpoint: %v", err)
	}
	return cp.EventID
}

func TestLiveEditReindexesAndStoresTheCheckpoint(t *testing.T) {
	env := liveEnv(t)
	replay := watch.Default().Capabilities().Replay
	if replay && checkpoint(t, env.Repo) == 0 {
		t.Fatal("no watcher checkpoint stored after the launch reconcile")
	}
	from := head(t, env.Repo)
	runs := env.Repo.Counters().Runs
	write(t, env.Root, "README.md", "# Live\n\nThe second version, edited while watched.\n")
	waitContent(t, env.Repo, from)
	daemontest.WaitIdle(t, env.Repo)
	if got := env.Repo.Counters().Runs; got <= runs {
		t.Fatalf("pipeline runs %d after the edit, want more than %d", got, runs)
	}
}

func TestLivePauseSurvivesRestartAndResumeCatchesUp(t *testing.T) {
	env := liveEnv(t)
	if err := env.Repo.SetWatching(t.Context(), true); err != nil {
		t.Fatalf("SetWatching(paused): %v", err)
	}
	if st := env.Repo.Status(); st.State != kit.StatePaused {
		t.Fatalf("status after pause = %+v, want paused", st)
	}
	// Edited while paused and while the daemon is down: nothing indexes it yet.
	write(t, env.Root, "docs/guide.md", "# Guide\n\nEdited while watching was paused.\n")
	if err := env.Daemon.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	again := daemontest.OpenDaemon(t, env.Config).Runtime(env.Repo.ID())
	if again == nil {
		t.Fatal("repository not running after the restart")
	}
	ctx, cancel := context.WithTimeout(t.Context(), daemontest.IndexDeadline)
	defer cancel()
	if st, err := again.Wait(ctx); err != nil || st.State != kit.StatePaused {
		t.Fatalf("status after restart = %+v, %v; want paused (the state is kept in the ledger)", st, err)
	}
	if c := again.Counters(); c.Runs != 0 {
		t.Fatalf("pipeline runs after a paused restart = %d, want none", c.Runs)
	}
	from := head(t, again)
	if err := again.SetWatching(t.Context(), false); err != nil {
		t.Fatalf("SetWatching(resumed): %v", err)
	}
	// Resuming replays from the stored checkpoint (or reconciles when replay is impossible): the edit is indexed.
	waitContent(t, again, from)
	if st := daemontest.WaitIdle(t, again); st.State != kit.StateIdle {
		t.Fatalf("status after resume = %+v, want idle", st)
	}
	if err := again.SetWatching(t.Context(), false); err != nil {
		t.Fatalf("SetWatching(resumed) again: %v", err)
	}
}
