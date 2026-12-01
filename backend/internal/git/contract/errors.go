package contract

import (
	"errors"
	"fmt"
)

// Errors a Runner returns. Match them with errors.Is; the typed ones with errors.As.
var (
	// ErrTimedOut: the Invocation's Timeout passed and git was stopped.
	ErrTimedOut = errors.New("git: timed out")
	// ErrNotARepository: git said "fatal: not a git repository".
	ErrNotARepository = errors.New("git: not a git repository")
	// ErrGitTooOld: the executable is older than MinimumSupported.
	ErrGitTooOld = errors.New("git: version too old (Plumb needs git 2.36 or newer)")
	// ErrNotAllowed: the subcommand is not on the read-only allowlist; no process was started (rule 5).
	ErrNotAllowed = errors.New("git: not a read-only command Plumb may run")
	// ErrOutputTooLarge: one record (Records) or the whole stdout (Run) passed the runner's size limit; git was
	// stopped.
	ErrOutputTooLarge = errors.New("git: output too large")
)

// ExitError is a non-zero exit not classified as anything more specific.
type ExitError struct {
	// Code is git's exit status (-1 when a signal ended it).
	Code int
	// Stderr is at most the first 64 KB git wrote to stderr.
	Stderr string
}

func (e *ExitError) Error() string {
	return fmt.Sprintf("git exited with status %d: %s", e.Code, e.Stderr)
}

// DubiousOwnershipError is git refusing a repository owned by someone else (§10.2 "Safe directory", §10.17).
// Plumb never writes git config: it shows FixLine for the user to run.
type DubiousOwnershipError struct {
	// Path is the repository path as git printed it.
	Path string
	// FixLine is the exact command the user can run: `git config --global --add safe.directory <path>`, with the
	// path shell-quoted only when it needs it.
	FixLine string
}

func (e *DubiousOwnershipError) Error() string {
	return fmt.Sprintf("git: detected dubious ownership in repository at %q; to allow it, run: %s", e.Path, e.FixLine)
}
