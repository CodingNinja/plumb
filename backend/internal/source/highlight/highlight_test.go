package highlight

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"plumb.app/backend/internal/source/contract"
	"plumb.app/backend/internal/source/treesitter"
)

func hasTreeSitter() bool { return treesitter.Highlighter() != nil }

// checkTiling fails unless toks cover code exactly, in order, without overlaps, gaps or adjacent equal kinds.
func checkTiling(t *testing.T, code string, toks []Token) {
	t.Helper()
	if code == "" {
		if len(toks) != 0 {
			t.Fatalf("empty code has tokens %v", toks)
		}
		return
	}
	pos := 0
	for i, tok := range toks {
		if err := tok.Kind.Validate(); err != nil {
			t.Fatalf("token %d: %v", i, err)
		}
		if tok.StartByte != pos || tok.EndByte <= tok.StartByte {
			t.Fatalf("token %d is [%d,%d), want it to start at %d", i, tok.StartByte, tok.EndByte, pos)
		}
		if i > 0 && toks[i-1].Kind == tok.Kind {
			t.Fatalf("tokens %d and %d are adjacent runs of %s", i-1, i, tok.Kind)
		}
		if !utf8.ValidString(code[tok.StartByte:tok.EndByte]) {
			t.Fatalf("token %d splits a rune", i)
		}
		pos = tok.EndByte
	}
	if pos != len(code) {
		t.Fatalf("tokens end at %d, code has %d bytes", pos, len(code))
	}
}

var samples = []struct {
	file string
	lang contract.Language
}{
	{"sample.swift", contract.Swift},
	{"sample.ts", contract.TypeScript},
	{"sample.tsx", contract.TSX},
	{"sample.js", contract.JavaScript},
	{"sample.py", contract.Python},
	{"sample.go", contract.Go},
	{"sample.rs", contract.Rust},
	{"sample.c", contract.C},
	{"sample.cpp", contract.CPP},
}

func readSample(t *testing.T, name string) string {
	t.Helper()
	b, err := fs.ReadFile(os.DirFS(filepath.Join("..", "treesitter", "testdata")), name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// render writes one line per token: kind, a tab and the JSON-quoted text.
func render(code string, toks []Token) string {
	var b strings.Builder
	for _, tok := range toks {
		fmt.Fprintf(&b, "%s\t%q\n", tok.Kind, code[tok.StartByte:tok.EndByte])
	}
	return b.String()
}

func TestSyntaxErrorStillTiles(t *testing.T) {
	for _, lang := range []contract.Language{contract.Go, contract.Python, contract.Rust, contract.Swift, contract.CPP, contract.TSX} {
		code := "func ( { \"unterminated\n\xc3\xa9 /* open"
		checkTiling(t, code, Highlight(lang, code))
	}
}

func TestEmptyAndOversized(t *testing.T) {
	checkTiling(t, "", Highlight(contract.Go, ""))
	big := strings.Repeat("x", 4<<20+1) // over treesitter.MaxSourceBytes
	toks := Highlight(contract.Go, big)
	if len(toks) != 1 || toks[0].Kind != contract.TokenPlain || toks[0].EndByte != len(big) {
		t.Fatalf("oversized code is not one plain run: %v", toks)
	}
}

// TestPlainRunWithoutTreeSitter runs in every build: a language with no grammar is one plain run, and
// so is every language when the build has no tree-sitter.
func TestPlainRunWithoutTreeSitter(t *testing.T) {
	code := "public class A { int x = 1; }\n"
	for _, lang := range []contract.Language{contract.Java, contract.Ruby, "", "klingon"} {
		toks := Highlight(lang, code)
		if len(toks) != 1 || toks[0] != (Token{Kind: contract.TokenPlain, StartByte: 0, EndByte: len(code)}) {
			t.Errorf("%q: got %v, want one plain run", lang, toks)
		}
	}
	if !hasTreeSitter() {
		for _, s := range samples {
			code := readSample(t, s.file)
			toks := Highlight(s.lang, code)
			if len(toks) != 1 || toks[0].Kind != contract.TokenPlain || toks[0].EndByte != len(code) {
				t.Errorf("%s without cgo: got %d tokens, want one plain run", s.file, len(toks))
			}
		}
	}
}

func TestLanguageOfInfo(t *testing.T) {
	cases := map[string]contract.Language{"go": contract.Go, "TS": contract.TypeScript, "py title=x": contract.Python, "c++": contract.CPP, "swift": contract.Swift, "mermaid": "", "": "", "{.rust}": contract.Rust}
	for in, want := range cases {
		if got := LanguageOfInfo(in); got != want {
			t.Errorf("LanguageOfInfo(%q) = %q, want %q", in, got, want)
		}
	}
}
