package plain

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/git/ignore"
)

type fakeVolumes struct {
	placeholders map[string]bool // absolute path → dataless
	offline      bool
}

func (v fakeVolumes) IsPlaceholder(p string) (bool, error) { return v.placeholders[p], nil }

func (v fakeVolumes) Availability(string) repo.Availability {
	if v.offline {
		return repo.OfflineVolume
	}
	return repo.Present
}

func put(t *testing.T, dir, rel, content string) {
	t.Helper()
	full := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func rp(t *testing.T, s string) core.RepoPath {
	t.Helper()
	p, err := core.ParseRepoPath(s)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func open(t *testing.T, dir string, opts Options) repo.Full {
	t.Helper()
	f, err := Open(t.Context(), dir, opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}

func statusPaths(t *testing.T, f repo.Full, dir string) []string {
	t.Helper()
	var out []string
	for e, err := range f.Status(t.Context(), dir) {
		if err != nil {
			t.Fatal(err)
		}
		if e.Kind != repo.StatusUntracked {
			t.Errorf("%s: kind %q, want untracked", e.Path, e.Kind)
		}
		out = append(out, e.Path.String())
	}
	return out
}

func TestFactsAndHistoryAreEmpty(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	put(t, dir, "a.md", "# a\n")
	f := open(t, dir, Options{})
	ctx := t.Context()
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}

	facts, err := f.Facts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if facts.WorktreeRoot != resolved || !IsPlain(facts) || facts.ObjectFormat != repo.SHA1 || !facts.RootCommit.IsZero() ||
		facts.Shallow || facts.PartialClone || facts.Sparse {
		t.Errorf("Facts = %+v", facts)
	}
	wts, err := f.Worktrees(ctx)
	if err != nil || len(wts) != 1 || wts[0].Path != resolved || !wts[0].Main || wts[0].Bare || wts[0].Detached {
		t.Errorf("Worktrees = %+v, %v", wts, err)
	}
	for _, err := range f.Refs(ctx) {
		t.Errorf("Refs must be empty (err %v)", err)
	}
	for _, err := range f.Commits(ctx, repo.Range{}) {
		t.Errorf("Commits must be empty (err %v)", err)
	}
	for _, err := range f.Diff(ctx, core.ObjectID{}, core.ObjectID{}) {
		t.Errorf("Diff must be empty (err %v)", err)
	}
	for _, err := range f.Tree(ctx, core.ObjectID{}) {
		t.Errorf("Tree must be empty (err %v)", err)
	}
	if b, av, err := f.ReadBlob(ctx, BlobOID([]byte("x"))); err != nil || av != repo.BlobUnavailable || b.Data != nil {
		t.Errorf("ReadBlob = %+v, %v, %v", b, av, err)
	}
	if base, ok, err := f.MergeBase(ctx, core.ObjectID{}, core.ObjectID{}); err != nil || ok || !base.IsZero() {
		t.Errorf("MergeBase = %v, %v, %v", base, ok, err)
	}
	if is, err := f.IsAncestor(ctx, core.ObjectID{}, core.ObjectID{}); err != nil || is {
		t.Errorf("IsAncestor = %v, %v", is, err)
	}
	if a, b, err := f.AheadBehind(ctx, core.ObjectID{}, core.ObjectID{}); err != nil || a != 0 || b != 0 {
		t.Errorf("AheadBehind = %d, %d, %v", a, b, err)
	}
}

func TestOpenErrors(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	put(t, dir, "file.md", "x")
	for name, p := range map[string]string{"empty": "", "missing": filepath.Join(dir, "nope"), "a file": filepath.Join(dir, "file.md")} {
		if f, err := Open(t.Context(), p, Options{}); err == nil {
			_ = f.Close()
			t.Errorf("%s: Open must fail", name)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if f, err := Open(ctx, dir, Options{}); !errors.Is(err, context.Canceled) {
		if err == nil {
			_ = f.Close()
		}
		t.Errorf("Open on a cancelled context: %v", err)
	}
}

func TestStatusListsNonIgnoredFilesInGitOrder(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	files := map[string]string{
		"README.md":              "# r\n",
		"a-b.md":                 "x",
		"a/x.md":                 "x",
		"a.md":                   "x",
		"docs/guide/intro.md":    "x",
		"docs/guide/.hidden.md":  "x",
		"notes/todo.txt":         "x",
		"build/out.md":           "x",
		"docs/guide/draft.md":    "x",
		"docs/guide/keep-me.tmp": "x",
		"docs/z.tmp":             "x",
		"src/main.go":            "package main\n",
		"ünï/çode.md":            "x",
		".gitignore":             "build/\n*.tmp\n!keep-me.tmp\ndocs/guide/draft.md\n",
		"docs/.gitignore":        "!z.tmp\n",
		"empty.md":               "",
	}
	for p, c := range files {
		put(t, dir, p, c)
	}
	f := open(t, dir, Options{})
	got := statusPaths(t, f, dir)

	if gitPath, err := exec.LookPath("git"); err == nil {
		// Compare with git itself, on the same folder. A repository is only made for the comparison, by the test.
		run := func(args ...string) []byte {
			cmd := exec.Command(gitPath, append( //nolint:gosec // G204: the git on PATH, fixed arguments.
				[]string{"-C", dir, "-c", "core.ignorecase=false", "-c", "core.quotepath=off"}, args...)...)
			cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "LC_ALL=C")
			out, err := cmd.Output()
			if err != nil {
				t.Fatalf("git %v: %v", args, err)
			}
			return out
		}
		run("init", "-q")
		want := strings.Split(strings.TrimRight(string(run("ls-files", "-z", "--others", "--exclude-standard")), "\x00"), "\x00")
		if !slices.Equal(got, want) {
			t.Errorf("Status differs from git ls-files --others --exclude-standard\n got: %q\nwant: %q", got, want)
		}
	} else if os.Getenv("PLUMB_REQUIRE_FIXTURES") == "1" {
		t.Fatal("git not found (PLUMB_REQUIRE_FIXTURES=1)")
	}

	for _, must := range []string{"README.md", "a/x.md", "docs/z.tmp", "docs/guide/keep-me.tmp", ".gitignore", "empty.md"} {
		if !slices.Contains(got, must) {
			t.Errorf("Status lacks %s: %q", must, got)
		}
	}
	for _, mustNot := range []string{"build/out.md", "docs/guide/draft.md"} {
		if slices.Contains(got, mustNot) {
			t.Errorf("Status lists ignored %s", mustNot)
		}
	}
	if !slices.IsSorted(got) {
		t.Errorf("Status is not in bytewise path order: %q", got)
	}
}

func TestStatusSkipsWhatSection102Excludes(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	put(t, dir, "ok.md", "# ok\n")
	put(t, dir, ".git/config", "[core]\n")
	put(t, dir, ".env", "TOKEN=1\n")
	put(t, dir, "k/server.pem", "-----BEGIN-----\n")
	put(t, dir, "k/readme.md", "x")
	put(t, dir, "img/logo.png", "\x89PNG\x00\x00")
	put(t, dir, "big.md", strings.Repeat("a", ignore.MaxKnowledgeSize+1))
	put(t, dir, "edge.md", strings.Repeat("a", ignore.MaxKnowledgeSize))
	put(t, dir, "weights.bin", "version https://git-lfs.github.com/spec/v1\noid sha256:ab\nsize 9\n")
	put(t, dir, "late-nul.md", strings.Repeat("a", ignore.BinaryWindow)+"\x00")
	put(t, dir, "plumb/.plumbignore", "*.draft\n")
	put(t, dir, "plumb/a.draft", "x")
	put(t, dir, "plumb/a.md", "x")
	put(t, dir, "clone/.git/HEAD", "ref: refs/heads/main\n")
	put(t, dir, "clone/README.md", "x")
	put(t, dir, "real/doc.md", "x")
	if err := os.Symlink("real/doc.md", filepath.Join(dir, "link.md")); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	if err := os.Symlink("real", filepath.Join(dir, "linkdir")); err != nil {
		t.Fatal(err)
	}
	f := open(t, dir, Options{})
	got := statusPaths(t, f, dir)
	want := []string{"edge.md", "k/readme.md", "late-nul.md", "ok.md", "plumb/.plumbignore", "plumb/a.md", "real/doc.md"}
	if !slices.Equal(got, want) {
		t.Errorf("Status = %q\nwant     %q", got, want)
	}
}

func TestStatusModesAndDatalessFiles(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	put(t, dir, "run.sh", "#!/bin/sh\n")
	put(t, dir, "plain.md", "x")
	put(t, dir, "cloud.md", "x")
	if err := os.Chmod(filepath.Join(dir, "run.sh"), 0o755); err != nil { //nolint:gosec // G302: the test needs the exec bit.
		t.Fatal(err)
	}
	// The dataless file cannot be opened at all: listing it proves Status never read it.
	if err := os.Chmod(filepath.Join(dir, "cloud.md"), 0); err != nil {
		t.Fatal(err)
	}
	resolved, _ := filepath.EvalSymlinks(dir)
	f := open(t, dir, Options{Volumes: fakeVolumes{placeholders: map[string]bool{filepath.Join(resolved, "cloud.md"): true}}})
	modes := map[string]repo.Mode{}
	for e, err := range f.Status(t.Context(), dir) {
		if err != nil {
			t.Fatal(err)
		}
		modes[e.Path.String()] = e.FileMode
	}
	if len(modes) != 3 || modes["run.sh"] != repo.ModeExecutable || modes["plain.md"] != repo.ModeFile || modes["cloud.md"] != repo.ModeFile {
		t.Errorf("modes = %v", modes)
	}
}

func TestStatusStopsEarlyAndOnCancel(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for _, n := range []string{"a", "b", "c", "d"} {
		put(t, dir, n+".md", "x")
	}
	f := open(t, dir, Options{})
	n := 0
	for _, err := range f.Status(t.Context(), dir) {
		if err != nil {
			t.Fatal(err)
		}
		if n++; n == 2 {
			break
		}
	}
	if n != 2 {
		t.Errorf("stopped after %d entries", n)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var last error
	for _, err := range f.Status(ctx, dir) {
		last = err
		cancel()
	}
	if !errors.Is(last, context.Canceled) {
		t.Errorf("a cancelled walk must end with the context error, got %v", last)
	}
}

func TestStatusRefusesOtherFolderAndOffline(t *testing.T) {
	t.Parallel()
	dir, other := t.TempDir(), t.TempDir()
	f := open(t, dir, Options{})
	for _, err := range f.Status(t.Context(), other) {
		if !errors.Is(err, ErrUnknownWorktree) {
			t.Errorf("err = %v, want ErrUnknownWorktree", err)
		}
	}
	off := open(t, dir, Options{Volumes: fakeVolumes{offline: true}})
	for _, err := range off.Status(t.Context(), dir) {
		if !errors.Is(err, ErrOffline) {
			t.Errorf("err = %v, want ErrOffline", err)
		}
	}
}

func TestReadFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	put(t, dir, "docs/a.md", "hello\n")
	put(t, dir, ".env", "TOKEN=1\n")
	put(t, dir, "cloud.md", "x")
	outside := t.TempDir()
	put(t, outside, "secret.md", "outside")
	if err := os.Symlink(filepath.Join(outside, "secret.md"), filepath.Join(dir, "escape.md")); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	resolved, _ := filepath.EvalSymlinks(dir)
	f := open(t, dir, Options{Volumes: fakeVolumes{placeholders: map[string]bool{filepath.Join(resolved, "cloud.md"): true}}})
	ctx := t.Context()

	data, av, err := f.ReadFile(ctx, dir, rp(t, "docs/a.md"))
	if err != nil || av != repo.Present || string(data) != "hello\n" {
		t.Fatalf("ReadFile = %q, %q, %v", data, av, err)
	}
	if got := BlobOID(data).String(); got != "ce013625030ba8dba906f756967f9e9ca394464a" {
		t.Errorf("BlobOID(hello\\n) = %s, want git's ce01362…", got)
	}
	if _, _, err := f.ReadFile(ctx, dir, rp(t, "nope.md")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing: %v", err)
	}
	if _, _, err := f.ReadFile(ctx, dir, rp(t, "docs")); !errors.Is(err, ErrNotRegular) {
		t.Errorf("directory: %v", err)
	}
	if _, _, err := f.ReadFile(ctx, dir, rp(t, ".env")); !errors.Is(err, ErrSecret) {
		t.Errorf("secret: %v", err)
	}
	if data, av, err := f.ReadFile(ctx, dir, rp(t, "cloud.md")); err != nil || av != repo.Dataless || data != nil {
		t.Errorf("dataless: %q %q %v", data, av, err)
	}
	if data, _, err := f.ReadFile(ctx, dir, rp(t, "escape.md")); err == nil {
		t.Errorf("a symlink out of the folder was read: %q", data)
	}
	if _, _, err := f.ReadFile(ctx, outside, rp(t, "secret.md")); !errors.Is(err, ErrUnknownWorktree) {
		t.Errorf("other folder: %v", err)
	}
	off := open(t, dir, Options{Volumes: fakeVolumes{offline: true}})
	if data, av, err := off.ReadFile(ctx, dir, rp(t, "docs/a.md")); err != nil || av != repo.OfflineVolume || data != nil {
		t.Errorf("offline: %q %q %v", data, av, err)
	}
}

func TestBlobOIDMatchesGitHashObject(t *testing.T) {
	t.Parallel()
	gitPath, err := exec.LookPath("git")
	if err != nil {
		if os.Getenv("PLUMB_REQUIRE_FIXTURES") == "1" {
			t.Fatal("git not found (PLUMB_REQUIRE_FIXTURES=1)")
		}
		t.Skip("git not found")
	}
	for _, content := range []string{"", "x", "# Title\n\nbody\n", strings.Repeat("é\x00\r\n", 1000)} {
		cmd := exec.Command(gitPath, "hash-object", "--stdin") //nolint:gosec // G204: the git on PATH, fixed arguments.
		cmd.Stdin = strings.NewReader(content)
		out, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		if got, want := BlobOID([]byte(content)).String(), strings.TrimSpace(string(out)); got != want {
			t.Errorf("BlobOID(%.20q) = %s, git hash-object = %s", content, got, want)
		}
	}
}

func TestIgnoredSeesEditsAndDirectories(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	put(t, dir, "build/out.md", "x")
	put(t, dir, "buildfile", "x")
	put(t, dir, "a.md", "x")
	f := open(t, dir, Options{})
	ctx := t.Context()
	paths := []core.RepoPath{rp(t, "build"), rp(t, "build/out.md"), rp(t, "buildfile"), rp(t, "a.md"), rp(t, ".git/HEAD"), rp(t, "x/.env")}

	got, err := f.Ignored(ctx, dir, paths)
	if err != nil || !slices.Equal(got, []bool{false, false, false, false, true, true}) {
		t.Fatalf("before any ignore file: %v, %v", got, err)
	}
	put(t, dir, ".gitignore", "build/\n")
	got, err = f.Ignored(ctx, dir, paths)
	if err != nil || !slices.Equal(got, []bool{true, true, false, false, true, true}) {
		t.Errorf("after .gitignore: %v, %v", got, err)
	}
	put(t, dir, ".plumbignore", "a.md\n!build/\n")
	got, err = f.Ignored(ctx, dir, paths)
	if err != nil || !slices.Equal(got, []bool{false, false, false, true, true, true}) {
		t.Errorf("after .plumbignore: %v, %v", got, err)
	}
	if _, err := f.Ignored(ctx, t.TempDir(), paths); !errors.Is(err, ErrUnknownWorktree) {
		t.Errorf("other folder: %v", err)
	}
	if got, err := f.Ignored(ctx, dir, nil); err != nil || len(got) != 0 {
		t.Errorf("no paths: %v %v", got, err)
	}
}

func TestFoldCaseOption(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	put(t, dir, ".gitignore", "Drafts/\n")
	put(t, dir, "drafts/a.md", "x")
	for fold, want := range map[bool]bool{false: false, true: true} {
		f := open(t, dir, Options{FoldCase: fold})
		got, err := f.Ignored(t.Context(), dir, []core.RepoPath{rp(t, "drafts/a.md")})
		if err != nil || got[0] != want {
			t.Errorf("FoldCase=%v: %v, %v", fold, got, err)
		}
	}
}

func TestClose(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	put(t, dir, "a.md", "x")
	f, err := Open(t.Context(), dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Errorf("second Close: %v", err)
	}
	if _, err := f.Facts(t.Context()); !errors.Is(err, ErrClosed) {
		t.Errorf("Facts after Close: %v", err)
	}
	for _, err := range f.Status(t.Context(), dir) {
		if !errors.Is(err, ErrClosed) {
			t.Errorf("Status after Close: %v", err)
		}
	}
	if _, _, err := f.ReadFile(t.Context(), dir, rp(t, "a.md")); !errors.Is(err, ErrClosed) {
		t.Errorf("ReadFile after Close: %v", err)
	}
}

// snapshot records every entry under dir: name, mode, size, modification time and content.
func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		desc := info.Mode().String() + " " + info.ModTime().String()
		if info.Mode().IsRegular() {
			b, err := os.ReadFile(p) //nolint:gosec // G304: the test sandbox.
			if err != nil {
				return err
			}
			desc += " " + string(bytes.Clone(b))
		}
		out[rel] = desc
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestNeverWritesTheFolder(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	put(t, dir, "a.md", "# a\n")
	put(t, dir, "sub/b.md", "b")
	put(t, dir, ".gitignore", "*.tmp\n")
	put(t, dir, "sub/c.tmp", "c")
	before := snapshot(t, dir)

	f := open(t, dir, Options{})
	ctx := t.Context()
	_, _ = f.Facts(ctx)
	_, _ = f.Worktrees(ctx)
	for _, err := range f.Status(ctx, dir) {
		if err != nil {
			t.Error(err)
		}
	}
	_, _ = f.Ignored(ctx, dir, []core.RepoPath{rp(t, "sub/c.tmp"), rp(t, "a.md")})
	_, _, _ = f.ReadFile(ctx, dir, rp(t, "a.md"))
	_, _, _ = f.ReadFile(ctx, dir, rp(t, "missing.md"))
	for _, err := range f.Commits(ctx, repo.Range{}) {
		t.Error(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	after := snapshot(t, dir)
	if len(before) != len(after) {
		t.Errorf("entries changed: %d before, %d after", len(before), len(after))
	}
	for k, v := range before {
		if after[k] != v {
			t.Errorf("%s changed", k)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf(".git was created: %v", err)
	}
}
