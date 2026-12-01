package reposource

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/testsupport"
)

const (
	oidA = "1111111111111111111111111111111111111111"
	oidB = "2222222222222222222222222222222222222222"
)

func TestPorcelainParser(t *testing.T) {
	// Two commits; the second group reuses commit A's filename; content that looks like a header stays content.
	records := []string{
		oidA + " 1 1 2", "author X", "filename old/name.md", "\t" + oidB + " 9 9",
		oidA + " 2 2", "\t",
		oidB + " 7 3 1", "author Y", "filename new.md", "\tplain",
	}
	p := &porcelain{files: map[core.ObjectID]core.RepoPath{}}
	var got []repo.BlameLine
	for _, r := range records {
		line, done, err := p.feed([]byte(r))
		if err != nil {
			t.Fatal(err)
		}
		if done {
			got = append(got, line)
		}
	}
	if err := p.finish(); err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d lines", len(got))
	}
	if got[1].OrigPath.String() != "old/name.md" || got[1].Line != 2 || got[1].OrigLine != 2 {
		t.Fatalf("line 2: %+v", got[1])
	}
	if got[2].Line != 3 || got[2].OrigLine != 7 || got[2].OrigPath.String() != "new.md" || got[2].Commit.String() != oidB {
		t.Fatalf("line 3: %+v", got[2])
	}
	if _, _, err := p.feed([]byte("garbage")); err == nil {
		t.Fatal("garbage header accepted")
	}
}

func TestBlameTelltale(t *testing.T) {
	root := testsupport.Sandbox(t, "small", "telltale")
	dir := filepath.Join(root, "telltale")
	src, _ := open(t, dir, nil)
	blamer, ok := src.(repo.Blamer)
	if !ok {
		t.Fatal("source is not a Blamer")
	}
	var head core.ObjectID
	for c, err := range src.Commits(t.Context(), repo.Range{}) {
		if err != nil {
			t.Fatal(err)
		}
		head = c.OID
		break
	}
	facts, _ := src.Facts(t.Context())
	data, err := os.ReadFile(filepath.Join(facts.WorktreeRoot, "README.md")) //nolint:gosec // G304: the sandbox file.
	if err != nil {
		t.Skip("fixture has no README.md")
	}
	want := strings.Count(string(data), "\n")
	name := mustPath(t, "README.md")
	n := 0
	for l, err := range blamer.Blame(t.Context(), head, name, repo.LineRange{}) {
		if err != nil {
			t.Fatal(err)
		}
		n++
		if l.Line != n || l.Commit.IsZero() || l.OrigPath.IsZero() {
			t.Fatalf("line %d: %+v", n, l)
		}
	}
	if n != want {
		t.Fatalf("blamed %d lines, file has %d", n, want)
	}
	if want >= 2 {
		var lines []int
		for l, err := range blamer.Blame(t.Context(), head, name, repo.LineRange{Start: 2, End: 2}) {
			if err != nil {
				t.Fatal(err)
			}
			lines = append(lines, l.Line)
		}
		if len(lines) != 1 || lines[0] != 2 {
			t.Fatalf("range 2-2 gave %v", lines)
		}
	}
	// Early stop ends git; a missing path is fs.ErrNotExist; a bad range is refused.
	for range blamer.Blame(t.Context(), head, name, repo.LineRange{}) {
		break
	}
	for _, err := range blamer.Blame(t.Context(), head, mustPath(t, "no/such.md"), repo.LineRange{}) {
		if !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("missing path: %v", err)
		}
	}
	for _, err := range blamer.Blame(t.Context(), head, name, repo.LineRange{Start: 3, End: 1}) {
		if err == nil {
			t.Fatal("bad range accepted")
		}
	}
}

func TestBlamePartialCloneUnavailableNeverFetches(t *testing.T) {
	root := testsupport.Sandbox(t, "edge", "partialClone", "partialClone-origin")
	clone := filepath.Join(root, "partialClone")
	log := testsupport.InstallLoggingPromisor(t, clone, filepath.Join(root, "partialClone-origin"))
	src, _ := open(t, clone, nil)
	blamer := src.(repo.Blamer)
	unavailable := 0
	for c, err := range src.Commits(t.Context(), repo.Range{}) {
		if err != nil {
			t.Fatal(err)
		}
		for e, err := range src.Tree(t.Context(), c.Tree) {
			if err != nil {
				t.Fatal(err)
			}
			if e.Blob.IsZero() {
				continue
			}
			if _, avail, _ := src.ReadBlob(t.Context(), e.Blob); avail != repo.BlobUnavailable {
				continue
			}
			for _, err := range blamer.Blame(t.Context(), c.OID, e.Path, repo.LineRange{}) {
				if !errors.Is(err, ErrBlameUnavailable) {
					t.Fatalf("%s:%s: %v", c.OID, e.Path, err)
				}
				unavailable++
			}
			if unavailable >= 3 {
				break
			}
		}
		if unavailable >= 3 {
			break
		}
	}
	if unavailable == 0 {
		t.Fatal("no missing blob found")
	}
	if data, err := os.ReadFile(log); err == nil && len(data) != 0 { //nolint:gosec // G304: the sandbox log.
		t.Fatalf("promisor was contacted:\n%s", data)
	}
}
