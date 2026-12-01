package invariant

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport"
	"plumb.app/backend/internal/testsupport/m4env"
)

// commitDate is the author and committer date of the documents these tests add: the day before the fixture as_of,
// so the commit is neither in the future of the frozen clock nor dependent on the wall clock (same bytes, same
// commit id, every run).
const commitDate = "2026-10-31T12:00:00Z"

// writeDoc writes a file under the Sandbox copy root.
func writeDoc(t *testing.T, root, path, body string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(path))
	//plumblint:ignore repowrite test setup on a Sandbox copy of the fixture
	storetest.NoErr(t, os.MkdirAll(filepath.Dir(full), 0o755), "mkdir "+path)
	//plumblint:ignore repowrite test setup on a Sandbox copy of the fixture
	storetest.NoErr(t, os.WriteFile(full, []byte(body), 0o644), "write "+path)
}

// commitAll stages everything in the Sandbox copy root and commits it with fixed identity and dates. It is
// testsupport.ScratchGit with GIT_AUTHOR_DATE / GIT_COMMITTER_DATE added (ScratchGit takes no environment).
func commitAll(t *testing.T, root, msg string) {
	t.Helper()
	testsupport.ScratchGit(t, root, "add", "-A")
	cmd := exec.Command("git", "-c", "user.name=Test Author", "-c", "user.email=author@example.com", //nolint:gosec // G204: test setup on a Sandbox copy
		"commit", "-q", "--no-verify", "-m", msg)
	cmd.Dir = root
	cmd.Env = append(testsupport.ScratchEnv(t), "GIT_AUTHOR_DATE="+commitDate, "GIT_COMMITTER_DATE="+commitDate)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git commit: %v: %s", err, strings.TrimSpace(string(out)))
	}
}

// views opens the view store (briefings, capsules) of the environment's index.
func views(t *testing.T, e *m4env.Env) *recindex.Views {
	t.Helper()
	x, err := e.Files.Index(t.Context(), e.ID)
	storetest.NoErr(t, err, "Files.Index")
	v, err := recindex.NewViews(x.DB(), e.ID.String())
	storetest.NoErr(t, err, "NewViews")
	return v
}

// capsules lists every stored capsule of the default snapshot.
func capsules(t *testing.T, e *m4env.Env) []store.CapsuleRecord {
	t.Helper()
	v := views(t, e)
	key := e.Default(t)
	var out []store.CapsuleRecord
	page := store.Page{Limit: store.MaxLimit}
	for {
		rows, next, err := v.Capsules(t.Context(), key, page)
		storetest.NoErr(t, err, "Capsules")
		out = append(out, rows...)
		if next == "" {
			return out
		}
		page.Cursor = next
	}
}

// briefingTexts reads every SessionStart briefing file the briefing engine published under the data directory,
// keyed by file name.
func briefingTexts(t *testing.T, e *m4env.Env) map[string]string {
	t.Helper()
	names, err := filepath.Glob(filepath.Join(e.Files.Layout().Base, "run", "briefing", "*.txt"))
	storetest.NoErr(t, err, "glob briefing")
	out := map[string]string{}
	for _, n := range names {
		raw, err := os.ReadFile(n)
		storetest.NoErr(t, err, "read "+n)
		out[filepath.Base(n)] = string(raw)
	}
	return out
}

// quoted matches one quoted span of capsule prose (capsule.quote wraps doc prose and titles in ASCII quotes).
var quoted = regexp.MustCompile(`"[^"]*"`)

// unquoted is line with every quoted span removed: what a capsule puts in a structural position.
func unquoted(line string) string { return quoted.ReplaceAllString(line, `""`) }
