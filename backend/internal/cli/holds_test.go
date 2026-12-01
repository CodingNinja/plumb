package cli

import (
	"os"
	"path/filepath"
	"testing"

	"plumb.app/backend/internal/protocol/gen"
)

// A repository reached through a symbolic link is the same repository.
func TestHoldsFollowsSymbolicLinks(t *testing.T) {
	real, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(real, "docs")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{real, sub, link, filepath.Join(link, "docs")} {
		if !holds(real, dir) {
			t.Errorf("holds(%s, %s) = false", real, dir)
		}
	}
	if holds(real, real+"-other") || holds(real, filepath.Dir(real)) {
		t.Error("a sibling or the parent folder was taken for the repository")
	}
}

// check reports on the copy it is run in: the main checkout's working copy, or the linked worktree whose folder
// holds the working directory, even when that worktree sits inside the repository's own folder.
func TestCheckScopeIsTheCopyYouAreIn(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	wt := filepath.Join(root, ".worktrees", "agent-1")
	for _, d := range []string{filepath.Join(root, ".git"), filepath.Join(root, "docs"), filepath.Join(wt, "docs")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(wt, ".git"), []byte("gitdir: elsewhere\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := &gen.RepoRow{RepoID: "r1", LocalRoot: root}
	for _, dir := range []string{root, filepath.Join(root, "docs")} {
		if s, _ := checkScope(r, dir); s["kind"] != "working_tree" || s["repo_id"] != "r1" {
			t.Errorf("checkScope(%s) = %v, want the main checkout's working copy", dir, s)
		}
	}
	for _, dir := range []string{wt, filepath.Join(wt, "docs")} {
		if s, _ := checkScope(r, dir); s["kind"] != "worktree" || s["name"] != wt {
			t.Errorf("checkScope(%s) = %v, want the linked worktree %s", dir, s, wt)
		}
	}
}
