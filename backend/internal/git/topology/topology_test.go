package topology

import (
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/git/contract"
	"plumb.app/backend/internal/git/runner"
	"plumb.app/backend/internal/testsupport"
)

// newRunner is a real-git runner with an isolated environment (no system or global config, temp HOME).
func newRunner(t *testing.T) contract.Runner {
	t.Helper()
	if runtimeIsWindows() {
		t.Skip("real-git topology tests run on unix")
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
		t.Skipf("git %s is older than %s", version, contract.MinimumSupported)
	}
	env := testsupport.ScratchEnv(t)
	pool, err := runner.NewPool(runner.Config{
		Git:     contract.Executable{Path: path, Version: version},
		Environ: func() []string { return env },
	})
	if err != nil {
		t.Fatal(err)
	}
	return pool.ForRepo()
}

func runtimeIsWindows() bool { return filepath.Separator == '\\' }

func realPath(t *testing.T, p string) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func oid(t *testing.T, s string) core.ObjectID {
	t.Helper()
	o, err := core.ParseObjectID(strings.TrimSpace(s))
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func rp(t *testing.T, s string) core.RepoPath {
	t.Helper()
	p, err := core.ParseRepoPath(s)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRefsEqualGitForEachRef(t *testing.T) {
	t.Parallel()
	sandbox := testsupport.Sandbox(t, "small", "telltale")
	dir := filepath.Join(sandbox, "telltale")
	// Add what the fixture lacks: a remote, an upstream, origin/HEAD, a lightweight and an annotated tag.
	testsupport.ScratchGit(t, dir, "update-ref", "refs/remotes/origin/main", "main")
	testsupport.ScratchGit(t, dir, "symbolic-ref", originHead, "refs/remotes/origin/main")
	testsupport.ScratchGit(t, dir, "config", "remote.origin.url", ".")
	testsupport.ScratchGit(t, dir, "config", "remote.origin.fetch", "+refs/heads/*:refs/remotes/origin/*")
	testsupport.ScratchGit(t, dir, "config", "branch.main.remote", "origin")
	testsupport.ScratchGit(t, dir, "config", "branch.main.merge", "refs/heads/main")
	testsupport.ScratchGit(t, dir, "tag", "light", "feature/ci-notes")
	testsupport.ScratchGit(t, dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "tag", "-a", "-m", "m", "annotated", "feature/can-decoder")

	r := RefReader{Runner: newRunner(t), Worktree: dir}
	refs, err := r.Refs(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	want := testsupport.ScratchGit(t, dir, "for-each-ref", "--format=%(refname)|%(objectname)|%(*objectname)|%(upstream)")
	var got []string
	byName := map[string]repo.Ref{}
	for _, ref := range refs {
		byName[ref.Name] = ref
		got = append(got, ref.Name)
	}
	var wantNames []string
	for line := range strings.SplitSeq(strings.TrimSpace(want), "\n") {
		f := strings.Split(line, "|")
		wantNames = append(wantNames, f[0])
		ref, ok := byName[f[0]]
		if !ok {
			continue
		}
		hex := f[1]
		if f[2] != "" {
			hex = f[2]
		}
		if ref.OID.String() != hex || ref.Upstream != f[3] {
			t.Errorf("%s: got %s upstream %q, want %s upstream %q", f[0], ref.OID, ref.Upstream, hex, f[3])
		}
	}
	if strings.Join(got, "\n") != strings.Join(wantNames, "\n") {
		t.Fatalf("ref names:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(wantNames, "\n"))
	}
	for name, kind := range map[string]repo.RefKind{
		"refs/heads/feature/can-decoder": repo.RefBranch,
		"refs/heads/feature/ci-notes":    repo.RefBranch,
		"refs/remotes/origin/main":       repo.RefRemote,
		"refs/tags/annotated":            repo.RefTag,
		"refs/tags/light":                repo.RefTag,
	} {
		if byName[name].Kind != kind {
			t.Errorf("%s kind = %q, want %q", name, byName[name].Kind, kind)
		}
	}
	if byName["refs/heads/main"].Upstream != "refs/remotes/origin/main" {
		t.Errorf("main upstream = %q", byName["refs/heads/main"].Upstream)
	}
	if want := strings.TrimSpace(testsupport.ScratchGit(t, dir, "rev-parse", "feature/can-decoder^{commit}")); byName["refs/tags/annotated"].OID.String() != want {
		t.Errorf("annotated tag not peeled: %s want %s", byName["refs/tags/annotated"].OID, want)
	}
}

func TestOriginHead(t *testing.T) {
	t.Parallel()
	sandbox := testsupport.Sandbox(t, "small", "telltale")
	dir := filepath.Join(sandbox, "telltale")
	r := RefReader{Runner: newRunner(t), Worktree: dir}
	if target, ok, err := r.OriginHead(t.Context()); err != nil || ok {
		t.Fatalf("no origin/HEAD: got %q %v %v, want absent and no error", target, ok, err)
	}
	testsupport.ScratchGit(t, dir, "update-ref", "refs/remotes/origin/trunk", "main")
	testsupport.ScratchGit(t, dir, "symbolic-ref", originHead, "refs/remotes/origin/trunk")
	target, ok, err := r.OriginHead(t.Context())
	if err != nil || !ok || target != "refs/remotes/origin/trunk" {
		t.Fatalf("got %q %v %v", target, ok, err)
	}
}

func TestWorktreesTelltale(t *testing.T) {
	t.Parallel()
	sandbox := testsupport.Sandbox(t, "small", "telltale", "telltale-wt-can")
	main := filepath.Join(sandbox, "telltale")
	list, err := WorktreeReader{Runner: newRunner(t), Worktree: main}.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("got %d worktrees: %+v", len(list), list)
	}
	// The paths come from git, so they are the sandbox copies, not the fixture folders.
	wantMain := realPath(t, main)
	wantWt := realPath(t, filepath.Join(sandbox, "telltale-wt-can"))
	if realPath(t, list[0].Path) != wantMain || !list[0].Main || list[0].Branch != "refs/heads/main" {
		t.Errorf("main entry: %+v, want path %s", list[0], wantMain)
	}
	if realPath(t, list[1].Path) != wantWt || list[1].Main || list[1].Branch != "refs/heads/feature/can-decoder" || list[1].Detached || list[1].Bare {
		t.Errorf("linked entry: %+v, want path %s", list[1], wantWt)
	}
	for i, dir := range []string{main, filepath.Join(sandbox, "telltale-wt-can")} {
		if want := strings.TrimSpace(testsupport.ScratchGit(t, dir, "rev-parse", "HEAD")); list[i].Head.String() != want {
			t.Errorf("entry %d HEAD %s, want %s", i, list[i].Head, want)
		}
	}
}

func TestWorktreesBareWithWorktrees(t *testing.T) {
	t.Parallel()
	sandbox := testsupport.Sandbox(t, "edge", "bareWithWorktrees")
	bare := filepath.Join(sandbox, "bareWithWorktrees", "repo.git")
	list, err := WorktreeReader{Runner: newRunner(t), Worktree: bare}.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 3 {
		t.Fatalf("got %d worktrees: %+v", len(list), list)
	}
	if !list[0].Bare || !list[0].Main || realPath(t, list[0].Path) != realPath(t, bare) || !list[0].Head.IsZero() || list[0].Branch != "" {
		t.Errorf("bare entry: %+v", list[0])
	}
	branches := map[string]string{}
	for _, w := range list[1:] {
		if w.Main || w.Bare || w.Head.IsZero() {
			t.Errorf("linked entry: %+v", w)
		}
		branches[filepath.Base(w.Path)] = w.Branch
	}
	if branches["main"] != "refs/heads/main" || branches["docs-refresh"] != "refs/heads/docs-refresh" {
		t.Errorf("branches: %v", branches)
	}
	// Refs also read from the bare directory.
	refs, err := RefReader{Runner: newRunner(t), Worktree: bare}.Refs(t.Context())
	if err != nil || len(refs) < 2 {
		t.Fatalf("refs in bare repo: %v %v", refs, err)
	}
}

func TestWorktreeFlags(t *testing.T) {
	t.Parallel()
	const zero = "0000000000000000000000000000000000000000"
	const head = "4ed00094ed00094ed00094ed00094ed00094ed00"
	data := "worktree /a\x00HEAD " + head + "\x00detached\x00locked why\x00\x00" +
		"worktree /b\x00HEAD " + zero + "\x00branch refs/heads/new\x00prunable gone\x00\x00"
	list, err := parseWorktrees([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || !list[0].Detached || !list[0].Locked || list[0].Branch != "" || list[0].Head.String() != head || !list[0].Main {
		t.Errorf("first: %+v", list)
	}
	if !list[1].Prunable || !list[1].Head.IsZero() || list[1].Branch != "refs/heads/new" || list[1].Main {
		t.Errorf("second: %+v", list[1])
	}
	if _, err := parseWorktrees([]byte("HEAD x\x00")); err == nil {
		t.Error("field outside an entry should fail")
	}
}

func TestMergeChecker(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(testsupport.Sandbox(t, "small", "telltale"), "telltale")
	m := MergeChecker{Runner: newRunner(t), Worktree: dir}
	rev := func(r string) core.ObjectID { return oid(t, testsupport.ScratchGit(t, dir, "rev-parse", r)) }
	main, merged, feature := rev("main"), rev("feature/ci-notes"), rev("feature/can-decoder")

	if ok, err := m.IsAncestor(t.Context(), merged, main); err != nil || !ok {
		t.Errorf("merged branch is an ancestor of main: %v %v", ok, err)
	}
	if ok, err := m.IsAncestor(t.Context(), feature, main); err != nil || ok {
		t.Errorf("feature/can-decoder is not an ancestor of main: %v %v", ok, err)
	}
	base, ok, err := m.MergeBase(t.Context(), feature, main)
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	if want := oid(t, testsupport.ScratchGit(t, dir, "merge-base", "feature/can-decoder", "main")); base != want {
		t.Errorf("merge-base %s, want %s", base, want)
	}
	left, right, err := m.LeftRight(t.Context(), feature, main)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Fields(testsupport.ScratchGit(t, dir, "rev-list", "--count", "--left-right", "feature/can-decoder...main"))
	if want[0] != strconv.Itoa(left) || want[1] != strconv.Itoa(right) || left == 0 && right == 0 {
		t.Errorf("left-right %d %d, want %v", left, right, want)
	}
}

func TestMergeBaseUnrelated(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(testsupport.Sandbox(t, "small", "telltale"), "telltale")
	testsupport.ScratchGit(t, dir, "checkout", "-q", "--orphan", "other")
	testsupport.ScratchGit(t, dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "root")
	other := oid(t, testsupport.ScratchGit(t, dir, "rev-parse", "HEAD"))
	main := oid(t, testsupport.ScratchGit(t, dir, "rev-parse", "main"))
	m := MergeChecker{Runner: newRunner(t), Worktree: dir}
	if base, ok, err := m.MergeBase(t.Context(), other, main); err != nil || ok || !base.IsZero() {
		t.Errorf("unrelated histories: %v %v %v", base, ok, err)
	}
}
