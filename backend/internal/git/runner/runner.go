// Package runner starts git processes under the invocation contract of APP_DESIGN §10.2 and the budgets of §8.5.
// It is the only implementation of contract.Runner.
//
// Every process gets the contract environment and leading arguments, runs only if its subcommand is on the
// read-only allowlist (rule 5), and is stopped with SIGTERM, then SIGKILL after 2 s (exec.Cmd.Cancel and WaitDelay).
// A Pool owns the process-wide budget (8 git processes) and the fsmonitor policy; each repository gets its own
// Runner from Pool.ForRepo with 4 process slots and 2 session slots.
package runner

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"iter"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/git/contract"
)

// Limits and timings of §8.5 and §10.2.
const (
	// GlobalLimit is the most git processes Plumb runs at once, across all repositories (sessions not counted).
	GlobalLimit = 8
	// PerRepoLimit is the most one-shot git processes per repository.
	PerRepoLimit = 4
	// SessionLimit is the most long-lived sessions (cat-file --batch-command) per repository.
	SessionLimit = 2
	// KillAfter is how long git has to exit after SIGTERM before it gets SIGKILL.
	KillAfter = 2 * time.Second
	// StderrCap is how much of git's stderr is kept.
	StderrCap = 64 << 10
	// DefaultMaxOutput bounds one record (Records) and a whole stdout (Run) (decisions/m2-go-04-output-limits.md).
	DefaultMaxOutput = 64 << 20
	// FsmonitorTTL is how long a "no daemon" answer is trusted.
	FsmonitorTTL = 10 * time.Second
	// ProbeTimeout bounds one `git fsmonitor--daemon status` probe; on timeout the flag stays.
	ProbeTimeout = 3 * time.Second

	chunkSize = 64 << 10
)

// Config configures a Pool. Zero fields take the defaults above.
type Config struct {
	// Git is the discovered executable (required, at least contract.MinimumSupported).
	Git contract.Executable
	// Clock times the fsmonitor cache (S14). Nil means clock.System.
	Clock clock.Clock
	// Environ is the environment git inherits before the contract is applied. Nil means os.Environ. Tests pass an
	// isolated one here (never os.Setenv: tests run in parallel).
	Environ func() []string

	GlobalLimit, PerRepoLimit, SessionLimit int
	// MaxOutput bounds one record and a whole Run stdout, in bytes.
	MaxOutput int
}

// Pool is shared by all repositories of one plumbd process.
type Pool struct {
	git          contract.Executable
	environ      func() []string
	maxOutput    int
	perRepo      int
	sessionLimit int
	global       *Budget
	fsmonitor    *FsmonitorPolicy
}

// NewPool checks the executable and returns a pool. It fails with contract.ErrGitTooOld for git older than 2.36.
func NewPool(cfg Config) (*Pool, error) { //nolint:gocritic // hugeParam: built once per process; a value keeps the caller's Config unaliased.
	if cfg.Git.Path == "" {
		return nil, errors.New("git runner: no git executable")
	}
	if !cfg.Git.Supported() {
		return nil, fmt.Errorf("%w: found %s at %s", contract.ErrGitTooOld, cfg.Git.Version, cfg.Git.Path)
	}
	p := &Pool{
		git:          cfg.Git,
		environ:      cfg.Environ,
		maxOutput:    orDefault(cfg.MaxOutput, DefaultMaxOutput),
		perRepo:      orDefault(cfg.PerRepoLimit, PerRepoLimit),
		sessionLimit: orDefault(cfg.SessionLimit, SessionLimit),
		global:       NewBudget(orDefault(cfg.GlobalLimit, GlobalLimit)),
	}
	if p.environ == nil {
		p.environ = os.Environ
	}
	clk := cfg.Clock
	if clk == nil {
		clk = clock.System{}
	}
	p.fsmonitor = NewFsmonitorPolicy(p.probe, clk, FsmonitorTTL)
	return p, nil
}

func orDefault(v, def int) int {
	if v > 0 {
		return v
	}
	return def
}

// Fsmonitor is the pool's fsmonitor policy (for Invalidate after the user changes their daemon).
func (p *Pool) Fsmonitor() *FsmonitorPolicy { return p.fsmonitor }

// ForRepo returns a Runner for one repository (all its worktrees), with its own process and session budgets.
func (p *Pool) ForRepo() *Runner {
	return &Runner{pool: p, processes: NewBudget(p.perRepo), sessions: NewBudget(p.sessionLimit)}
}

// probe runs `git fsmonitor--daemon status` with core.fsmonitor=false. It takes a global slot on lane P0, so the §8.5
// cap of 8 holds for probes too. This cannot deadlock: prepare, which asks for the probe, runs before the caller takes
// any slot, so a caller waiting here holds nothing. It is bounded by ProbeTimeout and shared per worktree.
func (p *Pool) probe(ctx context.Context, worktree string) (watching, ok bool) {
	if err := p.global.Acquire(ctx, contract.P0); err != nil {
		return false, false
	}
	defer p.global.Release()
	ctx, cancel := context.WithTimeout(ctx, ProbeTimeout)
	defer cancel()
	cmd := p.command(ctx, arguments(worktree, true, []string{"fsmonitor--daemon", "status"}), environment(p.environ(), false, nil))
	stdout := &capWriter{max: 4 << 10}
	cmd.Stdout = stdout
	err := cmd.Run()
	if ctx.Err() != nil {
		return false, false
	}
	code := 0
	if err != nil {
		exitErr, isExit := errors.AsType[*exec.ExitError](err)
		if !isExit {
			return false, false
		}
		code = exitErr.ExitCode()
	}
	return daemonWatching(code, stdout.buf), true
}

// command builds one git process: SIGTERM on cancel, SIGKILL KillAfter later.
func (p *Pool) command(ctx context.Context, args, env []string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, p.git.Path, args...) //nolint:gosec // G204: the path is the discovered git and args pass the read-only allowlist.
	cmd.Env = env
	cmd.Cancel = terminate(cmd)
	cmd.WaitDelay = KillAfter
	return cmd
}

// Runner runs git for one repository. It implements contract.Runner.
type Runner struct {
	pool      *Pool
	processes *Budget
	sessions  *Budget
}

var _ contract.Runner = (*Runner)(nil)

// prepared is one invocation that passed the allowlist, with its arguments and environment.
type prepared struct {
	args []string
	env  []string
}

func (r *Runner) prepare(ctx context.Context, inv *contract.Invocation, streaming bool) (prepared, error) {
	if err := ctx.Err(); err != nil {
		return prepared{}, err
	}
	if !permitted(inv.Args) {
		return prepared{}, fmt.Errorf("%w: git %s", contract.ErrNotAllowed, strings.Join(inv.Args, " "))
	}
	if !filepath.IsAbs(inv.Worktree) {
		return prepared{}, fmt.Errorf("git runner: worktree %q is not an absolute path", inv.Worktree)
	}
	config, err := configArguments(inv.Config)
	if err != nil {
		return prepared{}, err
	}
	disable := r.pool.fsmonitor.MustDisable(ctx, inv.Worktree)
	args := append(arguments(inv.Worktree, disable, nil), config...)
	return prepared{
		args: append(args, inv.Args...),
		env:  environment(r.pool.environ(), streaming, inv.Env),
	}, nil
}

// acquireProcess takes a repository slot, then a global one (always in that order, so waiting cannot deadlock).
func (r *Runner) acquireProcess(ctx context.Context, lane contract.Lane) (release func(), err error) {
	if err := r.processes.Acquire(ctx, lane); err != nil {
		return nil, err
	}
	if err := r.pool.global.Acquire(ctx, lane); err != nil {
		r.processes.Release()
		return nil, err
	}
	return func() {
		r.pool.global.Release()
		r.processes.Release()
	}, nil
}

// withTimeout bounds a command by inv.Timeout; its cause is contract.ErrTimedOut.
func withTimeout(ctx context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	if timeout <= 0 {
		return context.WithCancel(ctx)
	}
	return context.WithTimeoutCause(ctx, timeout, contract.ErrTimedOut)
}

// failure maps how a process ended to the contract's error; nil for a clean zero exit.
func failure(ctx, runCtx context.Context, waitErr error, stderr []byte, overflow bool) error {
	if waitErr == nil && !overflow {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if overflow {
		return contract.ErrOutputTooLarge
	}
	if errors.Is(context.Cause(runCtx), contract.ErrTimedOut) {
		return contract.ErrTimedOut
	}
	if exitErr, ok := errors.AsType[*exec.ExitError](waitErr); ok {
		return classify(exitErr.ExitCode(), stderr)
	}
	return fmt.Errorf("git runner: %w", waitErr)
}

// Run implements contract.Runner.
func (r *Runner) Run(ctx context.Context, inv contract.Invocation) (contract.Output, error) { //nolint:gocritic // hugeParam: contract.Runner takes Invocation by value.
	prep, err := r.prepare(ctx, &inv, false)
	if err != nil {
		return contract.Output{}, err
	}
	release, err := r.acquireProcess(ctx, inv.Lane)
	if err != nil {
		return contract.Output{}, err
	}
	defer release()

	runCtx, cancel := withTimeout(ctx, inv.Timeout)
	defer cancel()
	cmd := r.pool.command(runCtx, prep.args, prep.env)
	if inv.Stdin != nil {
		cmd.Stdin = bytes.NewReader(inv.Stdin)
	}
	stdout := &limitWriter{max: r.pool.maxOutput, overflow: cancel}
	stderr := &capWriter{max: StderrCap}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	waitErr := cmd.Run()
	if err := failure(ctx, runCtx, waitErr, stderr.buf, stdout.over); err != nil {
		return contract.Output{}, err
	}
	return contract.Output{Stdout: stdout.buf.Bytes(), Stderr: stderr.buf}, nil
}

// Records implements contract.Runner.
func (r *Runner) Records(ctx context.Context, inv contract.Invocation, sep byte) iter.Seq2[[]byte, error] { //nolint:gocritic // hugeParam: contract.Runner takes Invocation by value.
	return func(yield func([]byte, error) bool) {
		prep, err := r.prepare(ctx, &inv, true)
		if err != nil {
			yield(nil, err)
			return
		}
		release, err := r.acquireProcess(ctx, inv.Lane)
		if err != nil {
			yield(nil, err)
			return
		}
		defer release()

		runCtx, cancel := withTimeout(ctx, inv.Timeout)
		defer cancel()
		cmd := r.pool.command(runCtx, prep.args, prep.env)
		if inv.Stdin != nil {
			cmd.Stdin = bytes.NewReader(inv.Stdin)
		}
		stderr := &capWriter{max: StderrCap}
		cmd.Stderr = stderr
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			yield(nil, fmt.Errorf("git runner: %w", err))
			return
		}
		if err := cmd.Start(); err != nil {
			yield(nil, fmt.Errorf("git runner: start: %w", err))
			return
		}
		scanner := bufio.NewScanner(stdout)
		scanner.Buffer(make([]byte, 0, chunkSize), r.pool.maxOutput)
		scanner.Split(splitOn(sep))
		for scanner.Scan() {
			if !yield(bytes.Clone(scanner.Bytes()), nil) {
				cancel()
				_ = cmd.Wait() // the consumer stopped: git is being stopped, its exit status means nothing
				return
			}
		}
		scanErr := scanner.Err()
		if scanErr != nil {
			cancel()
		}
		waitErr := cmd.Wait()
		if err := failure(ctx, runCtx, waitErr, stderr.buf, errors.Is(scanErr, bufio.ErrTooLong)); err != nil {
			yield(nil, err)
			return
		}
		if scanErr != nil {
			yield(nil, fmt.Errorf("git runner: reading stdout: %w", scanErr))
		}
	}
}

// splitOn splits on sep and drops it; a final record without sep is kept.
func splitOn(sep byte) bufio.SplitFunc {
	return func(data []byte, atEOF bool) (int, []byte, error) {
		if i := bytes.IndexByte(data, sep); i >= 0 {
			return i + 1, data[:i], nil
		}
		if atEOF && len(data) > 0 {
			return len(data), data, nil
		}
		return 0, nil, nil
	}
}

// capWriter keeps the first max bytes and accepts (drops) the rest, so git never blocks on stderr.
type capWriter struct {
	max int
	buf []byte
}

func (w *capWriter) Write(p []byte) (int, error) {
	if room := w.max - len(w.buf); room > 0 {
		w.buf = append(w.buf, p[:min(room, len(p))]...)
	}
	return len(p), nil
}

// limitWriter collects stdout up to max bytes; past that it stops git through overflow.
type limitWriter struct {
	max      int
	buf      bytes.Buffer
	over     bool
	overflow func()
}

func (w *limitWriter) Write(p []byte) (int, error) {
	if w.buf.Len()+len(p) > w.max {
		w.over = true
		w.overflow()
		return 0, contract.ErrOutputTooLarge
	}
	return w.buf.Write(p)
}
