package testsupport

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// fakeTB records Skip and Fatal, then stops the goroutine like the real thing.
type fakeTB struct {
	testing.TB
	skipped, failed string
}

func (f *fakeTB) Helper()        {}
func (f *fakeTB) Skip(a ...any)  { f.skipped = join(a); runtime.Goexit() }
func (f *fakeTB) Fatal(a ...any) { f.failed = join(a); runtime.Goexit() }
func join(a []any) string        { return strings.TrimSpace(strings.Join(toStrings(a), " ")) }
func toStrings(a []any) (s []string) {
	for _, v := range a {
		s = append(s, v.(string))
	}
	return s
}

func runFake(fn func()) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn()
	}()
	<-done
}

func TestFixtureMissingSkips(t *testing.T) {
	t.Setenv("PLUMB_FIXTURES", t.TempDir())
	t.Setenv("PLUMB_REQUIRE_FIXTURES", "")
	f := &fakeTB{}
	runFake(func() { Fixture(f, "edge", "partialClone") })
	const want = "fixtures/entropy-edge/partialClone missing: run make fixtures"
	if f.skipped != want || f.failed != "" {
		t.Fatalf("skipped=%q failed=%q, want skip %q", f.skipped, f.failed, want)
	}
}

func TestFixtureMissingFailsWhenRequired(t *testing.T) {
	t.Setenv("PLUMB_FIXTURES", t.TempDir())
	t.Setenv("PLUMB_REQUIRE_FIXTURES", "1")
	f := &fakeTB{}
	runFake(func() { Fixture(f, "entropy-edge", "partialClone") })
	const want = "fixtures/entropy-edge/partialClone missing: run make fixtures"
	if f.failed != want || f.skipped != "" {
		t.Fatalf("skipped=%q failed=%q, want fatal %q", f.skipped, f.failed, want)
	}
}

func TestFixturesRootEnvAndWalk(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PLUMB_FIXTURES", dir)
	if got, ok := FixturesRoot(); !ok || got != dir {
		t.Fatalf("env: got %q %v", got, ok)
	}
	t.Setenv("PLUMB_FIXTURES", "")
	if got, ok := FixturesRoot(); ok && filepath.Base(got) != "fixtures" {
		t.Fatalf("walk: got %q", got)
	}
}

func TestDataDirIsTemp(t *testing.T) {
	dir := DataDir(t)
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		t.Fatalf("data dir: %v", err)
	}
	if home, _ := os.UserHomeDir(); home != "" && strings.HasPrefix(dir, filepath.Join(home, "Library")) {
		t.Fatalf("data dir %q is under ~/Library", dir)
	}
}

func TestRewrittenOnlyCopiedNames(t *testing.T) {
	r := linkRewriter{froms: []string{"/x/Fixtures/entropy-small"}, to: "/tmp/sb", names: map[string]bool{"a": true}}
	in := "gitdir: /x/fixtures/entropy-small/a/.git/worktrees/w\nurl = file:///x/Fixtures/entropy-small/b\n"
	want := "gitdir: /tmp/sb/a/.git/worktrees/w\nurl = file:///x/Fixtures/entropy-small/b\n"
	if got := r.rewritten(in); got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

// A real-path form (/private/var/...) contains the symlinked form (/var/...)
// as a substring; the short prefix must not rewrite inside the long path.
func TestRewrittenIgnoresPrefixInsideLongerPath(t *testing.T) {
	r := linkRewriter{froms: []string{"/var/T/Fixtures/entropy-edge", "/private/var/T/Fixtures/entropy-edge"}, to: "/private/var/T/sb/001", names: map[string]bool{"a": true}}
	in := "gitdir: /private/var/T/fixtures/entropy-edge/a/.git/worktrees/w\nx = file:///var/T/fixtures/entropy-edge/a\n"
	want := "gitdir: /private/var/T/sb/001/a/.git/worktrees/w\nx = file:///private/var/T/sb/001/a\n"
	if got := r.rewritten(in); got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestGoCopyKeepsModesSymlinksMtimes(t *testing.T) {
	src := filepath.Join(t.TempDir(), "src")
	dst := filepath.Join(t.TempDir(), "dst")
	if err := os.MkdirAll(filepath.Join(src, "d"), 0o755); err != nil { //nolint:gosec // G301: test helper on fixture copies and temp dirs
		t.Fatal(err)
	}
	file := filepath.Join(src, "d", "f.sh")
	if err := os.WriteFile(file, []byte("x"), 0o755); err != nil { //nolint:gosec // G306: test helper on fixture copies and temp dirs
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Symlink("d/f.sh", filepath.Join(src, "link")); err != nil {
			t.Fatal(err)
		}
	}
	want := mustStat(t, file).ModTime().Add(-1e9 * 3600)
	if err := os.Chtimes(file, want, want); err != nil {
		t.Fatal(err)
	}
	if err := goCopy(src, dst); err != nil {
		t.Fatal(err)
	}
	got := mustStat(t, filepath.Join(dst, "d", "f.sh"))
	if !got.ModTime().Equal(want) || (runtime.GOOS != "windows" && got.Mode().Perm() != 0o755) {
		t.Fatalf("mtime %v want %v, mode %v", got.ModTime(), want, got.Mode())
	}
	if runtime.GOOS != "windows" {
		if l, err := os.Readlink(filepath.Join(dst, "link")); err != nil || l != "d/f.sh" {
			t.Fatalf("link %q %v", l, err)
		}
	}
}

func mustStat(t *testing.T, p string) os.FileInfo {
	t.Helper()
	info, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	return info
}

func TestSandboxWorktreeLinksPointIntoCopy(t *testing.T) {
	root := Sandbox(t, "small", "telltale", "telltale-wt-can")
	wt := filepath.Join(root, "telltale-wt-can")
	if out := ScratchGit(t, wt, "status", "--porcelain"); strings.Contains(out, "fatal") {
		t.Fatalf("status: %q", out)
	}
	gitDir := strings.TrimSpace(ScratchGit(t, wt, "rev-parse", "--absolute-git-dir"))
	real, _ := filepath.EvalSymlinks(root)
	if !strings.HasPrefix(gitDir, root) && !strings.HasPrefix(gitDir, real) {
		t.Fatalf("git dir %q is not inside the copy %q", gitDir, root)
	}
	back, err := os.ReadFile(filepath.Join(root, "telltale", ".git", "worktrees", "telltale-wt-can", "gitdir")) //nolint:gosec // G304: test helper on fixture copies and temp dirs
	if err != nil || !strings.HasPrefix(strings.TrimSpace(string(back)), root) && !strings.HasPrefix(strings.TrimSpace(string(back)), real) {
		t.Fatalf("worktree gitdir back-link %q (%v)", back, err)
	}
}

// A fixtures tree whose links still name the folder it was made in (copied, restored or generated elsewhere): the
// sandbox must still point every worktree link into the copy, so a git write there never reaches that folder.
func TestSandboxIsolatesFixturesWithStaleLinks(t *testing.T) {
	// made: a correct fixtures tree at <tmp>/made/entropy-small, built from an isolated sandbox.
	box := Sandbox(t, "small", "telltale", "telltale-wt-can")
	made := filepath.Join(t.TempDir(), "made", "entropy-small")
	names := []string{"telltale", "telltale-wt-can"}
	if err := os.MkdirAll(made, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		if err := copyTree(filepath.Join(box, name), filepath.Join(made, name)); err != nil {
			t.Fatal(err)
		}
	}
	rw := linkRewriter{froms: []string{box}, to: made, names: map[string]bool{"telltale": true, "telltale-wt-can": true}}
	for _, name := range names {
		if err := rw.rewriteLinks(filepath.Join(made, name)); err != nil {
			t.Fatal(err)
		}
	}
	// moved: the same tree copied as is, so its links still lead into made.
	moved := filepath.Join(t.TempDir(), "moved")
	if err := os.MkdirAll(filepath.Join(moved, "entropy-small"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		if err := copyTree(filepath.Join(made, name), filepath.Join(moved, "entropy-small", name)); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PLUMB_FIXTURES", moved)
	root := Sandbox(t, "small", "telltale", "telltale-wt-can")
	wt := filepath.Join(root, "telltale-wt-can")
	ScratchGit(t, wt, "switch", "-q", "-c", "sandbox/probe")
	if r := ScratchGitRun(t, filepath.Join(made, "telltale"), "show-ref", "--verify", "--quiet", "refs/heads/sandbox/probe"); r.ExitCode == 0 {
		t.Fatal("a branch made in the sandbox's linked worktree reached the fixtures it was copied from")
	}
	ScratchGit(t, filepath.Join(root, "telltale"), "show-ref", "--verify", "--quiet", "refs/heads/sandbox/probe")
}

// A sandbox without a worktree's checkout has no link to the fixture's checkout: git there must not list it.
func TestSandboxPrunesWorktreesItDidNotCopy(t *testing.T) {
	root := Sandbox(t, "small", "telltale")
	out := ScratchGit(t, filepath.Join(root, "telltale"), "worktree", "list", "--porcelain")
	if n := strings.Count(out, "worktree "); n != 1 {
		t.Fatalf("worktree list has %d entries, want only the main checkout:\n%s", n, out)
	}
}

// A linked worktree copied without its repository would write into the fixture's repository: refused.
func TestSandboxRefusesLinkedWorktreeWithoutRepository(t *testing.T) {
	dir := t.TempDir()
	if err := copyTree(Fixture(t, "small", "telltale-wt-can"), filepath.Join(dir, "telltale-wt-can")); err != nil {
		t.Fatal(err)
	}
	iso := isolator{root: dir, profileFolder: "entropy-small", names: map[string]bool{"telltale-wt-can": true}}
	err := iso.isolate(filepath.Join(dir, "telltale-wt-can"))
	if _, ok := errors.AsType[*leakError](err); !ok {
		t.Fatalf("isolate = %v, want a leak error", err)
	}
}

func TestPromisorAuditSeesLazyFetch(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs sh")
	}
	root := Sandbox(t, "edge", "partialClone", "partialClone-origin")
	clone := filepath.Join(root, "partialClone")
	origin := filepath.Join(root, "partialClone-origin")
	logPath := InstallLoggingPromisor(t, clone, origin)
	if _, err := os.Stat(logPath); err == nil {
		t.Fatalf("log exists before any access")
	}
	if got := ScratchGit(t, clone, "config", "--get", "remote.origin.url"); strings.TrimSpace(got) != "file://"+origin {
		t.Fatalf("remote url %q", got)
	}
	missing := ScratchGit(t, clone, "rev-list", "--objects", "--all", "--missing=print")
	var blob string
	for line := range strings.SplitSeq(missing, "\n") {
		if rest, ok := strings.CutPrefix(line, "?"); ok {
			blob = rest
			break
		}
	}
	if blob == "" {
		t.Fatal("no missing blob in the partial clone")
	}
	// Positive control: the lazy fetch fails (the script exits 1) but leaves a line.
	r := ScratchGitRun(t, clone, "cat-file", "-p", blob)
	if r.ExitCode == 0 {
		t.Fatalf("cat-file of a missing blob succeeded: %q", r.Stdout)
	}
	data, err := os.ReadFile(logPath) //nolint:gosec // G304: test helper on fixture copies and temp dirs
	if err != nil || !strings.Contains(string(data), "upload-pack") {
		t.Fatalf("access log %q (%v): the audit cannot see an access", data, err)
	}
}
