//go:build cgo

package treesitter

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"flag"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/google/go-cmp/cmp"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/source/contract"
)

var update = flag.Bool("update", false, "rewrite testdata/*.golden.json from the current extractor")

// samples are the golden inputs, one or more per family.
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

func readSample(t *testing.T, name string) []byte {
	t.Helper()
	src, err := fs.ReadFile(os.DirFS("testdata"), name)
	if err != nil {
		t.Fatal(err)
	}
	return src
}

func extractorFor(t *testing.T, lang contract.Language) contract.Extractor {
	t.Helper()
	for _, e := range All() {
		if e.Supports(lang) {
			return e
		}
	}
	t.Fatalf("no extractor supports %s", lang)
	return nil
}

func extract(t *testing.T, lang contract.Language, src []byte) contract.Parse {
	t.Helper()
	p, err := extractorFor(t, lang).Extract(t.Context(), lang, src)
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
			got, err := json.Marshal(toGolden(t, s.file, new(extract(t, s.lang, src))), json.Deterministic(true), jsontext.WithIndent("  "))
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
				t.Errorf("%s symbols differ from %s (-want +got):\n%s", s.file, path, diff)
			}
		})
	}
}

// TestOverloadKeys checks the §9.1.1 suffix on the Swift and C++ overloads.
func TestOverloadKeys(t *testing.T) {
	cases := []struct {
		file, qualified string
		want            int
	}{
		{"sample.swift", "TrimEngine.apply", 2},
		{"sample.cpp", "trim::Engine::apply", 3},
	}
	suffix := regexp.MustCompile(`#[0-9a-f]{8}$`)
	for _, c := range cases {
		lang := contract.Swift
		if strings.HasSuffix(c.file, ".cpp") {
			lang = contract.CPP
		}
		g := toGolden(t, c.file, new(extract(t, lang, readSample(t, c.file))))
		keys := map[string]bool{}
		for _, s := range g.Symbols {
			if s.QualifiedName != c.qualified {
				continue
			}
			if !suffix.MatchString(s.Key) {
				t.Errorf("%s: overload key %q has no signature-hash suffix", c.file, s.Key)
			}
			keys[s.Key] = true
		}
		if len(keys) != c.want {
			t.Errorf("%s: %d distinct keys for %s, want %d", c.file, len(keys), c.qualified, c.want)
		}
	}
}

var hexHash = regexp.MustCompile(`^[0-9a-f]{64}$`)

// TestInvariants checks every sample's records against the contract.
func TestInvariants(t *testing.T) {
	for _, s := range samples {
		src := readSample(t, s.file)
		p := extract(t, s.lang, src)
		if p.Extractor != "ts:"+string(s.lang)+"@1" || p.Language != s.lang || p.Partial {
			t.Errorf("%s: extractor %q language %q partial %v", s.file, p.Extractor, p.Language, p.Partial)
		}
		if len(p.Symbols) == 0 || len(p.Comments) == 0 {
			t.Errorf("%s: %d symbols, %d comments", s.file, len(p.Symbols), len(p.Comments))
		}
		for i, sym := range p.Symbols {
			if err := sym.Kind.Validate(); err != nil {
				t.Errorf("%s %s: %v", s.file, sym.QualifiedName, err)
			}
			if err := sym.Range.Validate(len(src)); err != nil {
				t.Errorf("%s %s: %v", s.file, sym.QualifiedName, err)
			}
			if !bytes.Contains(src[sym.Range.StartByte:sym.Range.EndByte], []byte(lastSegment(sym.Name))) {
				t.Errorf("%s %s: range text does not contain the name", s.file, sym.QualifiedName)
			}
			if !hexHash.MatchString(sym.SignatureHash) || (sym.BodyHash != "" && !hexHash.MatchString(sym.BodyHash)) {
				t.Errorf("%s %s: hashes %q %q", s.file, sym.QualifiedName, sym.SignatureHash, sym.BodyHash)
			}
			if i > 0 && p.Symbols[i-1].Range.StartByte > sym.Range.StartByte {
				t.Errorf("%s: symbols out of source order at %s", s.file, sym.QualifiedName)
			}
			if !strings.HasSuffix(sym.QualifiedName, sym.Name) || (sym.Container != "" && !strings.HasPrefix(sym.QualifiedName, sym.Container)) {
				t.Errorf("%s: qualified %q, container %q, name %q", s.file, sym.QualifiedName, sym.Container, sym.Name)
			}
		}
		for i, c := range p.Comments {
			if err := c.Kind.Validate(); err != nil {
				t.Errorf("%s comment %d: %v", s.file, i, err)
			}
			if err := c.Range.Validate(len(src)); err != nil {
				t.Errorf("%s comment %d: %v", s.file, i, err)
			}
			if i > 0 && p.Comments[i-1].Range.EndByte > c.Range.StartByte {
				t.Errorf("%s: comments overlap or are out of order at %d", s.file, i)
			}
		}
	}
}

func lastSegment(name string) string {
	if i := strings.LastIndexAny(name, ".:"); i >= 0 {
		return name[i+1:]
	}
	return name
}

func TestAllAndSupports(t *testing.T) {
	all := All()
	if len(all) != len(contract.Families()) {
		t.Fatalf("All() has %d extractors, want %d", len(all), len(contract.Families()))
	}
	for _, info := range contract.Languages() {
		n := 0
		for _, e := range all {
			if e.Supports(info.Language) {
				n++
			}
		}
		want := 0
		if info.Language.HasGrammar() {
			want = 1
		}
		if n != want {
			t.Errorf("%s is supported by %d extractors, want %d", info.Language, n, want)
		}
	}
	if _, err := extractorFor(t, contract.Go).Extract(t.Context(), contract.Rust, []byte("fn main() {}")); err == nil {
		t.Error("the Go extractor accepted Rust")
	}
}

func TestPartialOnSyntaxError(t *testing.T) {
	p := extract(t, contract.Go, []byte("package p\n\nfunc Good() {}\n\nfunc broken( {\n"))
	if !p.Partial {
		t.Error("a file with syntax errors is not partial")
	}
	if !slices.ContainsFunc(p.Symbols, func(s contract.Symbol) bool { return s.Name == "Good" }) {
		t.Errorf("symbols before the error are lost: %+v", p.Symbols)
	}
}

func TestTooLargeIsPartial(t *testing.T) {
	src := bytes.Repeat([]byte("// x\n"), MaxSourceBytes/5+1)
	p := extract(t, contract.Go, src)
	if !p.Partial || len(p.Symbols) != 0 || len(p.Comments) != 0 {
		t.Errorf("oversized file: partial %v, %d symbols, %d comments", p.Partial, len(p.Symbols), len(p.Comments))
	}
}

func TestCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := extractorFor(t, contract.Python).Extract(ctx, contract.Python, readSample(t, "sample.py"))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Extract with a cancelled context: %v", err)
	}
	// The parser goes back to the pool and still works.
	extract(t, contract.Python, readSample(t, "sample.py"))
}

// doneContext is done from the start but reports no error at first, so
// Extract's up-front check passes and the parse itself must stop.
type doneContext struct {
	context.Context
	done chan struct{}
	errs int
	mu   sync.Mutex
}

func (c *doneContext) Done() <-chan struct{} { return c.done }

func (c *doneContext) Err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.errs++
	if c.errs == 1 {
		return nil
	}
	return context.Canceled
}

// TestCancelledMidParse checks that a context that ends during the parse
// stops it through the parser's cancellation flag, and that the parser can be
// used again afterwards.
func TestCancelledMidParse(t *testing.T) {
	g := loadRegistry().grammars[contract.Go]
	pp, err := g.parsers.get()
	if err != nil {
		t.Fatal(err)
	}
	defer g.parsers.put(pp)
	var src bytes.Buffer
	src.WriteString("package p\n")
	for src.Len() < MaxSourceBytes-100 {
		src.WriteString("func F(a, b int) int { return a + b*2 }\n")
	}
	ctx := &doneContext{Context: context.Background(), done: make(chan struct{})}
	close(ctx.done)
	if tree := pp.parse(ctx, src.Bytes()); tree != nil {
		tree.Close()
		t.Fatal("the parse ran to completion after the context ended")
	}
	// The flag itself stops the C parser (the case above cannot tell whether
	// the parse stopped early or its result was dropped).
	atomic.StoreUintptr(pp.cancel, 1)
	if tree := pp.parser.Parse(src.Bytes(), nil); tree != nil {
		tree.Close()
		t.Fatal("the C parser ignores the cancellation flag")
	}
	pp.parser.Reset()
	tree := pp.parse(context.Background(), []byte("package p\nfunc G() {}\n"))
	if tree == nil {
		t.Fatal("the parser does not work after a cancelled parse")
	}
	defer tree.Close()
	if tree.RootNode().HasError() {
		t.Error("the parse after a cancelled parse has errors")
	}
}

// TestLineEndings checks lines and columns against doc.SourceRange: CRLF and
// lone CR both end a line.
func TestLineEndings(t *testing.T) {
	src := []byte("package p\r\n\r/* Doc. */\rfunc F() {}\r\n")
	p := extract(t, contract.Go, src)
	if len(p.Symbols) != 1 {
		t.Fatalf("symbols: %+v", p.Symbols)
	}
	r := p.Symbols[0].Range
	if r.StartLine != 4 || r.EndLine != 4 || r.Col != 1 || string(src[r.StartByte:r.EndByte]) != "func F() {}" {
		t.Errorf("range %+v", r)
	}
	if p.Symbols[0].DocComment != "Doc." {
		t.Errorf("doc comment %q", p.Symbols[0].DocComment)
	}
}

// TestConcurrentDeterministic extracts every sample from many goroutines and
// compares the results with a sequential run.
func TestConcurrentDeterministic(t *testing.T) {
	want := make([][]byte, len(samples))
	for i, s := range samples {
		want[i] = mustJSON(t, extract(t, s.lang, readSample(t, s.file)))
	}
	var wg sync.WaitGroup
	errs := make(chan string, 8*len(samples))
	for range 8 {
		for i, s := range samples {
			src := readSample(t, s.file)
			wg.Go(func() {
				p, err := extractorFor(t, s.lang).Extract(context.Background(), s.lang, src)
				switch {
				case err != nil:
					errs <- err.Error()
				case !bytes.Equal(mustJSON(t, p), want[i]):
					errs <- s.file + ": concurrent result differs"
				}
			})
		}
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Error(e)
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v, json.Deterministic(true))
	if err != nil {
		t.Error(err)
	}
	return b
}

// TestNoCMemoryLeak counts tree-sitter's live C blocks around many
// extractions: parsers, trees, query cursors and tree cursors are all freed.
// Not parallel: the allocator is process-wide.
func TestNoCMemoryLeak(t *testing.T) {
	reg := loadRegistry()
	if reg.err != nil {
		t.Fatal(reg.err)
	}
	counter := installAllocCounter()
	defer uninstallAllocCounter()
	srcs := make([][]byte, len(samples))
	for i, s := range samples {
		srcs[i] = readSample(t, s.file)
	}
	run := func(rounds int) {
		for range rounds {
			for i, s := range samples {
				extract(t, s.lang, srcs[i])
			}
		}
	}
	drain := func() {
		for _, g := range reg.grammars {
			g.parsers.drain()
		}
	}
	run(1)
	drain()
	base := counter.liveBlocks()
	run(50)
	drain()
	if got := counter.liveBlocks(); got != base {
		t.Errorf("live tree-sitter blocks: %d before 50 rounds, %d after", base, got)
	}
	if base != 0 {
		t.Errorf("%d tree-sitter blocks outlive their extraction", base)
	}
}

// TestKeysUniquePerFile pins the §9.1.1 key rule on inputs that used to
// produce the same qualified name and signature hash twice.
func TestKeysUniquePerFile(t *testing.T) {
	cases := []struct {
		name  string
		lang  contract.Language
		src   string
		names []string // qualified names expected, in order
	}{
		{
			"rust trait impls", contract.Rust,
			"struct X;\nimpl fmt::Display for X { fn fmt(&self) {} }\nimpl fmt::Debug for X { fn fmt(&self) {} }\nimpl From< Vec<u8> > for X { fn from(a: Vec<u8>) {} }\nimpl From<String> for X { fn from(a: String) {} }\nimpl X { fn new() {} }\n",
			[]string{"X", "X::Display::fmt", "X::Debug::fmt", "X::From<Vec<u8>>::from", "X::From<String>::from", "X::new"},
		},
		{
			"c preprocessor alternatives", contract.C,
			"#ifdef A\n#define X 1\n#else\n#define X 2\n#endif\n",
			[]string{"X"},
		},
		{
			"python reassignment", contract.Python,
			"logger = None\nlogger = make()\n",
			nil,
		},
		{
			"go trailing comment is not a doc", contract.Go,
			"package p\n\nvar x = 1 // counter, not docs\nfunc F() {}\n",
			[]string{"F"},
		},
	}
	for _, c := range cases {
		p := extract(t, c.lang, []byte(c.src))
		seen := map[[2]string]bool{}
		var names []string
		for _, s := range p.Symbols {
			id := [2]string{s.QualifiedName, s.SignatureHash}
			if seen[id] {
				t.Errorf("%s: duplicate key for %s", c.name, s.QualifiedName)
			}
			seen[id] = true
			names = append(names, s.QualifiedName)
			if c.name == "go trailing comment is not a doc" && s.DocComment != "" {
				t.Errorf("%s: doc %q attached", c.name, s.DocComment)
			}
		}
		if c.names != nil && !slices.Equal(names, c.names) {
			t.Errorf("%s: names %v, want %v", c.name, names, c.names)
		}
		if c.name == "python reassignment" && len(names) > 1 {
			t.Errorf("%s: %v, want at most one", c.name, names)
		}
	}
}
