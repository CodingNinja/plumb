package fixtree_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/testsupport/fixtree"
)

func TestOpenTelltaleReadOnlyAndSorted(t *testing.T) {
	tr := fixtree.Open(t, "small", "telltale")
	files := tr.Files(t)
	if len(files) == 0 {
		t.Fatal("telltale has no files")
	}
	if !slices.IsSortedFunc(files, core.RepoPath.Compare) {
		t.Fatal("Files is not sorted")
	}
	for _, f := range files {
		if f.String() == ".git" || strings.Contains(f.String(), "/.git/") || strings.HasPrefix(f.String(), ".git/") {
			t.Fatalf("Files lists %s", f)
		}
	}
	if b := tr.ReadFile(t, files[0]); b == nil {
		t.Fatalf("ReadFile %s returned nil", files[0])
	}
	claude, err := core.ParseRepoPath("CLAUDE.md")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(files, claude) {
		t.Fatal("telltale has no CLAUDE.md")
	}
	if len(tr.ReadFile(t, claude)) == 0 {
		t.Error("CLAUDE.md is empty")
	}
	if len(fixtree.Expectations(t, "small")) == 0 {
		t.Fatal("empty expectations")
	}
}

func TestWriteThroughRootFails(t *testing.T) {
	tr := fixtree.Open(t, "small", "telltale")
	const name = "m3b21-should-not-exist"
	for _, flag := range []int{os.O_WRONLY | os.O_CREATE, os.O_RDWR | os.O_CREATE | os.O_TRUNC, os.O_WRONLY | os.O_APPEND} {
		f, err := tr.OpenFile(name, flag, 0o600)
		if err == nil {
			_ = f.Close()
			t.Fatalf("open with flag %#x succeeded on a read-only tree", flag)
		}
		if !errors.Is(err, fs.ErrPermission) {
			t.Fatalf("flag %#x: want ErrPermission, got %v", flag, err)
		}
	}
	if _, err := os.Stat(filepath.Join(tr.Dir, name)); err == nil {
		t.Fatal("a file was created in the fixture")
	}
	f, err := tr.OpenFile("README.md", os.O_RDONLY, 0)
	if err != nil {
		t.Skipf("no README.md to probe a read open: %v", err)
	}
	_ = f.Close()
}
