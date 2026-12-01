package snapshots

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport"
)

func commitKeys(ctx context.Context, r *rig) map[string]store.Snapshot {
	out := map[string]store.Snapshot{}
	snaps := r.snapshots(ctx)
	for k := range snaps {
		if k.Kind == store.SnapshotCommit {
			out[k.Name] = snaps[k]
		}
	}
	return out
}

func TestCommitSnapshotOverlayOrFull(t *testing.T) {
	root := testsupport.Sandbox(t, "small", "telltale", "telltale-wt-can")
	clk := &movableClock{at: asOfNov}
	r := newRig(t, filepath.Join(root, "telltale"), clk, nil)
	ctx := t.Context()
	defKey := store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/main"}

	near := r.oid("main~1")
	key, err := r.b.CommitSnapshot(ctx, near)
	storetest.NoErr(t, err, "CommitSnapshot near")
	s := r.snapshots(ctx)[key]
	if s.Base == nil || *s.Base != defKey || s.Default || s.State != store.SnapshotReady || s.Tip != near {
		t.Fatalf("near commit snapshot %+v", s)
	}
	if rows := r.rows(ctx, key); len(rows) != 1 {
		t.Fatalf("near commit has %d own rows, want the 1 file that differs: %v", len(rows), rows)
	}

	first := r.oid(strings.Fields(gitOut(t, r.root, "rev-list", "--max-parents=0", "main"))[0])
	key, err = r.b.CommitSnapshot(ctx, first)
	storetest.NoErr(t, err, "CommitSnapshot first")
	s = r.snapshots(ctx)[key]
	files := strings.Fields(gitOut(t, r.root, "ls-tree", "-r", "--name-only", first.String()))
	if s.Base != nil || len(r.rows(ctx, key)) != len(files) {
		t.Fatalf("first commit snapshot base %v, %d rows, tree has %d files", s.Base, len(r.rows(ctx, key)), len(files))
	}

	writes := r.idx.count()
	_, err = r.b.CommitSnapshot(ctx, near)
	storetest.NoErr(t, err, "CommitSnapshot again")
	if r.idx.count() != writes {
		t.Fatal("asking for a built commit snapshot again wrote to the index")
	}

	t.Run("LRU keeps five", func(t *testing.T) {
		revs := strings.Fields(gitOut(t, r.root, "rev-list", "--max-count=8", "main"))
		var made []string
		for _, rev := range revs {
			clk.Advance(time.Minute)
			if _, err := r.b.CommitSnapshot(ctx, r.oid(rev)); err != nil {
				t.Fatalf("CommitSnapshot %s: %v", rev, err)
			}
			made = append(made, rev)
		}
		storetest.NoErr(t, r.b.Evict(ctx), "Evict")
		left := commitKeys(ctx, r)
		if len(left) != 5 {
			t.Fatalf("%d commit snapshots left, want 5", len(left))
		}
		for _, rev := range made[len(made)-5:] {
			if _, ok := left[rev]; !ok {
				t.Fatalf("recent %s evicted", rev)
			}
		}
	})
}

func TestCommitSnapshotsAreEvictedAfterAnHourUnused(t *testing.T) {
	root := testsupport.Sandbox(t, "small", "telltale", "telltale-wt-can")
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t, filepath.Join(root, "telltale"), clock.System{}, nil)
		ctx := t.Context()
		first, second := r.oid("main~1"), r.oid("main~2")
		_, err := r.b.CommitSnapshot(ctx, first)
		storetest.NoErr(t, err, "first")
		time.Sleep(30 * time.Minute)
		_, err = r.b.CommitSnapshot(ctx, second)
		storetest.NoErr(t, err, "second")
		time.Sleep(31 * time.Minute) // first is idle 61 minutes, second 31
		storetest.NoErr(t, r.b.Evict(ctx), "Evict")
		left := commitKeys(ctx, r)
		if _, ok := left[first.String()]; ok || len(left) != 1 {
			t.Fatalf("left %v, want only the recently used commit", left)
		}
		if _, ok := left[second.String()]; !ok {
			t.Fatalf("recently used commit evicted: %v", left)
		}
	})
}

func TestPartialCloneCommitSnapshotNeverFetches(t *testing.T) {
	ctx := t.Context()
	root := testsupport.Sandbox(t, "edge", "partialClone", "partialClone-origin")
	clone := filepath.Join(root, "partialClone")
	accessLog := testsupport.InstallLoggingPromisor(t, clone, filepath.Join(root, "partialClone-origin"))
	r := newRig(t, clone, &movableClock{at: asOfNov}, nil)
	storetest.NoErr(t, r.b.Sync(t.Context(), nil), "Sync")
	first := r.oid(strings.Fields(gitOut(t, clone, "rev-list", "--max-parents=0", "--all"))[0])
	key, err := r.b.CommitSnapshot(t.Context(), first)
	storetest.NoErr(t, err, "CommitSnapshot")
	unavailable := 0
	for _, f := range r.rows(ctx, key) {
		if f.Availability == repo.BlobUnavailable {
			unavailable++
		}
	}
	if unavailable == 0 {
		t.Fatalf("no blob_unavailable row among %d rows", len(r.rows(ctx, key)))
	}
	if data, err := os.ReadFile(accessLog); err == nil && len(data) != 0 { //nolint:gosec // G304: the sandbox log.
		t.Fatalf("promisor was contacted:\n%s", data)
	}
}
