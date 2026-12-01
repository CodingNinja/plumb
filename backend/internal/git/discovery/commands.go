package discovery

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"time"
)

// Result is what a finished command printed on stdout and how it exited.
type Result struct {
	Stdout   string
	ExitCode int
}

// Commands runs one command to completion. A non-zero exit is a Result with ExitCode set and a nil error; an error
// means the command did not start or ctx ended first (then the error is ctx's own). It is the injection point for
// `$SHELL`, `xcode-select` and `git --version`, so tests can script all three.
type Commands interface {
	Run(ctx context.Context, name string, args ...string) (Result, error)
}

// ProcessCommands is the Commands that starts real processes. Stdin is the null device, stderr is dropped, and a
// grandchild that keeps stdout open (a login shell's sleeping rc file) is cut off shortly after the context ends.
type ProcessCommands struct{}

// killedPipeWait is how long after the context ends we wait for inherited pipes before closing them.
const killedPipeWait = 200 * time.Millisecond

// Run implements Commands.
func (ProcessCommands) Run(ctx context.Context, name string, args ...string) (Result, error) {
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // G204: discovery runs the shell and git paths it was told to
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	cmd.WaitDelay = killedPipeWait
	err := cmd.Run()
	if ctxErr := ctx.Err(); ctxErr != nil {
		return Result{}, ctxErr
	}
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		return Result{Stdout: stdout.String(), ExitCode: exit.ExitCode()}, nil
	}
	if err != nil {
		return Result{}, err
	}
	return Result{Stdout: stdout.String()}, nil
}
