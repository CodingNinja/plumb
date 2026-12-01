package ignore

import (
	"bytes"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// These tests prove the matcher against `git check-ignore` on generated fixtures: a hand-written corpus of tricky
// patterns and a seeded random one. Git settings that differ per machine (global excludes, core.ignorecase, which
// git init sets on a case-insensitive volume) are pinned.

func requireGit(t *testing.T) string {
	t.Helper()
	p, err := exec.LookPath("git")
	if err != nil {
		if os.Getenv("PLUMB_REQUIRE_FIXTURES") == "1" {
			t.Fatal("git not found (PLUMB_REQUIRE_FIXTURES=1)")
		}
		t.Skip("git not found")
	}
	return p
}

func gitCmd(t *testing.T, gitPath, dir string, fold bool, args ...string) *exec.Cmd {
	t.Helper()
	full := append([]string{"-C", dir, "-c", "core.ignorecase=" + strconv.FormatBool(fold), "-c", "core.excludesFile=", "-c", "core.quotepath=off"}, args...)
	cmd := exec.Command(gitPath, full...) //nolint:gosec // G204: the git on PATH, fixed arguments.
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_OPTIONAL_LOCKS=0", "LC_ALL=C")
	return cmd
}

type fixture struct {
	ignores map[string]string // path of ignore file → content
	files   []string          // files to create (slash-separated)
	fold    bool              // core.ignorecase / Options.FoldCase
}

// materialise writes the fixture under a fresh git-initialised temp dir and returns it, with every probe path
// (files and directories) and whether each is a directory.
func (f fixture) materialise(t *testing.T, gitPath string) (dir string, probes []string, isDir map[string]bool) {
	t.Helper()
	dir = t.TempDir()
	if out, err := gitCmd(t, gitPath, dir, f.fold, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	isDir = map[string]bool{}
	write := func(p, content string) {
		full := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		for d := filepath.ToSlash(filepath.Dir(p)); d != "." && d != ""; d = filepath.ToSlash(filepath.Dir(d)) {
			isDir[d] = true
		}
	}
	for p, c := range f.ignores {
		write(p, c)
	}
	for _, p := range f.files {
		write(p, "x\n")
	}
	seen := map[string]bool{}
	for p := range isDir {
		seen[p] = true
	}
	for p := range f.ignores {
		seen[p] = true
	}
	for _, p := range f.files {
		seen[p] = true
	}
	probes = slices.Sorted(func(yield func(string) bool) {
		for p := range seen {
			if !yield(p) {
				return
			}
		}
	})
	return dir, probes, isDir
}

// gitIgnored asks git which probes it ignores.
func gitIgnored(t *testing.T, gitPath, dir string, fold bool, probes []string) map[string]bool {
	t.Helper()
	cmd := gitCmd(t, gitPath, dir, fold, "check-ignore", "--stdin", "-z")
	cmd.Stdin = strings.NewReader(strings.Join(probes, "\x00") + "\x00")
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil {
		// Exit status 1 means none of the paths is ignored.
		if ee := (*exec.ExitError)(nil); !errors.As(err, &ee) || ee.ExitCode() != 1 {
			t.Fatalf("git check-ignore: %v\n%s", err, stderr.String())
		}
	}
	got := map[string]bool{}
	for p := range strings.SplitSeq(out.String(), "\x00") {
		if p != "" {
			got[p] = true
		}
	}
	return got
}

func compareWithGit(t *testing.T, gitPath string, f fixture) {
	t.Helper()
	dir, probes, isDir := f.materialise(t, gitPath)
	want := gitIgnored(t, gitPath, dir, f.fold, probes)
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	m := New(root.FS(), Options{NoBuiltin: true, FoldCase: f.fold})
	var diffs []string
	for _, p := range probes {
		if got := m.Ignored(p, isDir[p]); got != want[p] {
			diffs = append(diffs, fmt.Sprintf("  %s (dir=%v): matcher %v, git %v", p, isDir[p], got, want[p]))
		}
	}
	if len(diffs) > 0 {
		t.Errorf("matcher disagrees with git check-ignore on %d of %d paths\nignore files: %q\n%s",
			len(diffs), len(probes), f.ignores, strings.Join(diffs, "\n"))
	}
}

var corpus = map[string]fixture{
	"simple name": {
		ignores: map[string]string{".gitignore": "foo\n"},
		files:   []string{"foo", "a/foo", "a/b/foo", "foobar", "c/foo/x", "xfoo"},
	},
	"dir only": {
		ignores: map[string]string{".gitignore": "build/\n"},
		files:   []string{"build/a", "x/build/a", "build.txt", "x/y/build/z/w"},
	},
	"dir only vs file named like it": {
		ignores: map[string]string{".gitignore": "out/\n"},
		files:   []string{"out", "sub/out", "sub/out2/a"},
	},
	"anchored": {
		ignores: map[string]string{".gitignore": "/top.md\n/dir/\ndocs/internal\n"},
		files:   []string{"top.md", "a/top.md", "dir/x", "a/dir/x", "docs/internal", "a/docs/internal", "e/docs/internal/x"},
	},
	"negation": {
		ignores: map[string]string{".gitignore": "*.log\n!keep.log\n!/sub/*.log\nsub/other.log\n"},
		files:   []string{"a.log", "keep.log", "d/keep.log", "sub/a.log", "sub/other.log", "d/sub/a.log"},
	},
	"negation under ignored dir": {
		ignores: map[string]string{".gitignore": "vendor/\n!vendor/keep.md\ncache/*\n!cache/keep.md\n!cache/sub/\n"},
		files:   []string{"vendor/keep.md", "vendor/a", "cache/keep.md", "cache/a", "cache/sub/x"},
	},
	"double star": {
		ignores: map[string]string{".gitignore": "**/gen\na/**/z\nout/**\n**/tmp/**/x.md\n"},
		files: []string{
			"gen", "p/gen", "p/q/gen/r", "a/z", "a/b/z", "a/b/c/z", "az", "b/a/z", "out/x", "out/y/z", "o2/out",
			"tmp/x.md", "tmp/a/x.md", "q/tmp/a/b/x.md", "tmp/y.md",
		},
	},
	"double star glued to text": {
		ignores: map[string]string{".gitignore": "a**b\nc/**d\n"},
		files:   []string{"axxb", "a/b", "ab", "c/xd", "c/x/d", "c/d", "cd"},
	},
	"wildcards": {
		ignores: map[string]string{".gitignore": "*.md\nfile?.txt\n[ab]*.go\n[!a-c]x\n[[:digit:]]*\n"},
		files:   []string{"a.md", "x/y.md", "file1.txt", "file.txt", "file12.txt", "a.go", "b1.go", "c.go", "dx", "ax", "1abc", "x1"},
	},
	"star does not cross slash": {
		ignores: map[string]string{".gitignore": "a/*/c\n*/d\n"},
		files:   []string{"a/b/c", "a/b/b/c", "a/c", "x/d", "x/y/d", "d"},
	},
	"escapes": {
		ignores: map[string]string{".gitignore": "\\#hash\n\\!bang\n\\*star\nsp\\ \nplain\\?\n"},
		files:   []string{"#hash", "!bang", "*star", "sp ", "sp", "plain?", "plainx"},
	},
	"comments and blanks": {
		ignores: map[string]string{".gitignore": "# comment\n\n   \n#also\nreal\n"},
		files:   []string{"real", "comment", "#also"},
	},
	"trailing spaces": {
		ignores: map[string]string{".gitignore": "trim   \nkeepme\\ \n"},
		files:   []string{"trim", "trim ", "keepme ", "keepme"},
	},
	"crlf file": {
		ignores: map[string]string{".gitignore": "crlf\r\n!not.crlf\r\n*.out\r\n"},
		files:   []string{"crlf", "a.out", "not.crlf"},
	},
	"nested gitignore": {
		ignores: map[string]string{
			".gitignore":          "*.tmp\n",
			"sub/.gitignore":      "!keep.tmp\n/anch\nloose\n",
			"sub/deep/.gitignore": "*.md\n!/a.md\n",
		},
		files: []string{
			"a.tmp", "sub/a.tmp", "sub/keep.tmp", "sub/deep/keep.tmp", "sub/anch", "sub/x/anch", "sub/loose", "sub/x/loose",
			"loose", "anch", "sub/deep/a.md", "sub/deep/b.md", "sub/deep/e/a.md", "other/b.md",
		},
	},
	"nested overrides parent": {
		ignores: map[string]string{".gitignore": "!x.log\n*.log\n", "sub/.gitignore": "!*.log\ny.log\n"},
		files:   []string{"x.log", "z.log", "sub/x.log", "sub/z.log", "sub/y.log", "sub/d/z.log", "sub/d/y.log"},
	},
	"nested pattern with slash is relative to its file": {
		ignores: map[string]string{"sub/.gitignore": "a/b\n/c\nd/\n**/e\n"},
		files:   []string{"sub/a/b", "sub/x/a/b", "a/b", "sub/c", "sub/z/c", "sub/d/f", "sub/q/d/f", "sub/e", "sub/m/n/e"},
	},
	"ignored dir hides its own ignore file": {
		ignores: map[string]string{".gitignore": "gen/\n", "gen/.gitignore": "!*.md\n"},
		files:   []string{"gen/a.md", "gen/b.txt"},
	},
	"ignore the ignore file": {
		ignores: map[string]string{".gitignore": ".gitignore\n*.keep\n!a.keep\n"},
		files:   []string{"a.keep", "b.keep", "sub/x"},
	},
	"star dirs and files": {
		ignores: map[string]string{".gitignore": "*\n!*/\n!*.md\n"},
		files:   []string{"a.md", "b.txt", "d/a.md", "d/b.txt", "d/e/f.md"},
	},
	"bracket edge cases": {
		ignores: map[string]string{".gitignore": "[]]x\n[!]]y\n[a-]z\n[\\]]w\n[a-c-e]q\n"},
		files:   []string{"]x", "ax", "ay", "]y", "-z", "az", "bz", "]w", "aw", "dq", "-q", "eq"},
	},
	"malformed bracket": {
		ignores: map[string]string{".gitignore": "[abc\nok\n"},
		files:   []string{"[abc", "a", "ok"},
	},
	"leading dot and names": {
		ignores: map[string]string{".gitignore": ".*\n!.gitignore\n"},
		files:   []string{".hidden", "d/.hidden", ".hdir/x", "visible"},
	},
	"slash only and bang only": {
		ignores: map[string]string{".gitignore": "/\n!\nx\n"},
		files:   []string{"x", "y"},
	},
	"unicode names": {
		ignores: map[string]string{".gitignore": "café\n*.日本\n"},
		files:   []string{"café", "a/café", "x.日本", "cafe"},
	},
	"fold case": {
		ignores: map[string]string{".gitignore": "Drafts/\n*.TMP\n[A-C]x\n/Top.md\n"},
		files:   []string{"drafts/a", "DRAFTS/b", "x.tmp", "y.Tmp", "bx", "Bx", "dx", "top.md", "s/top.md"},
		fold:    true,
	},
	"fold case off": {
		ignores: map[string]string{".gitignore": "Drafts/\n*.TMP\n[A-C]x\n/Top.md\n"},
		files:   []string{"drafts/a", "Drafts/b", "x.tmp", "y.TMP", "bx", "Bx", "Top.md", "top.md"},
	},
	"trailing slash with wildcard": {
		ignores: map[string]string{".gitignore": "d*/\n**/log*/\n"},
		files:   []string{"da/x", "d", "e/dx/y", "log1/a", "p/log2/a", "log"},
	},
}

func TestMatcherAgreesWithGitOnCorpus(t *testing.T) {
	gitPath := requireGit(t)
	for name, f := range corpus {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			compareWithGit(t, gitPath, f)
		})
	}
}

// randomFixture builds a fixture from a seed: a few paths over a tiny alphabet (so patterns hit often) and a handful
// of ignore files made of random patterns.
func randomFixture(seed uint64) fixture {
	r := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15)) //nolint:gosec // G404: a seeded fixture generator, not security.
	names := []string{"a", "b", "ab", "abc", "a.md", "b.md", "x", "sub", "dir", "log", "o.log"}
	pick := func() string { return names[r.IntN(len(names))] }

	fileSet := map[string]bool{}
	for range 6 + r.IntN(10) {
		parts := make([]string, 1+r.IntN(3))
		for i := range parts {
			parts[i] = pick()
		}
		fileSet[strings.Join(parts, "/")] = true
	}
	// A path that is a file must not also be a directory.
	for p := range fileSet {
		for q := range fileSet {
			if strings.HasPrefix(q, p+"/") {
				delete(fileSet, p)
			}
		}
	}
	files := slices.Sorted(func(yield func(string) bool) {
		for p := range fileSet {
			if !yield(p) {
				return
			}
		}
	})

	dirs := []string{""}
	for _, p := range files {
		for d := filepath.ToSlash(filepath.Dir(p)); d != "."; d = filepath.ToSlash(filepath.Dir(d)) {
			if !slices.Contains(dirs, d) {
				dirs = append(dirs, d)
			}
		}
	}
	slices.Sort(dirs)

	elems := []string{"*", "?", "**", "a*", "*b", "*.md", "[ab]*", "[!a]*", "[a-b]", "?b", "*o*", "[[:alpha:]]x", "\\*"}
	pattern := func() string {
		var sb strings.Builder
		if r.IntN(6) == 0 {
			sb.WriteByte('!')
		}
		if r.IntN(4) == 0 {
			sb.WriteByte('/')
		}
		n := 1 + r.IntN(3)
		for i := range n {
			if i > 0 {
				sb.WriteByte('/')
			}
			if r.IntN(2) == 0 {
				sb.WriteString(pick())
			} else {
				sb.WriteString(elems[r.IntN(len(elems))])
			}
		}
		if r.IntN(4) == 0 {
			sb.WriteByte('/')
		}
		return sb.String()
	}

	ignores := map[string]string{}
	for i := range 1 + r.IntN(3) {
		dir := dirs[r.IntN(len(dirs))]
		if i == 0 {
			dir = ""
		}
		var sb strings.Builder
		for range 1 + r.IntN(5) {
			sb.WriteString(pattern())
			sb.WriteByte('\n')
		}
		ignores[strings.TrimPrefix(dir+"/.gitignore", "/")] += sb.String()
	}
	return fixture{ignores: ignores, files: files}
}

func TestMatcherAgreesWithGitOnRandomCorpus(t *testing.T) {
	gitPath := requireGit(t)
	n := 120
	if testing.Short() {
		n = 20
	}
	if v, err := strconv.Atoi(os.Getenv("PLUMB_IGNORE_SEEDS")); err == nil && v > 0 {
		n = v // a one-off wider sweep: PLUMB_IGNORE_SEEDS=2000 go test -run Random
	}
	for seed := range uint64(n) {
		t.Run(fmt.Sprintf("seed-%03d", seed), func(t *testing.T) {
			t.Parallel()
			compareWithGit(t, gitPath, randomFixture(seed))
		})
	}
}
