package gitingest

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport"
)

func commitAll(t *testing.T, dir, message string) core.ObjectID {
	t.Helper()
	testsupport.ScratchGit(t, dir, "add", "-A")
	testsupport.ScratchGit(t, dir, "-c", "user.name=T", "-c", "user.email=t@example.com", "commit", "-q", "-m", message)
	oid, err := core.ParseObjectID(strings.TrimSpace(testsupport.ScratchGit(t, dir, "rev-parse", "HEAD")))
	storetest.NoErr(t, err, "ParseObjectID")
	return oid
}

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, name)
	storetest.NoErr(t, os.MkdirAll(filepath.Dir(path), 0o750), "MkdirAll")
	storetest.NoErr(t, os.WriteFile(path, []byte(content), 0o600), "WriteFile")
}

func repeated(prefix string, n int) string {
	var b strings.Builder
	for i := range n {
		b.WriteString(prefix + strconv.Itoa(i) + "\n")
	}
	return b.String()
}

func repoState(t *testing.T, dir string) []string {
	t.Helper()
	var state []string
	storetest.NoErr(t, filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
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
	}), "WalkDir")
	return state
}

func commitFileRows(t *testing.T, e env, oid core.ObjectID) map[string]store.CommitFile {
	t.Helper()
	rows := map[string]store.CommitFile{}
	var cur store.Cursor
	for {
		page, next, err := e.r.CommitFiles(t.Context(), oid, store.Page{Cursor: cur, Limit: 500})
		storetest.NoErr(t, err, "CommitFiles")
		for _, f := range page {
			rows[f.Path.String()] = f
		}
		if next == "" {
			return rows
		}
		cur = next
	}
}

func lineStr(p *int) string {
	if p == nil {
		return "-"
	}
	return strconv.Itoa(*p)
}

// TestCommitFilesCountLinesOfUsedKindsOnly: the index stores line counts for knowledge, source, test, config and
// manifest files; a large log (kind other) is listed with its status and blobs and no counts, and a markdown file
// over the big-file threshold has none either. Markdown renames are still detected. The repository is left as it was.
func TestCommitFilesCountLinesOfUsedKindsOnly(t *testing.T) {
	dir := t.TempDir()
	testsupport.ScratchGit(t, dir, "init", "-q", "-b", "main")
	writeFile(t, dir, "docs/a.md", "# A\none\ntwo\n")
	writeFile(t, dir, "runs/log.jsonl", repeated(`{"event":`, 20000))
	writeFile(t, dir, "notes/huge.md", repeated("line ", 400000))
	writeFile(t, dir, "cmd/main.go", "package main\n\nfunc main() {}\n")
	commitAll(t, dir, "one")
	writeFile(t, dir, "docs/a.md", "# A\nONE\ntwo\nthree\nfour\n")
	writeFile(t, dir, "runs/log.jsonl", repeated(`{"event":`, 20000)+"more\n")
	writeFile(t, dir, "notes/huge.md", repeated("line ", 400000)+"tail\n")
	writeFile(t, dir, "cmd/main.go", "package main\n\nfunc main() {\n\tprintln(1)\n}\n")
	second := commitAll(t, dir, "two")
	testsupport.ScratchGit(t, dir, "mv", "docs/a.md", "docs/b.md")
	writeFile(t, dir, "docs/b.md", "# A\nONE\ntwo\nthree\nfour\nfive\n")
	third := commitAll(t, dir, "three")

	before := repoState(t, dir)
	e := setup(t, dir)
	storetest.NoErr(t, e.g.Ingest(t.Context()), "Ingest")

	rows := commitFileRows(t, e, second)
	for path, want := range map[string]string{"docs/a.md": "3/1", "cmd/main.go": "3/1", "notes/huge.md": "-/-", "runs/log.jsonl": "-/-"} {
		f, ok := rows[path]
		if !ok {
			t.Fatalf("%s is not listed in commit two: %v", path, rows)
		}
		if got := lineStr(f.LinesAdded) + "/" + lineStr(f.LinesDeleted); got != want {
			t.Errorf("%s: lines %s, want %s (kind %s)", path, got, want, f.Kind)
		}
	}
	logRow := rows["runs/log.jsonl"]
	if logRow.Kind != store.FileOther || logRow.Status != 'M' || logRow.Blob.IsZero() || logRow.OldBlob.IsZero() {
		t.Errorf("the log must be listed with kind, status and blobs: %+v", logRow)
	}
	if k := rows["docs/a.md"].Kind; k != store.FileKnowledge {
		t.Errorf("docs/a.md kind %s", k)
	}

	rename, ok := commitFileRows(t, e, third)["docs/b.md"]
	if !ok || rename.Status != 'R' || rename.OldPath.String() != "docs/a.md" || lineStr(rename.LinesAdded) != "1" || lineStr(rename.LinesDeleted) != "0" {
		t.Errorf("the markdown rename must be detected and counted against the old file: %+v", rename)
	}

	if after := repoState(t, dir); !slices.Equal(before, after) {
		t.Errorf("ingest changed the repository:\nbefore %v\nafter  %v", before, after)
	}
}

func TestCountsLinesKinds(t *testing.T) {
	for kind, want := range map[store.FileKind]bool{
		store.FileKnowledge: true, store.FileSource: true, store.FileTest: true, store.FileConfig: true,
		store.FileManifest: true, store.FileAsset: false, store.FileOther: false,
	} {
		if got := countsLines(kind); got != want {
			t.Errorf("countsLines(%s) = %v", kind, got)
		}
	}
}
