package discovery

import (
	"context"
	"errors"
	"runtime"
	"testing"
	"time"

	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/git/contract"
	"plumb.app/backend/internal/testsupport/perfwarn"
)

func TestLastAbsolutePathLine(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"":                                       "",
		"noise\n/usr/local/bin/git\n":            "/usr/local/bin/git",
		"/first/decoy\nnoise\n/opt/x/git\nbye\n": "/opt/x/git",
		"git: aliased to hub\n":                  "",
		"  /with/space/git  \r\n":                "/with/space/git",
	}
	for in, want := range cases {
		if got := lastAbsolutePath(in); got != want {
			t.Errorf("lastAbsolutePath(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDiscoverUsesTheSettingFirst(t *testing.T) {
	t.Parallel()
	w := newWorld()
	w.files["/custom/git"] = "git version 2.44.0"
	w.files["/opt/homebrew/bin/git"] = "git version 2.40.1"
	exe, err := w.discoverer().Discover(t.Context(), Settings{GitPath: "/custom/git"})
	if err != nil || exe.Path != "/custom/git" || exe.Version != (contract.Version{Major: 2, Minor: 44}) {
		t.Fatalf("Discover = %+v, %v", exe, err)
	}
	if w.called("/bin/fakesh") {
		t.Error("the shell ran although the setting was usable")
	}
}

func TestDiscoverSkipsTooOldGit(t *testing.T) {
	t.Parallel()
	w := newWorld()
	w.shellOut = "/old/git\n"
	w.files["/old/git"] = "git version 2.35.9"
	// A usable git the platform finds after the shell: on PATH (linux, windows) or in the Homebrew folder (macOS).
	w.lookPath["git"], w.lookPath["git.exe"] = "/path/git", "/path/git"
	w.files["/path/git"] = "git version 2.36.0"
	w.files["/opt/homebrew/bin/git"] = "git version 2.36.0"
	exe, err := w.discoverer().Discover(t.Context(), Settings{})
	if err != nil || exe.Path == "/old/git" || exe.Version.Minor != 36 {
		t.Fatalf("Discover = %+v, %v; want the 2.36.0 git, not the 2.35 one", exe, err)
	}
}

func TestDiscoverTooOldIsTheOnlyAnswer(t *testing.T) {
	t.Parallel()
	w := newWorld()
	w.files["/custom/git"] = "git version 2.35.1"
	_, err := w.discoverer().Discover(t.Context(), Settings{GitPath: "/custom/git"})
	if !errors.Is(err, contract.ErrGitTooOld) {
		t.Fatalf("err = %v, want ErrGitTooOld", err)
	}
}

func TestDiscoverNothingFound(t *testing.T) {
	t.Parallel()
	_, err := newWorld().discoverer().Discover(t.Context(), Settings{GitPath: "/missing/git"})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestDiscoverIgnoresARelativeSetting(t *testing.T) {
	t.Parallel()
	w := newWorld()
	w.files["git"] = "git version 2.45.0"
	if _, err := w.discoverer().Discover(t.Context(), Settings{GitPath: "git"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

// realShell is a Discoverer whose $SHELL is a real script and whose git `--version` is answered for the paths in
// versions; everything else is the scripted world.
func realShell(t *testing.T, w *world, shell string) *Discoverer {
	t.Helper()
	d := w.discoverer()
	// A freshly written script can take over 3 s to start under a loaded parallel run, so the tests that need its
	// answer wait longer; the timeout test sets the real 3 s back.
	d.ShellTimeout = 30 * time.Second
	scripted := d.Commands
	d.Getenv = func(k string) string {
		if k == "SHELL" {
			return shell
		}
		return ""
	}
	d.Commands = cmdFunc(func(ctx context.Context, name string, args ...string) (Result, error) {
		if name == shell {
			return ProcessCommands{}.Run(ctx, name, args...)
		}
		return scripted.Run(ctx, name, args...)
	})
	return d
}

func TestDiscoverShellPrintsRcNoiseThenAPath(t *testing.T) {
	t.Parallel()
	w := newWorld()
	w.files["/shell/found/git"] = "git version 2.46.1 (Apple Git-999)"
	shell := script(t, "fakeshell", `echo "Welcome back"; echo "/rc/decoy/git"; echo "loading plugins..."; echo "/shell/found/git"; echo "bye"`)
	exe, err := realShell(t, w, shell).Discover(t.Context(), Settings{})
	if err != nil || exe.Path != "/shell/found/git" || exe.Version.Minor != 46 {
		t.Fatalf("Discover = %+v, %v", exe, err)
	}
}

func TestDiscoverShellTimesOutAtAboutThreeSeconds(t *testing.T) {
	t.Parallel()
	w := newWorld()
	shell := script(t, "sleepyshell", `echo "starting"; sleep 5; echo "/never/git"`)
	d := realShell(t, w, shell)
	d.ShellTimeout = DefaultShellTimeout
	var shellElapsed time.Duration
	inner := d.Commands
	d.Commands = cmdFunc(func(ctx context.Context, name string, args ...string) (Result, error) {
		start := time.Now()
		res, err := inner.Run(ctx, name, args...)
		if name == shell {
			shellElapsed = time.Since(start)
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("shell err = %v, want deadline exceeded", err)
			}
		}
		return res, err
	})
	w.files["/fallback/git"] = "git version 2.45.0"
	w.files["/opt/homebrew/bin/git"] = "git version 2.45.0"
	w.lookPath["git"], w.lookPath["git.exe"] = "/fallback/git", "/fallback/git"
	start := time.Now()
	exe, err := d.Discover(t.Context(), Settings{})
	total := time.Since(start)
	if shellElapsed < 2900*time.Millisecond {
		t.Errorf("shell was cut after %v, before the 3 s timeout", shellElapsed)
	}
	perfwarn.Check(t, "discovery.shell-cut-off", shellElapsed, 4500*time.Millisecond)
	perfwarn.Check(t, "discovery.discover-total", total, 5*time.Second)
	if err != nil || exe.Path == "/never/git" {
		t.Fatalf("Discover = %+v, %v: want the fallthrough git, never the output of a shell that timed out", exe, err)
	}
}

func TestShellWithNoOutputFallsThrough(t *testing.T) {
	t.Parallel()
	w := newWorld()
	shell := script(t, "emptyshell", `exit 1`)
	w.files["/fallback/git"] = "git version 2.45.0"
	w.lookPath["git"], w.lookPath["git.exe"] = "/fallback/git", "/fallback/git"
	w.files["/opt/homebrew/bin/git"] = "git version 2.45.0"
	if exe, err := realShell(t, w, shell).Discover(t.Context(), Settings{}); err != nil || exe.Version.Minor != 45 {
		t.Fatalf("Discover = %+v, %v", exe, err)
	}
}

func TestRevalidate(t *testing.T) {
	t.Parallel()
	w := newWorld()
	d := w.discoverer()
	w.files["/g/git"] = "git version 2.45.0"
	cached := Record{
		Git:        contract.Executable{Path: "/g/git", Version: contract.Version{Major: 2, Minor: 45}},
		GitModTime: time.Unix(1_700_000_000, 0), GitSize: 100,
	}

	status, _, err := d.Revalidate(t.Context(), &cached)
	if status != Unchanged || err != nil {
		t.Fatalf("same binary: %v, %v", status, err)
	}
	if !w.called("/g/git --version") || w.called("/bin/fakesh") || w.called("xcode-select") {
		t.Errorf("revalidation ran more than stat and --version: %v", w.calls)
	}

	w.files["/g/git"] = "git version 2.47.1"
	status, next, err := d.Revalidate(t.Context(), &cached)
	if status != Changed || err != nil || next.Git.Version.Minor != 47 || next.Git.Path != "/g/git" {
		t.Fatalf("upgraded binary: %v, %+v, %v", status, next, err)
	}

	moved := cached
	moved.GitSize = 999
	w.files["/g/git"] = "git version 2.45.0"
	if status, _, _ = d.Revalidate(t.Context(), &moved); status != Changed {
		t.Errorf("different size: %v, want Changed", status)
	}

	delete(w.files, "/g/git")
	if status, _, err = d.Revalidate(t.Context(), &cached); status != Invalid || err != nil {
		t.Errorf("missing binary: %v, %v", status, err)
	}

	w.files["/g/git"] = "git version 2.30.2"
	if status, _, err = d.Revalidate(t.Context(), &cached); status != Invalid || !errors.Is(err, contract.ErrGitTooOld) {
		t.Errorf("downgraded binary: %v, %v", status, err)
	}
}

type memCache struct {
	rec    Record
	stored bool
}

func (c *memCache) Load(context.Context) (Record, bool, error) { return c.rec, c.stored, nil }
func (c *memCache) Store(_ context.Context, r *Record) error {
	c.rec, c.stored = *r, true
	return nil
}

func TestDiscoverAndStoreStoresEditorsGitAndAProbeVerdict(t *testing.T) {
	t.Parallel()
	w := newWorld()
	w.files["/custom/git"] = "git version 2.45.0" // not a real binary: the probe cannot run and must fall back
	w.files["/ed/bin/code"] = ""
	w.shellOut = "/ed/bin/code\n"
	cache := &memCache{}
	d := w.discoverer()
	d.Clock = clock.Fixed(time.Unix(1_800_000_000, 0).UTC())
	rec, err := d.DiscoverAndStore(t.Context(), Settings{GitPath: "/custom/git"}, cache)
	if err != nil {
		t.Fatal(err)
	}
	if !cache.stored || cache.rec.Git.Path != "/custom/git" || cache.rec.GitSize != 100 {
		t.Fatalf("stored = %+v", cache.rec)
	}
	if rec.Editors["code"] != "/ed/bin/code" {
		t.Errorf("editors = %v", rec.Editors)
	}
	if rec.Probe.Guard != GuardPresenceOnly || rec.Probe.Err == "" {
		t.Errorf("probe of an unrunnable git = %+v, want presence_only with an error", rec.Probe)
	}
	if !rec.DiscoveredAt.Equal(time.Unix(1_800_000_000, 0)) {
		t.Errorf("DiscoveredAt = %v", rec.DiscoveredAt)
	}
}

func TestEditorsFromShellFallbackAndMissing(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("editor fallbacks depend on %LOCALAPPDATA%")
	}
	w := newWorld()
	w.shellOut = "" // the shell finds nothing
	for _, paths := range editorFallbacks(func(string) string { return "" }) {
		for _, p := range paths {
			w.files[p] = ""
			break
		}
	}
	w.xcode = 0
	d := w.discoverer()
	got := d.DiscoverEditors(t.Context())
	if len(got) != len(editorNames) {
		t.Errorf("editors = %v, want one per %v", got, editorNames)
	}

	w2 := newWorld()
	if got := w2.discoverer().DiscoverEditors(t.Context()); len(got) != 0 {
		t.Errorf("editors on an empty machine = %v", got)
	}
}
