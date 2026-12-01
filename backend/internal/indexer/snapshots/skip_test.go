package snapshots

import (
	"os"
	"path/filepath"
	"testing"

	"plumb.app/backend/internal/core/change"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport"
)

// TestMergedCleanWorktreeIsSkippedUntilItDiverges is the PO's 2026-11-27 rule: a worktree whose HEAD is merged into
// the default branch and that has nothing uncommitted has no snapshot (only a lightweight evicted row), neither has
// its branch; a change that counts brings both back, and removing it takes them away again.
func TestMergedCleanWorktreeIsSkippedUntilItDiverges(t *testing.T) {
	ctx := t.Context()
	root := testsupport.Sandbox(t, "small", "telltale", "telltale-wt-can")
	main := filepath.Join(root, "telltale")
	wtPath := evalSymlinks(t, root) + "/wt-done"
	gitOut(t, main, "worktree", "add", "-b", "agent/done", wtPath, "main")
	r := newRig(t, main, &movableClock{at: asOfNov}, nil)
	key := store.SnapshotKey{Kind: store.SnapshotWorktree, Name: wtPath}
	sync := func(why *change.Job) {
		t.Helper()
		storetest.NoErr(t, r.b.Sync(ctx, why), "Sync")
	}
	skipped := func(label string) {
		t.Helper()
		s, ok := r.snapshots(ctx)[key]
		if !ok || s.State != store.SnapshotEvicted || !s.MergedIntoDefault || s.Tip != r.oid("main") {
			t.Fatalf("%s: want a lightweight evicted row, got %+v (found %v)", label, s, ok)
		}
		if n := len(r.rows(ctx, key)); n != 0 {
			t.Fatalf("%s: skipped worktree keeps %d overlay rows", label, n)
		}
		if _, ok := r.snapshots(ctx)[branchKey("agent/done")]; ok {
			t.Fatalf("%s: the skipped worktree's branch has a snapshot", label)
		}
	}
	tracked := func(label string, rows int) {
		t.Helper()
		s, ok := r.snapshots(ctx)[key]
		if !ok || s.State != store.SnapshotReady {
			t.Fatalf("%s: want a ready snapshot, got %+v (found %v)", label, s, ok)
		}
		if n := len(r.rows(ctx, key)); n != rows {
			t.Fatalf("%s: %d overlay rows, want %d", label, n, rows)
		}
		if _, ok := r.snapshots(ctx)[branchKey("agent/done")]; !ok {
			t.Fatalf("%s: the worktree's branch has no snapshot", label)
		}
	}
	sync(nil)
	skipped("merged and clean")
	snaps := r.snapshots(ctx)
	if s := snaps[store.SnapshotKey{Kind: store.SnapshotWorktree, Name: r.root}]; s.State != store.SnapshotReady {
		t.Fatalf("main worktree %+v", s)
	}
	wts, err := r.full.Worktrees(ctx)
	storetest.NoErr(t, err, "Worktrees")
	for _, w := range wts {
		if w.Main || w.Path == wtPath {
			continue
		}
		if s := snaps[store.SnapshotKey{Kind: store.SnapshotWorktree, Name: w.Path}]; s.State != store.SnapshotReady {
			t.Fatalf("unmerged worktree %s: %+v", w.Path, s)
		}
	}
	before := r.idx.count()
	sync(nil)
	if r.idx.count() != before {
		t.Fatal("a second sync of an unchanged skipped worktree wrote to the index")
	}

	// An untracked file that is not knowledge does not count.
	storetest.NoErr(t, os.WriteFile(wtPath+"/build.log", []byte("x"), 0o600), "write log")
	sync(nil)
	skipped("untracked build output")
	storetest.NoErr(t, os.Remove(wtPath+"/build.log"), "remove log")

	// An untracked knowledge file does, and a scoped job (the watcher's) notices it, branch included.
	note := wtPath + "/docs/scratch-note.md"
	storetest.NoErr(t, os.MkdirAll(filepath.Dir(note), 0o750), "mkdir")
	storetest.NoErr(t, os.WriteFile(note, []byte("# scratch\n"), 0o600), "write note")
	sync(&change.Job{Kind: change.Fast, Worktree: wtPath})
	tracked("untracked knowledge file", 1)
	storetest.NoErr(t, os.Remove(note), "remove note")
	sync(nil)
	skipped("untracked knowledge file removed")

	// A tracked change counts.
	readme := wtPath + "/README.md"
	orig, err := os.ReadFile(readme) //nolint:gosec // G304: a file of the test's own sandbox
	storetest.NoErr(t, err, "read README")
	storetest.NoErr(t, os.WriteFile(readme, append(orig, "\nedit\n"...), 0o600), "edit README") //nolint:gosec // G703: a file of the test's own sandbox
	sync(nil)
	if s := r.snapshots(ctx)[key]; s.State != store.SnapshotReady {
		t.Fatalf("tracked change: %+v", s)
	}
	storetest.NoErr(t, os.WriteFile(readme, orig, 0o600), "restore README") //nolint:gosec // G703: a file of the test's own sandbox
	sync(nil)
	skipped("tracked change reverted")

	// A new commit that is not in the default branch brings it back; the committed worktree is unmerged.
	storetest.NoErr(t, os.WriteFile(note, []byte("# scratch\n"), 0o600), "write note")
	gitOut(t, wtPath, "add", "docs/scratch-note.md")
	gitOut(t, wtPath, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "note")
	storetest.NoErr(t, r.ing.Ingest(ctx), "Ingest")
	sync(nil)
	tracked("new commit", 1)
	if s := r.snapshots(ctx)[key]; s.MergedIntoDefault || s.Ahead == nil || *s.Ahead != 1 {
		t.Fatalf("committed worktree %+v", s)
	}

	// The default branch catches up (the worktree's commit is merged): skipped again.
	gitOut(t, r.root, "merge", "-q", "--ff-only", "agent/done")
	storetest.NoErr(t, r.ing.Ingest(ctx), "Ingest")
	r.b.mu.Lock()
	r.b.builtAgainst = nil
	r.b.mu.Unlock()
	sync(nil)
	if s := r.snapshots(ctx)[key]; s.State != store.SnapshotEvicted || len(r.rows(ctx, key)) != 0 {
		t.Fatalf("merged again: %+v", s)
	}
}
