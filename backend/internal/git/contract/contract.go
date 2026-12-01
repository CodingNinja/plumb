// Package contract is the seam between Plumb's git readers and the process that runs git (APP_DESIGN §10.2, §8.5).
//
// Readers (objects, history, refs, status) depend only on Runner; internal/git/runner is the one implementation that
// starts git processes. Every invocation is read-only: a Runner refuses any subcommand outside its read-only
// allowlist with ErrNotAllowed before a process starts (BUILD_PROMPT §3 rule 5, §15.3 #3).
package contract

import (
	"context"
	"iter"
	"time"
)

// Runner runs git subcommands for one repository. Implementations are safe for concurrent use and enforce the
// process budgets of §8.5 (at most 4 git processes per repository, 8 in total, 2 long-lived sessions per repository).
//
// A non-zero exit is always an error (decisions/m2-02-nonzero-exit-throws.md): *DubiousOwnershipError,
// ErrNotARepository or *ExitError. A command whose deadline passes fails with ErrTimedOut; when ctx is cancelled the
// error is ctx's own (context.Canceled or context.DeadlineExceeded). Stopping git always means SIGTERM, then SIGKILL
// after 2 s.
type Runner interface {
	// Run runs one git command to completion and returns its whole output. A returned Output always comes from a
	// zero exit.
	Run(ctx context.Context, inv Invocation) (Output, error)

	// Records streams git's stdout split on sep (the separator is dropped; a final record without a separator is
	// yielded too). Each record is a fresh slice the consumer may keep. git's pipe is read only as fast as the
	// consumer pulls, and stopping the iteration early stops git. A failure is yielded once, as the last element,
	// after the records git wrote before it.
	Records(ctx context.Context, inv Invocation, sep byte) iter.Seq2[[]byte, error]

	// OpenSession starts a long-lived git process with stdin open (cat-file --batch-command, check-ignore --stdin).
	// It holds one of the repository's session slots until Close; it also ends, and gives the slot back, when ctx is
	// done.
	OpenSession(ctx context.Context, inv Invocation) (Session, error)
}

// Session is one long-lived git process. Send and Records may be used from different goroutines; each is used by
// one goroutine at a time.
type Session interface {
	// Send writes p to git's stdin.
	Send(p []byte) error

	// Records yields git's stdout as raw chunks in order (no splitting: a reply can contain any byte), each a fresh
	// slice. When git exits, the iteration ends; a failure is yielded as the last element. Calling Records again
	// continues where the previous iteration stopped.
	Records() iter.Seq2[[]byte, error]

	// Close closes stdin, stops git (SIGTERM, then SIGKILL after 2 s) and gives the session slot back. It is safe to
	// call more than once.
	Close() error
}

// Invocation is one git command. Args start with the subcommand; the runner adds the invocation contract
// (`-C <Worktree> --no-pager -c …`) in front of them and its environment around them.
type Invocation struct {
	// Worktree is the absolute path of the worktree (or bare repository) git runs in, passed as `-C`.
	Worktree string
	// Args is the subcommand and its arguments, for example {"ls-files", "-s", "-z"}.
	Args []string
	// Stdin is written to git's stdin by Run and Records (nil: empty stdin). Sessions ignore it and use Send.
	Stdin []byte
	// Config is extra `-c key=value` settings, added after the contract's own. The runner accepts only the keys it
	// knows are read-only tuning (core.bigFileThreshold) and refuses the rest with ErrNotAllowed.
	Config map[string]string
	// Timeout bounds the whole command (for a session, its whole life). Zero means no limit beyond ctx.
	Timeout time.Duration
	// Lane orders waiters for a process slot: P0 first. The zero value is P2.
	Lane Lane
	// Env is TEST-ONLY: it is never set by app code. Its entries are added last and win over everything, so tests can
	// pass git's own test hooks (for example GIT_TEST_ASSUME_DIFFERENT_OWNER=1, §10.17) per invocation instead of
	// through the process environment.
	Env map[string]string
}

// Output is what a successful Run captured.
type Output struct {
	Stdout []byte
	// Stderr holds at most the first 64 KB git wrote to stderr (warnings on a successful run).
	Stderr []byte
}

// Lane is the scheduling lane of §8.5, ordering waiters for a process slot.
type Lane string

// The lanes, most urgent first.
const (
	P0 Lane = "P0" // interactive: the reader the user is looking at
	P1 Lane = "P1" // live: file changes, new commits
	P2 Lane = "P2" // bulk: reconcile, cold indexing (the default)
	P3 Lane = "P3" // background: deep reconcile, GC
)

// Rank is the lane's priority: 0 for P0 up to 3 for P3. The zero Lane and unknown values rank as P2.
func (l Lane) Rank() int {
	switch l {
	case P0:
		return 0
	case P1:
		return 1
	case P3:
		return 3
	default:
		return 2
	}
}
