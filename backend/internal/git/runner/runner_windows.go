//go:build windows

package runner

import "os/exec"

// askpass is the NUL device: Windows has no /usr/bin/false, and the device can never be started as a program, so
// git's askpass call fails and, with GIT_TERMINAL_PROMPT=0, git gives up without asking
// (decisions/m2-go-04-windows-askpass.md).
const askpass = `\\.\NUL`

// terminate is exec.Cmd.Cancel. Windows has no SIGTERM for console processes, so git is killed at once;
// exec.Cmd.WaitDelay still bounds how long its pipes may stay open.
func terminate(cmd *exec.Cmd) func() error {
	return func() error { return cmd.Process.Kill() }
}
