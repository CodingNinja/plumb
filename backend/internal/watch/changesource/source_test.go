//go:build darwin && cgo

package changesource_test

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"plumb.app/backend/internal/core/change"
	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/watch"
	"plumb.app/backend/internal/watch/changesource"
)

func realTempDir(t *testing.T) string {
	t.Helper()
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// newRepoDir makes a root with a .git directory (the common dir) and returns both.
func newRepoDir(t *testing.T) (root, common string) {
	t.Helper()
	root = filepath.Join(realTempDir(t), "repo")
	common = filepath.Join(root, ".git")
	if err := os.MkdirAll(common, 0o700); err != nil {
		t.Fatal(err)
	}
	return root, common
}

func newSource() *changesource.Source { return &changesource.Source{Clock: clock.System{}} }

func watchTarget(t *testing.T, src *changesource.Source, tg *change.Target) change.Subscription {
	t.Helper()
	sub, err := src.Watch(t.Context(), *tg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sub.Close() })
	time.Sleep(200 * time.Millisecond) // the FSEvents stream needs about 200 ms to arm (m0b-04)
	return sub
}

func write(t *testing.T, p string) {
	t.Helper()
	if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// collect gathers jobs until done reports true, failing after 10 s.
func collect(t *testing.T, sub change.Subscription, what string, done func([]change.Job) bool) []change.Job {
	t.Helper()
	var jobs []change.Job
	deadline := time.After(10 * time.Second)
	for !done(jobs) {
		select {
		case j, ok := <-sub.Jobs():
			if !ok {
				t.Fatalf("jobs closed before %s; got %+v", what, jobs)
			}
			jobs = append(jobs, j)
		case <-deadline:
			t.Fatalf("timed out waiting for %s; got %+v", what, jobs)
		}
	}
	return jobs
}

func fastPaths(jobs []change.Job) []string {
	var out []string
	for _, j := range jobs {
		if j.Kind != change.Fast || j.Lane != change.P1 {
			continue
		}
		for _, p := range j.Paths {
			out = append(out, p.String())
		}
	}
	slices.Sort(out)
	return out
}

func hasKind(jobs []change.Job, k change.JobKind) bool {
	return slices.ContainsFunc(jobs, func(j change.Job) bool { return j.Kind == k })
}

func TestCreateAndRenameGiveJobs(t *testing.T) {
	root, common := newRepoDir(t)
	sub := watchTarget(t, newSource(), &change.Target{Repo: testRepo, Roots: []string{root}, CommonDir: common})

	write(t, filepath.Join(root, "a.md"))
	jobs := collect(t, sub, "a.md", func(js []change.Job) bool { return slices.Contains(fastPaths(js), "a.md") })
	if jobs[0].Worktree != root || jobs[0].Repo != testRepo {
		t.Errorf("job = %+v, want worktree %s repo testRepo", jobs[0], root)
	}

	if err := os.Rename(filepath.Join(root, "a.md"), filepath.Join(root, "b.md")); err != nil {
		t.Fatal(err)
	}
	collect(t, sub, "rename", func(js []change.Job) bool { return slices.Contains(fastPaths(js), "b.md") })
}

func TestGitMetadataSignalGivesJob(t *testing.T) {
	root, common := newRepoDir(t)
	sub := watchTarget(t, newSource(), &change.Target{Repo: testRepo, Roots: []string{root}, CommonDir: common})
	write(t, filepath.Join(common, "HEAD"))
	collect(t, sub, "git_metadata", func(js []change.Job) bool { return hasKind(js, change.GitMetadata) })
}

func TestSymlinkedRootIsResolved(t *testing.T) {
	root, common := newRepoDir(t)
	link := filepath.Join(realTempDir(t), "link")
	if err := os.Symlink(root, link); err != nil {
		t.Fatal(err)
	}
	sub := watchTarget(t, newSource(), &change.Target{Repo: testRepo, Roots: []string{link}, CommonDir: filepath.Join(link, ".git")})
	_ = common
	write(t, filepath.Join(root, "a.md"))
	jobs := collect(t, sub, "a.md", func(js []change.Job) bool { return slices.Contains(fastPaths(js), "a.md") })
	if jobs[0].Worktree != root {
		t.Errorf("worktree = %q, want the resolved %q", jobs[0].Worktree, root)
	}
}

func TestReplayFromCheckpointGivesExactlyTheMissedPaths(t *testing.T) {
	root, common := newRepoDir(t)
	src := newSource()
	sub := watchTarget(t, src, &change.Target{Repo: testRepo, Roots: []string{root}, CommonDir: common})
	initial := sub.Checkpoint().EventID
	write(t, filepath.Join(root, "before.md"))
	collect(t, sub, "before.md", func(js []change.Job) bool { return slices.Contains(fastPaths(js), "before.md") })
	// The loop marks the checkpoint safe just after it sends the job; wait for that.
	var cp change.Checkpoint
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if cp = sub.Checkpoint(); cp.EventID > initial {
			break
		}
	}
	if cp.EventID == 0 || len(cp.Volumes) == 0 {
		t.Fatalf("checkpoint = %+v, want an event id and volumes", cp)
	}
	if err := sub.Close(); err != nil {
		t.Fatal(err)
	}

	missed := []string{"m1.md", "m2.md", "m3.md"}
	for _, m := range missed {
		write(t, filepath.Join(root, m))
	}
	time.Sleep(300 * time.Millisecond)

	sub2 := watchTarget(t, src, &change.Target{Repo: testRepo, Roots: []string{root}, CommonDir: common, Since: &cp})
	jobs := collect(t, sub2, "replay", func(js []change.Job) bool { return len(fastPaths(js)) >= len(missed) })
	if got := fastPaths(jobs); !slices.Equal(got, missed) {
		t.Errorf("replayed paths = %v, want %v", got, missed)
	}
	if hasKind(jobs, change.ReplayImpossible) {
		t.Error("replay was refused")
	}
	// A launch trigger needs nothing when replay works.
	sub2.Trigger(change.Launch)
	select {
	case j := <-sub2.Jobs():
		t.Errorf("launch with a replayable checkpoint gave %+v", j)
	case <-time.After(300 * time.Millisecond):
	}
}

func TestForgedVolumeGivesReplayImpossible(t *testing.T) {
	root, common := newRepoDir(t)
	cp := change.Checkpoint{EventID: 42, Volumes: []string{"00000000-0000-0000-0000-000000000000", "00000000-0000-0000-0000-000000000000"}}
	sub := watchTarget(t, newSource(), &change.Target{Repo: testRepo, Roots: []string{root}, CommonDir: common, Since: &cp})
	jobs := collect(t, sub, "replay_impossible", func(js []change.Job) bool { return hasKind(js, change.ReplayImpossible) })
	if j := jobs[len(jobs)-1]; j.Kind != change.ReplayImpossible || j.Worktree != "" || len(j.Paths) != 0 {
		t.Errorf("job = %+v", j)
	}
	// With replay refused, a launch asks for a fast reconcile.
	sub.Trigger(change.Launch)
	jobs = collect(t, sub, "launch fast", func(js []change.Job) bool { return hasKind(js, change.Fast) })
	if j := jobs[len(jobs)-1]; j.Lane != change.P2 || j.Kind != change.Fast {
		t.Errorf("launch job = %+v", j)
	}
}

func TestRenamingTheWatchedRootGivesRelocate(t *testing.T) {
	root, common := newRepoDir(t)
	sub := watchTarget(t, newSource(), &change.Target{Repo: testRepo, Roots: []string{root}, CommonDir: common})
	if err := os.Rename(root, root+"-moved"); err != nil {
		t.Fatal(err)
	}
	jobs := collect(t, sub, "relocate", func(js []change.Job) bool { return hasKind(js, change.Relocate) })
	for _, j := range jobs {
		if j.Kind == change.Relocate && j.Worktree != root {
			t.Errorf("relocate worktree = %q, want %q", j.Worktree, root)
		}
	}
}

func TestTriggersFollowTheTable(t *testing.T) {
	root, common := newRepoDir(t)
	sub := watchTarget(t, newSource(), &change.Target{Repo: testRepo, Roots: []string{root}, CommonDir: common})
	for _, c := range []struct {
		tr   change.Trigger
		kind change.JobKind
	}{{change.Launch, change.Fast}, {change.Wake, change.Fast}, {change.Mount, change.Fast}, {change.Periodic, change.Fast}, {change.Daily, change.Deep}} {
		sub.Trigger(c.tr)
		jobs := collect(t, sub, string(c.tr), func(js []change.Job) bool { return len(js) > 0 })
		if j := jobs[0]; j.Kind != c.kind || j.Lane != change.P2 || j.Worktree != "" || len(j.Paths) != 0 {
			t.Errorf("trigger %s gave %+v, want a whole-repo %s job", c.tr, j, c.kind)
		}
	}
	sub.Trigger("bogus")
}

func TestOfflineVolumeStartsNothingUntilMount(t *testing.T) {
	root, common := newRepoDir(t)
	src := newSource()
	online := false
	src.Availability = func(string) repo.Availability {
		if online {
			return repo.Present
		}
		return repo.OfflineVolume
	}
	sub := watchTarget(t, src, &change.Target{Repo: testRepo, Roots: []string{root}, CommonDir: common})
	write(t, filepath.Join(root, "a.md"))
	sub.Trigger(change.Wake)
	sub.Trigger(change.Launch)
	select {
	case j := <-sub.Jobs():
		t.Fatalf("offline volume emitted %+v", j)
	case <-time.After(400 * time.Millisecond):
	}
	online = true
	sub.Trigger(change.Mount)
	collect(t, sub, "mount reconcile", func(js []change.Job) bool { return hasKind(js, change.Fast) })
	time.Sleep(200 * time.Millisecond)
	write(t, filepath.Join(root, "b.md"))
	collect(t, sub, "b.md", func(js []change.Job) bool { return slices.Contains(fastPaths(js), "b.md") })
}

func TestBadTargetsFail(t *testing.T) {
	root, _ := newRepoDir(t)
	src := newSource()
	ex := make([]string, change.MaxExclusions+1)
	for i := range ex {
		ex[i] = filepath.Join(root, "x")
	}
	for name, tg := range map[string]change.Target{
		"no roots":       {},
		"relative root":  {Roots: []string{"rel"}},
		"too many excl.": {Roots: []string{root}, Exclusions: ex},
	} {
		if _, err := src.Watch(t.Context(), tg); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if _, err := (&changesource.Source{}).Watch(t.Context(), change.Target{Roots: []string{root}}); err == nil {
		t.Error("no clock: no error")
	}
}

func TestCloseLeaksNoGoroutine(t *testing.T) {
	root, common := newRepoDir(t)
	src := newSource()
	before := runtime.NumGoroutine()
	for range 3 {
		sub, err := src.Watch(t.Context(), change.Target{Repo: testRepo, Roots: []string{root}, CommonDir: common})
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(200 * time.Millisecond)
		write(t, filepath.Join(root, "a.md"))
		sub.Trigger(change.Wake)
		_ = collect(t, sub, "a job", func(js []change.Job) bool { return len(js) > 0 })
		if err := sub.Close(); err != nil {
			t.Fatal(err)
		}
		if err := sub.Close(); err != nil {
			t.Fatal(err)
		}
		if _, ok := <-sub.Jobs(); ok {
			// drain whatever was buffered; the channel must still end closed
			for range sub.Jobs() {
			}
		}
	}
	deadline := time.Now().Add(5 * time.Second)
	for runtime.NumGoroutine() > before && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if n := runtime.NumGoroutine(); n > before {
		buf := make([]byte, 1<<16)
		t.Errorf("goroutines: %d before, %d after Close\n%s", before, n, buf[:runtime.Stack(buf, true)])
	}
}

// capturingBackend hands out the real streams and keeps the last one, so a test can end it behind the source's back.
type capturingBackend struct {
	watch.Backend
	last chan *watch.Stream
}

func (c *capturingBackend) Watch(ctx context.Context, o watch.Options) (*watch.Stream, error) {
	st, err := c.Backend.Watch(ctx, o)
	if err == nil {
		c.last <- st
	}
	return st, err
}

func TestBackendStreamEndingFallsBackToPolling(t *testing.T) {
	root, common := newRepoDir(t)
	cb := &capturingBackend{Backend: watch.Default(), last: make(chan *watch.Stream, 1)}
	src := &changesource.Source{Clock: clock.System{}, Backend: cb}
	sub := watchTarget(t, src, &change.Target{Repo: testRepo, Roots: []string{root}, CommonDir: common})
	_ = (<-cb.last).Close() // the backend fails at run time; the context is still live
	jobs := collect(t, sub, "replay_impossible", func(js []change.Job) bool { return hasKind(js, change.ReplayImpossible) })
	if j := jobs[len(jobs)-1]; j.Lane != change.P1 {
		t.Errorf("job = %+v", j)
	}
	select {
	case j, ok := <-sub.Jobs():
		if !ok {
			t.Fatal("jobs closed after the stream ended; polling should continue")
		}
		t.Errorf("unexpected job %+v", j)
	case <-time.After(200 * time.Millisecond):
	}
	if err := sub.Close(); err != nil {
		t.Fatal(err)
	}
	if _, ok := <-sub.Jobs(); ok {
		t.Error("jobs not closed")
	}
}
