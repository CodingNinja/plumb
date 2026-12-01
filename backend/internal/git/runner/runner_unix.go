//go:build !windows

package runner

import (
	"os/exec"
	"syscall"
)

// askpass always exits 1 without output, so git and ssh get no credentials and never prompt (§10.2).
const askpass = "/usr/bin/false" //nolint:gosec // G101: a program path, not a credential.

// terminate is exec.Cmd.Cancel: SIGTERM first. exec.Cmd.WaitDelay (killAfter) then delivers SIGKILL if git is
// still running 2 s later (§8.5).
func terminate(cmd *exec.Cmd) func() error {
	return func() error { return cmd.Process.Signal(syscall.SIGTERM) }
}
