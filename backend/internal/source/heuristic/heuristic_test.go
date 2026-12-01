package heuristic

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"flag"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/google/go-cmp/cmp"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/source/contract"
)

var update = flag.Bool("update", false, "rewrite testdata/*.golden.json from the current extractor")

// samples are the golden inputs, one per language of the source/contract table.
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
	{"sample.java", contract.Java},
	{"sample.kt", contract.Kotlin},
	{"sample.rb", contract.Ruby},
	{"sample.cs", contract.CSharp},
	{"sample.php", contract.PHP},
	{"sample.sh", contract.Bash},
	{"sample.m", contract.ObjectiveC},
	{"sample.scala", contract.Scala},
	{"sample.dart", contract.Dart},
	{"sample.lua", contract.Lua},
}

func readSample(t *testing.T, name string) []byte {
	t.Helper()
	src, err := fs.ReadFile(os.DirFS("testdata"), name)
	if err != nil {
		t.Fatal(err)
	}
	return src
}

func extract(t *testing.T, lang contract.Language, src []byte) contract.Parse {
	t.Helper()
	p, err := All()[0].Extract(context.Background(), lang, src)
	if err != nil {
		t.Fatalf("Extract(%s): %v", lang, err)
	}
	return p
}

// goldenSymbol is a symbol with its §9.1.1 node key; a name that is not
// unique in the file gets the signature-hash suffix.
type goldenSymbol struct {
	Key string `json:"key"`
	contract.Symbol
}

type golden struct {
	Language  contract.Language  `json:"language"`
	Extractor string             `json:"extractor"`
	Partial   bool               `json:"partial"`
	Symbols   []goldenSymbol     `json:"symbols"`
	Comments  []contract.Comment `json:"comments"`
}

func toGolden(t *testing.T, path string, p *contract.Parse) golden {
	t.Helper()
	counts := map[string]int{}
	for i := range p.Symbols {
		counts[p.Symbols[i].QualifiedName]++
	}
	rp, err := core.ParseRepoPath(path)
	if err != nil {
		t.Fatal(err)
	}
	g := golden{Language: p.Language, Extractor: p.Extractor, Partial: p.Partial, Symbols: []goldenSymbol{}, Comments: p.Comments}
	for i := range p.Symbols {
		s := &p.Symbols[i]
		key := contract.SymbolKey(rp, s.QualifiedName, s.SignatureHash, counts[s.QualifiedName] > 1)
		g.Symbols = append(g.Symbols, goldenSymbol{Key: key, Symbol: *s})
	}
	return g
}

func TestGoldenSymbols(t *testing.T) {
	for _, s := range samples {
		t.Run(s.file, func(t *testing.T) {
			src := readSample(t, s.file)
			p := extract(t, s.lang, src)
			got, err := json.Marshal(toGolden(t, s.file, &p), json.Deterministic(true), jsontext.WithIndent("  "))
			if err != nil {
				t.Fatal(err)
			}
			got = append(got, '\n')
			name := s.file + ".golden.json"
			path := filepath.Join("testdata", name)
			if *update {
				if err := os.WriteFile(path, got, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			want, err := fs.ReadFile(os.DirFS("testdata"), name)
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(string(want), string(got)); diff != "" {
				t.Errorf("%s differs from %s (-want +got):\n%s", s.file, path, diff)
			}
		})
	}
}

func TestSupportsEveryLanguage(t *testing.T) {
	t.Parallel()
	all := All()
	if len(all) != 1 {
		t.Fatalf("All() has %d extractors, want 1", len(all))
	}
	for _, row := range contract.Languages() {
		if !all[0].Supports(row.Language) {
			t.Errorf("heuristic extractor does not support %s", row.Language)
		}
	}
	if all[0].Supports("cobol") {
		t.Error("Supports(cobol) = true")
	}
	if _, err := all[0].Extract(context.Background(), "cobol", nil); err == nil {
		t.Error("Extract(cobol) succeeded")
	}
	covered := map[contract.Language]bool{}
	for _, s := range samples {
		covered[s.lang] = true
	}
	for _, row := range contract.Languages() {
		if !covered[row.Language] {
			t.Errorf("no golden sample for %s", row.Language)
		}
	}
}

func TestOutputIsLabelledPartialAndWellFormed(t *testing.T) {
	t.Parallel()
	for _, s := range samples {
		t.Run(s.file, func(t *testing.T) {
			t.Parallel()
			src := readSample(t, s.file)
			p := extract(t, s.lang, src)
			if p.Extractor != "heuristic@1" || !p.Partial || p.Language != s.lang {
				t.Errorf("Parse = {%s %s partial=%v}, want {%s heuristic@1 partial=true}", p.Language, p.Extractor, p.Partial, s.lang)
			}
			if len(p.Symbols) == 0 || len(p.Comments) == 0 {
				t.Errorf("%d symbols and %d comments, want both non-empty", len(p.Symbols), len(p.Comments))
			}
			checkWellFormed(t, src, &p)
		})
	}
}

// checkWellFormed checks the invariants every Parse keeps, whatever the input.
func checkWellFormed(t *testing.T, src []byte, p *contract.Parse) {
	t.Helper()
	prev := -1
	for i := range p.Symbols {
		s := &p.Symbols[i]
		if err := s.Kind.Validate(); err != nil {
			t.Errorf("symbol %q: %v", s.QualifiedName, err)
		}
		if err := s.Range.Validate(len(src)); err != nil {
			t.Errorf("symbol %q: %v", s.QualifiedName, err)
		}
		if s.Name == "" || s.Signature == "" || len(s.SignatureHash) != 64 {
			t.Errorf("symbol %q: name %q, signature %q, hash %q", s.QualifiedName, s.Name, s.Signature, s.SignatureHash)
		}
		if s.BodyHash != "" && len(s.BodyHash) != 64 {
			t.Errorf("symbol %q: body hash %q", s.QualifiedName, s.BodyHash)
		}
		if s.Range.StartByte < prev {
			t.Errorf("symbol %q starts at %d before the previous symbol at %d", s.QualifiedName, s.Range.StartByte, prev)
		}
		prev = s.Range.StartByte
	}
	prev = -1
	for i := range p.Comments {
		c := &p.Comments[i]
		if err := c.Kind.Validate(); err != nil {
			t.Errorf("comment %d: %v", i, err)
		}
		if err := c.Range.Validate(len(src)); err != nil {
			t.Errorf("comment %d: %v", i, err)
		}
		if c.Range.StartByte < prev {
			t.Errorf("comment %d starts at %d before the previous comment at %d", i, c.Range.StartByte, prev)
		}
		prev = c.Range.StartByte
	}
}

func names(p *contract.Parse) []string {
	out := make([]string, len(p.Symbols))
	for i := range p.Symbols {
		out[i] = string(p.Symbols[i].Kind) + " " + p.Symbols[i].QualifiedName
	}
	return out
}

// TestLexerKeepsStringsAndCommentsOutOfTheRules feeds each language's tricky
// literals: markers and braces inside strings, comments and here-documents
// must not create, hide or end declarations.
func TestLexerKeepsStringsAndCommentsOutOfTheRules(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		lang contract.Language
		src  string
		want []string
	}{
		{
			"go raw string", contract.Go, "package p\n\nvar s = `\nfunc fake() {\n`\n\nfunc Real() {\n\tx := \"}\"\n}\n\nfunc After() {}\n",
			[]string{"const s", "function Real", "function After"},
		},
		{
			"js regex and division", contract.JavaScript, "const a = 4 / 2;\nconst b = /[/{]/.test(x);\nfunction f() {\n  return a / 2 / 3;\n}\nfunction g() {}\n",
			[]string{"const a", "const b", "function f", "function g"},
		},
		{
			"rust lifetime and char", contract.Rust, "fn f<'a>(x: &'a str) -> char { '{' }\nfn g() {}\n",
			[]string{"function f", "function g"},
		},
		{
			"rust nested comment", contract.Rust, "/* a /* b */ fn fake() {} */\nfn real() {}\n",
			[]string{"function real"},
		},
		{
			"c comment and string", contract.C, "/* int fake() { */\nint real(void) { return \"/*\" == 0; }\nint after(void) { return 0; }\n",
			[]string{"function real", "function after"},
		},
		{
			"bash heredoc and hash", contract.Bash, "a() {\n  echo $# ${#x} 'it' \"}\"\n  cat <<'EOT'\nb() {\nEOT\n}\nc() { :; }\n",
			[]string{"function a", "function c"},
		},
		{
			"python triple quote", contract.Python, "def f():\n    \"\"\"\ndef fake():\n\"\"\"\n    return 1\n\ndef g(): pass\n",
			[]string{"function f", "function g"},
		},
		{
			"python nested def is local", contract.Python, "class A:\n    def m(self):\n        def local(): pass\n    X = 1\n",
			[]string{"class A", "method A.m", "const A.X"},
		},
		{
			"swift multi-line string", contract.Swift, "let s = \"\"\"\nfunc fake() {\n\"\"\"\nfunc real() {}\n",
			[]string{"const s", "function real"},
		},
		{
			"ruby end counting", contract.Ruby, "def a\n  [1].each do |x|\n    puts x if x\n  end\nend\ndef b = 1\ndef c\nend\n",
			[]string{"function a", "function b", "function c"},
		},
		{
			"lua long comment", contract.Lua, "--[==[ function fake() end ]==]\nfunction real() if x then end end\nfunction after() end\n",
			[]string{"function real", "function after"},
		},
		{
			"php hash attribute", contract.PHP, "<?php\n#[Attr]\nfunction f() { # }\n}\nfunction g() {}\n",
			[]string{"function f", "function g"},
		},
		{
			"csharp verbatim string", contract.CSharp, "class A {\n  string s = @\"a \"\" } \";\n  void M() {}\n}\n",
			[]string{"class A", "field A.s", "method A.M"},
		},
		{
			"cpp raw string", contract.CPP, "const char *s = R\"d(} {)d\";\nint f() { return 0; }\n",
			[]string{"const s", "function f"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			p := extract(t, c.lang, []byte(c.src))
			got := names(&p)
			if diff := cmp.Diff(c.want, got); diff != "" {
				t.Errorf("symbols (-want +got):\n%s", diff)
			}
			checkWellFormed(t, []byte(c.src), &p)
		})
	}
}

func TestBodyHashOnlyWhenTheBlockEndIsFound(t *testing.T) {
	t.Parallel()
	closed := extract(t, contract.Go, []byte("package p\n\nfunc F() {\n\treturn\n}\n"))
	open := extract(t, contract.Go, []byte("package p\n\nfunc F() {\n\treturn\n"))
	proto := extract(t, contract.Go, []byte("package p\n\nfunc F()\n"))
	if len(closed.Symbols) != 1 || closed.Symbols[0].BodyHash == "" {
		t.Fatalf("closed function: %+v", closed.Symbols)
	}
	for name, p := range map[string]contract.Parse{"unclosed": open, "bodyless": proto} {
		if len(p.Symbols) != 1 {
			t.Fatalf("%s: %d symbols", name, len(p.Symbols))
		}
		if p.Symbols[0].BodyHash != "" {
			t.Errorf("%s: body hash %q, want none", name, p.Symbols[0].BodyHash)
		}
		if p.Symbols[0].SignatureHash != closed.Symbols[0].SignatureHash {
			t.Errorf("%s: signature hash differs from the closed function's", name)
		}
	}
}

func TestHashesTrackSignatureAndBodySeparately(t *testing.T) {
	t.Parallel()
	base := extract(t, contract.TypeScript, []byte("function f(a: number) {\n  return a + 1;\n}\n"))
	reformatted := extract(t, contract.TypeScript, []byte("function   f(a: number)   {\n\n    return a   +   1;\n\n}\n"))
	bodyChanged := extract(t, contract.TypeScript, []byte("function f(a: number) {\n  return a + 2;\n}\n"))
	sigChanged := extract(t, contract.TypeScript, []byte("function f(a: string) {\n  return a + 1;\n}\n"))
	b, r, bc, sc := base.Symbols[0], reformatted.Symbols[0], bodyChanged.Symbols[0], sigChanged.Symbols[0]
	if b.SignatureHash != r.SignatureHash || b.BodyHash != r.BodyHash {
		t.Error("whitespace changes altered a hash")
	}
	if b.SignatureHash != bc.SignatureHash || b.BodyHash == bc.BodyHash {
		t.Error("a body change must change only the body hash")
	}
	if b.SignatureHash == sc.SignatureHash || b.BodyHash != sc.BodyHash {
		t.Error("a signature change must change only the signature hash")
	}
	if b.Signature != "function f(a: number)" {
		t.Errorf("signature = %q", b.Signature)
	}
}

func TestLineEndingsDoNotChangeTheSymbols(t *testing.T) {
	t.Parallel()
	for _, s := range samples {
		t.Run(s.file, func(t *testing.T) {
			t.Parallel()
			lf := readSample(t, s.file)
			crlf := bytes.ReplaceAll(lf, []byte("\n"), []byte("\r\n"))
			a, b := extract(t, s.lang, lf), extract(t, s.lang, crlf)
			if diff := cmp.Diff(names(&a), names(&b)); diff != "" {
				t.Errorf("CRLF symbols differ (-lf +crlf):\n%s", diff)
			}
			for i := range a.Symbols {
				if i < len(b.Symbols) && (a.Symbols[i].Range.StartLine != b.Symbols[i].Range.StartLine || a.Symbols[i].Range.EndLine != b.Symbols[i].Range.EndLine) {
					t.Errorf("%s: lines %d-%d under LF, %d-%d under CRLF", a.Symbols[i].QualifiedName,
						a.Symbols[i].Range.StartLine, a.Symbols[i].Range.EndLine, b.Symbols[i].Range.StartLine, b.Symbols[i].Range.EndLine)
				}
			}
			checkWellFormed(t, crlf, &b)
		})
	}
}

// TestMalformedSourceNeverFails cuts every sample at many points and damages
// it: the extractor must return a well-formed (partial) result, never panic.
func TestMalformedSourceNeverFails(t *testing.T) {
	t.Parallel()
	for _, s := range samples {
		t.Run(s.file, func(t *testing.T) {
			t.Parallel()
			src := readSample(t, s.file)
			step := max(1, len(src)/97)
			for cut := 0; cut <= len(src); cut += step {
				p := extract(t, s.lang, src[:cut])
				checkWellFormed(t, src[:cut], &p)
			}
			for i := 0; i < len(src); i += max(1, len(src)/41) {
				damaged := bytes.Clone(src)
				damaged[i] = "{}()\"'`/#<\\"[i%11]
				p := extract(t, s.lang, damaged)
				checkWellFormed(t, damaged, &p)
			}
		})
	}
}

func FuzzExtract(f *testing.F) {
	for _, s := range samples {
		src, err := fs.ReadFile(os.DirFS("testdata"), s.file)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(string(s.lang), src)
	}
	f.Fuzz(func(t *testing.T, lang string, src []byte) {
		l := contract.Language(lang)
		if !All()[0].Supports(l) {
			return
		}
		p, err := All()[0].Extract(context.Background(), l, src)
		if err != nil {
			t.Fatal(err)
		}
		checkWellFormed(t, src, &p)
	})
}

func TestContextAndSizeLimits(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := All()[0].Extract(ctx, contract.Go, []byte("package p\n")); err == nil {
		t.Error("cancelled context: no error")
	}
	big := bytes.Repeat([]byte("func F() {}\n"), MaxSourceBytes/8)
	p := extract(t, contract.Go, big)
	if !p.Partial || len(p.Symbols) != 0 || len(p.Comments) != 0 {
		t.Errorf("oversized file: partial=%v, %d symbols, %d comments; want an empty partial result", p.Partial, len(p.Symbols), len(p.Comments))
	}
	empty := extract(t, contract.Python, nil)
	if empty.Symbols == nil || empty.Comments == nil {
		t.Error("an empty file must give empty slices, not nil")
	}
}

func TestSpecsAreSafeForConcurrentUse(t *testing.T) {
	t.Parallel()
	src := readSample(t, "sample.go")
	var wg sync.WaitGroup
	results := make([]contract.Parse, 8)
	for i := range results {
		wg.Go(func() {
			p, err := All()[0].Extract(context.Background(), contract.Go, src)
			if err != nil {
				t.Error(err)
			}
			results[i] = p
		})
	}
	wg.Wait()
	for i := 1; i < len(results); i++ {
		if diff := cmp.Diff(results[0], results[i]); diff != "" {
			t.Fatalf("concurrent result %d differs:\n%s", i, diff)
		}
	}
}
