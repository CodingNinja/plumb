package repos

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/protocol/gen"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// clone makes a folder that looks like a repository on branch main, with n Markdown files.
func clone(t *testing.T, dir string, docs int) {
	t.Helper()
	write(t, filepath.Join(dir, ".git", "HEAD"), "ref: refs/heads/main\n")
	for i := range docs {
		write(t, filepath.Join(dir, "docs", "d"+string(rune('a'+i))+".md"), "# doc\n")
	}
	write(t, filepath.Join(dir, "main.go"), "package main\n")
}

// fakeGit writes a git that runs body (a shell script) and logs each call to the returned log file.
func fakeGit(t *testing.T, body string) (git, log string) {
	t.Helper()
	dir := t.TempDir()
	git, log = filepath.Join(dir, "git"), filepath.Join(dir, "calls.log")
	write(t, git, "#!/bin/sh\necho \"$*\" >> '"+log+"'\n"+body+"\n")
	if err := os.Chmod(git, 0o755); err != nil {
		t.Fatal(err)
	}
	return git, log
}

const okGit = `echo "git version 2.44.0"`

func rowFor(t *testing.T, res *gen.RepoScanResult, path string) gen.RepoScanRepo {
	t.Helper()
	for _, r := range res.Repos {
		if r.Path == path {
			return r
		}
	}
	t.Fatalf("no row for %s in %+v", path, res.Repos)
	return gen.RepoScanRepo{}
}

func TestScanFolderOfRepositories(t *testing.T) {
	root, _ := filepath.EvalSymlinks(t.TempDir())
	git, _ := fakeGit(t, okGit)
	for i, name := range []string{"alpha", "beta", "gamma", "delta"} {
		clone(t, filepath.Join(root, name), i+1)
	}
	alpha := filepath.Join(root, "alpha")
	// generated folders are skipped, and counted as skipped
	write(t, filepath.Join(alpha, "node_modules", "x", "README.md"), "# not mine\n")
	write(t, filepath.Join(alpha, "build", "out.md"), "# not mine\n")
	// a linked working copy next to it, and one inside .worktrees: both are alpha's, neither is a row
	write(t, filepath.Join(alpha, ".git", "worktrees", "wt1", "gitdir"), filepath.Join(root, "wt1", ".git")+"\n")
	write(t, filepath.Join(alpha, ".git", "worktrees", "wt1", "HEAD"), "ref: refs/heads/feature\n")
	write(t, filepath.Join(alpha, ".git", "worktrees", "wt1", "commondir"), "../..\n")
	write(t, filepath.Join(root, "wt1", ".git"), "gitdir: "+filepath.Join(alpha, ".git", "worktrees", "wt1")+"\n")
	write(t, filepath.Join(root, "wt1", "docs", "copy.md"), "# copy\n")
	// a submodule and a nested clone are rows of their own; one four folders down is not looked for
	write(t, filepath.Join(alpha, "libs", "sub", ".git"), "gitdir: "+filepath.Join(alpha, ".git", "modules", "sub")+"\n")
	write(t, filepath.Join(alpha, ".git", "modules", "sub", "HEAD"), "ref: refs/heads/trunk\n")
	clone(t, filepath.Join(root, "group", "nested"), 1)
	clone(t, filepath.Join(root, "a", "b", "c", "toodeep"), 1)
	// plain notes, no git
	write(t, filepath.Join(root, "notes", "ideas.md"), "# ideas\n")
	write(t, filepath.Join(root, "empty", "x.txt"), "no docs\n")

	s := &scanner{git: git, registered: []string{filepath.Join(root, "beta")}}
	res, err := s.scan(t.Context(), root, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := res.Validate(); err != nil {
		t.Fatal(err)
	}
	if res.Outcome != gen.RepoScanOutcomeFolderOfRepositories {
		t.Fatalf("outcome %s", res.Outcome)
	}
	var paths []string
	for _, r := range res.Repos {
		paths = append(paths, strings.TrimPrefix(r.Path, root+"/"))
	}
	slices.Sort(paths)
	want := []string{"alpha", "alpha/libs/sub", "beta", "delta", "gamma", "group/nested", "notes"}
	if !slices.Equal(paths, want) {
		t.Fatalf("rows %v, want %v", paths, want)
	}
	a := rowFor(t, res, alpha)
	if a.DocCount != 1 || a.SourceFileCount != 1 || a.Worktrees != 1 || a.Branch != "main" || !a.HasGit || a.AlreadyAdded {
		t.Fatalf("alpha %+v (node_modules, build and the linked copy must not count)", a)
	}
	if n := rowFor(t, res, filepath.Join(root, "notes")); n.HasGit || n.DocCount != 1 {
		t.Fatalf("notes %+v", n)
	}
	if b := rowFor(t, res, filepath.Join(root, "beta")); !b.AlreadyAdded {
		t.Fatalf("beta %+v", b)
	}
	if sub := rowFor(t, res, filepath.Join(alpha, "libs", "sub")); sub.Branch != "trunk" {
		t.Fatalf("submodule %+v", sub)
	}
	if res.SkippedCount != 2 {
		t.Fatalf("skipped %d", res.SkippedCount)
	}
}

func TestScanNotARepositoryAndPlainRepository(t *testing.T) {
	root, _ := filepath.EvalSymlinks(t.TempDir())
	git, _ := fakeGit(t, okGit)
	write(t, filepath.Join(root, "plain", "notes.md"), "# notes\n")
	clone(t, filepath.Join(root, "one"), 2)
	before := listing(t, root)
	s := &scanner{git: git}

	res, err := s.scan(t.Context(), filepath.Join(root, "plain"), 0)
	if err != nil || res.Outcome != gen.RepoScanOutcomeNotARepository || len(res.Repos) != 0 {
		t.Fatalf("plain folder: %+v %v", res, err)
	}
	res, err = s.scan(t.Context(), filepath.Join(root, "one"), 0)
	if err != nil || res.Outcome != gen.RepoScanOutcomeRepository || len(res.Repos) != 1 || res.Repos[0].DocCount != 2 {
		t.Fatalf("repository: %+v %v", res, err)
	}
	if after := listing(t, root); !slices.Equal(before, after) {
		t.Fatalf("a scan changed the folder:\n%v\n%v", before, after)
	}
}

func listing(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, _ error) error {
		if fi, err := d.Info(); err == nil {
			out = append(out, p+" "+fi.ModTime().String())
		}
		return nil
	})
	return out
}

func TestScanGitProblemsAreReportedWithTheFix(t *testing.T) {
	root, _ := filepath.EvalSymlinks(t.TempDir())
	for _, n := range []string{"a", "b", "c"} {
		clone(t, filepath.Join(root, n), 1)
	}
	run := func(git string) *gen.RepoScanResult {
		res, err := (&scanner{git: git}).scan(t.Context(), root, 0)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}

	res := run(filepath.Join(t.TempDir(), "no-git-here"))
	if res.Git.State != gen.RepoScanGitStateMissing || res.Outcome != gen.RepoScanOutcomeGitMissing || len(res.Repos) != 0 {
		t.Fatalf("missing: %+v", res)
	}

	old, _ := fakeGit(t, `echo "git version 2.30.1 (Apple Git-130)"`)
	res = run(old)
	if res.Git.State != gen.RepoScanGitStateTooOld || res.Git.Version != "2.30.1" || res.Git.FixCommand != "brew install git" || len(res.Repos) != 3 {
		t.Fatalf("too old: %+v", res)
	}

	// dubious ownership: git refuses the folder; the answer carries the exact line, and git ran twice at most
	bad := filepath.Join(root, "a")
	dub, log := fakeGit(t, `case "$*" in *--version*) echo "git version 2.47.1";; *) echo "fatal: detected dubious ownership in repository at '`+bad+`'" >&2; exit 128;; esac`)
	res = run(dub)
	if res.Git.State != gen.RepoScanGitStateDubiousOwnership || res.Git.ProblemPath != bad ||
		res.Git.FixCommand != "git config --global --add safe.directory "+bad {
		t.Fatalf("dubious: %+v", res.Git)
	}
	if b, _ := os.ReadFile(log); strings.Count(string(b), "\n") > 2 {
		t.Fatalf("git ran more than once per scan:\n%s", b)
	}

	// a git that hangs is given up on after three seconds; the scan still answers
	hang, _ := fakeGit(t, `exec sleep 30`)
	if res = run(hang); res.Git.State != gen.RepoScanGitStateMissing {
		t.Fatalf("hung git: %+v", res.Git)
	}
}
