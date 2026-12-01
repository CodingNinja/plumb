package datadir

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteBriefingAtomicReplaceAndMode(t *testing.T) {
	base := t.TempDir()
	for _, text := range []string{"one\n", "two\n"} {
		name, err := WriteBriefing(base, "repo-1", "branch-abc", text)
		if err != nil || name != "repo-1@branch-abc.txt" {
			t.Fatalf("WriteBriefing = %q, %v", name, err)
		}
	}
	p := filepath.Join(base, BriefingDir, "repo-1@branch-abc.txt")
	b, err := os.ReadFile(p)
	if err != nil || string(b) != "two\n" {
		t.Fatalf("content %q, %v", b, err)
	}
	if st, _ := os.Stat(p); st.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", st.Mode())
	}
	ents, _ := os.ReadDir(filepath.Join(base, BriefingDir))
	if len(ents) != 1 {
		t.Fatalf("temp files left behind: %v", ents)
	}
}

func TestNothingWrittenOutsideTheDataDir(t *testing.T) {
	parent := t.TempDir()
	base := filepath.Join(parent, "data")
	if err := os.Mkdir(base, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"../x", "a/b", "..", "", "a b"} {
		if _, err := WriteBriefing(base, bad, "s", "x"); err == nil {
			t.Errorf("repo %q accepted", bad)
		}
		if _, err := WriteBriefing(base, "r", bad, "x"); err == nil {
			t.Errorf("snapshot %q accepted", bad)
		}
	}
	if err := UpdateIndex(base, map[string]string{"/r": "../../evil.txt"}); err == nil {
		t.Error("index entry escaping the directory accepted")
	}
	ents, _ := os.ReadDir(parent)
	if len(ents) != 1 {
		t.Fatalf("something appeared next to the data dir: %v", ents)
	}
}

func TestUpdateIndex(t *testing.T) {
	base := t.TempDir()
	if err := UpdateIndex(base, map[string]string{"/work/a": "r@s.txt", "/work/b": "r@t.txt"}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(base, BriefingDir, IndexName))
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != `{"/work/a":"r@s.txt","/work/b":"r@t.txt"}` {
		t.Fatalf("index = %s", b)
	}
}

func TestUpdateIndexReplacesAndAcceptsEmpty(t *testing.T) {
	base := t.TempDir()
	if err := UpdateIndex(base, map[string]string{"/a": "r@s.txt"}); err != nil {
		t.Fatal(err)
	}
	if err := UpdateIndex(base, nil); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(base, BriefingDir, IndexName)
	b, _ := os.ReadFile(p)
	if string(b) != "{}" {
		t.Fatalf("index = %s", b)
	}
	if st, _ := os.Stat(p); st.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", st.Mode())
	}
	ents, _ := os.ReadDir(filepath.Join(base, BriefingDir))
	if len(ents) != 1 {
		t.Fatalf("leftovers: %v", ents)
	}
}

func TestUpdateIndexRejectsBadEntriesWithoutWriting(t *testing.T) {
	base := t.TempDir()
	for _, bad := range []map[string]string{
		{"": "r@s.txt"},
		{"/a": "r.txt"},
		{"/a": "r@s.json"},
		{"/a": "a/b@s.txt"},
		{"/a": "../r@s.txt"},
		{"/a": ""},
		{"/ok": "r@s.txt", "/a": "bad"},
	} {
		if err := UpdateIndex(base, bad); !errors.Is(err, ErrName) {
			t.Errorf("%v: err = %v", bad, err)
		}
	}
	if _, err := os.Stat(filepath.Join(base, BriefingDir)); err == nil {
		t.Error("a rejected index created the directory")
	}
}

func TestIndexIsDeterministic(t *testing.T) {
	base := t.TempDir()
	m := map[string]string{}
	for i := range 30 {
		m[fmt.Sprintf("/w/%02d", i)] = fmt.Sprintf("r@s%02d.txt", i)
	}
	var first []byte
	for range 5 {
		if err := UpdateIndex(base, m); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(filepath.Join(base, BriefingDir, IndexName))
		if first == nil {
			first = b
		} else if string(first) != string(b) {
			t.Fatal("index bytes differ between writes")
		}
	}
}

func TestBriefingFileName(t *testing.T) {
	if n, err := BriefingFileName("r.1_x", "branch-1"); err != nil || n != "r.1_x@branch-1.txt" {
		t.Fatalf("%q %v", n, err)
	}
	long := make([]byte, 121)
	for i := range long {
		long[i] = 'a'
	}
	for _, bad := range [][2]string{{".", "s"}, {"r", ".."}, {string(long), "s"}, {"r", "s@t"}, {"r\n", "s"}, {"é", "s"}} {
		if _, err := BriefingFileName(bad[0], bad[1]); !errors.Is(err, ErrName) {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestRemoveBriefing(t *testing.T) {
	base := t.TempDir()
	if err := RemoveBriefing(base, "r", "s"); err != nil {
		t.Fatalf("missing file is not an error: %v", err)
	}
	if _, err := WriteBriefing(base, "r", "s", "x"); err != nil {
		t.Fatal(err)
	}
	if _, err := WriteBriefing(base, "r", "t", "y"); err != nil {
		t.Fatal(err)
	}
	if err := RemoveBriefing(base, "r", "s"); err != nil {
		t.Fatal(err)
	}
	ents, _ := os.ReadDir(filepath.Join(base, BriefingDir))
	if len(ents) != 1 || ents[0].Name() != "r@t.txt" {
		t.Fatalf("%v", ents)
	}
	if err := RemoveBriefing(base, "../r", "s"); !errors.Is(err, ErrName) {
		t.Fatalf("err = %v", err)
	}
}

func TestDataDirErrors(t *testing.T) {
	if _, err := WriteBriefing("", "r", "s", "x"); err == nil {
		t.Error("empty data dir accepted")
	}
	if _, err := WriteBriefing(filepath.Join(t.TempDir(), "missing"), "r", "s", "x"); err == nil {
		t.Error("a missing data directory must not be created")
	}
}

func TestSymlinkCannotEscapeDataDir(t *testing.T) {
	parent := t.TempDir()
	base := filepath.Join(parent, "data")
	outside := filepath.Join(parent, "outside")
	for _, d := range []string{base, outside, filepath.Join(base, "run")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(outside, filepath.Join(base, BriefingDir)); err != nil {
		t.Fatal(err)
	}
	if _, err := WriteBriefing(base, "r", "s", "secret"); err == nil {
		t.Error("write through an escaping symlink succeeded")
	}
	if ents, _ := os.ReadDir(outside); len(ents) != 0 {
		t.Fatalf("files written outside the data dir: %v", ents)
	}
}

func TestEmptyAndLargeText(t *testing.T) {
	base := t.TempDir()
	big := strings.Repeat("x", 1<<20)
	for _, text := range []string{"", big} {
		if _, err := WriteBriefing(base, "r", "s", text); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(filepath.Join(base, BriefingDir, "r@s.txt"))
		if string(b) != text {
			t.Fatalf("round trip failed for %d bytes", len(text))
		}
	}
}

func TestReplaceRepoIndexKeepsOtherRepositories(t *testing.T) {
	root := t.TempDir()
	if err := ReplaceRepoIndex(root, "r1", map[string]string{"/a": "r1@s1.txt", "/b": "r1@s2.txt"}); err != nil {
		t.Fatal(err)
	}
	if err := ReplaceRepoIndex(root, "r2", map[string]string{"/c": "r2@s1.txt"}); err != nil {
		t.Fatal(err)
	}
	// r1 drops /b and gains /d; r2 stays.
	if err := ReplaceRepoIndex(root, "r1", map[string]string{"/a": "r1@s1.txt", "/d": "r1@s3.txt"}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(root, BriefingDir, IndexName)) //nolint:gosec // G304: under t.TempDir
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]string
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"/a": "r1@s1.txt", "/d": "r1@s3.txt", "/c": "r2@s1.txt"}
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("got %v want %v", got, want)
		}
	}
	if err := ReplaceRepoIndex(root, "r1", map[string]string{"/x": "r2@s1.txt"}); err == nil {
		t.Fatal("an entry of another repository must be refused")
	}
}

func TestWriteReposSortsDedupesAndSkipsAnUnchangedList(t *testing.T) {
	base := t.TempDir()
	changed, err := WriteRepos(base, []string{"/b/wt", "/a", "", "/b/wt/", "/a"})
	if err != nil || !changed {
		t.Fatalf("first write: %v %v", changed, err)
	}
	p := filepath.Join(base, ReposName)
	b, err := os.ReadFile(p) //nolint:gosec // G304: under t.TempDir
	if err != nil || string(b) != `["/a","/b/wt"]` {
		t.Fatalf("content %q, %v", b, err)
	}
	if st, _ := os.Stat(p); st.Mode().Perm() != fileMode {
		t.Fatalf("mode %v", st.Mode())
	}
	if changed, err := WriteRepos(base, []string{"/a", "/b/wt"}); err != nil || changed {
		t.Fatalf("same list: %v %v", changed, err)
	}
	if changed, err := WriteRepos(base, nil); err != nil || !changed {
		t.Fatalf("empty list: %v %v", changed, err)
	}
	if b, _ := os.ReadFile(p); string(b) != "[]" { //nolint:gosec // G304: under t.TempDir
		t.Fatalf("empty list written as %q", b)
	}
	ents, _ := os.ReadDir(filepath.Dir(p))
	if len(ents) != 1 {
		t.Fatalf("temporary files left behind: %v", ents)
	}
	if _, err := WriteRepos("", nil); err == nil {
		t.Fatal("no data directory must fail")
	}
}
