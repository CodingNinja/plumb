package history

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/git/contract"
	"plumb.app/backend/internal/git/runner"
	"plumb.app/backend/internal/testsupport"
)

// newRunner is a pool over the git on PATH with the isolated scratch environment (never os.Setenv).
func newRunner(t *testing.T) contract.Runner {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("real-git history tests need a unix shell")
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
	pool, err := runner.NewPool(runner.Config{
		Git:     contract.Executable{Path: path, Version: version},
		Environ: func() []string { return env },
	})
	if err != nil {
		t.Fatal(err)
	}
	return pool.ForRepo()
}

func factsFor(dir, defaultRef string, partial bool) repo.Facts {
	return repo.Facts{WorktreeRoot: dir, DefaultRef: defaultRef, PartialClone: partial}
}

func collect(t *testing.T, seq func(func(Entry, error) bool)) []Entry {
	t.Helper()
	var all []Entry
	for e, err := range seq {
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, e)
	}
	return all
}

func lines(t *testing.T, dir string, args ...string) []string {
	t.Helper()
	out := strings.TrimSpace(testsupport.ScratchGit(t, dir, args...))
	if out == "" {
		return nil
	}
	return strings.Split(out, "\n")
}

func oids(es []Entry) []string {
	out := make([]string, len(es))
	for i := range es {
		out[i] = es[i].Commit.OID.String()
	}
	return out
}

func mustOID(t *testing.T, s string) core.ObjectID {
	t.Helper()
	id, err := core.ParseObjectID(s)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
