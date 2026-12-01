package gitingest

import (
	"crypto/rand"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/change"
	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/git/contract"
	"plumb.app/backend/internal/git/reposource"
	"plumb.app/backend/internal/git/runner"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
	recindex "plumb.app/backend/internal/store/records/index"
	schema "plumb.app/backend/internal/store/schema/index"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport"
)

type env struct {
	g  *Ingester
	r  store.IndexReader
	id repo.RepoID
}

// setup opens a real Source over dir and a fresh index store.
func setup(t *testing.T, dir string) env {
	t.Helper()
	src := openSource(t, dir)
	clk := storetest.NewClock(storetest.Epoch)
	db, err := infra.OpenDB(t.Context(), filepath.Join(t.TempDir(), "index.sqlite"), infra.KindIndex,
		infra.OpenOptions{Clock: clk, Migrations: schema.Migrations(), Lane: infra.LaneOptions{Window: time.Millisecond}})
	storetest.NoErr(t, err, "OpenDB")
	t.Cleanup(func() { storetest.NoErr(t, db.Close(), "Close") })
	id := ids.NewV7(clk, rand.Reader).New()
	x, err := recindex.New(db, id)
	storetest.NoErr(t, err, "New")
	g := New(id, src, x, Deps{VolumeKind: repo.VolumeLocal, WatchMode: repo.WatchFSEvents, Clock: clk, Reader: x})
	return env{g: g, r: x, id: id}
}

// openSource opens a real Source over dir. A Source reads the repository's facts once, when it is opened.
func openSource(t *testing.T, dir string) repo.Source {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("real git tests need a unix shell")
	}
	path, err := exec.LookPath("git")
	if err != nil {
		t.Skip("no git on PATH")
	}
	out, err := exec.CommandContext(t.Context(), path, "--version").Output() //nolint:gosec // G204: the git on PATH, fixed arguments.
	storetest.NoErr(t, err, "git --version")
	version, err := contract.ParseVersion(string(out))
	storetest.NoErr(t, err, "ParseVersion")
	if version.Compare(contract.MinimumSupported) < 0 {
		t.Skipf("git %s is too old", version)
	}
	scratch := testsupport.ScratchEnv(t)
	exe := contract.Executable{Path: path, Version: version}
	pool, err := runner.NewPool(runner.Config{Git: exe, Environ: func() []string { return scratch }})
	storetest.NoErr(t, err, "NewPool")
	real, err := filepath.EvalSymlinks(dir)
	storetest.NoErr(t, err, "EvalSymlinks")
	src, err := reposource.Open(t.Context(), reposource.Deps{Runner: pool.ForRepo(), Executable: exe, Root: real})
	storetest.NoErr(t, err, "Open")
	t.Cleanup(func() { _ = src.(io.Closer).Close() })
	return src
}

func gitLines(t *testing.T, dir string, args ...string) []string {
	t.Helper()
	out := strings.TrimSpace(testsupport.ScratchGit(t, dir, args...))
	if out == "" {
		return nil
	}
	return strings.Split(out, "\n")
}

func counts(t *testing.T, e env) store.IndexCounts {
	t.Helper()
	c, err := e.r.Counts(t.Context())
	storetest.NoErr(t, err, "Counts")
	return c
}

func snapshotFiles(t *testing.T, e env, key store.SnapshotKey) []store.SnapshotFile {
	t.Helper()
	var all []store.SnapshotFile
	var cur store.Cursor
	for {
		page, next, err := e.r.SnapshotFiles(t.Context(), key, store.Page{Cursor: cur, Limit: 500})
		storetest.NoErr(t, err, "SnapshotFiles")
		all = append(all, page...)
		if next == "" {
			return all
		}
		cur = next
	}
}

func availabilityCounts(files []store.SnapshotFile) map[repo.Availability]int {
	m := map[repo.Availability]int{}
	for _, f := range files {
		m[f.Availability]++
	}
	return m
}

func TestIngestTelltale(t *testing.T) {
	root := testsupport.Sandbox(t, "small", "telltale", "telltale-wt-can")
	dir := filepath.Join(root, "telltale")
	e := setup(t, dir)
	storetest.NoErr(t, e.g.Ingest(t.Context()), "Ingest")

	c := counts(t, e)
	if want := int64(len(gitLines(t, dir, "rev-list", "--all"))); c.Commits != want {
		t.Fatalf("commits %d, rev-list --all %d", c.Commits, want)
	}
	if want := int64(len(gitLines(t, dir, "for-each-ref"))); c.Refs != want {
		t.Fatalf("refs %d, for-each-ref %d", c.Refs, want)
	}
	if c.Worktrees != 2 {
		t.Fatalf("worktrees %d, want 2", c.Worktrees)
	}
	if c.CommitFiles == 0 || c.Snapshots != 1 || c.SnapshotFiles == 0 {
		t.Fatalf("counts %+v", c)
	}
	rec, err := e.r.Repository(t.Context())
	storetest.NoErr(t, err, "Repository")
	if rec.Volume != repo.VolumeLocal || rec.Watch != repo.WatchFSEvents || rec.Facts.RootCommit.IsZero() {
		t.Fatalf("repository %+v", rec)
	}
	snaps, _, err := e.r.Snapshots(t.Context(), store.Page{Limit: 10})
	storetest.NoErr(t, err, "Snapshots")
	s := snaps[0]
	if s.Key.Kind != store.SnapshotBranch || !s.Default || s.State != store.SnapshotReady || s.Key.Name != rec.Facts.DefaultRef {
		t.Fatalf("snapshot %+v", s)
	}
	files := snapshotFiles(t, e, s.Key)
	if want := len(gitLines(t, dir, "ls-tree", "-r", "--name-only", s.Tip.String())); len(files) != want {
		t.Fatalf("snapshot files %d, ls-tree %d", len(files), want)
	}
	knowledge := 0
	for _, f := range files {
		if f.Availability != repo.Present || f.Status != store.FileClean {
			t.Fatalf("file %s: %s %s", f.Path, f.Availability, f.Status)
		}
		if f.Kind == store.FileKnowledge {
			knowledge++
		}
	}
	if knowledge == 0 {
		t.Fatal("no knowledge file classified")
	}
	// Some commit touches a knowledge file.
	touched := false
	commits, _, err := e.r.Commits(t.Context(), store.Page{Limit: 500})
	storetest.NoErr(t, err, "Commits")
	for _, sc := range commits {
		touched = touched || sc.TouchesKnowledge
	}
	if !touched {
		t.Fatal("no commit touches knowledge")
	}
}

func TestIngestIsIdempotentAndDoesNotRewalk(t *testing.T) {
	root := testsupport.Sandbox(t, "small", "telltale", "telltale-wt-can")
	e := setup(t, filepath.Join(root, "telltale"))
	storetest.NoErr(t, e.g.Ingest(t.Context()), "Ingest")
	first, firstCounters := counts(t, e), e.g.Counters()
	if firstCounters.CommitsWritten != first.Commits || firstCounters.HistoryWalks == 0 {
		t.Fatalf("counters %+v for %+v", firstCounters, first)
	}
	storetest.NoErr(t, e.g.Ingest(t.Context()), "Ingest again")
	if got := counts(t, e); got != first {
		t.Fatalf("counts changed: %+v then %+v", first, got)
	}
	if got := e.g.Counters(); got != firstCounters {
		t.Fatalf("a repeat run walked again: %+v then %+v", firstCounters, got)
	}
	// A new Ingester over the same index (a restart) continues from the stored refs: no walk either.
	again := New(e.id, e.g.src, e.g.w, Deps{VolumeKind: repo.VolumeLocal, WatchMode: repo.WatchFSEvents, Reader: e.r})
	storetest.NoErr(t, again.Ingest(t.Context()), "Ingest after restart")
	if got := again.Counters(); got != (Counters{}) {
		t.Fatalf("a restart walked again: %+v", got)
	}
	if got := counts(t, e); got != first {
		t.Fatalf("counts changed after restart: %+v then %+v", first, got)
	}
}

func TestIncrementalWalkAndUnreachable(t *testing.T) {
	root := testsupport.Sandbox(t, "small", "telltale", "telltale-wt-can")
	dir := filepath.Join(root, "telltale")
	e := setup(t, dir)
	storetest.NoErr(t, e.g.Ingest(t.Context()), "Ingest")
	before := counts(t, e)
	base := e.g.Counters()

	testsupport.ScratchGit(t, dir, "commit", "--allow-empty", "-m", "one more")
	testsupport.ScratchGit(t, dir, "branch", "doomed", "HEAD")
	storetest.NoErr(t, e.g.Ingest(t.Context()), "Ingest new commit")
	if got := e.g.Counters().CommitsWritten - base.CommitsWritten; got != 1 {
		t.Fatalf("incremental wrote %d commits, want 1", got)
	}
	if got := counts(t, e); got.Commits != before.Commits+1 || got.Refs != before.Refs+1 {
		t.Fatalf("counts %+v after %+v", got, before)
	}

	// Rewrite the branch: the old tip is orphaned, and a deleted ref disappears.
	head := strings.TrimSpace(testsupport.ScratchGit(t, dir, "rev-parse", "HEAD"))
	testsupport.ScratchGit(t, dir, "branch", "-D", "doomed")
	testsupport.ScratchGit(t, dir, "reset", "--hard", "HEAD~1")
	storetest.NoErr(t, e.g.Ingest(t.Context()), "Ingest after reset")
	oid, err := core.ParseObjectID(head)
	storetest.NoErr(t, err, "ParseObjectID")
	sc, err := e.r.Commit(t.Context(), oid)
	storetest.NoErr(t, err, "Commit")
	if sc.Reachable {
		t.Fatal("orphaned commit is still reachable")
	}
	if got := counts(t, e); got.Commits != before.Commits+1 || got.Refs != before.Refs {
		t.Fatalf("counts %+v after %+v", got, before)
	}
}

func TestSparseCheckoutNotCheckedOut(t *testing.T) {
	root := testsupport.Sandbox(t, "edge", "sparseCheckout")
	e := setup(t, filepath.Join(root, "sparseCheckout"))
	storetest.NoErr(t, e.g.Ingest(t.Context()), "Ingest")
	rec, err := e.r.Repository(t.Context())
	storetest.NoErr(t, err, "Repository")
	if !rec.Facts.Sparse {
		t.Fatal("fixture is not sparse")
	}
	snaps, _, _ := e.r.Snapshots(t.Context(), store.Page{Limit: 10})
	got := availabilityCounts(snapshotFiles(t, e, snaps[0].Key))
	if got[repo.NotCheckedOut] != 3 || got[repo.Present] != 2 || len(got) != 2 {
		t.Fatalf("availability %v, want 2 present and 3 not_checked_out", got)
	}
}

func TestPartialCloneCommitSnapshot(t *testing.T) {
	root := testsupport.Sandbox(t, "edge", "partialClone", "partialClone-origin")
	clone := filepath.Join(root, "partialClone")
	accessLog := testsupport.InstallLoggingPromisor(t, clone, filepath.Join(root, "partialClone-origin"))
	e := setup(t, clone)
	storetest.NoErr(t, e.g.Ingest(t.Context()), "Ingest")
	rec, err := e.r.Repository(t.Context())
	storetest.NoErr(t, err, "Repository")
	if !rec.Facts.PartialClone || len(rec.Facts.PromisorRemotes) == 0 {
		t.Fatalf("facts %+v", rec.Facts)
	}
	lines := gitLines(t, clone, "rev-list", "--max-parents=0", "--all")
	first, err := core.ParseObjectID(lines[len(lines)-1])
	storetest.NoErr(t, err, "ParseObjectID")
	storetest.NoErr(t, e.g.SnapshotAtCommit(t.Context(), first), "SnapshotAtCommit")
	files := snapshotFiles(t, e, store.SnapshotKey{Kind: store.SnapshotCommit, Name: first.String()})
	got := availabilityCounts(files)
	if len(files) == 0 || got[repo.BlobUnavailable] == 0 {
		t.Fatalf("availability %v over %d files, want blob_unavailable rows", got, len(files))
	}
	snaps, _, _ := e.r.Snapshots(t.Context(), store.Page{Limit: 10})
	var commitSnap *store.Snapshot
	for i := range snaps {
		if snaps[i].Key.Kind == store.SnapshotCommit {
			commitSnap = &snaps[i]
		}
	}
	if commitSnap == nil || commitSnap.State != store.SnapshotReady || commitSnap.Default || commitSnap.Base != nil {
		t.Fatalf("commit snapshot %+v", commitSnap)
	}
	if data, err := os.ReadFile(accessLog); err == nil && len(data) != 0 { //nolint:gosec // G304: the sandbox log.
		t.Fatalf("promisor was contacted:\n%s", data)
	}
}

func TestShallowFlag(t *testing.T) {
	root := testsupport.Sandbox(t, "small", "telltale-shallow")
	e := setup(t, filepath.Join(root, "telltale-shallow"))
	storetest.NoErr(t, e.g.Ingest(t.Context()), "Ingest")
	rec, err := e.r.Repository(t.Context())
	storetest.NoErr(t, err, "Repository")
	if !rec.Facts.Shallow {
		t.Fatal("is_shallow not set")
	}
}

func TestUnshallowRewalksColdAndKeepsWasShallow(t *testing.T) {
	root := testsupport.Sandbox(t, "small", "telltale", "telltale-shallow")
	dir := filepath.Join(root, "telltale-shallow")
	e := setup(t, dir)
	storetest.NoErr(t, e.g.Ingest(t.Context()), "Ingest shallow")
	rec, err := e.r.Repository(t.Context())
	storetest.NoErr(t, err, "Repository")
	if !rec.Facts.Shallow || rec.WasShallow {
		t.Fatalf("before: shallow %v was_shallow %v", rec.Facts.Shallow, rec.WasShallow)
	}
	shallowCommits, shallowWalks := counts(t, e).Commits, e.g.Counters().HistoryWalks
	gitDir := gitLines(t, dir, "rev-parse", "--absolute-git-dir")[0]
	shallowFile, err := os.ReadFile(filepath.Join(gitDir, "shallow")) //nolint:gosec // G304: a sandbox copy's git dir.
	storetest.NoErr(t, err, "read shallow file")
	var boundaryOIDs []core.ObjectID
	for f := range strings.FieldsSeq(string(shallowFile)) {
		oid, err := core.ParseObjectID(f)
		storetest.NoErr(t, err, "ParseObjectID")
		boundaryOIDs = append(boundaryOIDs, oid)
	}
	if len(boundaryOIDs) == 0 {
		t.Fatal("fixture has no shallow boundary")
	}
	if c, err := e.r.Commit(t.Context(), boundaryOIDs[0]); err != nil || len(c.Commit.Parents) != 0 {
		t.Fatalf("boundary commit before unshallow: %v, %v", c.Commit.Parents, err)
	}
	storetest.NoErr(t, e.g.Ingest(t.Context()), "Ingest unchanged")
	if got := e.g.Counters().HistoryWalks; got != shallowWalks {
		t.Fatalf("an unchanged shallow repository walked again: %d then %d", shallowWalks, got)
	}

	testsupport.ScratchGit(t, dir, "fetch", "--unshallow") // test setup, on the sandbox copy only
	// The Source read its facts when it was opened, so the unshallowed repository is seen by a fresh Source over the
	// same index (what a restart or a re-attachment does); the Reader supplies the stored shallow state.
	e.g = New(e.id, openSource(t, dir), e.g.w, Deps{VolumeKind: repo.VolumeLocal, WatchMode: repo.WatchFSEvents, Reader: e.r})
	storetest.NoErr(t, e.g.Ingest(t.Context()), "Ingest after unshallow")
	rec, err = e.r.Repository(t.Context())
	storetest.NoErr(t, err, "Repository")
	if rec.Facts.Shallow || !rec.WasShallow {
		t.Fatalf("after: shallow %v was_shallow %v", rec.Facts.Shallow, rec.WasShallow)
	}
	want := gitLines(t, dir, "rev-list", "--all", "--count")[0]
	after := counts(t, e)
	if strconv.FormatInt(after.Commits, 10) != want || after.Commits <= shallowCommits {
		t.Fatalf("commits %d (was %d), rev-list --all --count says %s", after.Commits, shallowCommits, want)
	}
	// The new Ingester starts at zero, so any walk is the cold one (the tips did not change; an incremental run
	// would have walked nothing and left the boundary commits parentless).
	if walks := e.g.Counters().HistoryWalks; walks == 0 {
		t.Fatal("no cold walk after unshallow")
	}
	// The old boundary commit has its real parent now.
	for _, oid := range boundaryOIDs {
		c, err := e.r.Commit(t.Context(), oid)
		storetest.NoErr(t, err, "Commit")
		if len(c.Commit.Parents) == 0 {
			t.Fatalf("boundary commit %s still has no parent", oid)
		}
	}

	// A third run, and a restarted Ingester, change nothing.
	walks := e.g.Counters().HistoryWalks
	storetest.NoErr(t, e.g.Ingest(t.Context()), "Ingest third")
	again := New(e.id, e.g.src, e.g.w, Deps{VolumeKind: repo.VolumeLocal, WatchMode: repo.WatchFSEvents, Reader: e.r})
	storetest.NoErr(t, again.Ingest(t.Context()), "Ingest after restart")
	if got := e.g.Counters().HistoryWalks; got != walks || again.Counters() != (Counters{}) {
		t.Fatalf("a repeat run walked: %d then %d, restart %+v", walks, got, again.Counters())
	}
	if got := counts(t, e); got != after {
		t.Fatalf("counts changed: %+v then %+v", after, got)
	}
	rec, err = e.r.Repository(t.Context())
	storetest.NoErr(t, err, "Repository")
	if rec.Facts.Shallow || !rec.WasShallow {
		t.Fatalf("was_shallow not sticky: shallow %v was_shallow %v", rec.Facts.Shallow, rec.WasShallow)
	}
}

func TestUpdateRootPathAndCheckpointRewalkNothing(t *testing.T) {
	root := testsupport.Sandbox(t, "small", "telltale", "telltale-wt-can")
	e := setup(t, filepath.Join(root, "telltale"))
	storetest.NoErr(t, e.g.Ingest(t.Context()), "Ingest")
	before, walks := counts(t, e), e.g.Counters()
	commits, _, err := e.r.Commits(t.Context(), store.Page{Limit: 500})
	storetest.NoErr(t, err, "Commits")

	storetest.NoErr(t, e.g.UpdateRootPath(t.Context(), filepath.Join(root, "moved")), "UpdateRootPath")
	cp := change.Checkpoint{EventID: 42, Volumes: []string{"vol-a"}}
	storetest.NoErr(t, e.g.RecordCheckpoint(t.Context(), cp), "RecordCheckpoint")

	if got := counts(t, e); got != before {
		t.Fatalf("counts changed: %+v then %+v", before, got)
	}
	if got := e.g.Counters(); got != walks {
		t.Fatalf("counters moved: %+v then %+v", walks, got)
	}
	after, _, err := e.r.Commits(t.Context(), store.Page{Limit: 500})
	storetest.NoErr(t, err, "Commits")
	if len(after) != len(commits) {
		t.Fatal("commit rows changed")
	}
	for i := range after {
		if after[i].Commit.OID != commits[i].Commit.OID || after[i].FileCount != commits[i].FileCount {
			t.Fatalf("commit %d changed", i)
		}
	}
	got, ok, err := e.r.Checkpoint(t.Context())
	storetest.NoErr(t, err, "Checkpoint")
	if !ok || got.EventID != 42 {
		t.Fatalf("checkpoint %+v %v", got, ok)
	}
}

func TestClassify(t *testing.T) {
	type want struct {
		kind              store.FileKind
		language, adapter string
	}
	for p, w := range map[string]want{
		"a.md": {store.FileKnowledge, "", "markdown"}, "docs/B.MDX": {store.FileKnowledge, "", "markdown"},
		"c.markdown": {store.FileKnowledge, "", "markdown"}, "CLAUDE.md": {store.FileKnowledge, "", "agent-instructions"},
		"docs/adr/0001-x.md": {store.FileKnowledge, "", "adr"}, "d.mmd": {store.FileKnowledge, "", "mermaid"},
		"main.go": {store.FileSource, "go", "source"}, "main_test.go": {store.FileTest, "go", "tests"},
		"package.json": {store.FileManifest, "", "manifest"}, "go.mod": {store.FileManifest, "", "manifest"},
		"cfg/app.yaml": {store.FileConfig, "", "config"}, "logo.png": {store.FileAsset, "", ""},
		"notes.txt": {store.FileOther, "", ""}, "md": {store.FileOther, "", ""},
	} {
		rp, err := core.ParseRepoPath(p)
		storetest.NoErr(t, err, "ParseRepoPath")
		got := Classify(rp, nil)
		if got.Kind != w.kind || got.Language != w.language || got.Adapter != w.adapter {
			t.Errorf("%s: %+v, want %+v", p, got, w)
		}
		if classify(rp) != w.kind {
			t.Errorf("%s: classify disagrees with Classify", p)
		}
	}
}
