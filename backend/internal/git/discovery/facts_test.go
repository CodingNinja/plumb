package discovery

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/git/contract"
	"plumb.app/backend/internal/git/runner"
	"plumb.app/backend/internal/testsupport"
)

// gitOnPath returns the git on PATH with its version, skipping the test when there is none usable.
func gitOnPath(t *testing.T) contract.Executable {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("real-git tests run on unix")
	}
	path, err := exec.LookPath("git")
	if err != nil {
		t.Skip("no git on PATH")
	}
	out, err := exec.CommandContext(t.Context(), path, "--version").Output() //nolint:gosec // G204: the git on PATH, fixed arguments.
	if err != nil {
		t.Fatal(err)
	}
	v, err := contract.ParseVersion(string(out))
	if err != nil {
		t.Fatal(err)
	}
	if v.Compare(contract.MinimumSupported) < 0 {
		t.Skipf("git %s is older than %s", v, contract.MinimumSupported)
	}
	return contract.Executable{Path: path, Version: v}
}

// factsReader is a FactsReader over a real runner with an isolated git environment (no user config).
func factsReader(t *testing.T) *FactsReader {
	t.Helper()
	exe := gitOnPath(t)
	env := testsupport.ScratchEnv(t)
	pool, err := runner.NewPool(runner.Config{Git: exe, Environ: func() []string { return env }})
	if err != nil {
		t.Fatal(err)
	}
	return NewFactsReader(pool.ForRepo())
}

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

func TestFactsTelltale(t *testing.T) {
	t.Parallel()
	dir := realPath(t, testsupport.Sandbox(t, "small", "telltale")) + "/telltale"
	got, err := factsReader(t).Read(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	root := oid(t, testsupport.ScratchGit(t, dir, "rev-list", "--max-parents=0", "HEAD"))
	want := repo.Facts{
		WorktreeRoot: dir, CommonDir: dir + "/.git", ObjectFormat: repo.SHA1, DefaultRef: "refs/heads/main", RootCommit: root,
	}
	if branch := strings.TrimSpace(testsupport.ScratchGit(t, dir, "symbolic-ref", "HEAD")); branch != "refs/heads/main" {
		want.DefaultRef = "refs/heads/master" // the fixture's branch name decides
	}
	assertFacts(t, &got, &want)
	if got.RootCommit.IsZero() {
		t.Error("no root commit")
	}
}

func TestFactsShallowHasNoRootCommit(t *testing.T) {
	t.Parallel()
	dir := realPath(t, testsupport.Sandbox(t, "small", "telltale-shallow")) + "/telltale-shallow"
	got, err := factsReader(t).Read(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Shallow || !got.RootCommit.IsZero() {
		t.Errorf("Shallow = %v, RootCommit = %q; want shallow with no root commit", got.Shallow, got.RootCommit)
	}
	if got.DefaultRef != "refs/remotes/origin/main" {
		t.Errorf("DefaultRef = %q, want the origin/HEAD target", got.DefaultRef)
	}
	if got.PartialClone || got.Sparse {
		t.Errorf("unexpected facts: %+v", got)
	}
}

func TestFactsPartialCloneAndNoPromisorContact(t *testing.T) {
	t.Parallel()
	root := realPath(t, testsupport.Sandbox(t, "edge", "partialClone", "partialClone-origin"))
	clone := root + "/partialClone"
	logPath := testsupport.InstallLoggingPromisor(t, clone, root+"/partialClone-origin")
	got, err := factsReader(t).Read(t.Context(), clone)
	if err != nil {
		t.Fatal(err)
	}
	if !got.PartialClone || len(got.PromisorRemotes) != 1 || got.PromisorRemotes[0] != "origin" {
		t.Errorf("partial = %v, promisors = %v", got.PartialClone, got.PromisorRemotes)
	}
	if got.RootCommit.IsZero() || got.DefaultRef != "refs/remotes/origin/main" {
		t.Errorf("RootCommit = %q, DefaultRef = %q", got.RootCommit, got.DefaultRef)
	}
	data, err := os.ReadFile(logPath) //nolint:gosec // G304: the path comes from testsupport.
	if err == nil && len(data) > 0 {
		t.Fatalf("reading the facts contacted the promisor: %s", data)
	}
}

func TestFactsSparseCheckout(t *testing.T) {
	t.Parallel()
	dir := realPath(t, testsupport.Sandbox(t, "edge", "sparseCheckout")) + "/sparseCheckout"
	got, err := factsReader(t).Read(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Sparse || got.PartialClone {
		t.Errorf("Sparse = %v, PartialClone = %v", got.Sparse, got.PartialClone)
	}
}

func TestFactsSHA256(t *testing.T) {
	t.Parallel()
	dir := realPath(t, testsupport.Sandbox(t, "edge", "sha256Repo")) + "/sha256Repo"
	got, err := factsReader(t).Read(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if got.ObjectFormat != repo.SHA256 || got.RootCommit.Algo() != core.HashSHA256 {
		t.Errorf("format = %q, root = %q (algo %v)", got.ObjectFormat, got.RootCommit, got.RootCommit.Algo())
	}
}

func TestFactsBareWithWorktrees(t *testing.T) {
	t.Parallel()
	base := realPath(t, testsupport.Sandbox(t, "edge", "bareWithWorktrees")) + "/bareWithWorktrees"
	r := factsReader(t)
	bare, err := r.Read(t.Context(), base+"/repo.git")
	if err != nil {
		t.Fatal(err)
	}
	if bare.CommonDir != base+"/repo.git" || bare.WorktreeRoot != base+"/repo.git" || bare.RootCommit.IsZero() {
		t.Errorf("bare = %+v", bare)
	}
	linked, err := r.Read(t.Context(), base+"/main")
	if err != nil {
		t.Fatal(err)
	}
	if linked.CommonDir != base+"/repo.git" || linked.WorktreeRoot != base+"/main" {
		t.Errorf("linked = %+v", linked)
	}
	if linked.RootCommit != bare.RootCommit || linked.DefaultRef != bare.DefaultRef {
		t.Errorf("one repository, two answers: %+v vs %+v", linked, bare)
	}
}

func TestFactsFromALinkedWorktreeNamesTheMainWorktree(t *testing.T) {
	t.Parallel()
	dir := realPath(t, testsupport.Sandbox(t, "small", "telltale")) + "/telltale"
	linked := filepath.Join(filepath.Dir(dir), "linked")
	testsupport.ScratchGit(t, dir, "worktree", "add", "-q", "--detach", linked)
	got, err := factsReader(t).Read(t.Context(), linked)
	if err != nil {
		t.Fatal(err)
	}
	if got.WorktreeRoot != dir || got.CommonDir != dir+"/.git" {
		t.Errorf("WorktreeRoot = %q, CommonDir = %q", got.WorktreeRoot, got.CommonDir)
	}
}

func TestFactsSmallRepositories(t *testing.T) {
	t.Parallel()
	newRepo := func(t *testing.T, branch string, commit bool) string {
		t.Helper()
		dir := realPath(t, t.TempDir())
		testsupport.ScratchGit(t, dir, "init", "-q", "-b", branch)
		if commit {
			testsupport.ScratchGit(t, dir, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q", "--allow-empty", "-m", "one")
		}
		return dir
	}
	r := factsReader(t)
	for _, branch := range []string{"master", "trunk", "main"} {
		got, err := r.Read(t.Context(), newRepo(t, branch, true))
		if err != nil || got.DefaultRef != "refs/heads/"+branch {
			t.Errorf("branch %s: DefaultRef = %q, %v", branch, got.DefaultRef, err)
		}
	}
	if got, err := r.Read(t.Context(), newRepo(t, "feature", true)); err != nil || got.DefaultRef != "" {
		t.Errorf("no default branch: DefaultRef = %q, %v", got.DefaultRef, err)
	}
	unborn, err := r.Read(t.Context(), newRepo(t, "main", false))
	if err != nil || !unborn.RootCommit.IsZero() || unborn.DefaultRef != "" || unborn.ObjectFormat != repo.SHA1 {
		t.Errorf("unborn = %+v, %v", unborn, err)
	}
}

func TestFactsSeveralRootsTakeTheSmallestId(t *testing.T) {
	t.Parallel()
	dir := realPath(t, t.TempDir())
	id := []string{"-c", "user.name=t", "-c", "user.email=t@example.invalid"}
	testsupport.ScratchGit(t, dir, "init", "-q", "-b", "main")
	testsupport.ScratchGit(t, dir, append(id, "commit", "-q", "--allow-empty", "-m", "root one")...)
	testsupport.ScratchGit(t, dir, "checkout", "-q", "--orphan", "other")
	testsupport.ScratchGit(t, dir, append(id, "commit", "-q", "--allow-empty", "-m", "root two")...)
	testsupport.ScratchGit(t, dir, "checkout", "-q", "main")
	testsupport.ScratchGit(t, dir, append(id, "merge", "-q", "--allow-unrelated-histories", "-m", "join", "other")...)
	roots := strings.Fields(testsupport.ScratchGit(t, dir, "rev-list", "--max-parents=0", "HEAD"))
	if len(roots) != 2 {
		t.Fatalf("setup: %v", roots)
	}
	got, err := factsReader(t).Read(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	want := min(roots[0], roots[1])
	if got.RootCommit.String() != want {
		t.Errorf("RootCommit = %q, want the smaller of %v", got.RootCommit, roots)
	}
}

func TestConfigTrue(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]bool{"": true, "true": true, "True": true, "yes": true, "on": true, "1": true, "false": false, "no": false, "0": false, "off": false} {
		if got := configTrue(in); got != want {
			t.Errorf("configTrue(%q) = %v", in, got)
		}
	}
}

func TestFactsNotARepository(t *testing.T) {
	t.Parallel()
	if _, err := factsReader(t).Read(t.Context(), realPath(t, t.TempDir())); err == nil {
		t.Fatal("a plain folder gave facts")
	}
}

func assertFacts(t *testing.T, got, want *repo.Facts) {
	t.Helper()
	if got.WorktreeRoot != want.WorktreeRoot || got.CommonDir != want.CommonDir || got.ObjectFormat != want.ObjectFormat ||
		got.DefaultRef != want.DefaultRef || got.RootCommit != want.RootCommit || got.Shallow != want.Shallow ||
		got.PartialClone != want.PartialClone || got.Sparse != want.Sparse || len(got.PromisorRemotes) != len(want.PromisorRemotes) {
		t.Errorf("facts = %+v\nwant   %+v", got, want)
	}
}
