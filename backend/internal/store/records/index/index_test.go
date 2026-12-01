package index_test

import (
	"context"
	"crypto/rand"
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/change"
	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
	recindex "plumb.app/backend/internal/store/records/index"
	schema "plumb.app/backend/internal/store/schema/index"
	"plumb.app/backend/internal/store/storetest"
)

// open returns a fixture over a fresh index database. The clock is the suites' settable one.
func open(t *testing.T) storetest.IndexFixture {
	t.Helper()
	clk := storetest.NewClock(storetest.Epoch)
	db, err := infra.OpenDB(t.Context(), filepath.Join(t.TempDir(), "index.sqlite"), infra.KindIndex,
		infra.OpenOptions{
			Clock: clk, Migrations: schema.Migrations(), Lane: infra.LaneOptions{Window: time.Millisecond}, // tests wait for each unit
		})
	storetest.NoErr(t, err, "OpenDB")
	t.Cleanup(func() { storetest.NoErr(t, db.Close(), "Close") })
	src := ids.NewV7(clk, rand.Reader)
	id := src.New()
	x, err := recindex.New(db, id)
	storetest.NoErr(t, err, "New")
	feed, err := infra.NewChangeFeed(t.Context(), db, src)
	storetest.NoErr(t, err, "NewChangeFeed")
	return storetest.IndexFixture{Writer: x, Reader: x, Feed: feed, RepoID: id}
}

func TestContractIndexStore(t *testing.T) {
	t.Parallel()
	storetest.RunIndexStore(t, open)
}

func commitSeq(t *testing.T, from, n int) func(func(store.CommitRecord) bool) {
	return func(yield func(store.CommitRecord) bool) {
		for i := range n {
			if !yield(storetest.IdxCommit(t, from+i, 0)) {
				return
			}
		}
	}
}

func feedRows(t *testing.T, f storetest.IndexFixture) []store.Change {
	t.Helper()
	got, _, err := f.Feed.Since(t.Context(), store.Page{Limit: store.MaxLimit})
	storetest.NoErr(t, err, "Since")
	return got
}

func prepare(t *testing.T) storetest.IndexFixture {
	t.Helper()
	f := open(t)
	storetest.NoErr(t, f.Writer.Update(t.Context(), func(tx store.IndexTx) error {
		return tx.UpsertRepository(repo.Facts{WorktreeRoot: "/work/plumb"}, repo.VolumeLocal, repo.WatchFSEvents)
	}), "UpsertRepository")
	return f
}

// A write of several units that is stopped between two of them keeps the finished units whole and the rest not at
// all: every stored commit has its feed row, and the count is a whole number of units.
func TestInterruptedWriteLeavesNoPartialUnit(t *testing.T) {
	t.Parallel()
	f := prepare(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	err := f.Writer.Update(ctx, func(tx store.IndexTx) error {
		return tx.PutCommits(func(yield func(store.CommitRecord) bool) {
			for n := range 1100 {
				if n == 600 {
					cancel() // the caller gives up while the second unit is still being filled
				}
				if !yield(storetest.IdxCommit(t, n, 0)) {
					return
				}
			}
		})
	})
	storetest.IsErr(t, err, context.Canceled, "Update")
	c, err := f.Reader.Counts(t.Context())
	storetest.NoErr(t, err, "Counts")
	if c.Commits != store.IndexUnitRows {
		t.Fatalf("commits after an interrupted write = %d, want the one finished unit of %d", c.Commits, store.IndexUnitRows)
	}
	commitRows := 0
	for _, ch := range feedRows(t, f) {
		if ch.EntityKind == "commit" {
			commitRows++
		}
	}
	if commitRows != store.IndexUnitRows {
		t.Fatalf("feed has %d commit rows, want %d", commitRows, store.IndexUnitRows)
	}
}

// An input that fails validation while the second unit is being filled stops the write there: the first unit stays,
// the half-filled second one is never applied.
func TestInvalidInputStopsBeforeThePartialUnit(t *testing.T) {
	t.Parallel()
	f := prepare(t)
	err := f.Writer.Update(t.Context(), func(tx store.IndexTx) error {
		return tx.PutCommits(func(yield func(store.CommitRecord) bool) {
			for n := range 560 {
				rec := storetest.IdxCommit(t, n, 0)
				if n == 540 {
					rec.Files = append(rec.Files, store.CommitFile{}) // an empty file change is invalid
				}
				if !yield(rec) {
					return
				}
			}
		})
	})
	if err == nil {
		t.Fatal("Update accepted an invalid file change")
	}
	c, cerr := f.Reader.Counts(t.Context())
	storetest.NoErr(t, cerr, "Counts")
	if c.Commits != store.IndexUnitRows {
		t.Fatalf("commits = %d, want only the first unit (%d)", c.Commits, store.IndexUnitRows)
	}
}

// A database failure inside a unit rolls the whole unit back, change-feed rows included.
func TestRolledBackUnitLeavesNoFeedRow(t *testing.T) {
	t.Parallel()
	f := prepare(t)
	before := len(feedRows(t, f))
	err := f.Writer.Update(t.Context(), func(tx store.IndexTx) error {
		return errors.Join(
			tx.UpsertRefs([]repo.Ref{{Name: "refs/heads/a", OID: storetest.IdxOID(t, 1), Kind: repo.RefBranch}}),
			tx.UpsertSnapshot(store.Snapshot{
				Key: store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/a"}, Tip: storetest.IdxOID(t, 77),
			}))
	})
	storetest.IsErr(t, err, store.ErrNotFound, "Update")
	c, cerr := f.Reader.Counts(t.Context())
	storetest.NoErr(t, cerr, "Counts")
	if c.Refs != 0 || c.Snapshots != 0 {
		t.Fatalf("a rolled-back unit left %d refs and %d snapshots", c.Refs, c.Snapshots)
	}
	if got := len(feedRows(t, f)); got != before {
		t.Fatalf("feed rows = %d after a rolled-back unit, want %d", got, before)
	}
}

// Each kind of mutation writes its feed rows in the same unit, and a caller's failing function writes none.
func TestFeedRowPerMutation(t *testing.T) {
	t.Parallel()
	f := prepare(t)
	steps := []struct {
		name, kind string
		write      func(store.IndexTx) error
	}{
		{"worktrees", "worktree", func(tx store.IndexTx) error {
			return tx.ReplaceWorktrees([]repo.Worktree{{Path: "/work/plumb", Main: true}})
		}},
		{"refs", "ref", func(tx store.IndexTx) error {
			return tx.UpsertRefs([]repo.Ref{{Name: "refs/heads/a", OID: storetest.IdxOID(t, 1), Kind: repo.RefBranch}})
		}},
		{"commits", "commit", func(tx store.IndexTx) error { return tx.PutCommits(commitSeq(t, 1, 1)) }},
		{"unreachable", "commit", func(tx store.IndexTx) error {
			return tx.MarkUnreachable(slices.Values([]core.ObjectID{storetest.IdxOID(t, 1)}))
		}},
		{"snapshot", "snapshot", func(tx store.IndexTx) error {
			return tx.UpsertSnapshot(store.Snapshot{Key: store.SnapshotKey{Kind: store.SnapshotFolder}, Default: true})
		}},
		{"checkpoint", "repository", func(tx store.IndexTx) error { return tx.RecordCheckpoint(change.Checkpoint{EventID: 1}) }},
	}
	for _, s := range steps {
		before := len(feedRows(t, f))
		storetest.NoErr(t, f.Writer.Update(t.Context(), s.write), s.name)
		rows := feedRows(t, f)
		if len(rows) <= before || rows[len(rows)-1].EntityKind != s.kind {
			t.Fatalf("%s: feed rows %d -> %d, last %+v, want a %s row", s.name, before, len(rows), rows[len(rows)-1], s.kind)
		}
	}
}

// UpdateRootPath touches the repository and the main worktree and no commit row.
func TestUpdateRootPathLeavesCommitsAlone(t *testing.T) {
	t.Parallel()
	f := prepare(t)
	storetest.NoErr(t, f.Writer.Update(t.Context(), func(tx store.IndexTx) error {
		return errors.Join(tx.ReplaceWorktrees([]repo.Worktree{{Path: "/work/plumb", Main: true}}), tx.PutCommits(commitSeq(t, 0, 50)))
	}), "setup")
	before, _, err := f.Reader.Commits(t.Context(), store.Page{Limit: 100})
	storetest.NoErr(t, err, "Commits")
	storetest.NoErr(t, f.Writer.Update(t.Context(), func(tx store.IndexTx) error { return tx.UpdateRootPath("/elsewhere") }), "UpdateRootPath")
	after, _, err := f.Reader.Commits(t.Context(), store.Page{Limit: 100})
	storetest.NoErr(t, err, "Commits")
	if !reflect.DeepEqual(before, after) {
		t.Fatal("UpdateRootPath changed a commit")
	}
}

// Dropping a worktree cascades its snapshot away, so the feed must say so.
func TestDroppedWorktreeAnnouncesItsSnapshot(t *testing.T) {
	t.Parallel()
	f := prepare(t)
	key := store.SnapshotKey{Kind: store.SnapshotWorktree, Name: "/work/other"}
	storetest.NoErr(t, f.Writer.Update(t.Context(), func(tx store.IndexTx) error {
		return errors.Join(
			tx.ReplaceWorktrees([]repo.Worktree{{Path: "/work/plumb", Main: true}, {Path: "/work/other"}}),
			tx.UpsertSnapshot(store.Snapshot{Key: key}))
	}), "setup")
	storetest.NoErr(t, f.Writer.Update(t.Context(), func(tx store.IndexTx) error {
		return tx.ReplaceWorktrees([]repo.Worktree{{Path: "/work/plumb", Main: true}})
	}), "drop")
	c, err := f.Reader.Counts(t.Context())
	storetest.NoErr(t, err, "Counts")
	if c.Snapshots != 0 {
		t.Fatalf("snapshots after dropping the worktree = %d, want 0", c.Snapshots)
	}
	var gone bool
	for _, ch := range feedRows(t, f) {
		if ch.EntityKind == "snapshot" && ch.Op == store.OpDelete && ch.EntityID == "worktree:/work/other" && ch.ViewID == key.ViewID() {
			gone = true
		}
	}
	if !gone {
		t.Fatal("no snapshot delete row in the feed for the dropped worktree")
	}
}

// was_shallow turns on when a shallow repository stops being shallow and stays on, including when it is shallow
// again later; a repository first indexed as not shallow never has it.
func TestWasShallowIsSticky(t *testing.T) {
	t.Parallel()
	f := open(t)
	upsert := func(shallow bool) store.RepositoryRecord {
		t.Helper()
		storetest.NoErr(t, f.Writer.Update(t.Context(), func(tx store.IndexTx) error {
			return tx.UpsertRepository(repo.Facts{WorktreeRoot: "/work/plumb", Shallow: shallow}, repo.VolumeLocal, repo.WatchFSEvents)
		}), "UpsertRepository")
		rec, err := f.Reader.Repository(t.Context())
		storetest.NoErr(t, err, "Repository")
		return rec
	}
	for i, step := range []struct{ shallow, was bool }{
		{false, false}, {true, false}, {true, false}, {false, true}, {false, true}, {true, true}, {false, true},
	} {
		if rec := upsert(step.shallow); rec.Facts.Shallow != step.shallow || rec.WasShallow != step.was {
			t.Fatalf("step %d: shallow %v was_shallow %v, want %v %v", i, rec.Facts.Shallow, rec.WasShallow, step.shallow, step.was)
		}
	}
}
