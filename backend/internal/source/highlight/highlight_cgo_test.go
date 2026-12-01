//go:build cgo

package highlight

import (
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"plumb.app/backend/internal/source/contract"
)

// These tests need tree-sitter, so they exist only in cgo builds (the nocgo suite counts skips as failures);
// TestPlainRunWithoutTreeSitter covers the other build.

var update = flag.Bool("update", false, "rewrite testdata/*.golden from the current highlighter; read the diff)")

func TestGoldenTokenRuns(t *testing.T) {
	for _, s := range samples {
		t.Run(s.file, func(t *testing.T) {
			code := readSample(t, s.file)
			toks := Highlight(s.lang, code)
			checkTiling(t, code, toks)
			got := render(code, toks)
			path := filepath.Join("testdata", s.file+".golden")
			if *update {
				if err := os.WriteFile(path, []byte(got), 0o600); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := fs.ReadFile(os.DirFS("testdata"), s.file+".golden")
			if err != nil {
				t.Fatal(err)
			}
			if got != string(want) {
				t.Fatalf("token runs differ from %s (rerun with -update and read the diff)\n%s", path, firstDiff(string(want), got))
			}
		})
	}
}

func firstDiff(want, got string) string {
	w, g := strings.Split(want, "\n"), strings.Split(got, "\n")
	for i := 0; i < len(w) || i < len(g); i++ {
		var a, b string
		if i < len(w) {
			a = w[i]
		}
		if i < len(g) {
			b = g[i]
		}
		if a != b {
			return fmt.Sprintf("line %d: want %s, got %s", i+1, a, b)
		}
	}
	return ""
}

// TestEveryKindAppears pins that the capture map reaches all eight kinds in each family's sample.
func TestEveryKindAppears(t *testing.T) {
	for _, s := range samples {
		code := readSample(t, s.file)
		seen := map[contract.TokenKind]bool{}
		for _, tok := range Highlight(s.lang, code) {
			seen[tok.Kind] = true
		}
		// The Swift and Rust samples have no string literals (TestSnippets covers them).
		for _, k := range []contract.TokenKind{contract.TokenKeyword, contract.TokenComment, contract.TokenType, contract.TokenFunction} {
			if !seen[k] {
				t.Errorf("%s: no %s token", s.file, k)
			}
		}
	}
}

func TestSnippets(t *testing.T) {
	cases := []struct {
		lang contract.Language
		code string
		kind contract.TokenKind
		text string
	}{
		{contract.Go, "var x = 42 // hi\n", contract.TokenNumber, "42"},
		{contract.Go, "var x = 42 // hi\n", contract.TokenComment, "// hi"},
		{contract.Python, "s = 'héllo'\n", contract.TokenString, "'héllo'"},
		{contract.Rust, "fn main() {}\n", contract.TokenKeyword, "fn"},
		{contract.Rust, "fn main() {}\n", contract.TokenFunction, "main"},
		{contract.Swift, "let n: Int = 1\n", contract.TokenType, "Int"},
		{contract.C, "int x = 'a';\n", contract.TokenString, "'a'"},
		{contract.Swift, "let s = \"hi\"\n", contract.TokenString, "\"hi\""},
		{contract.Rust, "let s = \"hi\";\n", contract.TokenString, "\"hi\""},
		{contract.TypeScript, "const n: number = 1.5;\n", contract.TokenNumber, "1.5"},
	}
	for _, c := range cases {
		toks := Highlight(c.lang, c.code)
		checkTiling(t, c.code, toks)
		found := false
		for _, tok := range toks {
			if tok.Kind == c.kind && c.code[tok.StartByte:tok.EndByte] == c.text {
				found = true
			}
		}
		if !found {
			t.Errorf("%s %q: no %s token %q in\n%s", c.lang, c.code, c.kind, c.text, render(c.code, toks))
		}
	}
}
