package runner

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/git/contract"
)

// realGit is a temp repository and a pool over the git on PATH, both with an isolated environment
// (no system or global config, a temp HOME, LC_ALL=C). Nothing here touches the process environment.
type realGit struct {
	pool *Pool
	repo string // EvalSymlinks'd, the path git prints
	env  []string
	git  string
}

func newRealGit(t *testing.T) *realGit {
	t.Helper()
	needUnix(t)
	path, err := exec.LookPath("git")
	if err != nil {
		t.Skip("no git on PATH")
	}
	home := t.TempDir()
	env := []string{
		"PATH=" + os.Getenv("PATH"), "HOME=" + home, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "LC_ALL=C",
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
	repo, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	g := &realGit{repo: repo, env: env, git: path}
	g.setup(t, "init", "-q")
	if err := os.WriteFile(filepath.Join(repo, "a.md"), []byte("# a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	g.setup(t, "add", "a.md")
	g.setup(t, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "one")
	g.pool, err = NewPool(Config{Git: contract.Executable{Path: path, Version: version}, Environ: func() []string { return env }})
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// setup runs git directly (not through the runner) to prepare the scratch repository.
func (g *realGit) setup(t *testing.T, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), g.git, append([]string{"-C", g.repo}, args...)...) //nolint:gosec // G204: test setup with fixed arguments.
	cmd.Env = g.env
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

// fsmonitorPaths lists .git entries whose name starts with "fsmonitor".
func (g *realGit) fsmonitorPaths(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(g.repo, ".git"))
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "fsmonitor") {
			found = append(found, e.Name())
		}
	}
	return found
}

// TestRealGitUserFsmonitorNeverStartsADaemon: with core.fsmonitor=true and no daemon, status, ls-files and a
// cat-file session start nothing and leave .git untouched (§15.3 #3, V38).
func TestRealGitUserFsmonitorNeverStartsADaemon(t *testing.T) {
	t.Parallel()
	g := newRealGit(t)
	g.setup(t, "config", "core.fsmonitor", "true")
	index := filepath.Join(g.repo, ".git", "index")
	before, err := os.Stat(index)
	if err != nil {
		t.Fatal(err)
	}
	// Make the worktree file look modified to a stat check, so a git that refreshed the index would rewrite it.
	later := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(filepath.Join(g.repo, "a.md"), later, later); err != nil {
		t.Fatal(err)
	}
	r := g.pool.ForRepo()
	ctx := t.Context()
	for _, args := range [][]string{{"status", "--porcelain=v2", "-z", "--untracked-files=all"}, {"ls-files", "-s", "-z"}} {
		if _, err := r.Run(ctx, contract.Invocation{Worktree: g.repo, Args: args}); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
	}
	s, err := r.OpenSession(ctx, contract.Invocation{Worktree: g.repo, Args: []string{"cat-file", "--batch-check"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Send([]byte("HEAD:a.md\n")); err != nil {
		t.Fatal(err)
	}
	for chunk, err := range s.Records() {
		if err != nil || !strings.HasSuffix(string(chunk), " blob 4\n") {
			t.Errorf("cat-file reply %q, %v", chunk, err)
		}
		break
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if found := g.fsmonitorPaths(t); len(found) != 0 {
		t.Errorf("Plumb's git calls created %v in .git", found)
	}
	after, err := os.Stat(index)
	if err != nil {
		t.Fatal(err)
	}
	if !after.ModTime().Equal(before.ModTime()) || after.Size() != before.Size() {
		t.Errorf(".git/index was rewritten")
	}
	if !r.pool.fsmonitor.MustDisable(ctx, g.repo) {
		t.Errorf("no daemon runs, yet the policy would leave core.fsmonitor=false out")
	}
}

// TestRealGitUsesTheUsersDaemon: with a daemon the test itself started, the flag is left out (V38).
func TestRealGitUsesTheUsersDaemon(t *testing.T) {
	t.Parallel()
	g := newRealGit(t)
	start := exec.CommandContext(t.Context(), g.git, "-C", g.repo, "fsmonitor--daemon", "start") //nolint:gosec // G204: fixed test arguments.
	start.Env = g.env
	if out, err := start.CombinedOutput(); err != nil {
		t.Skipf("this git cannot run fsmonitor--daemon here: %v %s", err, out)
	}
	t.Cleanup(func() {
		stop := exec.CommandContext(context.Background(), g.git, "-C", g.repo, "fsmonitor--daemon", "stop") //nolint:gosec // G204: fixed test arguments.
		stop.Env = g.env
		_ = stop.Run() // best effort: a daemon that already exited is fine
	})
	ctx := t.Context()
	deadline := time.Now().Add(10 * time.Second)
	for g.pool.fsmonitor.MustDisable(ctx, g.repo) {
		if time.Now().After(deadline) {
			t.Fatal("the daemon the test started was never reported as watching")
		}
		time.Sleep(100 * time.Millisecond)
	}
	if got := arguments(g.repo, g.pool.fsmonitor.MustDisable(ctx, g.repo), []string{"status"}); strings.Contains(strings.Join(got, " "), "core.fsmonitor=false") {
		t.Errorf("flag still present with the user's daemon: %q", got)
	}
	if _, err := g.pool.ForRepo().Run(ctx, contract.Invocation{Worktree: g.repo, Args: []string{"status", "--porcelain=v2", "-z"}}); err != nil {
		t.Errorf("status with the user's daemon: %v", err)
	}
}

// TestRealGitDubiousOwnership: git's own test hook, passed per invocation (never os.Setenv), gives the exact fix line.
func TestRealGitDubiousOwnership(t *testing.T) {
	t.Parallel()
	g := newRealGit(t)
	r := g.pool.ForRepo()
	_, err := r.Run(t.Context(), contract.Invocation{
		Worktree: g.repo,
		Args:     []string{"status", "--porcelain=v2", "-z"},
		Env:      map[string]string{"GIT_TEST_ASSUME_DIFFERENT_OWNER": "1"},
	})
	var dub *contract.DubiousOwnershipError
	if !errors.As(err, &dub) {
		t.Fatalf("status = %v, want DubiousOwnershipError", err)
	}
	if dub.Path != g.repo {
		t.Errorf("Path = %q, want %q", dub.Path, g.repo)
	}
	if want := "git config --global --add safe.directory " + g.repo; dub.FixLine != want {
		t.Errorf("FixLine = %q, want %q", dub.FixLine, want)
	}
	// Without the hook the same repository is healthy, and Plumb wrote no config.
	if _, err := r.Run(t.Context(), contract.Invocation{Worktree: g.repo, Args: []string{"status"}}); err != nil {
		t.Errorf("status without the hook: %v", err)
	}
	if _, err := os.Stat(filepath.Join(g.env[1][len("HOME="):], ".gitconfig")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a global config appeared: %v", err)
	}
}

func TestRealGitNotARepository(t *testing.T) {
	t.Parallel()
	g := newRealGit(t)
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	inv := contract.Invocation{Worktree: dir, Args: []string{"rev-parse", "--git-dir"}, Env: map[string]string{"GIT_CEILING_DIRECTORIES": filepath.Dir(dir)}}
	if _, err := g.pool.ForRepo().Run(t.Context(), inv); !errors.Is(err, contract.ErrNotARepository) {
		t.Errorf("rev-parse outside a repo = %v, want ErrNotARepository", err)
	}
}
