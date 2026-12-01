package daemon_test

import (
	"sync/atomic"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/change"
	cs "plumb.app/backend/internal/core/settings"
	"plumb.app/backend/internal/daemon"
	"plumb.app/backend/internal/daemon/daemontest"
)

// A settings change is stored even when the repository's job queue is full, and its re-index then waits for room
// instead of being dropped (commit 15576a8c). Here the queue is held full by a job that cannot finish; after it is
// released, the re-index runs and the index reflects the new setting (the skipped folder's documents are gone).
func TestSettingsReindexWaitsForAFullQueue(t *testing.T) {
	env := daemontest.OpenPlain(t)
	ctx := t.Context()
	rt := env.Repo
	id := rt.ID().String()
	if !docPathSet(t, rt)["docs/guide.md"] {
		t.Fatalf("before the change docs/guide.md should be indexed: %v", docPathSet(t, rt))
	}

	// Hold the job loop: the first job's done callback blocks it, so nothing after it is taken off the queue.
	release := make(chan struct{})
	started := make(chan struct{})
	known := map[string]bool{}
	bid, err := rt.Enqueue(ctx, change.Job{Kind: change.Fast, Lane: change.P2}, func(error) {
		close(started)
		<-release
	})
	if err != nil {
		t.Fatalf("Enqueue the blocking job: %v", err)
	}
	known[bid] = true
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
	})
	select {
	case <-started:
	case <-time.After(daemontest.WaitDeadline):
		t.Fatal("the blocking job did not run")
	}
	keep, err := core.ParseRepoPath("notes/ideas.md")
	if err != nil {
		t.Fatal(err)
	}
	filled := false
	for range daemon.QueueSize + 2 {
		// The filler jobs name one unrelated file, so only the waiting re-index can drop docs/ from the index.
		jid, err := rt.Enqueue(ctx, change.Job{Kind: change.Fast, Lane: change.P2, Paths: []core.RepoPath{keep}}, nil)
		if err != nil {
			filled = true
			break
		}
		known[jid] = true
	}
	if !filled {
		t.Fatalf("the queue did not fill after %d jobs", daemon.QueueSize+2)
	}

	v, err := env.Daemon.Settings(ctx, cs.ScopeRepo, id)
	if err != nil {
		t.Fatal(err)
	}
	out, err := env.Daemon.UpdateSettings(ctx, cs.ScopeRepo, id, []cs.Change{{Key: cs.FilesSkipFolders, Value: []string{"docs"}}}, v.Revision)
	if err != nil {
		t.Fatalf("UpdateSettings with a full queue: %v (the change must be stored, not refused)", err)
	}
	if out.JobID != "" {
		t.Fatalf("job %q started with a full queue", out.JobID)
	}
	got, err := env.Daemon.Settings(ctx, cs.ScopeRepo, id)
	if err != nil {
		t.Fatal(err)
	}
	if !cs.Equal(cs.Map(got.Values)[cs.FilesSkipFolders], []string{"docs"}) {
		t.Fatalf("the change was not stored: %v", cs.Map(got.Values))
	}

	// The queue drains and room appears; the waiting re-index must then run as a job of its own. The filler jobs'
	// ids are known, so any other job seen running is the re-index.
	var reindexed atomic.Bool
	stop := make(chan struct{})
	sampled := make(chan struct{})
	go func() {
		defer close(sampled)
		for {
			if st := rt.Status(); st.JobID != "" && !known[st.JobID] {
				reindexed.Store(true)
			}
			select {
			case <-stop:
				return
			case <-time.After(2 * time.Millisecond):
			}
		}
	}()
	close(release)
	daemontest.WaitIdle(t, rt)
	close(stop)
	<-sampled
	if !reindexed.Load() {
		t.Fatalf("the re-index after the settings change never ran (status %+v)", rt.Status())
	}
	if docPathSet(t, rt)["docs/guide.md"] {
		t.Fatalf("the re-index ran but docs/guide.md is still indexed: %v", docPathSet(t, rt))
	}
}

func docPathSet(t *testing.T, rt *daemon.RepoRuntime) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	for _, d := range defaultDocuments(t, rt) {
		out[d.Path.String()] = true
	}
	return out
}
