package gitingest

import (
	"context"
	"path/filepath"
	"testing"

	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport"
)

// The scale rule (b2-08): a cold ingest can write the default tip's commit and snapshot before any history, then
// walk the history in units the caller hears about, and end exactly where a plain Ingest ends.
func TestIngestTipThenBatchedHistoryEndsLikeIngest(t *testing.T) {
	root := testsupport.Sandbox(t, "small", "telltale", "telltale-wt-can")
	dir := filepath.Join(root, "telltale")
	e := setup(t, dir)

	wrote, err := e.g.IngestTip(t.Context())
	storetest.NoErr(t, err, "IngestTip")
	if !wrote {
		t.Fatal("IngestTip on a cold index wrote nothing")
	}
	c := counts(t, e)
	if c.Commits != 1 || c.Refs != 0 || c.Snapshots != 1 {
		t.Fatalf("after IngestTip: %+v; want 1 commit, no refs, 1 snapshot", c)
	}
	snaps, _, err := e.r.Snapshots(t.Context(), store.Page{Limit: 10})
	storetest.NoErr(t, err, "Snapshots")
	s := snaps[0]
	if !s.Default || s.State != store.SnapshotReady {
		t.Fatalf("snapshot %+v", s)
	}
	if want := gitLines(t, dir, "rev-parse", s.Key.Name)[0]; s.Tip.String() != want {
		t.Fatalf("snapshot tip %s, %s is at %s", s.Tip, s.Key.Name, want)
	}
	if got, want := len(snapshotFiles(t, e, s.Key)), len(gitLines(t, dir, "ls-tree", "-r", "--name-only", s.Tip.String())); got != want {
		t.Fatalf("snapshot files %d, ls-tree %d", got, want)
	}

	var calls []int
	storetest.NoErr(t, e.g.IngestBatched(t.Context(), func(_ context.Context, n int) error {
		calls = append(calls, n)
		return nil
	}), "IngestBatched")
	after := counts(t, e)
	if len(calls) == 0 || int64(calls[len(calls)-1]) != after.Commits-1 {
		t.Fatalf("batch calls %v for %d commits (the tip was written before)", calls, after.Commits)
	}
	if got := e.g.Counters().CommitsWritten; got != after.Commits {
		t.Fatalf("commits written %d, stored %d: the tip was written twice or not at all", got, after.Commits)
	}

	plain := setup(t, dir)
	storetest.NoErr(t, plain.g.Ingest(t.Context()), "Ingest")
	if want := counts(t, plain); after != want {
		t.Fatalf("tip first then history: %+v; a plain Ingest: %+v", after, want)
	}
	if wrote, err := e.g.IngestTip(t.Context()); err != nil || wrote {
		t.Fatalf("IngestTip over an ingested index: wrote %v, err %v; want a no-op", wrote, err)
	}
}
