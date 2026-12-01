package testsupport

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// ScratchEnv is the isolated environment for test-setup git: no system or
// global config, a private HOME, LC_ALL=C and no prompts.
func ScratchEnv(t testing.TB) []string {
	t.Helper()
	return []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + t.TempDir(),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=" + os.DevNull,
		"LC_ALL=C",
		"GIT_TERMINAL_PROMPT=0",
	}
}

// ScratchGitResult is the outcome of ScratchGitRun.
type ScratchGitResult struct {
	ExitCode       int
	Stdout, Stderr string
}

// ScratchGitRun runs git <args> in dir for test SETUP on copies only (never on
// fixtures in place, never by Plumb code) and returns the result without
// judging the exit code.
func ScratchGitRun(t testing.TB, dir string, args ...string) ScratchGitResult {
	t.Helper()
	cmd := exec.Command("git", args...) //nolint:gosec // G204: test helper on fixture copies and temp dirs
	cmd.Dir = dir
	cmd.Env = ScratchEnv(t)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	result := ScratchGitResult{Stdout: stdout.String(), Stderr: stderr.String()}
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("git %s: %v", strings.Join(args, " "), err)
		}
		result.ExitCode = exit.ExitCode()
	}
	return result
}

// ScratchGit runs git <args> in dir and returns stdout, failing the test on a
// non-zero exit.
func ScratchGit(t testing.TB, dir string, args ...string) string {
	t.Helper()
	r := ScratchGitRun(t, dir, args...)
	if r.ExitCode != 0 {
		t.Fatalf("git %s exited %d: %s", strings.Join(args, " "), r.ExitCode, strings.TrimSpace(r.Stderr))
	}
	return r.Stdout
}
