package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"iter"
	"os"
	"os/exec"
	"sync"
	"sync/atomic"

	"plumb.app/backend/internal/git/contract"
)

// OpenSession implements contract.Runner. Sessions use the repository's session slots, not its process slots
// (§8.5: 2 long-lived cat-file sessions per repository, counted separately).
func (r *Runner) OpenSession(ctx context.Context, inv contract.Invocation) (contract.Session, error) { //nolint:gocritic // hugeParam: contract.Runner takes Invocation by value.
	prep, err := r.prepare(ctx, &inv, true)
	if err != nil {
		return nil, err
	}
	if err := r.sessions.Acquire(ctx, inv.Lane); err != nil {
		return nil, err
	}
	runCtx, cancel := withTimeout(ctx, inv.Timeout)
	cmd := r.pool.command(runCtx, prep.args, prep.env)
	s := &session{ctx: ctx, runCtx: runCtx, cancel: cancel, cmd: cmd, stderr: &capWriter{max: StderrCap}}
	s.release = sync.OnceFunc(r.sessions.Release)
	cmd.Stderr = s.stderr
	if s.stdin, err = cmd.StdinPipe(); err == nil {
		s.stdout, err = cmd.StdoutPipe()
	}
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		cancel()
		s.release()
		return nil, fmt.Errorf("git runner: start session: %w", err)
	}
	// When ctx is done (or Close cancels), git is stopped through exec.CommandContext; reap it and free the slot.
	context.AfterFunc(runCtx, func() {
		_ = s.wait() // Records reports how git ended; here it only has to be reaped
		s.release()
	})
	return s, nil
}

type session struct {
	ctx, runCtx context.Context // a session outlives the OpenSession call and ends with its ctx
	cancel      context.CancelFunc
	cmd         *exec.Cmd
	stdin       io.WriteCloser
	stdout      io.ReadCloser
	stderr      *capWriter
	release     func()

	waitOnce sync.Once
	waitErr  error
	closed   atomic.Bool // Close was called by the owner
	closing  sync.Once
}

// wait reaps git once; every caller gets the same result.
func (s *session) wait() error {
	s.waitOnce.Do(func() { s.waitErr = s.cmd.Wait() })
	return s.waitErr
}

func (s *session) Send(p []byte) error {
	if s.closed.Load() {
		return fmt.Errorf("git session: send after close: %w", os.ErrClosed)
	}
	if _, err := s.stdin.Write(p); err != nil {
		if ctxErr := s.ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if errors.Is(context.Cause(s.runCtx), contract.ErrTimedOut) {
			return contract.ErrTimedOut
		}
		return fmt.Errorf("git session: send: %w", err)
	}
	return nil
}

func (s *session) Records() iter.Seq2[[]byte, error] {
	return func(yield func([]byte, error) bool) {
		buf := make([]byte, chunkSize)
		for {
			n, err := s.stdout.Read(buf)
			if n > 0 && !yield(bytes.Clone(buf[:n]), nil) {
				return
			}
			if err == nil {
				continue
			}
			if s.closed.Load() {
				return // the owner closed the session: a normal end
			}
			waitErr := s.wait()
			if !errors.Is(err, io.EOF) && !errors.Is(err, os.ErrClosed) && waitErr == nil {
				waitErr = err
			}
			if ferr := failure(s.ctx, s.runCtx, waitErr, s.stderr.buf, false); ferr != nil {
				yield(nil, ferr)
			}
			return
		}
	}
}

func (s *session) Close() error {
	s.closing.Do(func() {
		s.closed.Store(true)
		_ = s.stdin.Close() // git may already have exited; nothing to report
		s.cancel()          // SIGTERM now, SIGKILL after KillAfter (exec.Cmd.WaitDelay)
		_ = s.wait()        // the owner is done: how git ended no longer matters
		s.release()
	})
	return nil
}
