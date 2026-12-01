// Package fixtree gives the tests (M3b onward) read-only access to the
// generated fixture working trees.
//
// A fixture is found like every backend fixture (internal/testsupport):
// $PLUMB_FIXTURES, else the fixtures/ folder found walking up from the module,
// which from a task worktree (.worktrees/<id>) is the main checkout's. A
// missing fixture SKIPS the test with a reason naming it and `make fixtures`;
// with PLUMB_REQUIRE_FIXTURES=1 (make test-content, the acceptance suite, the
// verifier) it FAILS instead.
//
// This is the one read-only fixture locator for the whole module; it locates
// fixtures through testsupport.Fixture.
//
// Fixtures are opened through os.Root and only read: content code never sees
// a path (S27), and tests never write inside fixtures/.
package fixtree

import (
	"io/fs"
	"os"
	"slices"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/testsupport"
)

// Required reports whether missing fixtures fail instead of skipping.
func Required() bool { return os.Getenv("PLUMB_REQUIRE_FIXTURES") == "1" }

// Tree is a fixture working tree opened read-only.
type Tree struct {
	root *os.Root
	// Dir is the tree's absolute directory, for messages only.
	Dir string
}

// Open opens fixtures/entropy-<profile>/<name> (for example ("small",
// "telltale")) as a Tree that is closed when the test ends. A missing fixture
// skips or fails the test (see the package comment).
func Open(t testing.TB, profile, name string) *Tree {
	t.Helper()
	dir := testsupport.Fixture(t, profile, name)
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatalf("open fixture %s: %v", dir, err)
	}
	t.Cleanup(func() {
		if err := root.Close(); err != nil {
			t.Errorf("close fixture %s: %v", dir, err)
		}
	})
	return &Tree{root: root, Dir: dir}
}

// OpenFile opens a file in the tree. The tree is read-only: any flag other
// than os.O_RDONLY (write, create, truncate, append) fails with
// fs.ErrPermission before the root is touched, so a test that tries to modify
// a fixture fails instead of corrupting the shared working tree.
func (tr *Tree) OpenFile(name string, flag int, _ os.FileMode) (*os.File, error) {
	if flag != os.O_RDONLY {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrPermission}
	}
	return tr.root.Open(name)
}

// ReadFile returns the bytes of the file at p inside the tree.
func (tr *Tree) ReadFile(t testing.TB, p core.RepoPath) []byte {
	t.Helper()
	b, err := tr.root.ReadFile(p.String())
	if err != nil {
		t.Fatalf("read %s in fixture %s: %v", p, tr.Dir, err)
	}
	return b
}

// Files returns every regular file in the tree, sorted by RepoPath.Compare,
// leaving out the .git directory or file at any depth.
func (tr *Tree) Files(t testing.TB) []core.RepoPath {
	t.Helper()
	var out []core.RepoPath
	err := fs.WalkDir(tr.root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Name() == ".git" {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		p, perr := core.ParseRepoPath(name)
		if perr != nil {
			return perr
		}
		out = append(out, p)
		return nil
	})
	if err != nil {
		t.Fatalf("walk fixture %s: %v", tr.Dir, err)
	}
	slices.SortFunc(out, core.RepoPath.Compare)
	return out
}

// Expectations returns the bytes of fixtures/entropy-<profile>/expectations.json.
func Expectations(t testing.TB, profile string) []byte {
	t.Helper()
	path := testsupport.Fixture(t, profile, "expectations.json")
	b, err := os.ReadFile(path) // #nosec G304 -- a fixture path from the locator, read-only
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return b
}
