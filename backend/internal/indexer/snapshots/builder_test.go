package snapshots

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/core/change"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport"
)

var (
	asOfNov = time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	asOfApr = time.Date(2026, 4, 26, 0, 0, 0, 0, time.UTC)
)

func branchKey(name string) store.SnapshotKey {
	return store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/" + name}
}

func count(rows []store.SnapshotFile, st store.FileStatus) int {
	n := 0
	for _, r := range rows {
		if r.Status == st {
			n++
		}
	}
	return n
}

func linkedWorktree(t *testing.T, r *rig) repo.Worktree {
	t.Helper()
	wts, err := r.full.Worktrees(t.Context())
	storetest.NoErr(t, err, "Worktrees")
	for _, w := range wts {
		if !w.Main {
			return w
		}
	}
	t.Fatal("no linked worktree")
	return repo.Worktree{}
}

func TestSyncTelltale(t *testing.T) {
	root := testsupport.Sandbox(t, "small", "telltale", "telltale-wt-can")
	clk := &movableClock{at: asOfNov}
	r := newRig(t, filepath.Join(root, "telltale"), clk, nil)
	ctx := t.Context()
	storetest.NoErr(t, r.b.Sync(ctx, nil), "Sync")

	snaps := r.snapshots(ctx)
	def := r.oid("main")
	var defKey store.SnapshotKey
	for k, s := range snaps {
		if s.Default {
			defKey = k
		}
	}
	wt := linkedWorktree(t, r)
	wtKey := store.SnapshotKey{Kind: store.SnapshotWorktree, Name: wt.Path}
	mainKey := store.SnapshotKey{Kind: store.SnapshotWorktree, Name: r.root}

	t.Run("linked worktree overlay has its uncommitted rows", func(t *testing.T) {
		s, ok := snaps[wtKey]
		if !ok || s.Base == nil || *s.Base != defKey || !s.IncludesUncommitted || s.Tip != r.oid("feature/can-decoder") ||
			s.State != store.SnapshotReady {
			t.Fatalf("worktree snapshot %+v", s)
		}
		rows := r.rows(ctx, wtKey)
		if m, u := count(rows, store.FileModified), count(rows, store.FileUntracked); m != 2 || u != 1 {
			t.Fatalf("%d modified, %d untracked; rows %v", m, u, rows)
		}
		for _, f := range rows {
			if f.Status == store.FileUntracked && (f.Path.String() != "docs/can/bring-up-notes.md" || f.Content.IsZero() ||
				f.Kind != store.FileKnowledge || f.Size == nil) {
				t.Fatalf("untracked row %+v", f)
			}
		}
		if s.Ahead == nil || *s.Ahead != 3 || s.Behind == nil || *s.Behind != 39 || s.MergedIntoDefault {
			t.Fatalf("ahead/behind %v/%v merged %v", s.Ahead, s.Behind, s.MergedIntoDefault)
		}
	})

	t.Run("main worktree is an empty overlay", func(t *testing.T) {
		s, ok := snaps[mainKey]
		if !ok || s.Tip != def || len(r.rows(ctx, mainKey)) != 0 || !s.IncludesUncommitted {
			t.Fatalf("main worktree snapshot %+v rows %v", s, r.rows(ctx, mainKey))
		}
	})

	t.Run("tracked branch overlay and counts", func(t *testing.T) {
		s, ok := snaps[branchKey("feature/can-decoder")]
		if !ok || s.Base == nil || s.Ahead == nil || *s.Ahead != 3 || s.MergedIntoDefault || s.Tip != r.oid("feature/can-decoder") {
			t.Fatalf("branch snapshot %+v", s)
		}
		if want := r.oid(gitOut(t, r.root, "merge-base", "main", "feature/can-decoder")); s.MergeBase != want {
			t.Fatalf("merge base %s, want %s", s.MergeBase, want)
		}
		rows, err := r.b.NotYetInMain(ctx)
		storetest.NoErr(t, err, "NotYetInMain")
		var branch bool
		for _, row := range rows {
			if row.Ref == "refs/heads/feature/can-decoder" && row.WorktreePath == "" {
				branch = true
				if row.Added != 2 || row.Modified != 1 || row.Missing != 0 || row.Ahead != 3 || row.RecentlyMerged {
					t.Fatalf("branch row %+v", row)
				}
			}
		}
		if !branch {
			t.Fatalf("no row for the branch: %+v", rows)
		}
	})

	t.Run("merged and old or quiet branches have no snapshot", func(t *testing.T) {
		for _, name := range []string{"feature/ci-notes", "fix/trim-rate-restore"} {
			if _, ok := snaps[branchKey(name)]; ok {
				t.Fatalf("%s has a snapshot", name)
			}
		}
		if !r.b.isMerged(ctx, def, r.oid("feature/ci-notes")) {
			t.Fatal("feature/ci-notes is not merged")
		}
		at := time.Unix(r.b.mergedAtOf(ctx, def, r.oid("feature/ci-notes")), 0).UTC()
		if want := time.Date(2026, 4, 24, 15, 46, 5, 0, time.UTC); !at.Equal(want) {
			t.Fatalf("merged at %v, want %v", at, want)
		}
	})

	t.Run("worktree row counts include uncommitted files", func(t *testing.T) {
		rows, err := r.b.NotYetInMain(ctx)
		storetest.NoErr(t, err, "NotYetInMain")
		for _, row := range rows {
			if row.WorktreePath == wt.Path && (row.Added != 3 || row.Modified != 1 || row.Missing != 0) {
				t.Fatalf("worktree row %+v", row)
			}
		}
	})

	t.Run("a second sync writes nothing", func(t *testing.T) {
		before, writes := r.snapshots(ctx), r.idx.count()
		storetest.NoErr(t, r.b.Sync(ctx, nil), "Sync again")
		if after := r.snapshots(ctx); !reflect.DeepEqual(before, after) || r.idx.count() != writes {
			t.Fatalf("second sync wrote: writes %d -> %d", writes, r.idx.count())
		}
	})

	t.Run("a status change recomputes only that worktree", func(t *testing.T) {
		before := r.snapshots(ctx)
		storetest.NoErr(t, os.WriteFile(filepath.Join(wt.Path, "docs", "can", "second-note.md"), []byte("# Second\n"), 0o600), "write")
		storetest.NoErr(t, os.Remove(filepath.Join(wt.Path, "docs", "can", "frame-layout.md")), "remove added file")
		storetest.NoErr(t, os.Remove(filepath.Join(wt.Path, "docs", "can-decoder-timeouts.md")), "remove modified file")
		job := &change.Job{Kind: change.Fast, Worktree: wt.Path}
		storetest.NoErr(t, r.b.Sync(ctx, job), "Sync job")
		after := r.snapshots(ctx)
		if after[wtKey].Generation != before[wtKey].Generation+1 {
			t.Fatalf("generation %d -> %d", before[wtKey].Generation, after[wtKey].Generation)
		}
		for k, s := range after {
			if k != wtKey && !reflect.DeepEqual(s, before[k]) {
				t.Fatalf("%v changed", k)
			}
		}
		byPath := map[string]store.SnapshotFile{}
		for _, f := range r.rows(ctx, wtKey) {
			byPath[f.Path.String()] = f
		}
		if byPath["docs/can/second-note.md"].Status != store.FileUntracked ||
			byPath["docs/can-decoder-timeouts.md"].Status != store.FileTombstone {
			t.Fatalf("rows %v", byPath)
		}
		if _, ok := byPath["docs/can/frame-layout.md"]; ok {
			t.Fatal("a file the branch added and the disk removed still has a row")
		}
		writes := r.idx.count()
		storetest.NoErr(t, r.b.Sync(ctx, job), "Sync job again")
		if r.idx.count() != writes {
			t.Fatal("repeating the job wrote")
		}
		rows, err := r.b.NotYetInMain(ctx)
		storetest.NoErr(t, err, "NotYetInMain")
		for _, row := range rows {
			if row.WorktreePath == wt.Path && (row.Added != 3 || row.Modified != 0 || row.Missing != 1) {
				t.Fatalf("worktree row after edits %+v", row)
			}
		}
	})
}

func TestRecentlyMergedBranchKeepsASnapshot(t *testing.T) {
	ctx := t.Context()
	root := testsupport.Sandbox(t, "small", "telltale", "telltale-wt-can")
	r := newRig(t, filepath.Join(root, "telltale"), &movableClock{at: asOfApr}, nil)
	storetest.NoErr(t, r.b.Sync(t.Context(), nil), "Sync")
	s, ok := r.snapshots(ctx)[branchKey("feature/ci-notes")]
	if !ok || !s.MergedIntoDefault {
		t.Fatalf("snapshot %+v", s)
	}
	rows, err := r.b.NotYetInMain(t.Context())
	storetest.NoErr(t, err, "NotYetInMain")
	for _, row := range rows {
		if row.Ref == "refs/heads/feature/ci-notes" && row.RecentlyMerged {
			return
		}
	}
	t.Fatalf("no recently merged row: %+v", rows)
}

type fixedPins []string

func (p fixedPins) PinnedBranches(ctx context.Context) ([]string, error) { return p, nil }

func TestPinnedBranchIsTracked(t *testing.T) {
	ctx := t.Context()
	root := testsupport.Sandbox(t, "small", "telltale", "telltale-wt-can")
	pins := fixedPins{"refs/heads/fix/trim-rate-restore"}
	r := newRig(t, filepath.Join(root, "telltale"), &movableClock{at: asOfNov}, pins)
	storetest.NoErr(t, r.b.Sync(t.Context(), nil), "Sync")
	if _, ok := r.snapshots(ctx)[branchKey("fix/trim-rate-restore")]; !ok {
		t.Fatal("pinned branch has no snapshot")
	}
}

func TestNestedRepositoriesAreNeverEntered(t *testing.T) {
	ctx := t.Context()
	root := testsupport.Sandbox(t, "edge", "nestedRepo")
	r := newRig(t, filepath.Join(root, "nestedRepo"), &movableClock{at: asOfNov}, nil)
	storetest.NoErr(t, r.b.Sync(t.Context(), nil), "Sync")
	key := store.SnapshotKey{Kind: store.SnapshotWorktree, Name: r.root}
	if _, ok := r.snapshots(ctx)[key]; !ok {
		t.Fatal("no worktree snapshot")
	}
	for _, f := range r.rows(ctx, key) {
		if strings.HasPrefix(f.Path.String(), "tools/plugin-kit") || strings.HasPrefix(f.Path.String(), "tools/linked-checkout") {
			t.Fatalf("row inside a nested repository: %v", f.Path)
		}
	}
	logs := r.logs.String()
	for _, dir := range []string{"tools/plugin-kit", "tools/linked-checkout"} {
		if !strings.Contains(logs, "offered as a separate repository") || !strings.Contains(logs, dir) {
			t.Fatalf("no log line for %s:\n%s", dir, logs)
		}
	}
}

func TestSparseCheckoutAvailability(t *testing.T) {
	ctx := t.Context()
	root := testsupport.Sandbox(t, "edge", "sparseCheckout")
	dir := filepath.Join(root, "sparseCheckout")
	out := gitOut(t, dir, "ls-files", "-t")
	var outside, inside string
	for l := range strings.SplitSeq(out, "\n") {
		switch {
		case strings.HasPrefix(l, "S ") && outside == "":
			outside = strings.TrimPrefix(l, "S ")
		case strings.HasPrefix(l, "H ") && inside == "" && strings.HasSuffix(l, ".md"):
			inside = strings.TrimPrefix(l, "H ")
		}
	}
	if outside == "" || inside == "" {
		t.Fatalf("fixture has no in/out of cone files:\n%s", out)
	}
	// Branch off, change one file in the cone and one outside it (by lifting the cone for the commit), then restore
	// the cone: the worktree's HEAD differs from the default in a present and a not-checked-out file.
	r0 := func(args ...string) { t.Helper(); testsupport.ScratchGit(t, dir, args...) }
	r0("checkout", "-q", "-b", "side")
	cone := strings.Fields(gitOut(t, dir, "sparse-checkout", "list"))
	r0("sparse-checkout", "disable")
	storetest.NoErr(t, os.WriteFile(filepath.Join(dir, inside), []byte("# changed inside\n"), 0o600), "write inside")
	storetest.NoErr(t, os.WriteFile(filepath.Join(dir, outside), []byte("# changed outside\n"), 0o600), "write outside")
	r0("commit", "-q", "-am", "change both")
	r0(append([]string{"sparse-checkout", "set", "--cone"}, cone...)...)
	if _, err := os.Stat(filepath.Join(dir, outside)); err == nil {
		t.Skip("the cone was not restored; cannot make a not-checked-out change")
	}
	r := newRig(t, dir, &movableClock{at: asOfNov}, nil)
	storetest.NoErr(t, r.b.Sync(t.Context(), nil), "Sync")
	got := map[string]repo.Availability{}
	for _, f := range r.rows(ctx, store.SnapshotKey{Kind: store.SnapshotWorktree, Name: r.root}) {
		got[f.Path.String()] = f.Availability
	}
	if got[inside] != repo.Present || got[outside] != repo.NotCheckedOut {
		t.Fatalf("availability %v (inside %s, outside %s)", got, inside, outside)
	}
}

func TestRemovedWorktreeLosesItsSnapshot(t *testing.T) {
	ctx := t.Context()
	root := testsupport.Sandbox(t, "small", "telltale", "telltale-wt-can")
	r := newRig(t, filepath.Join(root, "telltale"), &movableClock{at: asOfNov}, nil)
	storetest.NoErr(t, r.b.Sync(ctx, nil), "Sync")
	wt := linkedWorktree(t, r)
	key := store.SnapshotKey{Kind: store.SnapshotWorktree, Name: wt.Path}
	if _, ok := r.snapshots(ctx)[key]; !ok {
		t.Fatal("no linked worktree snapshot")
	}
	storetest.NoErr(t, os.RemoveAll(wt.Path), "remove folder")
	if _, err := r.b.NotYetInMain(ctx); err != nil {
		t.Fatalf("NotYetInMain with a missing worktree folder: %v", err)
	}
	gitOut(t, r.root, "worktree", "prune")
	storetest.NoErr(t, r.b.Sync(ctx, nil), "Sync after prune")
	if _, ok := r.snapshots(ctx)[key]; ok {
		t.Fatal("snapshot of a removed worktree survived")
	}
	if rows, err := r.b.NotYetInMain(ctx); err != nil {
		t.Fatalf("NotYetInMain: %v", err)
	} else {
		for _, row := range rows {
			if row.WorktreePath == wt.Path {
				t.Fatalf("stale row %+v", row)
			}
		}
	}
}

func TestUnknownMergeBaseCountsNothing(t *testing.T) {
	ctx := t.Context()
	root := testsupport.Sandbox(t, "small", "telltale", "telltale-wt-can")
	r := newRig(t, filepath.Join(root, "telltale"), &movableClock{at: asOfNov}, nil)
	s := &store.Snapshot{Key: branchKey("feature/can-decoder"), Tip: r.oid("feature/can-decoder")}
	cls, err := r.b.sinceMergeBase(ctx, s)
	storetest.NoErr(t, err, "sinceMergeBase")
	if len(cls) != 0 {
		t.Fatalf("zero merge base reported %d files", len(cls))
	}
	if !strings.Contains(r.logs.String(), "merge base unknown") {
		t.Fatalf("no log line:\n%s", r.logs.String())
	}
}
