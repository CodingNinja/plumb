package hook

import (
	"encoding/json/v2"
	"io"
	"os"
	"path/filepath"
)

// maxReposFile bounds what the hook reads of run/repos.json; a list that large is not a list the daemon wrote.
const maxReposFile = 1 << 20

// ReposFile is the daemon's list of folders the hook may record: <data>/run/repos.json, a JSON array of the realpath
// of every registered repository root and every worktree root the daemon knows (the same layout as
// internal/datadir.ReposName, which a test keeps in step).
func ReposFile(dataDir string) string { return filepath.Join(dataDir, "run", "repos.json") }

// Registered reports whether cwd is a registered repository, one of its worktrees, or a folder below either, as listed
// in run/repos.json. It reads one small file and never opens a database. A missing, unreadable or malformed list
// means the daemon has not said which folders count, so the answer is false: the hook records nothing it was not told
// to (decisions/fp-01-hook-registered-repos-only.md).
func Registered(dataDir, cwd string) bool {
	if dataDir == "" || cwd == "" || !filepath.IsAbs(cwd) {
		return false
	}
	f, err := os.Open(ReposFile(dataDir)) //nolint:gosec // G304: a fixed name under the data directory
	if err != nil {
		return false
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxReposFile+1))
	if err != nil || len(data) > maxReposFile {
		return false
	}
	var roots []string
	if json.Unmarshal(data, &roots) != nil {
		return false
	}
	real := filepath.Clean(cwd)
	if r, err := filepath.EvalSymlinks(cwd); err == nil {
		real = r
	}
	for _, root := range roots {
		if root != "" && filepath.IsAbs(root) && within(real, filepath.Clean(root)) {
			return true
		}
	}
	return false
}
