package history

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/testsupport"
)

// countFixture is a repository built in a temp dir: a markdown file edited then renamed, a log that is large but
// not a used kind, a markdown file over BigFileBytes, and a file whose name is full of pathspec magic.
type countFixture struct {
	dir                     string
	c1, c2, c3              string
	bigLog, bigDoc, magicMD string
}

func commit(t *testing.T, dir, message string) string {
	t.Helper()
	testsupport.ScratchGit(t, dir, "add", "-A")
	testsupport.ScratchGit(t, dir, "-c", "user.name=T", "-c", "user.email=t@example.com", "commit", "-q", "-m", message)
	return strings.TrimSpace(testsupport.ScratchGit(t, dir, "rev-parse", "HEAD"))
}

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func manyLines(prefix string, n int) string {
	var b strings.Builder
	for i := range n {
		b.WriteString(prefix + strconv.Itoa(i) + "\n")
	}
	return b.String()
}

func newCountFixture(t *testing.T) countFixture {
	t.Helper()
	dir := t.TempDir()
	testsupport.ScratchGit(t, dir, "init", "-q", "-b", "main")
	f := countFixture{dir: dir, bigLog: "runs/log.jsonl", bigDoc: "notes/huge.md", magicMD: "docs/[a]*:b.md"}
	write(t, dir, "docs/a.md", "# A\none\ntwo\n")
	write(t, dir, f.bigLog, manyLines(`{"event":`, 20000))
	write(t, dir, f.bigDoc, manyLines("line ", 400000)) // about 4 MiB
	write(t, dir, f.magicMD, "x\n")
	f.c1 = commit(t, dir, "one")
	write(t, dir, "docs/a.md", "# A\nONE\ntwo\nthree\nfour\n")
	write(t, dir, f.bigLog, manyLines(`{"event":`, 20000)+`{"event":"more"}`+"\n")
	write(t, dir, f.bigDoc, manyLines("line ", 400000)+"tail\n")
	write(t, dir, f.magicMD, "x\ny\n")
	f.c2 = commit(t, dir, "two")
	testsupport.ScratchGit(t, dir, "mv", "docs/a.md", "docs/b.md")
	write(t, dir, "docs/b.md", "# A\nONE\ntwo\nthree\nfour\nfive\n")
	f.c3 = commit(t, dir, "three")
	return f
}

// treeState lists every file under dir (the .git directory included) with its size and modification time.
func treeState(t *testing.T, dir string) []string {
	t.Helper()
	var state []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		state = append(state, rel+" "+strconv.FormatInt(info.Size(), 10)+" "+info.ModTime().String())
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return state
}

func change(path string) repo.FileChange {
	p, err := core.ParseRepoPath(path)
	if err != nil {
		panic(err)
	}
	return repo.FileChange{Path: p}
}

func countOf(files []repo.FileChange, path string) (repo.FileChange, bool) {
	for _, f := range files {
		if f.Path.String() == path {
			return f, true
		}
	}
	return repo.FileChange{}, false
}

func intStr(p *int) string {
	if p == nil {
		return "-"
	}
	return strconv.Itoa(*p)
}

func TestLineCounterCountsOnlyTheNamedFiles(t *testing.T) {
	f := newCountFixture(t)
	before := treeState(t, f.dir)
	run := newRunner(t)

	// The walk lists every changed file, the big log included, with status and blobs but no counts.
	entries := collect(t, NewWalker(run, factsFor(f.dir, "refs/heads/main", false)).ColdWalk(t.Context()))
	byOID := map[string]Entry{}
	for _, e := range entries {
		byOID[e.Commit.OID.String()] = e
	}
	logChange, ok := countOf(byOID[f.c2].Files, f.bigLog)
	if !ok || logChange.Status != repo.Modified || logChange.Blob.IsZero() || logChange.OldBlob.IsZero() {
		t.Fatalf("the big log should be listed with status and blobs: %+v", logChange)
	}
	for _, e := range entries {
		for _, fc := range e.Files {
			if fc.LinesAdded != nil || fc.LinesDeleted != nil {
				t.Fatalf("the walk must carry no counts: %+v", fc)
			}
		}
	}
	rename, ok := countOf(byOID[f.c3].Files, "docs/b.md")
	if !ok || rename.Status != repo.Renamed || rename.OldPath.String() != "docs/a.md" {
		t.Fatalf("the markdown rename must still be detected: %+v", rename)
	}

	skipLog := []core.RepoPath{change(f.bigLog).Path}
	wanted := []CommitChanges{
		{Commit: mustOID(t, f.c1), Skip: skipLog},
		{Commit: mustOID(t, f.c2), Skip: skipLog},
		{Commit: mustOID(t, f.c3)},
	}
	got, err := NewLineCounter(run, f.dir, false).Count(t.Context(), wanted)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("counts for %d commits, want 3: %+v", len(got), got)
	}
	type want struct{ commit, path, added, deleted string }
	for _, w := range []want{
		{f.c1, "docs/a.md", "3", "0"}, // the root commit: --root
		{f.c2, "docs/a.md", "3", "1"},
		{f.c2, f.bigDoc, "-", "-"}, // over BigFileBytes: counted as binary, never read
		{f.c2, f.magicMD, "1", "0"},
		{f.c3, "docs/b.md", "1", "0"}, // counted against the old path
	} {
		fc, ok := countOf(got[mustOID(t, w.commit)], w.path)
		if !ok || intStr(fc.LinesAdded) != w.added || intStr(fc.LinesDeleted) != w.deleted {
			t.Errorf("%s %s: got %s/%s (found %v), want %s/%s", w.commit[:7], w.path, intStr(fc.LinesAdded), intStr(fc.LinesDeleted), ok, w.added, w.deleted)
		}
	}
	// The skipped log is reported as binary, not counted; counted without the skip, git does diff it.
	if fc, ok := countOf(got[mustOID(t, f.c2)], f.bigLog); !ok || fc.LinesAdded != nil || fc.LinesDeleted != nil {
		t.Errorf("a skipped file must come back uncounted: %+v (found %v)", fc, ok)
	}
	unskipped, err := NewLineCounter(run, f.dir, false).Count(t.Context(), []CommitChanges{{Commit: mustOID(t, f.c2)}})
	if err != nil {
		t.Fatal(err)
	}
	if fc, _ := countOf(unskipped[mustOID(t, f.c2)], f.bigLog); intStr(fc.LinesAdded) != "1" {
		t.Errorf("without the skip the log would be counted: %+v", fc)
	}
	if after := treeState(t, f.dir); !slices.Equal(before, after) {
		t.Errorf("the repository changed while it was read:\nbefore %v\nafter  %v", before, after)
	}
}

func TestLineCounterSkipsLargeAndAwkwardPathLists(t *testing.T) {
	dir := t.TempDir()
	testsupport.ScratchGit(t, dir, "init", "-q", "-b", "main")
	var skip []core.RepoPath
	for i := range maxSkipPaths + 7 {
		name := "data/n" + strconv.Itoa(i) + ".bin"
		write(t, dir, name, "a\nb\n")
		skip = append(skip, change(name).Path)
	}
	write(t, dir, "docs/a.md", "a\nb\n")
	write(t, dir, "docs/odd name \"q\" [x]\\*.md", "a\nb\n")
	oid := commit(t, dir, "many")
	got, err := NewLineCounter(newRunner(t), dir, false).Count(t.Context(), []CommitChanges{{Commit: mustOID(t, oid), Skip: skip}})
	if err != nil {
		t.Fatal(err)
	}
	files := got[mustOID(t, oid)]
	if len(files) != len(skip)+2 {
		t.Fatalf("%d files reported, want %d", len(files), len(skip)+2)
	}
	for _, f := range files {
		counted := strings.HasPrefix(f.Path.String(), "docs/")
		if counted != (f.LinesAdded != nil) || (counted && intStr(f.LinesAdded) != "2") {
			t.Fatalf("%s: %s/%s", f.Path, intStr(f.LinesAdded), intStr(f.LinesDeleted))
		}
	}
}

func TestLineCounterCountsNothingInAPartialClone(t *testing.T) {
	f := newCountFixture(t)
	got, err := NewLineCounter(newRunner(t), f.dir, true).Count(t.Context(), []CommitChanges{{Commit: mustOID(t, f.c2)}})
	if err != nil || got != nil {
		t.Fatalf("a partial clone counts nothing: %v, %v", got, err)
	}
}

// TestWalkFilesEqualPerCommitDiff: the files the walk reads for every commit equal what Changes(first parent,
// commit) gives: a root commit, a markdown rename with edits, a merge (first parent only), an empty commit, a
// deletion, a mode change, in normal and tree-only mode.
func TestWalkFilesEqualPerCommitDiff(t *testing.T) {
	f := newCountFixture(t) // root, edit, rename
	dir := f.dir
	testsupport.ScratchGit(t, dir, "switch", "-q", "-c", "side")
	write(t, dir, "side.md", "side\n")
	write(t, dir, "docs/b.md", "# A\nONE\ntwo\nthree\nfour\nfive\nsix\n")
	commit(t, dir, "side work")
	testsupport.ScratchGit(t, dir, "switch", "-q", "main")
	write(t, dir, "main.md", "main\n")
	testsupport.ScratchGit(t, dir, "rm", "-q", f.bigLog)
	commit(t, dir, "main work")
	testsupport.ScratchGit(t, dir, "-c", "user.name=T", "-c", "user.email=t@example.com", "merge", "-q", "--no-ff", "-m", "merge", "side")
	testsupport.ScratchGit(t, dir, "-c", "user.name=T", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "empty")
	if err := os.Chmod(filepath.Join(dir, "main.md"), 0o700); err != nil { //nolint:gosec // G302: the test needs an executable file to change the mode
		t.Fatal(err)
	}
	commit(t, dir, "mode change")

	run := newRunner(t)
	all := lines(t, dir, "rev-list", "--topo-order", "main")
	if len(all) < 7 {
		t.Fatalf("fixture has %d commits", len(all))
	}
	empty := strings.TrimSpace(testsupport.ScratchGit(t, dir, "hash-object", "-t", "tree", "/dev/null"))
	for _, treeOnly := range []bool{false, true} {
		differ := NewTreeDiffer(run, dir, treeOnly)
		batched := map[core.ObjectID][]repo.FileChange{}
		for _, e := range collect(t, NewWalker(run, factsFor(dir, "refs/heads/main", treeOnly)).ColdWalk(t.Context())) {
			batched[e.Commit.OID] = e.Files
		}
		renames, merges := 0, 0
		for _, h := range all {
			base := empty
			if parents := strings.Fields(testsupport.ScratchGit(t, dir, "log", "-1", "--format=%P", h)); len(parents) > 0 {
				base = parents[0]
				if len(parents) > 1 {
					merges++
				}
			}
			want, err := differ.Diff(t.Context(), base, h)
			if err != nil {
				t.Fatal(err)
			}
			got := batched[mustOID(t, h)]
			if len(got) != len(want) {
				t.Fatalf("treeOnly=%v %s: %d changes from the walk, %d per commit", treeOnly, h, len(got), len(want))
			}
			for i := range want {
				if got[i] != want[i] {
					t.Fatalf("treeOnly=%v %s: change %d walk %+v, per commit %+v", treeOnly, h, i, got[i], want[i])
				}
				if want[i].Status == repo.Renamed {
					renames++
				}
			}
		}
		if merges != 1 || (!treeOnly && renames == 0) || (treeOnly && renames != 0) {
			t.Fatalf("treeOnly=%v: fixture covers %d merges and %d renames", treeOnly, merges, renames)
		}
	}
}
