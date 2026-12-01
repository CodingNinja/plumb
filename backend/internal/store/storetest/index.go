package storetest

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"reflect"
	"slices"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/change"
	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/store"
)

// IndexFixture is one backend's index of one repository under test.
type IndexFixture struct {
	// Writer and Reader are the interfaces under test, over the same repository.
	Writer store.IndexWriter
	Reader store.IndexReader
	// Feed is the change feed of the same database; every IndexTx mutation must show up in it.
	Feed store.ChangeFeed
	// RepoID is the repository the feed rows must carry.
	RepoID ids.ID
}

// RunIndexStore runs the store.IndexWriter and store.IndexReader contract against fresh fixtures from open.
func RunIndexStore(t *testing.T, open func(t *testing.T) IndexFixture) {
	cases := []struct {
		name string
		run  func(*testing.T, IndexFixture)
	}{
		{"Repository", idxRepository},
		{"Worktrees", idxWorktrees},
		{"Refs", idxRefs},
		{"Commits", idxCommits},
		{"CommitsPagedExactlyOnce", idxCommitPaging},
		{"Unreachable", idxUnreachable},
		{"Snapshots", idxSnapshots},
		{"SnapshotFiles", idxSnapshotFiles},
		{"HomeFiles", idxHomeFiles},
		{"DefaultSnapshotMoves", idxDefaultMoves},
		{"Checkpoint", idxCheckpoint},
		{"UpdateRootPath", idxRootPath},
		{"BumpGeneration", idxBumpGeneration},
		{"IdempotentRerun", idxIdempotent},
		{"FailedUpdateWritesNothing", idxFailedUpdate},
		{"Cursors", idxCursors},
		{"NotFound", idxNotFound},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { c.run(t, open(t)) })
	}
}

// ---- test data ----------------------------------------------------------------------------------------------------

// IdxOID returns a distinct commit or tree id for n.
func IdxOID(t testing.TB, n int) core.ObjectID {
	t.Helper()
	o, err := core.ParseObjectID(fmt.Sprintf("%040x", n+1))
	NoErr(t, err, "ObjectID")
	return o
}

func idxBlob(t testing.TB, n int) core.ContentOID {
	t.Helper()
	o, err := core.ParseContentOID(fmt.Sprintf("%040x", n+1<<40))
	NoErr(t, err, "ContentOID")
	return o
}

func idxPath(t testing.TB, s string) core.RepoPath {
	t.Helper()
	p, err := core.ParseRepoPath(s)
	NoErr(t, err, "RepoPath")
	return p
}

// IdxCommit returns commit number n (oid IdxOID(n), committed n seconds after Epoch) with files file changes.
func IdxCommit(t testing.TB, n, files int) store.CommitRecord {
	t.Helper()
	c := repo.Commit{
		OID: IdxOID(t, n), Tree: IdxOID(t, 1_000_000+n),
		AuthorName: "Ann", AuthorEmail: "ann@example.com",
		AuthoredAt: Epoch.Add(time.Duration(n) * time.Second), CommittedAt: Epoch.Add(time.Duration(n) * time.Second),
		Subject: fmt.Sprintf("commit %d", n),
	}
	if n > 0 {
		c.Parents = []core.ObjectID{IdxOID(t, n-1)}
	}
	if n%3 == 0 {
		c.Body, c.Trailers = "body", map[string][]string{"Co-Authored-By": {"Bot <bot@example.com>"}}
		c.AgentKind, c.AgentRule = "claude", "trailer"
	}
	rec := store.CommitRecord{Commit: c}
	for i := range files {
		added, deleted := i+1, i
		f := store.CommitFile{
			Kind:   store.FileSource,
			Status: repo.Added, Path: idxPath(t, fmt.Sprintf("src/c%d/f%02d.go", n, i)), Blob: idxBlob(t, n*100+i),
			LinesAdded: &added, LinesDeleted: &deleted,
		}
		if i == 0 {
			f.Kind = store.FileKnowledge
			f.Path = idxPath(t, fmt.Sprintf("docs/c%d.md", n))
			f.Status, f.OldPath, f.OldBlob = repo.Renamed, idxPath(t, fmt.Sprintf("docs/old%d.md", n)), idxBlob(t, n)
		}
		rec.Files = append(rec.Files, f)
	}
	return rec
}

func idxSeq[T any](items ...T) iter.Seq[T] { return slices.Values(items) }

func idxFacts(t testing.TB, root string) repo.Facts {
	return repo.Facts{
		WorktreeRoot: root, CommonDir: root + "/.git", ObjectFormat: repo.SHA1, DefaultRef: "refs/heads/main",
		RootCommit: IdxOID(t, 0), PartialClone: true, PromisorRemotes: []string{"origin"}, Sparse: true,
	}
}

func idxUpsertRepo(t *testing.T, f IndexFixture) {
	t.Helper()
	NoErr(t, f.Writer.Update(t.Context(), func(tx store.IndexTx) error {
		return tx.UpsertRepository(idxFacts(t, "/work/plumb"), repo.VolumeExternal, repo.WatchPolling)
	}), "UpsertRepository")
}

func idxUpdate(t *testing.T, f IndexFixture, what string, fn func(store.IndexTx) error) {
	t.Helper()
	NoErr(t, f.Writer.Update(t.Context(), fn), what)
}

// idxFeed returns the feed rows written since the returned mark was taken: call mark first, then the writes, then
// the returned function.
func idxFeed(t *testing.T, f IndexFixture) func() []store.Change {
	t.Helper()
	head, err := f.Feed.Head(t.Context())
	NoErr(t, err, "Head")
	return func() []store.Change {
		t.Helper()
		var out []store.Change
		cur := head
		for {
			got, next, err := f.Feed.Since(t.Context(), store.Page{Cursor: cur, Limit: store.MaxLimit})
			NoErr(t, err, "Since")
			out = append(out, got...)
			if len(got) < store.MaxLimit {
				return out
			}
			cur = next
		}
	}
}

func idxHas(changes []store.Change, kind, id, view string, op store.ChangeOp) bool {
	return slices.ContainsFunc(changes, func(c store.Change) bool {
		return c.EntityKind == kind && c.EntityID == id && c.ViewID == view && c.Op == op
	})
}

func idxWantFeed(t *testing.T, f IndexFixture, got []store.Change, kind, id, view string, op store.ChangeOp) {
	t.Helper()
	if !idxHas(got, kind, id, view, op) {
		t.Errorf("feed lacks %s %s %s %s; has %d rows", kind, id, view, op, len(got))
	}
	for i := range got {
		if got[i].RepoID != f.RepoID.String() {
			t.Fatalf("feed row %d has repo %q, want %q", i, got[i].RepoID, f.RepoID)
		}
	}
}

func idxSameCommit(t *testing.T, got, want *repo.Commit) {
	t.Helper()
	if got.OID != want.OID || got.Tree != want.Tree || !slices.Equal(got.Parents, want.Parents) ||
		got.AuthorName != want.AuthorName || got.AuthorEmail != want.AuthorEmail || got.Subject != want.Subject ||
		got.Body != want.Body || got.AgentKind != want.AgentKind || got.AgentRule != want.AgentRule ||
		!got.AuthoredAt.Equal(want.AuthoredAt) || !got.CommittedAt.Equal(want.CommittedAt) ||
		!reflect.DeepEqual(got.Trailers, want.Trailers) {
		t.Fatalf("commit %s read back as %+v, want %+v", want.OID, got, want)
	}
}

// idxAll reads every page of a list with the given limit and checks the cursors.
func idxAll[T any](t *testing.T, limit int, list func(store.Page) ([]T, store.Cursor, error)) []T {
	t.Helper()
	var out []T
	var cur store.Cursor
	for pages := 0; ; pages++ {
		items, next, err := list(store.Page{Cursor: cur, Limit: limit})
		NoErr(t, err, "list page")
		if len(items) > limit {
			t.Fatalf("page of %d items for limit %d", len(items), limit)
		}
		out = append(out, items...)
		if next == "" {
			return out
		}
		if len(items) != limit {
			t.Fatalf("a short page of %d (limit %d) returned a next cursor", len(items), limit)
		}
		if pages > 100_000 {
			t.Fatal("paging does not end")
		}
		cur = next
	}
}

func idxCounts(t *testing.T, f IndexFixture) store.IndexCounts {
	t.Helper()
	c, err := f.Reader.Counts(t.Context())
	NoErr(t, err, "Counts")
	return c
}

// ---- cases --------------------------------------------------------------------------------------------------------

func idxRepository(t *testing.T, f IndexFixture) {
	_, err := f.Reader.Repository(t.Context())
	IsErr(t, err, store.ErrNotFound, "Repository before the first write")
	changes := idxFeed(t, f)
	idxUpsertRepo(t, f)
	got, err := f.Reader.Repository(t.Context())
	NoErr(t, err, "Repository")
	want := idxFacts(t, "/work/plumb")
	if got.ID != f.RepoID || !reflect.DeepEqual(got.Facts, want) || got.Volume != repo.VolumeExternal ||
		got.Watch != repo.WatchPolling || got.Generation != 0 || got.WasShallow {
		t.Fatalf("Repository = %+v, want facts %+v", got, want)
	}
	idxWantFeed(t, f, changes(), "repository", f.RepoID.String(), "primary", store.OpUpsert)

	// A shallow repository that is no longer shallow remembers it.
	for _, shallow := range []bool{true, false} {
		facts := want
		facts.Shallow = shallow
		idxUpdate(t, f, "UpsertRepository", func(tx store.IndexTx) error {
			return tx.UpsertRepository(facts, repo.VolumeLocal, repo.WatchFSEvents)
		})
	}
	got, err = f.Reader.Repository(t.Context())
	NoErr(t, err, "Repository")
	if got.Facts.Shallow || !got.WasShallow || got.Volume != repo.VolumeLocal {
		t.Fatalf("after unshallow: %+v", got)
	}

	err = f.Writer.Update(t.Context(), func(tx store.IndexTx) error {
		return tx.UpsertRepository(want, "mars", repo.WatchFSEvents)
	})
	if err == nil {
		t.Fatal("UpsertRepository accepted an unknown volume kind")
	}
}

func idxWorktrees(t *testing.T, f IndexFixture) {
	idxUpsertRepo(t, f)
	ws := []repo.Worktree{
		{Path: "/work/plumb", Main: true, Branch: "refs/heads/main", Head: IdxOID(t, 1)},
		{Path: "/work/wt-b", Branch: "refs/heads/b", Head: IdxOID(t, 2), Locked: true},
		{Path: "/work/wt-a", Head: IdxOID(t, 3), Detached: true, Prunable: true},
		{Path: "/work/wt-c", Branch: "refs/heads/unborn"},
	}
	changes := idxFeed(t, f)
	idxUpdate(t, f, "ReplaceWorktrees", func(tx store.IndexTx) error { return tx.ReplaceWorktrees(ws) })
	got := idxAll(t, 2, func(p store.Page) ([]repo.Worktree, store.Cursor, error) { return f.Reader.Worktrees(t.Context(), p) })
	wantOrder := []repo.Worktree{ws[0], ws[2], ws[1], ws[3]} // by path
	if !slices.Equal(got, wantOrder) {
		t.Fatalf("Worktrees = %+v, want %+v", got, wantOrder)
	}
	feed := changes()
	for i := range ws {
		idxWantFeed(t, f, feed, "worktree", ws[i].Path, "primary", store.OpUpsert)
	}

	changes = idxFeed(t, f)
	idxUpdate(t, f, "ReplaceWorktrees", func(tx store.IndexTx) error { return tx.ReplaceWorktrees(ws[:2]) })
	if c := idxCounts(t, f); c.Worktrees != 2 {
		t.Fatalf("worktrees after replace = %d, want 2", c.Worktrees)
	}
	idxWantFeed(t, f, changes(), "worktree", "/work/wt-a", "primary", store.OpDelete)
	idxWantFeed(t, f, changes(), "worktree", "/work/wt-c", "primary", store.OpDelete)
}

func idxRefs(t *testing.T, f IndexFixture) {
	idxUpsertRepo(t, f)
	refs := []repo.Ref{
		{Name: "refs/heads/main", OID: IdxOID(t, 1), Kind: repo.RefBranch, Upstream: "refs/remotes/origin/main"},
		{Name: "refs/remotes/origin/main", OID: IdxOID(t, 1), Kind: repo.RefRemote},
		{Name: "refs/tags/v1", OID: IdxOID(t, 2), Kind: repo.RefTag},
		{Name: "refs/heads/b", OID: IdxOID(t, 3), Kind: repo.RefBranch},
	}
	changes := idxFeed(t, f)
	idxUpdate(t, f, "UpsertRefs", func(tx store.IndexTx) error { return tx.UpsertRefs(refs) })
	got := idxAll(t, 3, func(p store.Page) ([]repo.Ref, store.Cursor, error) { return f.Reader.Refs(t.Context(), p) })
	want := []repo.Ref{refs[3], refs[0], refs[1], refs[2]}
	if !slices.Equal(got, want) {
		t.Fatalf("Refs = %+v, want %+v", got, want)
	}
	for i := range refs {
		idxWantFeed(t, f, changes(), "ref", refs[i].Name, "primary", store.OpUpsert)
	}

	moved := refs[3]
	moved.OID = IdxOID(t, 9)
	idxUpdate(t, f, "UpsertRefs", func(tx store.IndexTx) error { return tx.UpsertRefs([]repo.Ref{moved}) })
	changes = idxFeed(t, f)
	idxUpdate(t, f, "DeleteRefs", func(tx store.IndexTx) error {
		return tx.DeleteRefs([]string{"refs/tags/v1", "refs/tags/never-existed"})
	})
	got = idxAll(t, 10, func(p store.Page) ([]repo.Ref, store.Cursor, error) { return f.Reader.Refs(t.Context(), p) })
	if want := []repo.Ref{moved, refs[0], refs[1]}; !slices.Equal(got, want) {
		t.Fatalf("Refs after delete = %+v, want %+v", got, want)
	}
	feed := changes()
	idxWantFeed(t, f, feed, "ref", "refs/tags/v1", "primary", store.OpDelete)
	if idxHas(feed, "ref", "refs/tags/never-existed", "primary", store.OpDelete) {
		t.Error("deleting a ref that was not stored emitted a change")
	}
}

func idxCommits(t *testing.T, f IndexFixture) {
	idxUpsertRepo(t, f)
	var recs []store.CommitRecord
	for n := range 7 {
		recs = append(recs, IdxCommit(t, n, n%4))
	}
	changes := idxFeed(t, f)
	idxUpdate(t, f, "PutCommits", func(tx store.IndexTx) error { return tx.PutCommits(slices.Values(recs)) })
	feed := changes()
	for i := range recs {
		idxWantFeed(t, f, feed, "commit", recs[i].Commit.OID.String(), "primary", store.OpUpsert)
	}

	got := idxAll(t, 3, func(p store.Page) ([]store.StoredCommit, store.Cursor, error) {
		return f.Reader.Commits(t.Context(), p)
	})
	if len(got) != len(recs) {
		t.Fatalf("Commits returned %d, want %d", len(got), len(recs))
	}
	for i := range got { // newest first
		sc, want := &got[i], &recs[len(recs)-1-i]
		idxSameCommit(t, &sc.Commit, &want.Commit)
		if !sc.Reachable || sc.FileCount != len(want.Files) || sc.TouchesKnowledge != (len(want.Files) > 0) {
			t.Fatalf("commit %d: %+v, want %d files, knowledge %v", i, sc, len(want.Files), len(want.Files) > 0)
		}
	}

	one, err := f.Reader.Commit(t.Context(), recs[6].Commit.OID)
	NoErr(t, err, "Commit")
	idxSameCommit(t, &one.Commit, &recs[6].Commit)
	files := idxAll(t, 2, func(p store.Page) ([]store.CommitFile, store.Cursor, error) {
		return f.Reader.CommitFiles(t.Context(), recs[6].Commit.OID, p)
	})
	if len(files) != len(recs[6].Files) {
		t.Fatalf("CommitFiles returned %d, want %d", len(files), len(recs[6].Files))
	}
	want := slices.Clone(recs[6].Files)
	slices.SortFunc(want, func(a, b store.CommitFile) int { return a.Path.Compare(b.Path) })
	for i := range files {
		if !reflect.DeepEqual(files[i], want[i]) {
			t.Fatalf("file %d = %+v, want %+v", i, files[i], want[i])
		}
	}

	// Putting a commit again replaces its file changes.
	again := IdxCommit(t, 6, 1)
	idxUpdate(t, f, "PutCommits", func(tx store.IndexTx) error { return tx.PutCommits(idxSeq(again)) })
	files = idxAll(t, 10, func(p store.Page) ([]store.CommitFile, store.Cursor, error) {
		return f.Reader.CommitFiles(t.Context(), again.Commit.OID, p)
	})
	if len(files) != 1 {
		t.Fatalf("file changes after re-put = %d, want 1", len(files))
	}
}

func idxCommitPaging(t *testing.T, f IndexFixture) {
	idxUpsertRepo(t, f)
	const total = 2500
	idxUpdate(t, f, "PutCommits", func(tx store.IndexTx) error {
		return tx.PutCommits(func(yield func(store.CommitRecord) bool) {
			for n := range total {
				rec := IdxCommit(t, n, 0)
				if n%10 == 0 { // equal committer times: the oid breaks the tie
					rec.Commit.CommittedAt = Epoch.Add(time.Duration(n-1) * time.Second)
				}
				if !yield(rec) {
					return
				}
			}
		})
	})
	got := idxAll(t, store.MaxLimit, func(p store.Page) ([]store.StoredCommit, store.Cursor, error) {
		return f.Reader.Commits(t.Context(), p)
	})
	if len(got) != total {
		t.Fatalf("paging returned %d commits, want %d", len(got), total)
	}
	seen := make(map[core.ObjectID]bool, total)
	for i := range got {
		sc := &got[i]
		if seen[sc.Commit.OID] {
			t.Fatalf("commit %s returned twice", sc.Commit.OID)
		}
		seen[sc.Commit.OID] = true
		if i > 0 {
			prev := got[i-1].Commit
			older := sc.Commit.CommittedAt.Before(prev.CommittedAt) ||
				(sc.Commit.CommittedAt.Equal(prev.CommittedAt) && sc.Commit.OID.Compare(prev.OID) < 0)
			if !older {
				t.Fatalf("commit %d (%s) is not older than commit %d (%s)", i, sc.Commit.OID, i-1, prev.OID)
			}
		}
	}
	// The default limit applies to a zero limit, and no limit goes past the maximum.
	first, _, err := f.Reader.Commits(t.Context(), store.Page{})
	NoErr(t, err, "Commits default")
	if len(first) != store.DefaultLimit {
		t.Fatalf("default page = %d, want %d", len(first), store.DefaultLimit)
	}
	big, _, err := f.Reader.Commits(t.Context(), store.Page{Limit: 10 * store.MaxLimit})
	NoErr(t, err, "Commits big")
	if len(big) != store.MaxLimit {
		t.Fatalf("page for a huge limit = %d, want %d", len(big), store.MaxLimit)
	}
}

func idxUnreachable(t *testing.T, f IndexFixture) {
	idxUpsertRepo(t, f)
	idxUpdate(t, f, "PutCommits", func(tx store.IndexTx) error {
		return tx.PutCommits(idxSeq(IdxCommit(t, 0, 1), IdxCommit(t, 1, 1), IdxCommit(t, 2, 1)))
	})
	changes := idxFeed(t, f)
	idxUpdate(t, f, "MarkUnreachable", func(tx store.IndexTx) error {
		return tx.MarkUnreachable(idxSeq(IdxOID(t, 1), IdxOID(t, 99)))
	})
	idxWantFeed(t, f, changes(), "commit", IdxOID(t, 1).String(), "primary", store.OpUpsert)
	got := idxAll(t, 10, func(p store.Page) ([]store.StoredCommit, store.Cursor, error) {
		return f.Reader.Commits(t.Context(), p)
	})
	if len(got) != 2 {
		t.Fatalf("Commits lists %d, want the 2 reachable ones", len(got))
	}
	sc, err := f.Reader.Commit(t.Context(), IdxOID(t, 1))
	NoErr(t, err, "Commit")
	if sc.Reachable || sc.FileCount != 1 {
		t.Fatalf("unreachable commit = %+v, want it kept with its file", sc)
	}
	idxUpdate(t, f, "PutCommits", func(tx store.IndexTx) error { return tx.PutCommits(idxSeq(IdxCommit(t, 1, 1))) })
	if sc, _ = f.Reader.Commit(t.Context(), IdxOID(t, 1)); !sc.Reachable {
		t.Fatal("a commit put again must be reachable")
	}
}

func idxSnapshotSetup(t *testing.T, f IndexFixture) (def, branch, wt, commit store.Snapshot) {
	idxUpsertRepo(t, f)
	idxUpdate(t, f, "setup", func(tx store.IndexTx) error {
		return errors.Join(
			tx.ReplaceWorktrees([]repo.Worktree{{Path: "/work/plumb", Main: true}, {Path: "/work/wt"}}),
			tx.PutCommits(idxSeq(IdxCommit(t, 0, 0), IdxCommit(t, 1, 0), IdxCommit(t, 2, 0))))
	})
	ahead, behind := 2, 0
	def = store.Snapshot{
		Key: store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/main"}, Tip: IdxOID(t, 2),
		Default: true, State: store.SnapshotReady, Generation: 3, IndexedAt: Epoch.Add(time.Minute),
	}
	branch = store.Snapshot{
		Key: store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/feature"}, Tip: IdxOID(t, 1),
		Base: &def.Key, MergeBase: IdxOID(t, 0), Ahead: &ahead, Behind: &behind, State: store.SnapshotIndexing,
		LastUsedAt: Epoch.Add(2 * time.Minute),
	}
	wt = store.Snapshot{
		Key: store.SnapshotKey{Kind: store.SnapshotWorktree, Name: "/work/wt"}, Tip: IdxOID(t, 2),
		Base: &def.Key, IncludesUncommitted: true, State: store.SnapshotPending,
	}
	commit = store.Snapshot{
		Key: store.SnapshotKey{Kind: store.SnapshotCommit, Name: IdxOID(t, 1).String()}, Tip: IdxOID(t, 1),
		Base: &def.Key, MergedIntoDefault: true, State: store.SnapshotStale,
	}
	return def, branch, wt, commit
}

func idxSameSnapshot(t *testing.T, got, want *store.Snapshot) {
	t.Helper()
	g, w := *got, *want
	if g.Base != nil && w.Base != nil && *g.Base == *w.Base {
		g.Base, w.Base = nil, nil
	}
	if g.Ahead != nil && w.Ahead != nil && *g.Ahead == *w.Ahead {
		g.Ahead, w.Ahead = nil, nil
	}
	if g.Behind != nil && w.Behind != nil && *g.Behind == *w.Behind {
		g.Behind, w.Behind = nil, nil
	}
	if !g.IndexedAt.Equal(w.IndexedAt) || !g.LastUsedAt.Equal(w.LastUsedAt) {
		t.Fatalf("snapshot %v times = %v %v, want %v %v", w.Key, g.IndexedAt, g.LastUsedAt, w.IndexedAt, w.LastUsedAt)
	}
	g.IndexedAt, g.LastUsedAt, w.IndexedAt, w.LastUsedAt = time.Time{}, time.Time{}, time.Time{}, time.Time{}
	if !reflect.DeepEqual(g, w) {
		t.Fatalf("snapshot read back as %+v, want %+v", g, w)
	}
}

func idxSnapshots(t *testing.T, f IndexFixture) {
	def, branch, wt, commit := idxSnapshotSetup(t, f)
	changes := idxFeed(t, f)
	for _, s := range []*store.Snapshot{&def, &branch, &wt, &commit} {
		idxUpdate(t, f, "UpsertSnapshot", func(tx store.IndexTx) error { return tx.UpsertSnapshot(*s) })
	}
	feed := changes()
	idxWantFeed(t, f, feed, "snapshot", "branch:refs/heads/main", "primary", store.OpUpsert) // the default: view primary
	idxWantFeed(t, f, feed, "snapshot", "branch:refs/heads/feature", "branch:refs/heads/feature", store.OpUpsert)
	idxWantFeed(t, f, feed, "snapshot", "worktree:/work/wt", "worktree:/work/wt", store.OpUpsert)
	idxWantFeed(t, f, feed, "snapshot", string(commit.Key.Kind)+":"+commit.Key.Name, "commit:"+commit.Key.Name, store.OpUpsert)

	got := idxAll(t, 3, func(p store.Page) ([]store.Snapshot, store.Cursor, error) { return f.Reader.Snapshots(t.Context(), p) })
	if len(got) != 4 {
		t.Fatalf("Snapshots returned %d, want 4", len(got))
	}
	// Ordered by kind, then name: branch feature, branch main, commit, worktree.
	order := []*store.Snapshot{&branch, &def, &commit, &wt}
	for i := range order {
		idxSameSnapshot(t, &got[i], order[i])
	}

	// Upserting again changes nothing; updating changes the row in place.
	idxUpdate(t, f, "UpsertSnapshot", func(tx store.IndexTx) error { return tx.UpsertSnapshot(def) })
	branch.State, branch.Generation = store.SnapshotReady, 7
	idxUpdate(t, f, "UpsertSnapshot", func(tx store.IndexTx) error { return tx.UpsertSnapshot(branch) })
	if c := idxCounts(t, f); c.Snapshots != 4 {
		t.Fatalf("snapshots = %d, want 4", c.Snapshots)
	}
	got = idxAll(t, 10, func(p store.Page) ([]store.Snapshot, store.Cursor, error) { return f.Reader.Snapshots(t.Context(), p) })
	idxSameSnapshot(t, &got[0], &branch)

	// A tip that is not stored is refused.
	bad := branch
	bad.Tip = IdxOID(t, 500)
	err := f.Writer.Update(t.Context(), func(tx store.IndexTx) error { return tx.UpsertSnapshot(bad) })
	IsErr(t, err, store.ErrNotFound, "UpsertSnapshot with an unknown tip")
}

func idxHomeFiles(t *testing.T, f IndexFixture) {
	def, branch, _, _ := idxSnapshotSetup(t, f)
	idxUpdate(t, f, "UpsertSnapshot", func(tx store.IndexTx) error {
		return errors.Join(tx.UpsertSnapshot(def), tx.UpsertSnapshot(branch))
	})
	mk := func(p string, n int, adapter string) store.SnapshotFile {
		return store.SnapshotFile{
			Path: idxPath(t, p), Content: idxBlob(t, n), Status: store.FileClean, Kind: store.FileKnowledge,
			Adapter: adapter, Availability: repo.Present,
		}
	}
	// Blob 1: in the default at docs/z.md and in the branch at a.md: the default wins over a smaller path.
	// Blob 2: only in the branch, at two paths: the smaller wins. Blob 3: in the default at two paths.
	idxUpdate(t, f, "files", func(tx store.IndexTx) error {
		return errors.Join(
			tx.PutSnapshotFiles(def.Key, slices.Values([]store.SnapshotFile{
				mk("docs/z.md", 1, "markdown"), mk("docs/decisions/0001-x.md", 3, "adr"), mk("notes/x.md", 3, "markdown"),
			})),
			tx.PutSnapshotFiles(branch.Key, slices.Values([]store.SnapshotFile{
				mk("a.md", 1, "markdown"), mk("docs/decisions/0002-y.md", 2, "adr"), mk("b.md", 2, "markdown"),
				{Path: idxPath(t, "gone.md"), Status: store.FileTombstone, Kind: store.FileKnowledge, Availability: repo.Present},
			})))
	})
	got, err := f.Reader.HomeFiles(t.Context(), []core.ContentOID{idxBlob(t, 2), idxBlob(t, 1), idxBlob(t, 3), idxBlob(t, 9), idxBlob(t, 1)})
	NoErr(t, err, "HomeFiles")
	want := map[core.ContentOID]string{idxBlob(t, 1): "docs/z.md", idxBlob(t, 2): "b.md", idxBlob(t, 3): "docs/decisions/0001-x.md"}
	if len(got) != len(want) {
		t.Fatalf("HomeFiles = %v, want %v", got, want)
	}
	for oid, p := range want {
		if h := got[oid]; h.Path.String() != p || h.Content != oid {
			t.Fatalf("home of %v = %+v, want %s", oid, h, p)
		}
	}
	if got[idxBlob(t, 3)].Adapter != "adr" {
		t.Fatalf("home of blob 3 carries adapter %q, want its file's", got[idxBlob(t, 3)].Adapter)
	}
}

func idxSnapshotFiles(t *testing.T, f IndexFixture) {
	def, branch, _, _ := idxSnapshotSetup(t, f)
	idxUpdate(t, f, "UpsertSnapshot", func(tx store.IndexTx) error {
		return errors.Join(tx.UpsertSnapshot(def), tx.UpsertSnapshot(branch))
	})
	size := int64(42)
	mk := func(p string, n int, avail repo.Availability) store.SnapshotFile {
		return store.SnapshotFile{
			Path: idxPath(t, p), Content: idxBlob(t, n), Status: store.FileClean, Kind: store.FileKnowledge,
			Language: "markdown", Adapter: "md", Size: &size, Availability: avail,
		}
	}
	files := []store.SnapshotFile{
		mk("docs/a.md", 1, repo.Present),
		mk("docs/b.md", 2, repo.NotCheckedOut),
		mk("docs/c.md", 3, repo.BlobUnavailable),
		{
			Path: idxPath(t, "notes/secret.md"), Status: store.FileUntracked, Kind: store.FileKnowledge,
			IgnoredUntracked: true, Availability: repo.Dataless,
		},
		{Path: idxPath(t, "gone.md"), Status: store.FileTombstone, Kind: store.FileOther, Availability: repo.OfflineVolume},
	}
	changes := idxFeed(t, f)
	idxUpdate(t, f, "PutSnapshotFiles", func(tx store.IndexTx) error {
		return tx.PutSnapshotFiles(def.Key, slices.Values(files))
	})
	idxWantFeed(t, f, changes(), "snapshot", "branch:refs/heads/main", "primary", store.OpUpsert)
	got := idxAll(t, 2, func(p store.Page) ([]store.SnapshotFile, store.Cursor, error) {
		return f.Reader.SnapshotFiles(t.Context(), def.Key, p)
	})
	want := []store.SnapshotFile{files[0], files[1], files[2], files[4], files[3]} // by path
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("SnapshotFiles = %+v, want %+v", got, want)
	}
	other, _, err := f.Reader.SnapshotFiles(t.Context(), branch.Key, store.Page{})
	NoErr(t, err, "SnapshotFiles of the other snapshot")
	if len(other) != 0 {
		t.Fatalf("another snapshot has %d files", len(other))
	}

	// Putting again updates in place; deleting removes.
	changed := files[0]
	changed.Status = store.FileModified
	changed.Availability = repo.Dataless
	idxUpdate(t, f, "PutSnapshotFiles", func(tx store.IndexTx) error {
		return tx.PutSnapshotFiles(def.Key, idxSeq(changed))
	})
	idxUpdate(t, f, "DeleteSnapshotFiles", func(tx store.IndexTx) error {
		return tx.DeleteSnapshotFiles(def.Key, idxSeq(files[1].Path, idxPath(t, "never/there.md")))
	})
	got = idxAll(t, 10, func(p store.Page) ([]store.SnapshotFile, store.Cursor, error) {
		return f.Reader.SnapshotFiles(t.Context(), def.Key, p)
	})
	if len(got) != 4 || !reflect.DeepEqual(got[0], changed) || got[1].Path != files[2].Path {
		t.Fatalf("SnapshotFiles after update = %+v", got)
	}
	if c := idxCounts(t, f); c.SnapshotFiles != 4 {
		t.Fatalf("snapshot files = %d, want 4", c.SnapshotFiles)
	}
}

func idxDefaultMoves(t *testing.T, f IndexFixture) {
	def, branch, _, _ := idxSnapshotSetup(t, f)
	idxUpdate(t, f, "UpsertSnapshot", func(tx store.IndexTx) error {
		return errors.Join(tx.UpsertSnapshot(def), tx.UpsertSnapshot(branch))
	})
	changes := idxFeed(t, f)
	promoted := branch
	promoted.Default = true
	idxUpdate(t, f, "UpsertSnapshot", func(tx store.IndexTx) error { return tx.UpsertSnapshot(promoted) })
	got := idxAll(t, 10, func(p store.Page) ([]store.Snapshot, store.Cursor, error) { return f.Reader.Snapshots(t.Context(), p) })
	defaults := 0
	for i := range got {
		if got[i].Default {
			defaults++
			if got[i].Key != branch.Key {
				t.Fatalf("default is %v, want %v", got[i].Key, branch.Key)
			}
		}
	}
	if defaults != 1 {
		t.Fatalf("%d default snapshots, want 1", defaults)
	}
	feed := changes()
	idxWantFeed(t, f, feed, "snapshot", "branch:refs/heads/feature", "primary", store.OpUpsert)
	idxWantFeed(t, f, feed, "snapshot", "branch:refs/heads/main", "branch:refs/heads/main", store.OpUpsert)
}

func idxCheckpoint(t *testing.T, f IndexFixture) {
	idxUpsertRepo(t, f)
	_, ok, err := f.Reader.Checkpoint(t.Context())
	NoErr(t, err, "Checkpoint")
	if ok {
		t.Fatal("a fresh index has a checkpoint")
	}
	cp := change.Checkpoint{EventID: 1 << 40, Volumes: []string{"uuid-a", "uuid-b"}}
	changes := idxFeed(t, f)
	idxUpdate(t, f, "RecordCheckpoint", func(tx store.IndexTx) error { return tx.RecordCheckpoint(cp) })
	got, ok, err := f.Reader.Checkpoint(t.Context())
	NoErr(t, err, "Checkpoint")
	if !ok || !reflect.DeepEqual(got, cp) {
		t.Fatalf("Checkpoint = %+v %v, want %+v", got, ok, cp)
	}
	idxWantFeed(t, f, changes(), "repository", f.RepoID.String(), "primary", store.OpUpsert)
	// Upserting the repository keeps the checkpoint.
	idxUpsertRepo(t, f)
	if got, _, _ = f.Reader.Checkpoint(t.Context()); !reflect.DeepEqual(got, cp) {
		t.Fatalf("Checkpoint after UpsertRepository = %+v, want %+v", got, cp)
	}
}

func idxRootPath(t *testing.T, f IndexFixture) {
	def, _, _, _ := idxSnapshotSetup(t, f)
	idxUpdate(t, f, "UpsertSnapshot", func(tx store.IndexTx) error { return tx.UpsertSnapshot(def) })
	before := idxAll(t, 10, func(p store.Page) ([]store.StoredCommit, store.Cursor, error) {
		return f.Reader.Commits(t.Context(), p)
	})
	countsBefore := idxCounts(t, f)
	changes := idxFeed(t, f)
	idxUpdate(t, f, "UpdateRootPath", func(tx store.IndexTx) error { return tx.UpdateRootPath("/moved/plumb") })
	r, err := f.Reader.Repository(t.Context())
	NoErr(t, err, "Repository")
	if r.Facts.WorktreeRoot != "/moved/plumb" {
		t.Fatalf("root path = %q", r.Facts.WorktreeRoot)
	}
	ws := idxAll(t, 10, func(p store.Page) ([]repo.Worktree, store.Cursor, error) { return f.Reader.Worktrees(t.Context(), p) })
	if len(ws) != 2 || ws[0].Path != "/moved/plumb" || !ws[0].Main || ws[1].Path != "/work/wt" {
		t.Fatalf("worktrees after move = %+v", ws)
	}
	after := idxAll(t, 10, func(p store.Page) ([]store.StoredCommit, store.Cursor, error) {
		return f.Reader.Commits(t.Context(), p)
	})
	if !reflect.DeepEqual(before, after) || idxCounts(t, f) != countsBefore {
		t.Fatal("UpdateRootPath changed commits or row counts")
	}
	feed := changes()
	idxWantFeed(t, f, feed, "repository", f.RepoID.String(), "primary", store.OpUpsert)
	idxWantFeed(t, f, feed, "worktree", "/moved/plumb", "primary", store.OpUpsert)
	if len(feed) != 2 {
		t.Fatalf("UpdateRootPath emitted %d changes, want 2", len(feed))
	}
}

func idxBumpGeneration(t *testing.T, f IndexFixture) {
	err := f.Writer.Update(t.Context(), func(tx store.IndexTx) error { return tx.BumpGeneration() })
	IsErr(t, err, store.ErrNotFound, "BumpGeneration before the repository row")
	idxUpsertRepo(t, f)
	countsBefore := idxCounts(t, f)
	changes := idxFeed(t, f)
	for range 2 {
		idxUpdate(t, f, "BumpGeneration", func(tx store.IndexTx) error { return tx.BumpGeneration() })
	}
	r, err := f.Reader.Repository(t.Context())
	NoErr(t, err, "Repository")
	if r.Generation != 2 {
		t.Fatalf("generation after two publishes = %d, want 2", r.Generation)
	}
	if idxCounts(t, f) != countsBefore {
		t.Fatal("BumpGeneration changed row counts")
	}
	feed := changes()
	if len(feed) != 2 {
		t.Fatalf("two publishes emitted %d changes, want 2", len(feed))
	}
	idxWantFeed(t, f, feed, "repository", f.RepoID.String(), "primary", store.OpUpsert)
	// Re-writing the repository's facts keeps the generation.
	idxUpsertRepo(t, f)
	if r, err = f.Reader.Repository(t.Context()); err != nil || r.Generation != 2 {
		t.Fatalf("generation after UpsertRepository = %d (%v), want 2", r.Generation, err)
	}
}

// idxPopulate writes one of everything.
func idxPopulate(t *testing.T, f IndexFixture) {
	def, branch, _, _ := idxSnapshotSetup(t, f)
	idxUpdate(t, f, "populate", func(tx store.IndexTx) error {
		return errors.Join(
			tx.UpsertRefs([]repo.Ref{{Name: "refs/heads/main", OID: IdxOID(t, 2), Kind: repo.RefBranch}}),
			tx.UpsertSnapshot(def), tx.UpsertSnapshot(branch),
			tx.PutSnapshotFiles(def.Key, idxSeq(store.SnapshotFile{
				Path: idxPath(t, "a.md"), Status: store.FileClean, Kind: store.FileKnowledge, Availability: repo.Present,
			})),
			tx.RecordCheckpoint(change.Checkpoint{EventID: 5}))
	})
}

func idxIdempotent(t *testing.T, f IndexFixture) {
	idxPopulate(t, f)
	counts := idxCounts(t, f)
	commits := idxAll(t, 10, func(p store.Page) ([]store.StoredCommit, store.Cursor, error) {
		return f.Reader.Commits(t.Context(), p)
	})
	snaps := idxAll(t, 10, func(p store.Page) ([]store.Snapshot, store.Cursor, error) { return f.Reader.Snapshots(t.Context(), p) })
	idxPopulate(t, f)
	if got := idxCounts(t, f); got != counts {
		t.Fatalf("counts after a re-run = %+v, want %+v", got, counts)
	}
	if got := idxAll(t, 10, func(p store.Page) ([]store.StoredCommit, store.Cursor, error) {
		return f.Reader.Commits(t.Context(), p)
	}); !reflect.DeepEqual(got, commits) {
		t.Fatalf("commits changed on a re-run")
	}
	if got := idxAll(t, 10, func(p store.Page) ([]store.Snapshot, store.Cursor, error) { return f.Reader.Snapshots(t.Context(), p) }); !reflect.DeepEqual(got, snaps) {
		t.Fatalf("snapshots changed on a re-run")
	}
}

func idxFailedUpdate(t *testing.T, f IndexFixture) {
	idxUpsertRepo(t, f)
	before := idxCounts(t, f)
	changes := idxFeed(t, f)
	boom := errors.New("boom")
	err := f.Writer.Update(t.Context(), func(tx store.IndexTx) error {
		if err := tx.PutCommits(idxSeq(IdxCommit(t, 0, 2), IdxCommit(t, 1, 2))); err != nil {
			return err
		}
		if err := tx.UpsertRefs([]repo.Ref{{Name: "refs/heads/x", OID: IdxOID(t, 1), Kind: repo.RefBranch}}); err != nil {
			return err
		}
		return boom
	})
	IsErr(t, err, boom, "Update")
	if got := idxCounts(t, f); got != before {
		t.Fatalf("counts after a failed Update = %+v, want %+v", got, before)
	}
	if feed := changes(); len(feed) != 0 {
		t.Fatalf("a failed Update left %d feed rows", len(feed))
	}
}

func idxCursors(t *testing.T, f IndexFixture) {
	idxUpsertRepo(t, f)
	idxUpdate(t, f, "put", func(tx store.IndexTx) error {
		return errors.Join(
			tx.UpsertRefs([]repo.Ref{
				{Name: "refs/heads/a", OID: IdxOID(t, 1), Kind: repo.RefBranch},
				{Name: "refs/heads/b", OID: IdxOID(t, 1), Kind: repo.RefBranch},
			}),
			tx.PutCommits(idxSeq(IdxCommit(t, 0, 0), IdxCommit(t, 1, 0))))
	})
	_, refCursor, err := f.Reader.Refs(t.Context(), store.Page{Limit: 1})
	NoErr(t, err, "Refs")
	if refCursor == "" {
		t.Fatal("no cursor after a page with more rows")
	}
	for _, bad := range []store.Cursor{"garbage", "ix1.!!", "ix1."} {
		_, _, err := f.Reader.Refs(t.Context(), store.Page{Cursor: bad, Limit: 1})
		IsErr(t, err, store.ErrInvalidCursor, "Refs with cursor "+string(bad))
	}
	_, _, err = f.Reader.Commits(t.Context(), store.Page{Cursor: refCursor, Limit: 1})
	IsErr(t, err, store.ErrInvalidCursor, "Commits with a Refs cursor")
	_, _, err = f.Reader.Worktrees(t.Context(), store.Page{Cursor: refCursor, Limit: 1})
	IsErr(t, err, store.ErrInvalidCursor, "Worktrees with a Refs cursor")
}

func idxNotFound(t *testing.T, f IndexFixture) {
	ctx := context.Background()
	idxUpsertRepo(t, f)
	_, err := f.Reader.Commit(ctx, IdxOID(t, 1))
	IsErr(t, err, store.ErrNotFound, "Commit")
	_, _, err = f.Reader.CommitFiles(ctx, IdxOID(t, 1), store.Page{})
	IsErr(t, err, store.ErrNotFound, "CommitFiles")
	_, _, err = f.Reader.SnapshotFiles(ctx, store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/x"}, store.Page{})
	IsErr(t, err, store.ErrNotFound, "SnapshotFiles")
	err = f.Writer.Update(ctx, func(tx store.IndexTx) error {
		return tx.PutSnapshotFiles(store.SnapshotKey{Kind: store.SnapshotFolder}, idxSeq(store.SnapshotFile{
			Path: idxPath(t, "a.md"), Status: store.FileClean, Kind: store.FileOther, Availability: repo.Present,
		}))
	})
	IsErr(t, err, store.ErrNotFound, "PutSnapshotFiles on an unknown snapshot")
	err = f.Writer.Update(ctx, func(tx store.IndexTx) error { return tx.UpsertRefs(nil) })
	NoErr(t, err, "empty UpsertRefs")
}
