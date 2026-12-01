package proposals

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/protocol/gen"
)

// maxFile bounds a file Plumb reads or writes for a proposal (the payload limit of APP_DESIGN 12.2).
const maxFile = 200 << 10

// relPath turns the agent's path (repository-relative, or absolute inside root) into a clean repository path.
// Paths into .git, or outside the worktree, are refused.
func relPath(root, p string) (string, error) {
	bad := func(why string) error { return fmt.Errorf("%w: path: %s", gen.ErrInvalidParams, why) }
	if filepath.IsAbs(p) {
		if root == "" {
			return "", bad("give a path relative to the repository root")
		}
		r, err := filepath.Rel(root, p)
		if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
			return "", bad("the file is not inside the repository")
		}
		p = filepath.ToSlash(r)
	}
	rp, err := core.ParseRepoPath(p)
	if err != nil {
		return "", bad(err.Error())
	}
	s := rp.String()
	if s == ".git" || strings.HasPrefix(s, ".git/") || strings.Contains(s, "/.git/") {
		return "", bad("Plumb never changes files inside .git")
	}
	return s, nil
}

// fileAt is the absolute path of rel inside root, refusing a path whose existing parent resolves outside root
// through a symbolic link.
func fileAt(root, rel string) (string, error) {
	if root == "" {
		return "", errors.New("the copy of the repository this proposal was made in is not known")
	}
	abs := filepath.Join(root, filepath.FromSlash(rel))
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", fmt.Errorf("the repository folder %s cannot be found", root)
	}
	dir := filepath.Dir(abs)
	for {
		if real, err := filepath.EvalSymlinks(dir); err == nil {
			if real != realRoot && !strings.HasPrefix(real, realRoot+string(filepath.Separator)) {
				return "", fmt.Errorf("%w: path: the file's folder links outside the repository", gen.ErrInvalidParams)
			}
			break
		}
		if dir == root || dir == filepath.Dir(dir) {
			break
		}
		dir = filepath.Dir(dir)
	}
	if fi, err := os.Lstat(abs); err == nil && fi.Mode()&fs.ModeSymlink != 0 {
		return "", fmt.Errorf("%w: path: the file is a symbolic link; propose a change to the file it points to", gen.ErrInvalidParams)
	}
	return abs, nil
}

// readCurrent reads the file as it is now; exists is false when there is none.
func readCurrent(abs string) (content []byte, exists bool, err error) {
	fi, err := os.Stat(abs)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if !fi.Mode().IsRegular() {
		return nil, false, fmt.Errorf("%w: path: not a regular file", gen.ErrInvalidParams)
	}
	if fi.Size() > maxFile {
		return nil, true, fmt.Errorf("%w: path: the file is larger than 200 KB, too large to change through a proposal", gen.ErrInvalidParams)
	}
	b, err := os.ReadFile(abs)
	return b, true, err
}

// writeAtomic replaces abs with content through a temporary file in the same folder, keeping the file's mode.
// The folders are created when the file is new. It is Plumb's only write to a repository's working tree and runs
// only from proposals.apply, a human-only op (APP_DESIGN P3 (a), 4.5.20); it never stages or commits.
func writeAtomic(abs string, content []byte) error {
	mode := fs.FileMode(0o644)
	if fi, err := os.Stat(abs); err == nil {
		mode = fi.Mode().Perm()
	}
	dir := filepath.Dir(abs)
	//plumblint:ignore repowrite P3 (a): the explicit, human-only Apply to Working Tree of a proposal the user is looking at
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	//plumblint:ignore repowrite P3 (a): the explicit, human-only Apply to Working Tree of a proposal the user is looking at
	f, err := os.CreateTemp(dir, ".plumb-proposal-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	//plumblint:ignore repowrite P3 (a): the explicit, human-only Apply to Working Tree of a proposal the user is looking at
	defer os.Remove(tmp) // a no-op after the rename
	if _, err := f.Write(content); err != nil {
		f.Close()
		return err
	}
	if err := f.Chmod(mode); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	//plumblint:ignore repowrite P3 (a): the explicit, human-only Apply to Working Tree of a proposal the user is looking at
	return os.Rename(tmp, abs)
}
