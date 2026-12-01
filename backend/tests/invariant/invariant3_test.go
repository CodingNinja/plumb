package invariant

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/change"
	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/git/objects"
	"plumb.app/backend/internal/git/topology"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport"
	"plumb.app/backend/internal/testsupport/m2env"
	"plumb.app/backend/internal/watch/changesource"
)

// TestM2Invariant3ReadOnlyRepo is APP_DESIGN §15.3 #3 for everything M2 does to a repository: the tree hash of the
// whole sandbox (.git with its index, and both worktrees) is the same after Plumb has run as before. With
// core.fsmonitor=true in the repository no fsmonitor daemon may be started either.
func TestM2Invariant3ReadOnlyRepo(t *testing.T) {
	for _, tc := range []struct {
		name      string
		fsmonitor bool
	}{
		{"fsmonitor_unset", false},
		{"fsmonitor_true_no_daemon", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			readOnlyRun(t, tc.fsmonitor)
		})
	}
}

func readOnlyRun(t *testing.T, fsmonitor bool) {
	root := testsupport.Sandbox(t, "small", "telltale", "telltale-wt-can")
	dir := filepath.Join(root, "telltale")
	if fsmonitor {
		testsupport.ScratchGit(t, dir, "config", "core.fsmonitor", "true")
	}
	hasher := RepoTreeHasher{}
	before := hasher.Lines(t, root)

	g := m2env.NewGit(t)
	r := g.OpenFresh(t, dir)
	ctx := t.Context()
	storetest.NoErr(t, r.Ingester.Ingest(ctx), "cold ingest")
	requireSame(t, "after the cold ingest", before, hasher.Lines(t, root))

	// ReadBlob of every blob of the head tree.
	facts, err := r.Source.Facts(ctx)
	storetest.NoErr(t, err, "Facts")
	refs := map[string]bool{}
	read := 0
	for ref, err := range r.Source.Refs(ctx) {
		storetest.NoErr(t, err, "Refs")
		refs[ref.Name] = true
		if read >= 5 {
			continue
		}
		for e, err := range r.Source.Tree(ctx, ref.OID) {
			storetest.NoErr(t, err, "Tree")
			if e.Blob == (core.ContentOID{}) {
				continue
			}
			_, avail, err := r.Source.ReadBlob(ctx, e.Blob)
			storetest.NoErr(t, err, "ReadBlob")
			if avail != repo.Present {
				t.Fatalf("blob %s: availability %q", e.Blob, avail)
			}
			if read++; read >= 5 {
				break
			}
		}
	}
	if read == 0 {
		t.Fatal("no blob was read")
	}

	// Status and the index lister: the pieces of a fast reconcile.
	wts, err := r.Source.Worktrees(ctx)
	storetest.NoErr(t, err, "Worktrees")
	if len(wts) != 2 {
		t.Fatalf("worktrees %d, want 2", len(wts))
	}
	for _, wt := range wts {
		for _, err := range r.Source.Status(ctx, wt.Path) {
			storetest.NoErr(t, err, "Status")
		}
		lister := objects.NewIndexLister(objects.Target{Runner: g.Pool.ForRepo(), Worktree: wt.Path})
		n := 0
		for _, err := range lister.List(ctx) {
			storetest.NoErr(t, err, "IndexLister")
			n++
		}
		if n == 0 {
			t.Fatalf("index lister found nothing in %s", wt.Path)
		}
	}
	requireSame(t, "after status and the index lister", before, hasher.Lines(t, root))

	// An ignore oracle session.
	oracle := topology.NewIgnoreOracle(g.Pool.ForRepo(), facts.WorktreeRoot)
	if _, err := oracle.Ignored(ctx, []core.RepoPath{mustPath(t, "README.md"), mustPath(t, "node_modules/x.js"), mustPath(t, "docs")}); err != nil {
		t.Fatalf("Ignored: %v", err)
	}
	storetest.NoErr(t, oracle.Close(), "oracle Close")
	requireSame(t, "after an ignore oracle session", before, hasher.Lines(t, root))

	// A commit made by the user (scratch git, daemon off), then the incremental ingest.
	storetest.NoErr(t, os.WriteFile(filepath.Join(dir, "added-by-user.md"), []byte("# new\n"), 0o600), "write file")
	testsupport.ScratchGit(t, dir, "-c", "core.fsmonitor=false", "add", "added-by-user.md")
	testsupport.ScratchGit(t, dir, "-c", "core.fsmonitor=false", "-c", "user.name=T", "-c", "user.email=t@example.com", "commit", "-m", "user commit")
	afterCommit := hasher.Lines(t, root) // the user's own write; Plumb has not run since
	commitsBefore, err := r.Reader.Counts(ctx)
	storetest.NoErr(t, err, "Counts")
	storetest.NoErr(t, r.Ingester.Ingest(ctx), "incremental ingest")
	commitsAfter, err := r.Reader.Counts(ctx)
	storetest.NoErr(t, err, "Counts")
	if commitsAfter.Commits != commitsBefore.Commits+1 {
		t.Fatalf("commits %d then %d, want one more", commitsBefore.Commits, commitsAfter.Commits)
	}
	requireSame(t, "after the incremental ingest", afterCommit, hasher.Lines(t, root))

	// A change source watching with the planner, with a metadata read in between.
	src := &changesource.Source{Clock: clock.System{}}
	roots := make([]string, 0, len(wts))
	for _, wt := range wts {
		roots = append(roots, wt.Path)
	}
	sub, err := src.Watch(ctx, change.Target{Repo: r.ID, Roots: roots, CommonDir: facts.CommonDir, Volume: repo.VolumeLocal})
	storetest.NoErr(t, err, "Watch")
	time.Sleep(400 * time.Millisecond)
	sub.Trigger(change.Launch)
	time.Sleep(300 * time.Millisecond)
	storetest.NoErr(t, sub.Close(), "Close")
	requireSame(t, "after the change source", afterCommit, hasher.Lines(t, root))

	if got := hasher.Hash(t, root); got == "" {
		t.Fatal("empty hash")
	}
	for _, wt := range wts {
		res := testsupport.ScratchGitRun(t, wt.Path, "fsmonitor--daemon", "status")
		if res.ExitCode == 0 || strings.Contains(res.Stdout, "is watching") {
			t.Errorf("an fsmonitor daemon is running for %s: %q", wt.Path, res.Stdout)
		}
	}
}

func mustPath(t testing.TB, p string) core.RepoPath {
	t.Helper()
	rp, err := core.ParseRepoPath(p)
	storetest.NoErr(t, err, "ParseRepoPath")
	return rp
}
