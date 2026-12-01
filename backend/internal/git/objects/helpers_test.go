package objects

import (
	"crypto/sha1" //nolint:gosec // G505: git's blob ids are SHA-1; this is verification, not security.
	"crypto/sha256"
	"encoding/hex"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/git/contract"
	"plumb.app/backend/internal/git/runner"
	"plumb.app/backend/internal/testsupport"
)

// realTarget is a runner pool over the git on PATH with the isolated test environment, aimed at dir.
func realTarget(t *testing.T, dir string) Target {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("real git tests need a unix shell")
	}
	path, err := exec.LookPath("git")
	if err != nil {
		t.Skip("no git on PATH")
	}
	out, err := exec.CommandContext(t.Context(), path, "--version").Output() //nolint:gosec // G204: the git on PATH, fixed arguments.
	if err != nil {
		t.Fatal(err)
	}
	version, err := contract.ParseVersion(string(out))
	if err != nil {
		t.Fatal(err)
	}
	if version.Compare(contract.MinimumSupported) < 0 {
		t.Skipf("git %s is older than %s", version, contract.MinimumSupported)
	}
	env := testsupport.ScratchEnv(t)
	pool, err := runner.NewPool(runner.Config{Git: contract.Executable{Path: path, Version: version}, Environ: func() []string { return env }})
	if err != nil {
		t.Fatal(err)
	}
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	return Target{Runner: pool.ForRepo(), Worktree: real}
}

// gitBlobID hashes data the way `git hash-object` does; len(want) picks SHA-1 or SHA-256.
func gitBlobID(data []byte, want string) string {
	header := "blob " + strconv.Itoa(len(data)) + "\x00"
	if len(want) == 64 {
		h := sha256.New()
		h.Write([]byte(header))
		h.Write(data)
		return hex.EncodeToString(h.Sum(nil))
	}
	h := sha1.New() //nolint:gosec // G401: see the import.
	h.Write([]byte(header))
	h.Write(data)
	return hex.EncodeToString(h.Sum(nil))
}

func lines(s string) []string {
	s = strings.TrimRight(s, "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func headCommit(t *testing.T, dir string) core.ObjectID {
	t.Helper()
	oid, err := core.ParseObjectID(strings.TrimSpace(testsupport.ScratchGit(t, dir, "rev-parse", "HEAD")))
	if err != nil {
		t.Fatal(err)
	}
	return oid
}
