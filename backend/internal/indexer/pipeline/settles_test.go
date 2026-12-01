package pipeline_test

import (
	"log/slog"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/change"
	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/indexer/pipeline"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport/m3env"
)

// pf-11: a repository where nothing changes settles after its first index. The daemon's launch reconcile and its
// 10-minute checks (marked Periodic, daemon/settings.go) publish nothing and leave no stage or background work
// behind, so Plumb stops saying it is still reading. And a commit in a working copy, whose fast job runs before
// the git job, reads git first instead of failing and turning the next job into a whole first scan again.
func TestSettlesWhenNothingChanges(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	clk := clock.Fixed(storetest.Epoch)
	e := telltale(t, m3env.Options{Clock: clk})
	var logs lockedBuffer
	p, err := pipeline.New(pipeline.Deps{
		RepoID: e.ID, Source: e.Source, Files: e.Files, Selector: m3env.NewFakeSelector(), Clock: clk,
		AsOf: pipeline.DayBoundaryAsOf(clk, time.UTC), Progressive: true, SymbolBatch: 70, FailFast: true,
		Background: true, ActiveWorktree: t.TempDir(),
		Logger: slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelInfo})),
	})
	storetest.NoErr(t, err, "pipeline.New")

	// The first index, as the daemon runs it: the cold stages, the symbol tiers, the launch reconcile, the background.
	storetest.NoErr(t, p.Cold(ctx), "Cold")
	for more := true; more; {
		if more, err = p.IndexSymbols(ctx); err != nil {
			t.Fatalf("IndexSymbols: %v", err)
		}
	}
	storetest.NoErr(t, p.Apply(ctx, change.Job{Kind: change.Fast, Lane: change.P2}), "launch reconcile")
	for more := p.BackgroundLeft(); more; {
		if more, err = p.DeriveBackground(ctx); err != nil {
			t.Fatalf("DeriveBackground: %v", err)
		}
	}
	if p.SymbolsPending() || p.BackgroundLeft() {
		t.Fatalf("work left after the first index: symbols pending %v, background left %v", p.SymbolsPending(), p.BackgroundLeft())
	}

	// Two 10-minute checks with nothing changed: no publish, no documents pass, nothing left to do.
	c0 := p.Counters()
	for i := range 2 {
		storetest.NoErr(t, p.Apply(ctx, change.Job{Kind: change.Fast, Lane: change.P2, Periodic: true}), "periodic check")
		c := p.Counters()
		if c.Publishes != c0.Publishes || c.DocsRuns != c0.DocsRuns || c.Failed != c0.Failed {
			t.Fatalf("periodic check %d with nothing changed: publishes %d->%d, documents passes %d->%d, failed %d->%d",
				i+1, c0.Publishes, c.Publishes, c0.DocsRuns, c.DocsRuns, c0.Failed, c.Failed)
		}
		if p.SymbolsPending() || p.BackgroundLeft() {
			t.Fatalf("periodic check %d left work: symbols pending %v, background left %v", i+1, p.SymbolsPending(), p.BackgroundLeft())
		}
	}

	// A commit in the working copy: its fast job comes first and meets a HEAD the index has not read yet.
	write(t, e.Root, "README.md", "# Telltale\n\nCommitted by the settle test.\n")
	scratchGit(t, e.Root, "commit", "-q", "-am", "settle test commit")
	job := change.Job{Kind: change.Fast, Worktree: e.Root, Lane: change.P1, Paths: []core.RepoPath{repoPath(t, "README.md")}}
	if err := p.Apply(ctx, job); err != nil {
		t.Fatalf("the fast job after a commit failed (the next job would rescan everything): %v", err)
	}
	if !strings.Contains(logs.String(), "reading git first") {
		t.Fatal("the fast job did not meet the unread commit: the test no longer covers the git-first path")
	}
	// The git job the HEAD move queues finds it read; then the repository settles again: a 10-minute check is quiet
	// (it is skipped after a failed run, so this also proves the fast job did not leave a failure behind).
	storetest.NoErr(t, p.Apply(ctx, change.Job{Kind: change.GitMetadata, Lane: change.P1}), "git job")
	c1 := p.Counters()
	storetest.NoErr(t, p.Apply(ctx, change.Job{Kind: change.Fast, Lane: change.P2, Periodic: true}), "periodic check after the commit")
	if c := p.Counters(); c.Publishes != c1.Publishes || c.DocsRuns != c1.DocsRuns || c.Failed != c0.Failed {
		t.Fatalf("after the commit: periodic check publishes %d->%d, documents passes %d->%d, failed %d->%d",
			c1.Publishes, c.Publishes, c1.DocsRuns, c.DocsRuns, c0.Failed, c.Failed)
	}
	if strings.Contains(logs.String(), "running a scoped job as a deep job") {
		t.Fatal("a job after the commit ran as a whole first scan")
	}
}
