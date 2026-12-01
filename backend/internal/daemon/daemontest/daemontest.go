// Package daemontest runs the daemon runtime on a sandbox copy of a fixture, for tests: Open copies the fixture into
// t.TempDir(), opens a Daemon on a fresh data directory with a fixed clock, registers the copy and waits until its
// first job is done. It is test support; production code never imports it.
package daemontest

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/daemon"
	"plumb.app/backend/internal/indexer/content"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport"
	"plumb.app/backend/internal/testsupport/m2env"
)

// WaitDeadline bounds waits for something that must happen promptly (Close returning, a job reaching extraction);
// waits return as soon as it happened (lessons rule 9). It is a hang deadline, not a timing budget: a cold index with
// real derive under -race takes about 85 s on a loaded machine.
var WaitDeadline = scaled(5 * time.Minute)

// IndexDeadline bounds a wait for a repository's index jobs. A cold index of entropy-small/telltale takes about 25 s
// under -race at load 30, so this is a hang guard, not a budget: how long indexing takes is recorded with perfwarn
// (decisions/mp-03-wait-deadlines.md).
var IndexDeadline = scaled(5 * time.Minute)

// scaled multiplies a hang deadline by PLUMB_TEST_DEADLINE_FACTOR (a positive number, default 1). A machine shared
// with a dozen other builds can run a cold index ten times slower than a quiet one; the factor lets such a run wait
// longer without turning the deadline that catches real hangs off for everyone else.
func scaled(d time.Duration) time.Duration {
	if f, err := strconv.ParseFloat(os.Getenv("PLUMB_TEST_DEADLINE_FACTOR"), 64); err == nil && f > 0 {
		return time.Duration(float64(d) * f)
	}
	return d
}

// Options configure OpenWith.
type Options struct {
	// Selector chooses the adapters; nil means the built-in ones.
	Selector content.Selector
}

// Env is a daemon serving one sandbox repository.
type Env struct {
	Daemon *daemon.Daemon
	Repo   *daemon.RepoRuntime
	// Root is the sandbox copy's path (symlink-resolved).
	Root string
	// Config is the configuration the daemon was opened with; Reopen uses it again.
	Config daemon.Config
	// Elapsed is how long Open took from registering the copy until its first job was done.
	Elapsed time.Duration
}

// Open runs the daemon on a sandbox copy of fixture ("entropy-small/telltale", or "small/telltale") and waits until
// the copy is idle. A missing fixture skips the test (fails it with PLUMB_REQUIRE_FIXTURES=1).
func Open(t *testing.T, fixture string) *Env {
	t.Helper()
	return OpenWith(t, fixture, Options{})
}

// OpenWith is Open with options.
func OpenWith(t *testing.T, fixture string, o Options) *Env {
	t.Helper()
	root := SandboxCopy(t, fixture)
	cfg := Config(t, testsupport.DataDir(t))
	cfg.Selector = o.Selector
	d := OpenDaemon(t, cfg)
	start := time.Now()
	rt, err := d.Register(t.Context(), root)
	if err != nil {
		t.Fatalf("daemontest: register %s: %v", root, err)
	}
	WaitIdle(t, rt)
	return &Env{Daemon: d, Repo: rt, Root: root, Config: cfg, Elapsed: time.Since(start)}
}

// SandboxCopy copies fixture into t.TempDir() and returns the copy's symlink-resolved path.
func SandboxCopy(t *testing.T, fixture string) string {
	t.Helper()
	profile, name, ok := strings.Cut(fixture, "/")
	if !ok || name == "" {
		t.Fatalf("daemontest: fixture %q is not <profile>/<name>", fixture)
	}
	profile = strings.TrimPrefix(profile, "entropy-")
	sb := testsupport.Sandbox(t, profile, name)
	root, err := filepath.EvalSymlinks(filepath.Join(sb, name))
	if err != nil {
		t.Fatalf("daemontest: %v", err)
	}
	return root
}

// Config returns a daemon configuration over dataDir with a fixed clock, the git on PATH and an isolated git
// environment. The test is skipped when git is missing or too old.
func Config(t *testing.T, dataDir string) daemon.Config {
	t.Helper()
	g := m2env.NewGit(t)
	env := testsupport.ScratchEnv(t)
	return daemon.Config{
		DataDir:    dataDir,
		Clock:      storetest.NewClock(storetest.Epoch),
		Git:        g.Exe,
		GitEnviron: func() []string { return env },
	}
}

// OpenDaemon opens a daemon with cfg and closes it with the test.
func OpenDaemon(t *testing.T, cfg daemon.Config) *daemon.Daemon { //nolint:gocritic // hugeParam: a value keeps the caller's Config unaliased.
	t.Helper()
	d, err := daemon.Open(t.Context(), cfg)
	if err != nil {
		t.Fatalf("daemontest: open: %v", err)
	}
	t.Cleanup(func() {
		if err := d.Close(); err != nil {
			t.Errorf("daemontest: close: %v", err)
		}
	})
	return d
}

// Reopen closes e's daemon and opens a new one with the same configuration, waiting until the repository is idle.
func (e *Env) Reopen(t *testing.T) *Env {
	t.Helper()
	if err := e.Daemon.Close(); err != nil {
		t.Fatalf("daemontest: close: %v", err)
	}
	d := OpenDaemon(t, e.Config)
	rt := d.Runtime(e.Repo.ID())
	if rt == nil {
		t.Fatalf("daemontest: repository %s is not running after reopen", e.Repo.ID())
	}
	start := time.Now()
	WaitIdle(t, rt)
	return &Env{Daemon: d, Repo: rt, Root: e.Root, Config: e.Config, Elapsed: time.Since(start)}
}

// WaitIdle waits (IndexDeadline, returning early) until rt has no job left and fails the test unless it is idle.
func WaitIdle(t *testing.T, rt *daemon.RepoRuntime) kit.Status {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), IndexDeadline)
	defer cancel()
	st, err := rt.Wait(ctx)
	if err != nil {
		t.Fatalf("daemontest: repository %s not done within %s (state %s, phase %s): %v", rt.ID(), IndexDeadline, st.State,
			st.Phase, err)
	}
	if st.State != kit.StateIdle {
		t.Fatalf("daemontest: repository %s is %s, not idle: %s", rt.ID(), st.State, st.LastError)
	}
	return st
}
