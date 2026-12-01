package ignore

import (
	"io/fs"
	"testing"
	"testing/fstest"
)

func fsOf(files map[string]string) fstest.MapFS {
	m := fstest.MapFS{}
	for name, content := range files {
		m[name] = &fstest.MapFile{Data: []byte(content)}
	}
	return m
}

func TestMatcherBasics(t *testing.T) {
	t.Parallel()
	m := New(fsOf(map[string]string{
		".gitignore":         "*.log\n!keep.log\nbuild/\n/top.txt\n",
		"sub/.gitignore":     "*.md\n!/readme.md\n",
		"sub/x/.plumbignore": "only-here\n",
	}), Options{})
	cases := []struct {
		path  string
		isDir bool
		want  bool
	}{
		{"a.log", false, true},
		{"keep.log", false, false},
		{"deep/a.log", false, true},
		{"build", true, true},
		{"build", false, false}, // dir-only pattern: a file called build stays
		{"build/out.o", false, true},
		{"top.txt", false, true},
		{"sub/top.txt", false, false},
		{"sub/a.md", false, true},
		{"sub/readme.md", false, false},
		{"sub/x/readme.md", false, true},
		{"sub/x/only-here", false, true},
		{"sub/only-here", false, false},
		{"other/only-here", false, false},
		{"notes.md", false, false},
	}
	for _, c := range cases {
		if got := m.Ignored(c.path, c.isDir); got != c.want {
			t.Errorf("Ignored(%q, dir=%v) = %v, want %v", c.path, c.isDir, got, c.want)
		}
	}
}

func TestMatcherPlumbignoreWinsInSameDir(t *testing.T) {
	t.Parallel()
	m := New(fsOf(map[string]string{
		".gitignore":   "*.tmp\n",
		".plumbignore": "!keep.tmp\nsecret-notes/\n",
	}), Options{})
	if m.Ignored("keep.tmp", false) {
		t.Error(".plumbignore negation must override .gitignore")
	}
	if !m.Ignored("a.tmp", false) || !m.Ignored("secret-notes/a.md", false) {
		t.Error("rules of both files apply")
	}
}

func TestMatcherCannotReincludeUnderIgnoredDir(t *testing.T) {
	t.Parallel()
	m := New(fsOf(map[string]string{".gitignore": "vendor/\n!vendor/keep.md\nlogs/*\n!logs/keep.md\n"}), Options{})
	if !m.Ignored("vendor/keep.md", false) {
		t.Error("a negation cannot re-include below an ignored directory")
	}
	if m.Ignored("logs/keep.md", false) || !m.Ignored("logs/other.md", false) {
		t.Error("logs/* ignores the entries, not the directory, so a negation re-includes")
	}
}

func TestMatcherIgnoreFileInsideIgnoredDirIsMoot(t *testing.T) {
	t.Parallel()
	m := New(fsOf(map[string]string{".gitignore": "gen/\n", "gen/.gitignore": "!*.md\n"}), Options{})
	if !m.Ignored("gen/a.md", false) {
		t.Error("an ignore file inside an ignored directory cannot re-include")
	}
}

func TestMatcherBuiltin(t *testing.T) {
	t.Parallel()
	m := New(fsOf(map[string]string{".gitignore": "!.env\n!*.pem\n"}), Options{})
	for _, p := range []string{".git/config", "a/.git/HEAD", ".env", "app/.env.local", "k/server.PEM", "id_rsa.pub", "x/credentials-prod.json"} {
		if !m.Ignored(p, false) {
			t.Errorf("%s must be always ignored", p)
		}
	}
	for _, p := range []string{".env.example", "notes.md", "gitignore.md", ".github/x.md", "keys/readme.md", "credentials.md"} {
		if m.Ignored(p, false) {
			t.Errorf("%s must not be ignored", p)
		}
	}
	if m.Ignored("a.key", true) {
		t.Error("secret names apply to files only, not directories")
	}
	off := New(fsOf(nil), Options{NoBuiltin: true})
	if off.Ignored(".env", false) || off.Ignored(".git/x", false) {
		t.Error("NoBuiltin leaves git's rules alone")
	}
}

func TestMatcherFoldCase(t *testing.T) {
	t.Parallel()
	files := map[string]string{".gitignore": "Drafts/\n*.TMP\n"}
	if New(fsOf(files), Options{}).Ignored("drafts/a.md", false) {
		t.Error("case-sensitive by default")
	}
	m := New(fsOf(files), Options{FoldCase: true})
	if !m.Ignored("drafts/a.md", false) || !m.Ignored("x.tmp", false) {
		t.Error("FoldCase must fold")
	}
}

func TestMatcherRefreshSeesEdits(t *testing.T) {
	t.Parallel()
	fsys := fsOf(map[string]string{".gitignore": "a.md\n"})
	m := New(fsys, Options{})
	if !m.Ignored("a.md", false) || m.Ignored("b.md", false) {
		t.Fatal("initial rules")
	}
	fsys[".gitignore"] = &fstest.MapFile{Data: []byte("b.md\nlonger\n")}
	if !m.Ignored("a.md", false) {
		t.Error("without Refresh the cache is used")
	}
	m.Refresh()
	if m.Ignored("a.md", false) || !m.Ignored("b.md", false) {
		t.Error("after Refresh the edited file is read")
	}
	delete(fsys, ".gitignore")
	m.Refresh()
	if m.Ignored("b.md", false) {
		t.Error("a deleted ignore file stops applying")
	}
	fsys["sub/.gitignore"] = &fstest.MapFile{Data: []byte("z\n")}
	m.Refresh()
	if !m.Ignored("sub/z", false) {
		t.Error("a new nested ignore file is found")
	}
}

func TestMatcherIgnoresSymlinkedIgnoreFile(t *testing.T) {
	t.Parallel()
	fsys := fstest.MapFS{
		"real":       &fstest.MapFile{Data: []byte("a.md\n")},
		".gitignore": &fstest.MapFile{Mode: fs.ModeSymlink | 0o777, Data: []byte("real")},
	}
	if New(fsys, Options{}).Ignored("a.md", false) {
		t.Error("a symlinked .gitignore is not read")
	}
}

func TestSkipContent(t *testing.T) {
	t.Parallel()
	lfs := []byte("version https://git-lfs.github.com/spec/v1\noid sha256:abc\nsize 12\n")
	cases := []struct {
		name string
		size int64
		head []byte
		want Skip
	}{
		{"text", 10, []byte("# hi\n"), SkipNone},
		{"empty", 0, nil, SkipNone},
		{"at the limit", MaxKnowledgeSize, []byte("x"), SkipNone},
		{"over the limit", MaxKnowledgeSize + 1, []byte("x"), SkipTooLarge},
		{"nul", 10, []byte("ab\x00cd"), SkipBinary},
		{"nul beyond the window", 10, append(repeat('a', BinaryWindow), 0), SkipNone},
		{"lfs", int64(len(lfs)), lfs, SkipLFS},
		{"lfs prefix only", 40, []byte("version https://git-lfs.github.com/spec/v1x"), SkipNone},
	}
	for _, c := range cases {
		if got := SkipContent(c.size, c.head); got != c.want {
			t.Errorf("%s: SkipContent = %q, want %q", c.name, got, c.want)
		}
	}
}

func repeat(b byte, n int) []byte {
	out := make([]byte, n)
	for i := range out {
		out[i] = b
	}
	return out
}
