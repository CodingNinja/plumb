package reposource

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/git/contract"
	"plumb.app/backend/internal/git/runner"
	"plumb.app/backend/internal/testsupport"
)

// openFull is open for OpenFull: the same real-git setup on a sandbox copy, with the spy runner underneath.
func openFull(t *testing.T, dir string) (repo.Full, *spyRunner) {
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
	src, err := OpenFull(t.Context(), Deps{Runner: spy, Executable: exe, Root: real})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = src.Close() })
	return src, spy
}

func revOf(t *testing.T, dir, rev string) core.ObjectID {
	t.Helper()
	id, err := core.ParseObjectID(strings.TrimSpace(testsupport.ScratchGit(t, dir, "rev-parse", rev+"^{commit}")))
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestOpenFullMergeBase(t *testing.T) {
	dir := filepath.Join(testsupport.Sandbox(t, "small", "telltale"), "telltale")
	src, _ := openFull(t, dir)
	want := strings.TrimSpace(testsupport.ScratchGit(t, dir, "merge-base", "main", "feature/can-decoder"))
	base, ok, err := src.MergeBase(t.Context(), revOf(t, dir, "feature/can-decoder"), revOf(t, dir, "main"))
	if err != nil {
		t.Fatal(err)
	}
	if !ok || base.String() != want {
		t.Fatalf("merge-base = %v %v, git says %s", base, ok, want)
	}
}

func TestOpenFullIsAncestor(t *testing.T) {
	dir := filepath.Join(testsupport.Sandbox(t, "small", "telltale"), "telltale")
	src, _ := openFull(t, dir)
	main := revOf(t, dir, "main")
	for _, tc := range []struct {
		branch string
		want   bool
	}{
		{"feature/ci-notes", true},
		{"feature/can-decoder", false},
	} {
		got, err := src.IsAncestor(t.Context(), revOf(t, dir, tc.branch), main)
		if err != nil {
			t.Fatalf("%s: %v", tc.branch, err)
		}
		gitSays := testsupport.ScratchGitRun(t, dir, "merge-base", "--is-ancestor", tc.branch, "main").ExitCode == 0
		if got != tc.want || gitSays != tc.want {
			t.Fatalf("%s ancestor of main: got %v, git %v, want %v", tc.branch, got, gitSays, tc.want)
		}
	}
	if got, err := src.IsAncestor(t.Context(), main, main); err != nil || !got {
		t.Fatalf("a commit is its own ancestor: %v %v", got, err)
	}
}

func TestOpenFullAheadBehindMatchesRevList(t *testing.T) {
	dir := filepath.Join(testsupport.Sandbox(t, "small", "telltale"), "telltale")
	src, _ := openFull(t, dir)
	// rev-list --left-right prints "<commits only in left>\t<commits only in right>": left is main here.
	fields := strings.Fields(testsupport.ScratchGit(t, dir, "rev-list", "--count", "--left-right", "main...feature/can-decoder"))
	if len(fields) != 2 {
		t.Fatalf("rev-list output %q", fields)
	}
	mainOnly, _ := strconv.Atoi(fields[0])
	featureOnly, _ := strconv.Atoi(fields[1])
	ahead, behind, err := src.AheadBehind(t.Context(), revOf(t, dir, "main"), revOf(t, dir, "feature/can-decoder"))
	if err != nil {
		t.Fatal(err)
	}
	if featureOnly == 0 && mainOnly == 0 {
		t.Fatal("fixture gives no divergence to compare")
	}
	if ahead != featureOnly || behind != mainOnly {
		t.Fatalf("ahead/behind = %d/%d, rev-list says %d/%d", ahead, behind, featureOnly, mainOnly)
	}
}

func TestOpenFullIgnoredMatchesCheckIgnore(t *testing.T) {
	dir := filepath.Join(testsupport.Sandbox(t, "small", "telltale"), "telltale")
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("*.log\nbuild/\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"build/out.txt", "src/x.log", "keep.txt", "a.log"} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, p)), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, p), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	names := []string{"keep.txt", "a.log", "build/out.txt", "src/x.log", "README.md"}
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	src, _ := openFull(t, dir)
	paths := make([]core.RepoPath, len(names))
	for i, n := range names {
		paths[i] = mustPath(t, n)
	}
	got, err := src.Ignored(t.Context(), real, paths)
	if err != nil {
		t.Fatal(err)
	}
	oneShot := testsupport.ScratchGitRun(t, dir, append([]string{"check-ignore", "--"}, names...)...)
	ignored := strings.Fields(oneShot.Stdout)
	for i, n := range names {
		if want := slices.Contains(ignored, n); got[i] != want {
			t.Fatalf("%s: ignored = %v, check-ignore says %v", n, got[i], want)
		}
	}
	if !slices.Contains(ignored, "build/out.txt") || slices.Contains(ignored, "keep.txt") {
		t.Fatalf("fixture expectations off: check-ignore printed %q", ignored)
	}
}

func TestOpenFullIgnoredRefusesForeignWorktree(t *testing.T) {
	dir := filepath.Join(testsupport.Sandbox(t, "small", "telltale"), "telltale")
	src, _ := openFull(t, dir)
	_, err := src.Ignored(t.Context(), t.TempDir(), []core.RepoPath{mustPath(t, "a.txt")})
	if !errors.Is(err, ErrUnknownWorktree) {
		t.Fatalf("foreign worktree: %v", err)
	}
}

func TestOpenFullCloseLeavesNoGitProcess(t *testing.T) {
	dir := filepath.Join(testsupport.Sandbox(t, "small", "telltale"), "telltale")
	src, spy := openFull(t, dir)
	if _, err := src.Ignored(t.Context(), mustWorktree(t, dir), []core.RepoPath{mustPath(t, "README.md")}); err != nil {
		t.Fatal(err)
	}
	if spy.sessions.Load() == 0 {
		t.Fatal("no check-ignore session was opened")
	}
	if err := src.Close(); err != nil {
		t.Fatal(err)
	}
	if n := spy.active(); n != 0 {
		t.Fatalf("%d git processes after Close", n)
	}
	if _, err := src.Ignored(t.Context(), mustWorktree(t, dir), []core.RepoPath{mustPath(t, "README.md")}); !errors.Is(err, ErrClosed) {
		t.Fatalf("after close: %v", err)
	}
	if err := src.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
}

func mustWorktree(t *testing.T, dir string) string {
	t.Helper()
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	return real
}
