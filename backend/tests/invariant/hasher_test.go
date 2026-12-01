// Package invariant holds the APP_DESIGN §15.3 invariant tests that M2 can already prove: #3 (Plumb never writes
// to a repository, with core.fsmonitor unset or true and no daemon) and #11 (no lazy fetch from a promisor remote).
package invariant

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// RepoTreeHasher is a recursive sha256 of everything under a folder: for every path (files, folders, symlinks) its
// relative name, type, mode and modification time in nanoseconds, and for a file its bytes, for a symlink its
// target. Folder times are included on purpose: a lock file created and removed under .git changes the folder's
// time, so even a transient write is seen. Run on a sandbox root, it covers .git (the index too) and every worktree.
type RepoTreeHasher struct{}

// Hash returns the hex digest of root, or fails the test.
func (RepoTreeHasher) Hash(t testing.TB, root string) string {
	t.Helper()
	sum, _ := hashTree(t, root)
	return sum
}

// Lines returns the digest line of every path ("path type mode mtime sum"), for a readable diff of two states.
func (RepoTreeHasher) Lines(t testing.TB, root string) []string {
	t.Helper()
	_, lines := hashTree(t, root)
	return lines
}

func hashTree(t testing.TB, root string) (string, []string) {
	t.Helper()
	total := sha256.New()
	var lines []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		content, kind := "", "dir"
		switch {
		case info.Mode()&fs.ModeSymlink != 0:
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			content, kind = target, "link"
		case info.Mode().IsRegular():
			sum, err := fileSum(path)
			if err != nil {
				return err
			}
			content, kind = sum, "file"
		case !info.IsDir():
			kind = "other"
		}
		line := fmt.Sprintf("%s %s %o %d %s", rel, kind, info.Mode(), info.ModTime().UnixNano(), content)
		lines = append(lines, line)
		_, err = io.WriteString(total, line+"\n")
		return err
	})
	if err != nil {
		t.Fatalf("hash %s: %v", root, err)
	}
	return hex.EncodeToString(total.Sum(nil)), lines
}

func fileSum(path string) (string, error) {
	f, err := os.Open(path) //nolint:gosec // G304: a sandbox path chosen by the test.
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// requireSame fails with the paths that differ between two Lines results.
func requireSame(t testing.TB, what string, before, after []string) {
	t.Helper()
	seen := map[string]bool{}
	for _, l := range before {
		seen[l] = true
	}
	var diff []string
	for _, l := range after {
		if seen[l] {
			delete(seen, l)
		} else {
			diff = append(diff, "+ "+l)
		}
	}
	for l := range seen {
		diff = append(diff, "- "+l)
	}
	if len(diff) > 0 {
		if len(diff) > 20 {
			diff = diff[:20]
		}
		t.Fatalf("%s: the repository changed (%d lines differ):\n%v", what, len(diff), diff)
	}
}

func TestRepoTreeHasherSeesWrites(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(dir, ".git", "index")
	if err := os.WriteFile(f, []byte("a"), 0o600); err != nil {
		t.Fatal(err)
	}
	h := RepoTreeHasher{}
	base := h.Hash(t, dir)
	if h.Hash(t, dir) != base {
		t.Fatal("hash is not stable")
	}
	lock := filepath.Join(dir, ".git", "index.lock")
	if err := os.WriteFile(lock, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	if h.Hash(t, dir) == base {
		t.Error("a created and removed lock file went unseen")
	}
	base = h.Hash(t, dir)
	if err := os.Chmod(f, 0o644); err != nil { //nolint:gosec // G302: the test changes the mode on purpose.
		t.Fatal(err)
	}
	if h.Hash(t, dir) == base {
		t.Error("a mode change went unseen")
	}
}
