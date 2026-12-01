package mcp

import (
	"encoding/json/jsontext"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOtherCopyNotice(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	wt := filepath.Join(root, ".worktrees", "agent-1")
	for _, d := range []string{filepath.Join(root, ".git"), filepath.Join(root, "docs"), filepath.Join(wt, "docs")} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	// A linked worktree has a .git file, not a folder.
	if err := os.WriteFile(filepath.Join(wt, ".git"), []byte("gitdir: elsewhere\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	index := func(worktree string) map[string]jsontext.Value {
		return map[string]jsontext.Value{"worktree": jsontext.Value(mustQuote(worktree)), "branch": jsontext.Value(`"main"`), "head": jsontext.Value(`"8a32693"`)}
	}
	// Asked from inside a worktree that sits in the repository folder, answered about the main checkout.
	got := otherCopyNotice(filepath.Join(wt, "docs"), index(root))
	for _, want := range []string{root, wt, "branch main", "commit 8a32693", "not the copy you are working in"} {
		if !strings.Contains(got, want) {
			t.Errorf("notice %q lacks %q", got, want)
		}
	}
	// Answered about the caller's own copy, from any folder inside it: nothing is added.
	for _, c := range []struct{ caller, answered string }{{filepath.Join(wt, "docs"), wt}, {wt, wt}, {filepath.Join(root, "docs"), root}} {
		if got := otherCopyNotice(c.caller, index(c.answered)); got != "" {
			t.Errorf("caller %s, answered %s: %q, want nothing", c.caller, c.answered, got)
		}
	}
	// A symbolic link to the copy is the same copy.
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(wt, link); err != nil {
		t.Fatal(err)
	}
	if got := otherCopyNotice(filepath.Join(link, "docs"), index(wt)); got != "" {
		t.Errorf("symlinked caller: %q, want nothing", got)
	}
	// Nothing to compare: no envelope worktree, no caller, or a caller outside any copy.
	if otherCopyNotice(wt, map[string]jsontext.Value{}) != "" || otherCopyNotice("", index(root)) != "" || otherCopyNotice(t.TempDir(), index(root)) != "" {
		t.Error("a notice was added with nothing to compare")
	}
}
