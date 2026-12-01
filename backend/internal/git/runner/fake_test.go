package runner

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"plumb.app/backend/internal/git/contract"
	"plumb.app/backend/internal/testsupport/perfwarn"
)

// fakeGit is a shell script standing in for git. FAKE_MODE (passed through the TEST-ONLY Invocation.Env) picks what
// it does; FAKE_DIR is where it leaves evidence. The fsmonitor probe always hears "not watching".
const fakeGit = `#!/bin/sh
for a in "$@"; do
  if [ "$a" = "fsmonitor--daemon" ]; then echo "fsmonitor-daemon is not watching '$2'"; exit 1; fi
done
case "$FAKE_MODE" in
dump) printf '%s\n' "$@" > "$FAKE_DIR/argv"; env > "$FAKE_DIR/env"; printf 'ok' ;;
records) printf 'one\0two\0\0last' ;;
stream) exec yes line ;;
fail) echo "error: boom" >&2; exit 3 ;;
notrepo) echo "fatal: not a git repository (or any of the parent directories): .git" >&2; exit 128 ;;
bigerr) head -c 100000 /dev/zero | tr '\0' e >&2; exit 2 ;;
big) head -c 200000 /dev/zero | tr '\0' a ;;
sleep) exec sleep 30 ;;
trapterm) trap 'echo term >> "$FAKE_DIR/signals"' TERM; echo started; while :; do sleep 0.05; done ;;
hold) mkdir -p "$FAKE_DIR/running/$$"; while [ ! -e "$FAKE_DIR/go" ]; do sleep 0.02; done; rmdir "$FAKE_DIR/running/$$" ;;
cat) exec cat ;;
*) echo "unknown FAKE_MODE $FAKE_MODE" >&2; exit 99 ;;
esac
`

func needUnix(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("uses a /bin/sh fake git and POSIX signals; Windows has neither")
	}
}

type fakeEnv struct {
	pool *Pool
	dir  string // FAKE_DIR
	wt   string // an absolute "worktree" (the fake never looks at it)
}

func newFake(t *testing.T, cfg Config) *fakeEnv { //nolint:gocritic // hugeParam: test helper mirroring NewPool.
	t.Helper()
	needUnix(t)
	dir := t.TempDir()
	script := filepath.Join(dir, "git")
	if err := os.WriteFile(script, []byte(fakeGit), 0o700); err != nil { //nolint:gosec // G306: the fake must be executable.
		t.Fatal(err)
	}
	cfg.Git = contract.Executable{Path: script, Version: contract.Version{Major: 2, Minor: 40, Patch: 1}}
	path := os.Getenv("PATH")
	cfg.Environ = func() []string {
		return []string{"PATH=" + path, "HOME=/nonexistent-home", "GIT_DIR=/elsewhere/.git", "GIT_CONFIG_COUNT=1"}
	}
	pool, err := NewPool(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return &fakeEnv{pool: pool, dir: dir, wt: filepath.Join(dir, "wt")}
}

func (f *fakeEnv) inv(mode string, args ...string) contract.Invocation {
	return contract.Invocation{
		Worktree: f.wt,
		Args:     args,
		Env:      map[string]string{"FAKE_MODE": mode, "FAKE_DIR": f.dir},
	}
}

func TestFakeExactContract(t *testing.T) {
	t.Parallel()
	f := newFake(t, Config{})
	out, err := f.pool.ForRepo().Run(t.Context(), f.inv("dump", "ls-files", "-s", "-z"))
	if err != nil || string(out.Stdout) != "ok" {
		t.Fatalf("Run = %q, %v", out.Stdout, err)
	}
	argv, err := os.ReadFile(filepath.Join(f.dir, "argv"))
	if err != nil {
		t.Fatal(err)
	}
	wantArgs := []string{
		"-C", f.wt, "--no-pager", "-c", "core.quotepath=off", "-c", "color.ui=never", "-c", "log.showSignature=false",
		"-c", "core.fsmonitor=false", "-c", "maintenance.auto=false", "-c", "gc.auto=0", "ls-files", "-s", "-z",
	}
	if got := strings.Split(strings.TrimSuffix(string(argv), "\n"), "\n"); !slices.Equal(got, wantArgs) {
		t.Errorf("argv =\n%q\nwant\n%q", got, wantArgs)
	}
	env, err := os.ReadFile(filepath.Join(f.dir, "env"))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for line := range strings.Lines(string(env)) {
		line = strings.TrimSuffix(line, "\n")
		key, _, _ := strings.Cut(line, "=")
		if key == "PWD" || key == "SHLVL" || key == "_" || key == "OLDPWD" {
			continue // added by /bin/sh itself
		}
		got = append(got, line)
	}
	slices.Sort(got)
	want := []string{
		"FAKE_DIR=" + f.dir, "FAKE_MODE=dump", "GIT_ASKPASS=/usr/bin/false", "GIT_NO_LAZY_FETCH=1", "GIT_OPTIONAL_LOCKS=0",
		"GIT_PAGER=cat", "GIT_TERMINAL_PROMPT=0", "HOME=/nonexistent-home", "LC_ALL=C", "PATH=" + os.Getenv("PATH"),
		"SSH_ASKPASS=/usr/bin/false",
	}
	if !slices.Equal(got, want) {
		t.Errorf("env =\n%q\nwant\n%q", got, want)
	}

	// Streams and sessions add GIT_FLUSH=1.
	for _, err := range f.pool.ForRepo().Records(t.Context(), f.inv("dump", "log"), 0) {
		if err != nil {
			t.Fatal(err)
		}
	}
	env, err = os.ReadFile(filepath.Join(f.dir, "env"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(env), "GIT_FLUSH=1\n") {
		t.Errorf("Records env lacks GIT_FLUSH=1")
	}
}

func TestFakeAllowlistStartsNoProcess(t *testing.T) {
	t.Parallel()
	f := newFake(t, Config{})
	r := f.pool.ForRepo()
	for _, args := range [][]string{{"commit", "-m", "x"}, {"fetch"}, {"fetch", "origin"}} {
		if _, err := r.Run(t.Context(), f.inv("dump", args...)); !errors.Is(err, contract.ErrNotAllowed) {
			t.Errorf("Run(%q) = %v, want ErrNotAllowed", args, err)
		}
		for _, err := range r.Records(t.Context(), f.inv("dump", args...), 0) {
			if !errors.Is(err, contract.ErrNotAllowed) {
				t.Errorf("Records(%q) = %v, want ErrNotAllowed", args, err)
			}
		}
		if _, err := r.OpenSession(t.Context(), f.inv("dump", args...)); !errors.Is(err, contract.ErrNotAllowed) {
			t.Errorf("OpenSession(%q) = %v, want ErrNotAllowed", args, err)
		}
	}
	if _, err := os.Stat(filepath.Join(f.dir, "argv")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a refused command started the fake: %v", err)
	}
	if _, err := r.Run(t.Context(), contract.Invocation{Worktree: "relative/wt", Args: []string{"status"}}); err == nil {
		t.Errorf("relative worktree accepted")
	}
}

func TestFakeFailures(t *testing.T) {
	t.Parallel()
	f := newFake(t, Config{MaxOutput: 1000})
	r := f.pool.ForRepo()
	ctx := t.Context()

	var exitErr *contract.ExitError
	if _, err := r.Run(ctx, f.inv("fail", "status")); !errors.As(err, &exitErr) || exitErr.Code != 3 || exitErr.Stderr != "error: boom\n" {
		t.Errorf("fail = %v", err)
	}
	if _, err := r.Run(ctx, f.inv("notrepo", "status")); !errors.Is(err, contract.ErrNotARepository) {
		t.Errorf("notrepo = %v", err)
	}
	if _, err := r.Run(ctx, f.inv("bigerr", "status")); !errors.As(err, &exitErr) || len(exitErr.Stderr) != StderrCap {
		t.Errorf("bigerr = %d bytes of stderr, want %d", len(exitErr.Stderr), StderrCap)
	}
	if _, err := r.Run(ctx, f.inv("big", "show")); !errors.Is(err, contract.ErrOutputTooLarge) {
		t.Errorf("big Run = %v, want ErrOutputTooLarge", err)
	}
	var last error
	for _, err := range r.Records(ctx, f.inv("big", "log"), 0) {
		last = err
	}
	if !errors.Is(last, contract.ErrOutputTooLarge) {
		t.Errorf("big record = %v, want ErrOutputTooLarge", last)
	}

	start := time.Now()
	inv := f.inv("sleep", "status")
	inv.Timeout = 200 * time.Millisecond
	if _, err := r.Run(ctx, inv); !errors.Is(err, contract.ErrTimedOut) {
		t.Errorf("timeout = %v, want ErrTimedOut", err)
	}
	cctx, cancel := context.WithCancel(ctx)
	time.AfterFunc(100*time.Millisecond, cancel)
	if _, err := r.Run(cctx, f.inv("sleep", "status")); !errors.Is(err, context.Canceled) {
		t.Errorf("cancel = %v, want context.Canceled", err)
	}
	perfwarn.Check(t, "runner.timeout-and-cancel", time.Since(start), 5*time.Second)
	if r.processes.Held() != 0 || f.pool.global.Held() != 0 {
		t.Errorf("slots leaked: repo %d, global %d", r.processes.Held(), f.pool.global.Held())
	}
}

func TestFakeRecordsAndStdin(t *testing.T) {
	t.Parallel()
	f := newFake(t, Config{})
	r := f.pool.ForRepo()
	var got []string
	for rec, err := range r.Records(t.Context(), f.inv("records", "log"), 0) {
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, string(rec))
	}
	if want := []string{"one", "two", "", "last"}; !slices.Equal(got, want) {
		t.Errorf("records = %q, want %q", got, want)
	}

	// Stopping early stops git (an endless `yes`) and gives the slots back.
	n := 0
	for rec, err := range r.Records(t.Context(), f.inv("stream", "log"), '\n') {
		if err != nil || string(rec) != "line" {
			t.Fatalf("stream record %q, %v", rec, err)
		}
		if n++; n == 3 {
			break
		}
	}
	if r.processes.Held() != 0 || f.pool.global.Held() != 0 {
		t.Errorf("early stop leaked slots")
	}

	inv := f.inv("cat", "hash-object", "--stdin")
	inv.Stdin = []byte("piped\x00bytes")
	out, err := r.Run(t.Context(), inv)
	if err != nil || string(out.Stdout) != "piped\x00bytes" {
		t.Errorf("stdin round trip = %q, %v", out.Stdout, err)
	}
}

// TestFakeSigtermThenSigkill: git that ignores SIGTERM gets SIGKILL about KillAfter later.
func TestFakeSigtermThenSigkill(t *testing.T) {
	t.Parallel()
	f := newFake(t, Config{})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var cancelledAt time.Time
	var last error
	for rec, err := range f.pool.ForRepo().Records(ctx, f.inv("trapterm", "log"), '\n') {
		if err != nil {
			last = err
			continue
		}
		if string(rec) == "started" {
			cancelledAt = time.Now()
			cancel()
		}
	}
	took := time.Since(cancelledAt)
	if cancelledAt.IsZero() {
		t.Fatal("the fake never started")
	}
	if !errors.Is(last, context.Canceled) {
		t.Errorf("final error = %v, want context.Canceled", last)
	}
	if took < KillAfter-100*time.Millisecond {
		t.Errorf("git was gone %v after cancel, before the %v grace period", took, KillAfter)
	}
	perfwarn.Check(t, "runner.kill-after-cancel", took, KillAfter+1500*time.Millisecond)
	signals, err := os.ReadFile(filepath.Join(f.dir, "signals"))
	if err != nil || !strings.Contains(string(signals), "term") {
		t.Errorf("SIGTERM was not sent first: %q, %v", signals, err)
	}
}

// running counts the hold fakes alive now.
func (f *fakeEnv) running(t *testing.T) int {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(f.dir, "running"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return len(entries)
}

// settle waits until n hold fakes run, then checks that no more start for a while.
func (f *fakeEnv) settle(t *testing.T, n int) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for f.running(t) < n {
		if time.Now().After(deadline) {
			t.Fatalf("only %d of %d fakes started", f.running(t), n)
		}
		time.Sleep(20 * time.Millisecond)
	}
	time.Sleep(400 * time.Millisecond)
	if got := f.running(t); got != n {
		t.Fatalf("%d fakes running, want the cap %d", got, n)
	}
}

func (f *fakeEnv) release(t *testing.T) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(f.dir, "go"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestFakePerRepoCap(t *testing.T) {
	t.Parallel()
	f := newFake(t, Config{})
	r := f.pool.ForRepo()
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			if _, err := r.Run(t.Context(), f.inv("hold", "status")); err != nil {
				t.Error(err)
			}
		})
	}
	f.settle(t, PerRepoLimit)
	if r.processes.Held() != PerRepoLimit {
		t.Errorf("repo budget holds %d", r.processes.Held())
	}
	f.release(t)
	wg.Wait()
}

func TestFakeGlobalCap(t *testing.T) {
	t.Parallel()
	f := newFake(t, Config{})
	var wg sync.WaitGroup
	for range 3 {
		r := f.pool.ForRepo()
		for range PerRepoLimit {
			wg.Go(func() {
				if _, err := r.Run(t.Context(), f.inv("hold", "status")); err != nil {
					t.Error(err)
				}
			})
		}
	}
	f.settle(t, GlobalLimit)
	if f.pool.global.Held() != GlobalLimit {
		t.Errorf("global budget holds %d", f.pool.global.Held())
	}
	f.release(t)
	wg.Wait()
}

func TestFakeSessionCap(t *testing.T) {
	t.Parallel()
	f := newFake(t, Config{})
	r := f.pool.ForRepo()
	ctx := t.Context()
	var sessions []contract.Session
	for range SessionLimit {
		s, err := r.OpenSession(ctx, f.inv("cat", "cat-file", "--batch-command"))
		if err != nil {
			t.Fatal(err)
		}
		sessions = append(sessions, s)
	}
	short, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()
	if _, err := r.OpenSession(short, f.inv("cat", "cat-file", "--batch-command")); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("third session = %v, want to wait (DeadlineExceeded)", err)
	}

	// Sessions do not use process slots: 4 processes still run beside 2 sessions.
	var wg sync.WaitGroup
	for range PerRepoLimit {
		wg.Go(func() {
			if _, err := r.Run(ctx, f.inv("hold", "status")); err != nil {
				t.Error(err)
			}
		})
	}
	f.settle(t, PerRepoLimit)
	f.release(t)
	wg.Wait()

	// A session echoes what it is sent.
	if err := sessions[0].Send([]byte("hello\n")); err != nil {
		t.Fatal(err)
	}
	for chunk, err := range sessions[0].Records() {
		if err != nil || string(chunk) != "hello\n" {
			t.Errorf("session chunk %q, %v", chunk, err)
		}
		break
	}
	if err := sessions[0].Close(); err != nil {
		t.Fatal(err)
	}
	if err := sessions[0].Close(); err != nil {
		t.Errorf("second Close: %v", err)
	}
	if err := sessions[0].Send([]byte("x\n")); err == nil {
		t.Errorf("Send after Close succeeded")
	}
	third, err := r.OpenSession(ctx, f.inv("cat", "cat-file", "--batch-command"))
	if err != nil {
		t.Fatalf("session after Close: %v", err)
	}
	if err := errors.Join(third.Close(), sessions[1].Close()); err != nil {
		t.Fatal(err)
	}
	if r.sessions.Held() != 0 {
		t.Errorf("session slots leaked: %d", r.sessions.Held())
	}
}

func TestFakeSessionEndsWithContext(t *testing.T) {
	t.Parallel()
	f := newFake(t, Config{})
	r := f.pool.ForRepo()
	ctx, cancel := context.WithCancel(t.Context())
	s, err := r.OpenSession(ctx, f.inv("cat", "cat-file", "--batch-command"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	cancel()
	var last error
	for _, err := range s.Records() {
		last = err
	}
	if !errors.Is(last, context.Canceled) {
		t.Errorf("records after cancel = %v, want context.Canceled", last)
	}
	deadline := time.Now().Add(5 * time.Second)
	for r.sessions.Held() != 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if r.sessions.Held() != 0 {
		t.Errorf("a session whose ctx ended still holds its slot")
	}
}
