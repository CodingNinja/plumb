package history

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"plumb.app/backend/internal/testsupport"
)

// V49 (APP_DESIGN §18.3): with GIT_NO_LAZY_FETCH=1 in a --filter=blob:none clone, do `log --numstat -M`,
// `diff-tree -M` and `blame` fail, skip the missing blobs, or try to fetch? This runs plain git (outside the
// walker, which never issues these commands in a partial clone) with the scratch environment on a sandbox copy
// whose promisor is a logging stub. A line in the access log is an attempt to fetch.

type probeOutcome struct {
	exit     int
	attempts int
	stderr   string
}

func lineCount(log string) int {
	data, err := os.ReadFile(log) //nolint:gosec // G304: the sandbox's own access log.
	if err != nil {
		return 0
	}
	return strings.Count(string(data), "\n")
}

func probe(t *testing.T, dir, log string, args ...string) probeOutcome {
	t.Helper()
	before := lineCount(log)
	cmd := exec.CommandContext(t.Context(), "git", args...) //nolint:gosec // G204: probe of fixed git commands.
	cmd.Dir = dir
	cmd.Env = append(testsupport.ScratchEnv(t), "GIT_NO_LAZY_FETCH=1")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out := probeOutcome{}
	if err := cmd.Run(); err != nil {
		exit, ok := err.(*exec.ExitError) //nolint:errorlint // exec.Command returns it unwrapped.
		if !ok {
			t.Fatal(err)
		}
		out.exit = exit.ExitCode()
	}
	out.attempts = lineCount(log) - before
	out.stderr, _, _ = strings.Cut(strings.TrimSpace(stderr.String()), "\n")
	return out
}

func mktree(t *testing.T, dir, listing string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", "mktree", "--missing")
	cmd.Dir = dir
	cmd.Env = testsupport.ScratchEnv(t)
	cmd.Stdin = strings.NewReader(listing)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("mktree: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func TestV49NumstatRenameDetectionAndBlameInABlobNoneClone(t *testing.T) {
	newRunner(t) // skips on windows or without git
	root := testsupport.Sandbox(t, "edge", "partialClone", "partialClone-origin")
	clone := filepath.Join(root, "partialClone")
	log := testsupport.InstallLoggingPromisor(t, clone, filepath.Join(root, "partialClone-origin"))
	version := strings.TrimSpace(testsupport.ScratchGit(t, clone, "--version"))

	commits := lines(t, clone, "log", "--format=%H")
	oldest, newest := commits[len(commits)-2], commits[0]
	// Two trees whose only difference is one path deleted and another added, both with blobs that are not stored
	// locally, so rename detection has to read contents. (mktree --missing writes tree objects into the sandbox copy.)
	tree := func(name, spec string) string {
		oid := strings.TrimSpace(testsupport.ScratchGit(t, clone, "rev-parse", spec))
		return mktree(t, clone, "100644 blob "+oid+"\t"+name+"\n")
	}
	treeA := tree("guide.md", oldest+":docs/guide.md")
	treeB := tree("other.md", newest+":docs/guide.md")

	numstat := probe(t, clone, log, "log", "--numstat", "-M", "--format=%H")
	diffTreeM := probe(t, clone, log, "diff-tree", "-r", "-M", "--raw", treeA, treeB)
	diffTreeNo := probe(t, clone, log, "diff-tree", "-r", "--no-renames", "--raw", treeA, treeB)
	logRawNo := probe(t, clone, log, "log", "--raw", "--no-renames", "--format=%H")
	blame := probe(t, clone, log, "blame", oldest, "--", "docs/guide.md")
	t.Logf("V49 %s\n  log --numstat -M: %+v\n  diff-tree -M: %+v\n  diff-tree --no-renames: %+v\n  log --raw --no-renames: %+v\n  blame: %+v",
		version, numstat, diffTreeM, diffTreeNo, logRawNo, blame)

	// Tree-only commands are safe on every git version.
	if diffTreeNo.exit != 0 || diffTreeNo.attempts != 0 || logRawNo.exit != 0 || logRawNo.attempts != 0 {
		t.Fatalf("tree-only commands must succeed without contacting the promisor: %+v %+v", diffTreeNo, logRawNo)
	}
	// What git 2.40.1 does is the recorded V49 result; other versions are only reported.
	if !strings.HasPrefix(version, "git version 2.40.") {
		return
	}
	for name, o := range map[string]probeOutcome{"log --numstat -M": numstat, "diff-tree -M": diffTreeM, "blame": blame} {
		if o.attempts < 1 || o.exit == 0 {
			t.Errorf("%s should try to fetch and fail on 2.40: %+v", name, o)
		}
	}
}
