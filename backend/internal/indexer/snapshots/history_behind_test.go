package snapshots

import (
	"path/filepath"
	"testing"

	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport"
)

// TestWorktreeCommittedAfterTheIngestWaitsInsteadOfFailing is ticket pf-08: a commit made after the run's git ingest
// left the worktree's HEAD without a commit row, which failed the whole Sync ("store: not found: tip commit"), so
// every such run failed and the next one became a full rerun. Now the worktree keeps its snapshot as it was, its
// HEAD is listed as unread, and the next ingest brings it up to date.
func TestWorktreeCommittedAfterTheIngestWaitsInsteadOfFailing(t *testing.T) {
	ctx := t.Context()
	root := testsupport.Sandbox(t, "small", "telltale", "telltale-wt-can")
	main := filepath.Join(root, "telltale")
	wtPath := evalSymlinks(t, root) + "/wt-busy"
	gitOut(t, main, "worktree", "add", "-b", "agent/busy", wtPath, "main")
	r := newRig(t, main, &movableClock{at: asOfNov}, nil)
	key := store.SnapshotKey{Kind: store.SnapshotWorktree, Name: wtPath}
	gitOut(t, wtPath, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "first")
	storetest.NoErr(t, r.ing.Ingest(ctx), "Ingest")
	storetest.NoErr(t, r.b.Sync(ctx, nil), "Sync after the ingest")
	before := r.snapshots(ctx)[key]
	if before.Tip != r.oid("agent/busy") || len(r.b.UnreadHeads()) != 0 {
		t.Fatalf("setup: worktree tip %s, unread %v", before.Tip, r.b.UnreadHeads())
	}

	gitOut(t, wtPath, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "after the ingest")
	head := r.oid("agent/busy")
	if err := r.b.Sync(ctx, nil); err != nil {
		t.Fatalf("Sync with a HEAD the ingest has not read failed: %v", err)
	}
	if got := r.snapshots(ctx)[key]; got.Tip != before.Tip || got.Generation != before.Generation {
		t.Fatalf("the waiting worktree's snapshot changed: tip %s gen %d, want tip %s gen %d", got.Tip, got.Generation, before.Tip, before.Generation)
	}
	if got, want := r.b.UnreadHeads(), []string{wtPath + "@" + head.String()}; len(got) != 1 || got[0] != want[0] {
		t.Fatalf("UnreadHeads = %v, want %v", got, want)
	}

	storetest.NoErr(t, r.ing.Ingest(ctx), "Ingest of the new commit")
	storetest.NoErr(t, r.b.Sync(ctx, nil), "Sync after the new ingest")
	if got := r.snapshots(ctx)[key]; got.Tip != head {
		t.Fatalf("after the ingest the worktree tip is %s, want %s", got.Tip, head)
	}
	if u := r.b.UnreadHeads(); len(u) != 0 {
		t.Fatalf("UnreadHeads after the ingest = %v, want none", u)
	}
}
