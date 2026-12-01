package reposource

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"iter"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/git/contract"
	"plumb.app/backend/internal/git/history"
	"plumb.app/backend/internal/git/runner"
	"plumb.app/backend/internal/git/topology"
	"plumb.app/backend/internal/testsupport"
)

// spyRunner counts Records streams that started and that were fully unwound (the runner reaps git before the
// iterator returns), and the sessions it has open.
type spyRunner struct {
	contract.Runner
	started, finished atomic.Int32
	sessions          atomic.Int32
}

func (s *spyRunner) Records(ctx context.Context, inv contract.Invocation, sep byte) iter.Seq2[[]byte, error] { //nolint:gocritic // hugeParam: contract.Runner takes Invocation by value.
	return func(yield func([]byte, error) bool) {
		s.started.Add(1)
		defer s.finished.Add(1)
		for rec, err := range s.Runner.Records(ctx, inv, sep) {
			if !yield(rec, err) {
				return
			}
		}
	}
}

func (s *spyRunner) OpenSession(ctx context.Context, inv contract.Invocation) (contract.Session, error) { //nolint:gocritic // hugeParam: contract.Runner takes Invocation by value.
	sess, err := s.Runner.OpenSession(ctx, inv)
	if err != nil {
		return nil, err
	}
	s.sessions.Add(1)
	return &spySession{Session: sess, spy: s}, nil
}

type spySession struct {
	contract.Session
	spy  *spyRunner
	done atomic.Bool
}

func (s *spySession) Close() error {
	if s.done.CompareAndSwap(false, true) {
		s.spy.sessions.Add(-1)
	}
	return s.Session.Close()
}

func (s *spyRunner) active() int {
	return int(s.started.Load() - s.finished.Load() + s.sessions.Load())
}

type fakeVolumes struct {
	placeholder func(string) bool
	offline     bool
	opened      []string
}

func (f *fakeVolumes) IsPlaceholder(p string) (bool, error) {
	f.opened = append(f.opened, p)
	return f.placeholder != nil && f.placeholder(p), nil
}

func (f *fakeVolumes) Availability(string) repo.Availability {
	if f.offline {
		return repo.OfflineVolume
	}
	return repo.Present
}

func open(t *testing.T, dir string, vols Volumes) (repo.Source, *spyRunner) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("real git tests need a unix shell")
	}
	path, err := exec.LookPath("git")
	if err != nil {
		t.Skip("no git on PATH")
	}
	out, err := exec.CommandContext(t.Context(), path, "--version").Output() //nolint:gosec // G204: the git on PATH, fixed arguments.
	if err != nil {
		t.Fatal(err)
	}
	version, err := contract.ParseVersion(string(out))
	if err != nil {
		t.Fatal(err)
	}
	if version.Compare(contract.MinimumSupported) < 0 {
		t.Skipf("git %s is too old", version)
	}
	env := testsupport.ScratchEnv(t)
	exe := contract.Executable{Path: path, Version: version}
	pool, err := runner.NewPool(runner.Config{Git: exe, Environ: func() []string { return env }})
	if err != nil {
		t.Fatal(err)
	}
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	spy := &spyRunner{Runner: pool.ForRepo()}
	src, err := Open(t.Context(), Deps{Runner: spy, Executable: exe, Root: real, Volumes: vols})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = src.(io.Closer).Close() })
	return src, spy
}

func mustPath(t *testing.T, s string) core.RepoPath {
	t.Helper()
	p, err := core.ParseRepoPath(s)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestReadFileEqualsHeadBlob(t *testing.T) {
	root := testsupport.Sandbox(t, "small", "telltale")
	dir := filepath.Join(root, "telltale")
	src, _ := open(t, dir, nil)
	facts, err := src.Facts(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	head, err := core.ParseObjectID(strings.TrimSpace(testsupport.ScratchGit(t, dir, "rev-parse", "HEAD")))
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for e, err := range src.Tree(t.Context(), head) {
		if err != nil {
			t.Fatal(err)
		}
		if e.Mode != repo.ModeFile && e.Mode != repo.ModeExecutable {
			continue
		}
		file, avail, err := src.ReadFile(t.Context(), facts.WorktreeRoot, e.Path)
		if err != nil || avail != repo.Present {
			t.Fatalf("%s: %v %v", e.Path, avail, err)
		}
		blob, bavail, err := src.ReadBlob(t.Context(), e.Blob)
		if err != nil || bavail != repo.Present {
			t.Fatalf("blob %s: %v %v", e.Blob, bavail, err)
		}
		if !bytes.Equal(file, blob.Data) {
			t.Fatalf("%s: worktree file differs from HEAD blob", e.Path)
		}
		n++
	}
	if n == 0 {
		t.Fatal("no files compared")
	}
}

func TestCommitsAndRefsMatchReaders(t *testing.T) {
	root := testsupport.Sandbox(t, "small", "telltale")
	dir := filepath.Join(root, "telltale")
	src, spy := open(t, dir, nil)
	facts, _ := src.Facts(t.Context())

	var got []core.ObjectID
	for c, err := range src.Commits(t.Context(), repo.Range{}) {
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, c.OID)
	}
	var want []core.ObjectID
	for e, err := range history.NewWalker(spy.Runner, facts).ColdWalk(t.Context()) {
		if err != nil {
			t.Fatal(err)
		}
		want = append(want, e.Commit.OID)
	}
	if len(want) == 0 || !slices.Equal(got, want) {
		t.Fatalf("commits %d vs walker %d", len(got), len(want))
	}

	wantRefs, err := topology.RefReader{Runner: spy.Runner, Worktree: facts.WorktreeRoot}.Refs(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var gotRefs []repo.Ref
	for r, err := range src.Refs(t.Context()) {
		if err != nil {
			t.Fatal(err)
		}
		gotRefs = append(gotRefs, r)
	}
	if len(wantRefs) == 0 || !slices.Equal(gotRefs, wantRefs) {
		t.Fatalf("refs %v vs %v", gotRefs, wantRefs)
	}
	wts, err := src.Worktrees(t.Context())
	if err != nil || len(wts) == 0 || !wts[0].Main {
		t.Fatalf("worktrees %v %v", wts, err)
	}
}

func TestCommitsRangeOptions(t *testing.T) {
	root := testsupport.Sandbox(t, "small", "telltale")
	dir := filepath.Join(root, "telltale")
	src, _ := open(t, dir, nil)
	head, _ := core.ParseObjectID(strings.TrimSpace(testsupport.ScratchGit(t, dir, "rev-parse", "HEAD")))

	firstParent := strings.Fields(testsupport.ScratchGit(t, dir, "rev-list", "--first-parent", "HEAD"))
	var got []string
	for c, err := range src.Commits(t.Context(), repo.Range{Tips: []core.ObjectID{head}, FirstParent: true}) {
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, c.OID.String())
	}
	slices.Sort(got)
	slices.Sort(firstParent)
	if len(got) == 0 || !slices.Equal(got, firstParent) {
		t.Fatalf("first-parent %d vs git %d", len(got), len(firstParent))
	}

	n := 0
	for _, err := range src.Commits(t.Context(), repo.Range{Tips: []core.ObjectID{head}, MaxCount: 2}) {
		if err != nil {
			t.Fatal(err)
		}
		n++
	}
	if n != 2 {
		t.Fatalf("MaxCount 2 gave %d", n)
	}
}

func TestDiffTreeStatus(t *testing.T) {
	root := testsupport.Sandbox(t, "small", "telltale", "telltale-wt-can")
	dir := filepath.Join(root, "telltale")
	src, _ := open(t, dir, nil)
	head, _ := core.ParseObjectID(strings.TrimSpace(testsupport.ScratchGit(t, dir, "rev-parse", "HEAD")))
	trees, files := 0, 0
	for _, err := range src.Tree(t.Context(), head) {
		if err != nil {
			t.Fatal(err)
		}
		trees++
	}
	for _, err := range src.Diff(t.Context(), core.ObjectID{}, head) {
		if err != nil {
			t.Fatal(err)
		}
		files++
	}
	if trees == 0 || files != trees {
		t.Fatalf("tree %d entries, diff from the empty tree %d", trees, files)
	}
	wts, err := src.Worktrees(t.Context())
	if err != nil || len(wts) < 2 {
		t.Fatalf("worktrees %v %v", wts, err)
	}
	for _, w := range wts {
		for _, err := range src.Status(t.Context(), w.Path) {
			if err != nil {
				t.Fatalf("%s: %v", w.Path, err)
			}
		}
	}
	for _, err := range src.Status(t.Context(), t.TempDir()) {
		if !errors.Is(err, ErrUnknownWorktree) {
			t.Fatalf("foreign worktree: %v", err)
		}
	}
}

func TestSparseCheckoutNotCheckedOut(t *testing.T) {
	root := testsupport.Sandbox(t, "edge", "sparseCheckout")
	dir := filepath.Join(root, "sparseCheckout")
	src, _ := open(t, dir, nil)
	facts, _ := src.Facts(t.Context())
	if !facts.Sparse {
		t.Fatal("fixture is not sparse")
	}
	head, _ := core.ParseObjectID(strings.TrimSpace(testsupport.ScratchGit(t, dir, "rev-parse", "HEAD")))
	present, omitted := 0, 0
	var presentPath core.RepoPath
	for e, err := range src.Tree(t.Context(), head) {
		if err != nil {
			t.Fatal(err)
		}
		data, avail, err := src.ReadFile(t.Context(), facts.WorktreeRoot, e.Path)
		if err != nil {
			t.Fatalf("%s: %v", e.Path, err)
		}
		switch avail {
		case repo.Present:
			present++
			presentPath = e.Path
		case repo.NotCheckedOut:
			omitted++
			if data != nil {
				t.Fatalf("%s: data with not_checked_out", e.Path)
			}
		default:
			t.Fatalf("%s: %s", e.Path, avail)
		}
	}
	if present != 2 || omitted != 3 {
		t.Fatalf("present %d (want 2), not checked out %d (want 3)", present, omitted)
	}
	// A present sparse file the user deleted is tracked without the skip-worktree bit: an error, never not_checked_out.
	if err := os.Remove(filepath.Join(facts.WorktreeRoot, filepath.FromSlash(presentPath.String()))); err != nil {
		t.Fatal(err)
	}
	if _, avail, err := src.ReadFile(t.Context(), facts.WorktreeRoot, presentPath); !errors.Is(err, fs.ErrNotExist) || avail == repo.NotCheckedOut {
		t.Fatalf("deleted sparse file: %q %v", avail, err)
	}
	// A path that is neither on disk nor in the tree is a plain error.
	if _, _, err := src.ReadFile(t.Context(), facts.WorktreeRoot, mustPath(t, "nowhere/at-all.md")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing file: %v", err)
	}
}

func TestPartialCloneBlobUnavailableNeverFetches(t *testing.T) {
	root := testsupport.Sandbox(t, "edge", "partialClone", "partialClone-origin")
	clone := filepath.Join(root, "partialClone")
	log := testsupport.InstallLoggingPromisor(t, clone, filepath.Join(root, "partialClone-origin"))
	src, _ := open(t, clone, nil)
	facts, _ := src.Facts(t.Context())
	if !facts.PartialClone {
		t.Fatal("fixture is not a partial clone")
	}
	// Every blob any commit's tree names, through the Source (tree listings read no blobs).
	seen := map[core.ContentOID]bool{}
	for c, err := range src.Commits(t.Context(), repo.Range{}) {
		if err != nil {
			t.Fatal(err)
		}
		for e, err := range src.Tree(t.Context(), c.Tree) {
			if err != nil {
				t.Fatal(err)
			}
			if !e.Blob.IsZero() {
				seen[e.Blob] = true
			}
		}
	}
	present, unavailable := 0, 0
	for oid := range seen {
		blob, avail, err := src.ReadBlob(t.Context(), oid)
		if err != nil {
			t.Fatalf("%s: %v", oid, err)
		}
		switch avail {
		case repo.Present:
			present++
		case repo.BlobUnavailable:
			unavailable++
			if blob.Data != nil {
				t.Fatalf("%s: data with blob_unavailable", oid)
			}
		default:
			t.Fatalf("%s: %s", oid, avail)
		}
	}
	if present == 0 || unavailable == 0 {
		t.Fatalf("expected both kinds: %d present, %d unavailable of %d", present, unavailable, len(seen))
	}
	if data, err := os.ReadFile(log); err == nil && len(data) != 0 { //nolint:gosec // G304: the sandbox log.
		t.Fatalf("promisor was contacted:\n%s", data)
	}
}

func TestPlaceholderIsNotOpened(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("permission bits")
	}
	root := testsupport.Sandbox(t, "small", "telltale")
	dir := filepath.Join(root, "telltale")
	vols := &fakeVolumes{placeholder: func(string) bool { return true }}
	src, _ := open(t, dir, vols)
	facts, _ := src.Facts(t.Context())
	name := "README.md"
	full := filepath.Join(facts.WorktreeRoot, name)
	if _, err := os.Stat(full); err != nil {
		t.Skipf("fixture has no %s", name)
	}
	if err := os.Chmod(full, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(full, 0o600) })
	if f, err := os.Open(full); err == nil { //nolint:gosec // G304: the sandbox file.
		_ = f.Close()
		t.Skip("running as a user who can read mode 000 files")
	}
	data, avail, err := src.ReadFile(t.Context(), facts.WorktreeRoot, mustPath(t, name))
	if err != nil || avail != repo.Dataless || data != nil {
		t.Fatalf("got %d bytes, %q, %v; want dataless without reading", len(data), avail, err)
	}
	if len(vols.opened) != 1 || vols.opened[0] != full {
		t.Fatalf("placeholder checks %v", vols.opened)
	}
	// The same file, not a placeholder, fails to read: so the first call really did not open it.
	vols.placeholder = nil
	if _, _, err := src.ReadFile(t.Context(), facts.WorktreeRoot, mustPath(t, name)); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("control read: %v", err)
	}
}

func TestOfflineVolume(t *testing.T) {
	root := testsupport.Sandbox(t, "small", "telltale")
	dir := filepath.Join(root, "telltale")
	vols := &fakeVolumes{}
	src, _ := open(t, dir, vols)
	facts, _ := src.Facts(t.Context())
	vols.offline = true
	data, avail, err := src.ReadFile(t.Context(), facts.WorktreeRoot, mustPath(t, "README.md"))
	if err != nil || avail != repo.OfflineVolume || data != nil {
		t.Fatalf("%d bytes, %q, %v", len(data), avail, err)
	}
	if len(vols.opened) != 0 {
		t.Fatalf("placeholder asked on an offline volume: %v", vols.opened)
	}
}

func TestReadFileStaysInsideRoot(t *testing.T) {
	root := testsupport.Sandbox(t, "small", "telltale")
	dir := filepath.Join(root, "telltale")
	src, _ := open(t, dir, nil)
	facts, _ := src.Facts(t.Context())
	secret := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(secret, []byte("outside"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(facts.WorktreeRoot, "escape.md")); err != nil {
		t.Skip("no symlinks")
	}
	t.Cleanup(func() { _ = os.Remove(filepath.Join(facts.WorktreeRoot, "escape.md")) })
	if data, avail, err := src.ReadFile(t.Context(), facts.WorktreeRoot, mustPath(t, "escape.md")); err == nil {
		t.Fatalf("read outside the worktree: %q %s", data, avail)
	}
	if err := os.Mkdir(filepath.Join(facts.WorktreeRoot, "adir"), 0o750); err != nil {
		t.Fatal(err)
	}
	if _, _, err := src.ReadFile(t.Context(), facts.WorktreeRoot, mustPath(t, "adir")); !errors.Is(err, ErrNotRegular) {
		t.Fatalf("directory read: %v", err)
	}
}

func TestEarlyBreakLeavesNoGitChild(t *testing.T) {
	root := testsupport.Sandbox(t, "small", "telltale", "telltale-wt-can")
	dir := filepath.Join(root, "telltale")
	src, spy := open(t, dir, nil)
	head, _ := core.ParseObjectID(strings.TrimSpace(testsupport.ScratchGit(t, dir, "rev-parse", "HEAD")))
	facts, _ := src.Facts(t.Context())

	before := spy.started.Load()
	for _, err := range src.Commits(t.Context(), repo.Range{}) {
		if err != nil {
			t.Fatal(err)
		}
		break
	}
	for _, err := range src.Tree(t.Context(), head) {
		if err != nil {
			t.Fatal(err)
		}
		break
	}
	for _, err := range src.Status(t.Context(), facts.WorktreeRoot) {
		if err != nil {
			t.Fatal(err)
		}
		break
	}
	if spy.started.Load() == before {
		t.Fatal("the spy saw no stream")
	}
	if n := spy.active(); n != 0 {
		t.Fatalf("%d git streams or sessions still active after early breaks", n)
	}
}

func TestCloseReleasesSessions(t *testing.T) {
	root := testsupport.Sandbox(t, "small", "telltale")
	dir := filepath.Join(root, "telltale")
	src, spy := open(t, dir, nil)
	head, _ := core.ParseObjectID(strings.TrimSpace(testsupport.ScratchGit(t, dir, "rev-parse", "HEAD")))
	for e, err := range src.Tree(t.Context(), head) {
		if err != nil {
			t.Fatal(err)
		}
		if _, avail, err := src.ReadBlob(t.Context(), e.Blob); err != nil || avail != repo.Present {
			t.Fatalf("%v %v", avail, err)
		}
		break
	}
	if spy.sessions.Load() == 0 {
		t.Fatal("no cat-file session was opened")
	}
	if err := src.(io.Closer).Close(); err != nil {
		t.Fatal(err)
	}
	if n := spy.active(); n != 0 {
		t.Fatalf("%d sessions after Close", n)
	}
	if _, _, err := src.ReadBlob(t.Context(), core.ContentOID{}); !errors.Is(err, ErrClosed) {
		t.Fatalf("after close: %v", err)
	}
}

func TestCommitsFirstParentEdges(t *testing.T) {
	root := testsupport.Sandbox(t, "small", "telltale")
	dir := filepath.Join(root, "telltale")
	src, _ := open(t, dir, nil)
	head, _ := core.ParseObjectID(strings.TrimSpace(testsupport.ScratchGit(t, dir, "rev-parse", "HEAD")))

	for _, err := range src.Commits(t.Context(), repo.Range{FirstParent: true}) {
		if !errors.Is(err, ErrFirstParentNeedsTips) {
			t.Fatalf("empty tips: %v", err)
		}
		break
	}
	all := strings.Fields(testsupport.ScratchGit(t, dir, "rev-list", "--first-parent", "HEAD"))
	if len(all) < 3 {
		t.Skip("history too short")
	}
	collect := func(r repo.Range) []string {
		var out []string
		for c, err := range src.Commits(t.Context(), r) {
			if err != nil {
				t.Fatal(err)
			}
			out = append(out, c.OID.String())
		}
		slices.Sort(out)
		return out
	}
	excl, _ := core.ParseObjectID(all[1])
	want := strings.Fields(testsupport.ScratchGit(t, dir, "rev-list", "--first-parent", "HEAD", "^"+all[1]))
	slices.Sort(want)
	if got := collect(repo.Range{Tips: []core.ObjectID{head}, Exclude: []core.ObjectID{excl}, FirstParent: true}); !slices.Equal(got, want) {
		t.Fatalf("exclude: got %v want %v", got, want)
	}
	if got := collect(repo.Range{Tips: []core.ObjectID{head}, FirstParent: true, MaxCount: 2}); len(got) != 2 {
		t.Fatalf("max count: got %d", len(got))
	}
}

// A long-lived Source reports the facts as they are now: a shallow clone that is unshallowed stops saying Shallow
// (decisions/m3b-25-fresh-facts.md).
func TestFactsFollowAnUnshallow(t *testing.T) {
	sb := testsupport.Sandbox(t, "small", "telltale-shallow", "telltale")
	dir := filepath.Join(sb, "telltale-shallow")
	src, _ := open(t, dir, nil)
	before, err := src.Facts(t.Context())
	if err != nil || !before.Shallow {
		t.Fatalf("shallow clone: Shallow %v, err %v", before.Shallow, err)
	}
	testsupport.ScratchGit(t, dir, "remote", "set-url", "origin", filepath.Join(sb, "telltale"))
	testsupport.ScratchGit(t, dir, "fetch", "--unshallow", "origin")
	after, err := src.Facts(t.Context())
	if err != nil || after.Shallow {
		t.Fatalf("after unshallow: Shallow %v, err %v", after.Shallow, err)
	}
}
