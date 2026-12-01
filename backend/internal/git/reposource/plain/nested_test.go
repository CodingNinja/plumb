package plain

import (
	"slices"
	"testing"
)

// A folder inside the folder that has a .git of its own (a nested repository, or a linked worktree whose .git is a
// file holding "gitdir: ...") is never walked, as the usual tools do not descend into one either. Ordinary folders
// next to them are unaffected.
func TestStatusDoesNotDescendIntoNestedRepositories(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	put(t, dir, "CLAUDE.md", "# Rules\n")
	put(t, dir, "docs/guide.md", "# Guide\n")
	// A linked worktree: .git is a file.
	put(t, dir, ".claude/worktrees/agent-a/.git", "gitdir: /elsewhere/.git/worktrees/agent-a\n")
	put(t, dir, ".claude/worktrees/agent-a/CLAUDE.md", "# Rules\n")
	put(t, dir, ".claude/worktrees/agent-a/src/main.go", "package main\n")
	// A nested repository: .git is a directory.
	put(t, dir, "vendor/lib/.git/HEAD", "ref: refs/heads/main\n")
	put(t, dir, "vendor/lib/README.md", "# Lib\n")
	// A sibling that is not a repository, next to them.
	put(t, dir, ".claude/commands/review.md", "# Review\n")
	f := open(t, dir, Options{})
	got := statusPaths(t, f, dir)
	want := []string{".claude/commands/review.md", "CLAUDE.md", "docs/guide.md"}
	if !slices.Equal(got, want) {
		t.Fatalf("status = %v, want %v", got, want)
	}
}
