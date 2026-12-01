package runner

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"plumb.app/backend/internal/git/contract"
)

func TestEnvironmentStripsAndContractWins(t *testing.T) {
	t.Parallel()
	inherited := []string{
		"PATH=/usr/bin", "HOME=/home/u",
		"GIT_DIR=/elsewhere/.git", "GIT_WORK_TREE=/elsewhere", "GIT_INDEX_FILE=/x/index",
		"GIT_OBJECT_DIRECTORY=/x/objects", "GIT_ALTERNATE_OBJECT_DIRECTORIES=/y", "GIT_COMMON_DIR=/z",
		"GIT_CEILING_DIRECTORIES=/", "GIT_CONFIG_PARAMETERS='core.fsmonitor'='true'", "GIT_CONFIG_COUNT=1",
		"GIT_CONFIG_KEY_0=core.fsmonitor", "GIT_CONFIG_VALUE_0=true",
		"GIT_OPTIONAL_LOCKS=1", "LC_ALL=de_DE.UTF-8", "GIT_PAGER=less", "GIT_ASKPASS=/bin/ask", "GIT_FLUSH=0",
		"GIT_AUTHOR_NAME=kept",
	}
	got := environment(inherited, false, nil)
	want := []string{
		"PATH=/usr/bin", "HOME=/home/u", "GIT_AUTHOR_NAME=kept",
		"GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0", "GIT_NO_LAZY_FETCH=1", "GIT_PAGER=cat", "LC_ALL=C",
		"GIT_ASKPASS=" + askpass, "SSH_ASKPASS=" + askpass,
	}
	if !slices.Equal(got, want) {
		t.Errorf("environment =\n%q\nwant\n%q", got, want)
	}
	streaming := environment(inherited, true, nil)
	if !slices.Equal(streaming, append(slices.Clone(want), "GIT_FLUSH=1")) {
		t.Errorf("streaming environment = %q", streaming)
	}
	overridden := environment(inherited, true, map[string]string{"GIT_TEST_ASSUME_DIFFERENT_OWNER": "1", "HOME": "/tmp/h"})
	if slices.Contains(overridden, "HOME=/home/u") || !slices.Contains(overridden, "HOME=/tmp/h") ||
		overridden[len(overridden)-1] != "HOME=/tmp/h" || !slices.Contains(overridden, "GIT_TEST_ASSUME_DIFFERENT_OWNER=1") {
		t.Errorf("overrides not applied last and once: %q", overridden)
	}
}

func TestArguments(t *testing.T) {
	t.Parallel()
	got := arguments("/r/w/", true, []string{"status", "-z"})
	want := []string{
		"-C", "/r/w", "--no-pager", "-c", "core.quotepath=off", "-c", "color.ui=never", "-c", "log.showSignature=false",
		"-c", "core.fsmonitor=false", "-c", "maintenance.auto=false", "-c", "gc.auto=0", "status", "-z",
	}
	if !slices.Equal(got, want) {
		t.Errorf("arguments =\n%q\nwant\n%q", got, want)
	}
	withDaemon := arguments("/r/w", false, []string{"status"})
	if slices.Contains(withDaemon, "core.fsmonitor=false") || len(withDaemon) != len(want)-3 {
		t.Errorf("with a daemon the flag must be left out: %q", withDaemon)
	}
}

func TestAllowlist(t *testing.T) {
	t.Parallel()
	allowed := [][]string{
		{"status", "--porcelain=v2", "-z"},
		{"ls-files", "-s", "-z"},
		{"cat-file", "--batch-command", "--buffer"},
		{"log", "--format=%H"},
		{"diff-tree", "-r", "HEAD"},
		{"diff-index", "HEAD"},
		{"diff-files"},
		{"config", "--get", "core.fsmonitor"},
		{"config", "--list"},
		{"fsmonitor--daemon", "status"},
		{"worktree", "list", "--porcelain", "-z"},
		{"stash", "list"},
		{"reflog"},
		{"reflog", "show"},
		{"hash-object", "--stdin"},
		{"describe", "--tags"},
		{"symbolic-ref", "-q", "HEAD"},
		{"grep", "-n", "x"},
		{"check-ignore", "--stdin", "-z", "-v", "-n"},
		{"rev-parse", "--git-common-dir"},
		{"--version"},
		{"hash-object", "-t", "blob", "--stdin"},
		{"hash-object", "-tblob", "--no-filters", "f"},
		{"symbolic-ref", "--short", "HEAD"},
		{"config", "--show-origin", "--list"},
	}
	for _, args := range allowed {
		if !permitted(args) {
			t.Errorf("permitted(%q) = false, want true", args)
		}
	}
	refused := [][]string{
		nil,
		{"commit", "-m", "x"},
		{"fetch"},
		{"fetch", "origin"},
		{"gc"},
		{"maintenance", "run"},
		{"commit-graph", "write"},
		{"diff"},
		{"diff", "--cached"},
		{"describe", "--dirty"},
		{"describe", "--dirty=-x"},
		{"add", "."},
		{"update-index", "--refresh"},
		{"config", "core.fsmonitor", "true"},
		{"config", "--add", "--get", "x"},
		{"config", "--global", "--add", "safe.directory", "/r"},
		{"fsmonitor--daemon", "start"},
		{"worktree", "add", "x"},
		{"stash"},
		{"stash", "push"},
		{"reflog", "expire"},
		{"hash-object", "-w", "f"},
		{"symbolic-ref", "HEAD", "refs/heads/x"},
		{"symbolic-ref", "--delete", "HEAD"},
		{"grep", "-Ovim", "x"},
		{"grep", "--open-files-in-pager", "x"},
		{"log", "--output=/tmp/x"},
		{"show", "--output", "/tmp/x"},
		{"-c", "core.fsmonitor=true", "status"},
		{"--git-dir=/x", "status"},
		{"checkout", "main"},
		{"pull"},
		{"push"},
		{"ls-remote", "origin"},
		{"repack"},
		{"config", "--show-scope", "k", "v"},
		{"config", "--show-origin", "k", "v"},
		{"config", "--show-scope", "--ad", "k", "v"},
		{"hash-object", "-wtblob", "f"},
		{"hash-object", "-tblob", "-w", "f"},
		{"symbolic-ref", "--del", "refs/heads/x"},
		{"symbolic-ref", "-qd", "refs/heads/x"},
		{"describe", "--dirt"},
		{"describe", "--di=x"},
		{"grep", "--open-files-in", "x"},
		{"grep", "--op=vim", "x"},
		{"grep", "-iOvim", "x"},
	}
	for _, args := range refused {
		if permitted(args) {
			t.Errorf("permitted(%q) = true, want false", args)
		}
	}
}

// v48Stderr is git 2.40.1's stderr recorded in decisions/verify/V48.md (LC_ALL=C).
const v48Stderr = "fatal: detected dubious ownership in repository at '/private/var/folders/x/T/dubiousOwnership'\n" +
	"To add an exception for this directory, call:\n\n" +
	"\tgit config --global --add safe.directory /private/var/folders/x/T/dubiousOwnership\n"

func TestClassify(t *testing.T) {
	t.Parallel()
	err := classify(128, []byte(v48Stderr))
	var dub *contract.DubiousOwnershipError
	if !errors.As(err, &dub) {
		t.Fatalf("classify(V48 stderr) = %v, want DubiousOwnershipError", err)
	}
	if dub.Path != "/private/var/folders/x/T/dubiousOwnership" {
		t.Errorf("Path = %q", dub.Path)
	}
	// The fix line equals the one git printed (its tab-indented fourth line).
	gitLine := strings.TrimSpace(strings.Split(v48Stderr, "\n")[3])
	if dub.FixLine != gitLine {
		t.Errorf("FixLine = %q, want git's own %q", dub.FixLine, gitLine)
	}
	if !errors.Is(classify(128, []byte("fatal: not a git repository (or any of the parent directories): .git\n")), contract.ErrNotARepository) {
		t.Errorf("not a repository not classified")
	}
	var exitErr *contract.ExitError
	if err := classify(3, []byte("error: boom\n")); !errors.As(err, &exitErr) || exitErr.Code != 3 || exitErr.Stderr != "error: boom\n" {
		t.Errorf("classify(3) = %v", err)
	}
	if _, ok := dubiousOwnershipPath("fatal: detected dubious ownership in repository at ''\n"); ok {
		t.Errorf("empty path accepted")
	}
	if p, ok := dubiousOwnershipPath("warning: x\r\nfatal: detected dubious ownership in repository at 'C:/it's here'\r\n"); !ok || p != "C:/it's here" {
		t.Errorf("path with a quote and CRLF = %q %v", p, ok)
	}
}

func TestSafeDirectoryFixLineQuoting(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"/Users/a/repo":             "git config --global --add safe.directory /Users/a/repo",
		"C:/Users/a/re-po_1.2+@%,=": "git config --global --add safe.directory C:/Users/a/re-po_1.2+@%,=",
		"/Users/a/my repo":          "git config --global --add safe.directory '/Users/a/my repo'",
		"/Users/a/it's":             `git config --global --add safe.directory '/Users/a/it'\''s'`,
		"/r/$HOME;rm":               "git config --global --add safe.directory '/r/$HOME;rm'",
		"/r/naïve":                  "git config --global --add safe.directory '/r/naïve'",
	}
	for path, want := range cases {
		if got := SafeDirectoryFixLine(path); got != want {
			t.Errorf("SafeDirectoryFixLine(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestBudgetLanesAndCancellation(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		b := NewBudget(1)
		ctx := t.Context()
		if err := b.Acquire(ctx, contract.P2); err != nil {
			t.Fatal(err)
		}
		var order []contract.Lane
		var mu sync.Mutex
		var wg sync.WaitGroup
		for _, lane := range []contract.Lane{contract.P3, contract.P2, contract.P0, contract.P1} {
			wg.Go(func() {
				if err := b.Acquire(ctx, lane); err != nil {
					t.Error(err)
					return
				}
				mu.Lock()
				order = append(order, lane)
				mu.Unlock()
				time.Sleep(time.Millisecond)
				b.Release()
			})
			synctest.Wait() // queue them in this order
		}
		// A cancelled waiter leaves the queue holding nothing.
		cctx, cancel := context.WithTimeout(ctx, time.Second)
		defer cancel()
		if err := b.Acquire(cctx, contract.P0); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("Acquire after deadline = %v", err)
		}
		b.Release()
		wg.Wait()
		want := []contract.Lane{contract.P0, contract.P1, contract.P2, contract.P3}
		if !slices.Equal(order, want) {
			t.Errorf("served %v, want %v", order, want)
		}
		if b.Held() != 0 {
			t.Errorf("Held = %d after all released", b.Held())
		}
		done, cancelDone := context.WithCancel(ctx)
		cancelDone()
		if err := b.Acquire(done, contract.P0); !errors.Is(err, context.Canceled) || b.Held() != 0 {
			t.Errorf("Acquire on a done ctx = %v, held %d", err, b.Held())
		}
	})
}

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func TestFsmonitorPolicy(t *testing.T) {
	t.Parallel()
	clk := &fakeClock{now: time.Date(2026, 11, 25, 0, 0, 0, 0, time.UTC)}
	var probes atomic.Int32
	var watching, ok atomic.Bool
	ok.Store(true)
	p := NewFsmonitorPolicy(func(context.Context, string) (bool, bool) {
		probes.Add(1)
		return watching.Load(), ok.Load()
	}, clk, 10*time.Second)
	ctx := t.Context()

	if !p.MustDisable(ctx, "/r") || !p.MustDisable(ctx, "/r/") || probes.Load() != 1 {
		t.Fatalf("no daemon: want disable and one cached probe, got %d probes", probes.Load())
	}
	clk.advance(11 * time.Second)
	watching.Store(true)
	if p.MustDisable(ctx, "/r") || probes.Load() != 2 {
		t.Errorf("daemon watching after TTL: want flag omitted, %d probes", probes.Load())
	}
	// "watching" is never cached.
	if p.MustDisable(ctx, "/r") || probes.Load() != 3 {
		t.Errorf("watching answer was cached: %d probes", probes.Load())
	}
	// Doubt keeps the flag and is not cached.
	ok.Store(false)
	first, second := p.MustDisable(ctx, "/r"), p.MustDisable(ctx, "/r")
	if !first || !second || probes.Load() != 5 {
		t.Errorf("failed probe: want disable, uncached; %d probes", probes.Load())
	}
	ok.Store(true)
	watching.Store(false)
	p.MustDisable(ctx, "/r")
	p.Invalidate()
	p.MustDisable(ctx, "/r")
	if probes.Load() != 7 {
		t.Errorf("Invalidate did not forget: %d probes", probes.Load())
	}
	if got := daemonWatching(0, []byte("fsmonitor-daemon is watching '/r'\n")); !got {
		t.Errorf("recorded watching output not recognised")
	}
	if daemonWatching(1, []byte("fsmonitor-daemon is not watching '/r'\n")) || daemonWatching(0, []byte("fsmonitor-daemon is not watching '/r'\n")) ||
		daemonWatching(0, nil) || daemonWatching(128, []byte("fatal: cannot change to '/x'")) {
		t.Errorf("non-watching output recognised as watching")
	}
}

func TestFsmonitorPolicySharesOneProbe(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var probes atomic.Int32
		p := NewFsmonitorPolicy(func(context.Context, string) (bool, bool) {
			probes.Add(1)
			time.Sleep(time.Second)
			return true, true
		}, &fakeClock{}, 10*time.Second)
		var wg sync.WaitGroup
		for range 5 {
			wg.Go(func() {
				if p.MustDisable(t.Context(), "/r") {
					t.Error("daemon watching: flag must be omitted")
				}
			})
		}
		wg.Wait()
		if probes.Load() != 1 {
			t.Errorf("%d probes for 5 concurrent questions, want 1", probes.Load())
		}
	})
}

func TestSplitOn(t *testing.T) {
	t.Parallel()
	split := splitOn(0)
	adv, tok, err := split([]byte("ab\x00cd"), false)
	if err != nil || adv != 3 || string(tok) != "ab" {
		t.Errorf("split = %d %q %v", adv, tok, err)
	}
	if adv, tok, _ := split([]byte("cd"), false); adv != 0 || tok != nil {
		t.Errorf("partial record split early: %d %q", adv, tok)
	}
	if adv, tok, _ := split([]byte("cd"), true); adv != 2 || string(tok) != "cd" {
		t.Errorf("final record lost: %d %q", adv, tok)
	}
	if adv, tok, _ := split(nil, true); adv != 0 || tok != nil {
		t.Errorf("empty EOF yielded %d %q", adv, tok)
	}
}

func TestNewPoolRejectsOldGit(t *testing.T) {
	t.Parallel()
	_, err := NewPool(Config{Git: contract.Executable{Path: "/usr/bin/git", Version: contract.Version{Major: 2, Minor: 35, Patch: 9}}})
	if !errors.Is(err, contract.ErrGitTooOld) {
		t.Errorf("NewPool(2.35.9) = %v, want ErrGitTooOld", err)
	}
	if _, err := NewPool(Config{}); err == nil {
		t.Errorf("NewPool without a path succeeded")
	}
}

func TestConfigArguments(t *testing.T) {
	t.Parallel()
	got, err := configArguments(map[string]string{"core.bigFileThreshold": "2097152"})
	if err != nil || !slices.Equal(got, []string{"-c", "core.bigFileThreshold=2097152"}) {
		t.Errorf("configArguments = %q, %v", got, err)
	}
	if got, err := configArguments(map[string]string{"core.attributesFile": "/dev/stdin"}); err != nil || !slices.Equal(got, []string{"-c", "core.attributesFile=/dev/stdin"}) {
		t.Errorf("attributes file: %q, %v", got, err)
	}
	if got, err := configArguments(nil); err != nil || got != nil {
		t.Errorf("no config must add nothing: %q, %v", got, err)
	}
	for _, bad := range []map[string]string{
		{"core.bigFileThreshold": "big"},
		{"core.bigFileThreshold": "1;touch x"},
		{"core.fsmonitor": "true"},
		{"core.pager": "sh"},
		{"core.attributesFile": "relative/a"},
		{"core.attributesFile": "/tmp/a\nb"},
		{"core.hooksPath": "/tmp/a"},
	} {
		if _, err := configArguments(bad); !errors.Is(err, contract.ErrNotAllowed) {
			t.Errorf("%v must be refused, got %v", bad, err)
		}
	}
}
