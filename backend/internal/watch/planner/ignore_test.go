package planner_test

import (
	"errors"
	"testing"

	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/watch/planner"
)

func core0() repo.RepoID { return repo.RepoID{} }

func TestIgnoreTrie(t *testing.T) {
	trie, err := planner.NewIgnoreTrie([]string{"# c", "", "node_modules", "/build", "docs/tmp/", "gen/**", "**/.cache", "a/b"})
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]bool{
		"node_modules": true, "x/node_modules/y": true, "build": true, "build/o": true, "src/build": false,
		"docs/tmp": true, "docs/tmp/a": true, "docs/other": false, "docs": false, "gen/x/y": true,
		"p/q/.cache/z": true, "a/b/c": true, "a": false, "a/bc": false, ".git/objects/ab/cd": true, ".git/HEAD": false,
		"src/main.go": false, "": false,
	} {
		if got := trie.Ignored(path); got != want {
			t.Errorf("Ignored(%q) = %v, want %v", path, got, want)
		}
	}
	var nilTrie *planner.IgnoreTrie
	if nilTrie.Ignored("a") {
		t.Error("nil trie ignores")
	}
}

func TestIgnoreTrieRejectsUnsupported(t *testing.T) {
	for _, pat := range []string{"!keep", "*.log", "a/*/b", "x?", "[ab]"} {
		if _, err := planner.NewIgnoreTrie([]string{pat}); !errors.Is(err, planner.ErrUnsupportedPattern) {
			t.Errorf("%q: err = %v", pat, err)
		}
	}
}

func TestIgnoredDoesNotAllocate(t *testing.T) {
	trie, err := planner.NewIgnoreTrie([]string{"node_modules", "docs/tmp"})
	if err != nil {
		t.Fatal(err)
	}
	if n := testing.AllocsPerRun(100, func() {
		trie.Ignored("src/deep/path/to/file.go")
		trie.Ignored("a/node_modules/x")
		trie.Ignored("docs/tmp/y")
	}); n != 0 {
		t.Errorf("allocs = %v", n)
	}
}
