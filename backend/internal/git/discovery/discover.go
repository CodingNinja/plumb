package discovery

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/git/contract"
)

// Timeouts of §10.2. The shell gets a hard 3 s because rc files can be slow; `git --version` gets more room.
const (
	DefaultShellTimeout   = 3 * time.Second
	DefaultVersionTimeout = 10 * time.Second
)

// ErrNotFound means no git binary was found by any step. The message lists what was tried.
var ErrNotFound = errors.New("git: no git executable found")

// Settings are the user-controlled inputs of discovery.
type Settings struct {
	// GitPath is the user's own choice of git binary (absolute); empty means search.
	GitPath string
}

// Discoverer runs discovery. The zero value is not usable: build one with New.
type Discoverer struct {
	// Commands runs `$SHELL`, `xcode-select` and `git --version`.
	Commands Commands
	// Clock stamps Records (S14).
	Clock clock.Clock
	// Getenv reads the environment (SHELL, ProgramFiles, LOCALAPPDATA).
	Getenv func(string) string
	// LookPath is exec.LookPath.
	LookPath func(string) (string, error)
	// Stat is os.Stat.
	Stat func(string) (fs.FileInfo, error)
	// ShellTimeout bounds each `$SHELL -lc` call; VersionTimeout bounds `git --version` and `xcode-select -p`.
	ShellTimeout, VersionTimeout time.Duration
}

// New returns a Discoverer that uses the real system.
func New() *Discoverer {
	return &Discoverer{
		Commands: ProcessCommands{}, Clock: clock.System{}, Getenv: os.Getenv, LookPath: exec.LookPath, Stat: os.Stat,
		ShellTimeout: DefaultShellTimeout, VersionTimeout: DefaultVersionTimeout,
	}
}

// Discover finds a usable git (>= 2.36) with the real system: the user setting, then the per-OS order of §10.2.
func Discover(ctx context.Context, s Settings) (contract.Executable, error) {
	return New().Discover(ctx, s)
}

// step is one place to look for git, in order.
type step struct {
	name  string
	paths func(ctx context.Context) []string
}

// Discover walks the steps and returns the first candidate that exists, passes the platform gate and reports a
// version of at least contract.MinimumSupported. A candidate that is too old is skipped; if that was the only kind of
// failure the error wraps contract.ErrGitTooOld, otherwise ErrNotFound.
func (d *Discoverer) Discover(ctx context.Context, s Settings) (contract.Executable, error) {
	var tried []string
	var tooOld []string
	seen := map[string]bool{}
	try := func(path string) (contract.Executable, bool) {
		if path == "" || !filepath.IsAbs(path) || seen[path] {
			return contract.Executable{}, false
		}
		seen[path] = true
		tried = append(tried, path)
		if !d.isFile(path) || !d.gate(ctx, path) {
			return contract.Executable{}, false
		}
		v, err := d.version(ctx, path)
		if err != nil {
			return contract.Executable{}, false
		}
		exe := contract.Executable{Path: path, Version: v}
		if !exe.Supported() {
			tooOld = append(tooOld, fmt.Sprintf("%s (%s)", path, v))
			return contract.Executable{}, false
		}
		return exe, true
	}
	if exe, ok := try(s.GitPath); ok {
		return exe, nil
	}
	for _, st := range d.steps() {
		for _, path := range st.paths(ctx) {
			if exe, ok := try(path); ok {
				return exe, nil
			}
		}
		if err := ctx.Err(); err != nil {
			return contract.Executable{}, err
		}
	}
	if len(tooOld) > 0 {
		return contract.Executable{}, fmt.Errorf("%w: found %s", contract.ErrGitTooOld, strings.Join(tooOld, ", "))
	}
	return contract.Executable{}, fmt.Errorf("%w: tried %s", ErrNotFound, strings.Join(tried, ", "))
}

func (d *Discoverer) isFile(path string) bool {
	info, err := d.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// version runs `<path> --version` and parses it.
func (d *Discoverer) version(ctx context.Context, path string) (contract.Version, error) {
	ctx, cancel := context.WithTimeout(ctx, d.VersionTimeout)
	defer cancel()
	res, err := d.Commands.Run(ctx, path, "--version")
	if err != nil {
		return contract.Version{}, err
	}
	if res.ExitCode != 0 {
		return contract.Version{}, fmt.Errorf("%s --version exited %d", path, res.ExitCode)
	}
	return contract.ParseVersion(res.Stdout)
}

// shellFind runs `$SHELL -lc 'command -v <name>'` with ShellTimeout and returns the last absolute-path line of
// stdout: rc files can print noise before it. A timeout or failure gives "".
func (d *Discoverer) shellFind(ctx context.Context, name string) string {
	if !useLoginShell {
		return ""
	}
	shell := d.Getenv("SHELL")
	if shell == "" {
		shell = defaultShell
	}
	ctx, cancel := context.WithTimeout(ctx, d.ShellTimeout)
	defer cancel()
	res, err := d.Commands.Run(ctx, shell, "-lc", "command -v "+name)
	if err != nil || res.ExitCode != 0 {
		return ""
	}
	return lastAbsolutePath(res.Stdout)
}

// lastAbsolutePath returns the last line of out that is an absolute path.
func lastAbsolutePath(out string) string {
	lines := strings.Split(out, "\n")
	for _, line := range slices.Backward(lines) {
		line = strings.TrimSpace(line)
		if filepath.IsAbs(line) {
			return line
		}
	}
	return ""
}

// shellStep is the `$SHELL -lc 'command -v git'` step.
func (d *Discoverer) shellStep() step {
	return step{name: "shell", paths: func(ctx context.Context) []string { return []string{d.shellFind(ctx, "git")} }}
}

// fixedStep is a list of well-known paths.
func fixedStep(paths ...string) step {
	return step{name: "known path", paths: func(context.Context) []string { return paths }}
}

// Revalidation says what Revalidate found.
type Revalidation int

// The Revalidate outcomes.
const (
	// Unchanged: same file stat and same version; the cached Record stands.
	Unchanged Revalidation = iota
	// Changed: the binary still runs and is supported, but its stat or version differs; Record is the new one and the
	// caller should re-run the probe (DiscoverAndStore does the full pass).
	Changed
	// Invalid: the binary is gone or does not run; run Discover again.
	Invalid
)

// Revalidate is the launch-time check: one stat and one `git --version`, nothing else. A binary that now reports
// a version below 2.36 returns an error wrapping contract.ErrGitTooOld.
func (d *Discoverer) Revalidate(ctx context.Context, cached *Record) (Revalidation, Record, error) {
	info, err := d.Stat(cached.Git.Path)
	if err != nil || !info.Mode().IsRegular() {
		return Invalid, *cached, nil
	}
	v, err := d.version(ctx, cached.Git.Path)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return Invalid, *cached, ctxErr
		}
		return Invalid, *cached, nil
	}
	exe := contract.Executable{Path: cached.Git.Path, Version: v}
	if !exe.Supported() {
		return Invalid, *cached, fmt.Errorf("%w: %s is %s", contract.ErrGitTooOld, exe.Path, v)
	}
	if v == cached.Git.Version && info.Size() == cached.GitSize && info.ModTime().Equal(cached.GitModTime) {
		return Unchanged, *cached, nil
	}
	next := *cached
	next.Git, next.GitSize, next.GitModTime = exe, info.Size(), info.ModTime()
	return Changed, next, nil
}

// DiscoverAndStore runs the whole one-time pass: git, the editor CLIs (concurrently with git) and the V31 probe, then
// stores the Record through cache.
func (d *Discoverer) DiscoverAndStore(ctx context.Context, s Settings, cache Cache) (Record, error) {
	var editors map[string]string
	var wg sync.WaitGroup
	wg.Go(func() { editors = d.DiscoverEditors(ctx) })
	exe, err := d.Discover(ctx, s)
	wg.Wait()
	if err != nil {
		return Record{}, err
	}
	rec := Record{Git: exe, Editors: editors}
	if info, err := d.Stat(exe.Path); err == nil {
		rec.GitModTime, rec.GitSize = info.ModTime(), info.Size()
	}
	rec.Probe = RunLazyFetchProbe(ctx, exe)
	rec.DiscoveredAt = d.Clock.Now()
	if err := cache.Store(ctx, &rec); err != nil {
		return Record{}, fmt.Errorf("store discovery record: %w", err)
	}
	return rec, nil
}
