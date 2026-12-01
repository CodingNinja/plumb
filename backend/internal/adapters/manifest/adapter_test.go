package manifest_test

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"flag"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/adapters/manifest"
	"plumb.app/backend/internal/core"
)

var update = flag.Bool("update", false, "rewrite the golden files in testdata")

func repoPath(tb testing.TB, p string) core.RepoPath {
	tb.Helper()
	rp, err := core.ParseRepoPath(p)
	if err != nil {
		tb.Fatal(err)
	}
	return rp
}

func read(tb testing.TB, path string, src []byte) manifest.Result {
	tb.Helper()
	r, err := (manifest.Adapter{}).Read(context.Background(), contract.Input{
		Path: repoPath(tb, path), Bytes: src, Sniff: contract.SniffOf(src),
	})
	if err != nil {
		tb.Fatalf("%s: %v", path, err)
	}
	return r
}

func TestIdentity(t *testing.T) {
	a := manifest.Adapter{}
	if a.ID() != contract.Manifest || a.Version() != manifest.Version {
		t.Errorf("id %q version %d", a.ID(), a.Version())
	}
}

func TestMatch(t *testing.T) {
	yes := []string{
		"package.json", "pnpm-lock.yaml", "yarn.lock", "package-lock.json", "bun.lockb", ".nvmrc", ".node-version",
		".tool-versions", ".python-version", "Makefile", "justfile", "Dockerfile", "Package.swift", "Cargo.toml",
		"go.mod", "pyproject.toml", "requirements.txt", "requirements-dev.txt", "requirements_test.txt", "Gemfile",
		"build.gradle", "build.gradle.kts", "CMakeLists.txt", "apps/web/package.json", "services/api/Dockerfile",
		"Dockerfile.prod",
	}
	no := []string{"README.md", "tsconfig.json", "main.go", "docs/requirements.md", "requirements.md", "Gemfile.lock", "settings.gradle"}
	for _, p := range yes {
		score, ok := (manifest.Adapter{}).Match(repoPath(t, p), nil)
		if !ok || score != manifest.MatchScore {
			t.Errorf("Match(%s) = %d, %v", p, score, ok)
		}
	}
	for _, p := range no {
		if _, ok := (manifest.Adapter{}).Match(repoPath(t, p), nil); ok {
			t.Errorf("Match(%s) claimed", p)
		}
	}
}

// goldens maps a testdata file to the repository path it stands for.
var goldens = map[string]string{
	"package.json":         "package.json",
	"pnpm-lock.yaml":       "pnpm-lock.yaml",
	"yarn.lock":            "yarn.lock",
	"package-lock.json":    "package-lock.json",
	"bun.lockb":            "bun.lockb",
	".nvmrc":               ".nvmrc",
	".node-version":        ".node-version",
	".tool-versions":       ".tool-versions",
	".python-version":      ".python-version",
	"requirements-dev.txt": "requirements-dev.txt",
	"Gemfile":              "Gemfile",
	"pyproject.toml":       "services/telemetry/pyproject.toml",
	"Cargo.toml":           "Cargo.toml",
	"go.mod":               "go.mod",
	"Package.swift":        "kit/Package.swift",
	"Makefile":             "Makefile",
	"justfile":             "justfile",
	"Dockerfile":           "Dockerfile",
	"build.gradle.kts":     "build.gradle.kts",
	"CMakeLists.txt":       "native/CMakeLists.txt",
}

type goldenOf struct {
	Facts       []contract.Fact         `json:"facts"`
	Entities    []contract.EntityRecord `json:"entities"`
	Symbols     []symbolLine            `json:"symbols"`
	Diagnostics []manifest.Diagnostic   `json:"diagnostics"`
}

type symbolLine struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
	Line int    `json:"line"`
	Text string `json:"signature"`
}

func goldenFor(r *manifest.Result) goldenOf {
	g := goldenOf{Facts: r.Output.Facts, Entities: r.Output.Entities, Diagnostics: r.Diagnostics}
	for i := range r.Output.Symbols {
		s := &r.Output.Symbols[i]
		g.Symbols = append(g.Symbols, symbolLine{string(s.Kind), s.Name, s.Range.StartLine, s.Signature})
	}
	return g
}

func TestGolden(t *testing.T) {
	for name, path := range goldens {
		t.Run(name, func(t *testing.T) {
			src, err := os.ReadFile(filepath.Join("testdata", name)) //nolint:gosec // testdata
			if err != nil {
				t.Fatal(err)
			}
			r := read(t, path, src)
			got, err := json.Marshal(goldenFor(&r), json.Deterministic(true), jsontext.WithIndent("  "))
			if err != nil {
				t.Fatal(err)
			}
			got = append(got, '\n')
			golden := filepath.Join("testdata", name+".golden.json")
			if *update {
				if err := os.WriteFile(golden, got, 0o600); err != nil { //nolint:gosec // testdata path
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(golden) //nolint:gosec // testdata
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, want) {
				t.Errorf("%s differs from its golden file (run go test -update to review)\n got: %s", name, got)
			}
			again := read(t, path, src)
			if !slices.EqualFunc(r.Output.Facts, again.Output.Facts, func(a, b contract.Fact) bool { return a == b }) {
				t.Error("two runs gave different facts")
			}
		})
	}
}

func factMap(r *manifest.Result) map[string]string {
	m := map[string]string{}
	for _, f := range r.Output.Facts {
		m[f.Key] = f.Value
	}
	return m
}

// TestTelltale is the entropy-small manifestFacts scenario: the repository
// has pnpm-lock.yaml and a .nvmrc that changed from 18 to 22.
func TestTelltale(t *testing.T) {
	pm := factMap(new(read(t, "pnpm-lock.yaml", []byte("lockfileVersion: '9.0'\n\nimporters:\n  .: {}\n"))))
	if pm["package_manager"] != "pnpm" {
		t.Errorf("package_manager = %q", pm["package_manager"])
	}
	node := read(t, ".nvmrc", []byte("22\n"))
	if got := factMap(&node)["node.version"]; got != "22" {
		t.Errorf("node.version = %q", got)
	}
	if f := node.Output.Facts[0]; f.Line != 1 || f.RuleID != "manifest.nvmrc@1" {
		t.Errorf("fact = %+v", f)
	}
}

func TestFirstFactWinsAndDiagnostics(t *testing.T) {
	r := read(t, ".tool-versions", []byte("python 3.12\npython 3.11\n"))
	if got := factMap(&r)["python.version"]; got != "3.12" {
		t.Errorf("kept %q", got)
	}
	if len(r.Output.Facts) != 1 || len(r.Diagnostics) != 1 {
		t.Fatalf("facts %d diagnostics %d", len(r.Output.Facts), len(r.Diagnostics))
	}
	d := r.Diagnostics[0]
	if d.Kind != "fact_conflict" || d.Key != "python.version" || d.Value != "3.11" || d.Kept != "3.12" || d.Line != 2 {
		t.Errorf("diagnostic %+v", d)
	}
}

func TestRangesPointAtTheirLine(t *testing.T) {
	for name, path := range goldens {
		src, err := os.ReadFile(filepath.Join("testdata", name)) //nolint:gosec // testdata
		if err != nil {
			t.Fatal(err)
		}
		r := read(t, path, src)
		lines := strings.Split(string(src), "\n")
		for _, f := range r.Output.Facts {
			if f.Line < 0 || f.Line > len(lines) {
				t.Errorf("%s: fact %s line %d", name, f.Key, f.Line)
			}
		}
		for _, e := range r.Output.Entities {
			rg := e.Range
			if rg.StartLine < 1 || rg.EndLine != rg.StartLine || string(src[rg.StartByte:rg.EndByte]) != lines[rg.StartLine-1] {
				t.Errorf("%s: entity %s range %+v", name, e.Key, rg)
			}
		}
		for i := range r.Output.Symbols {
			rg := r.Output.Symbols[i].Range
			if string(src[rg.StartByte:rg.EndByte]) != lines[rg.StartLine-1] {
				t.Errorf("%s: symbol %s range %+v", name, r.Output.Symbols[i].Name, rg)
			}
		}
	}
}

func TestBOMAndCRLF(t *testing.T) {
	src := []byte("\xef\xbb\xbfnodejs 22.1.0\r\npython 3.12\r\n")
	r := read(t, ".tool-versions", src)
	f := r.Output.Facts
	if len(f) != 2 || f[0].Value != "22.1.0" || f[1].Line != 2 {
		t.Fatalf("facts %+v", f)
	}
}

func TestMalformed(t *testing.T) {
	r := read(t, "package.json", []byte(`{"scripts": {"a": `))
	if len(r.Diagnostics) != 1 || r.Diagnostics[0].Kind != "parse_error" {
		t.Errorf("diagnostics %+v", r.Diagnostics)
	}
	r = read(t, "Cargo.toml", []byte("[package\nname = 1"))
	if len(r.Diagnostics) != 1 || r.Diagnostics[0].Kind != "parse_error" {
		t.Errorf("diagnostics %+v", r.Diagnostics)
	}
	if out, err := (manifest.Adapter{}).Extract(context.Background(), contract.Input{Path: repoPath(t, "README.md"), Bytes: []byte("# x")}); err != nil || len(out.Facts) != 0 {
		t.Errorf("unknown file: %v %+v", err, out.Facts)
	}
}

// TestTruncations reads every prefix of every testdata file: no panic, and
// every range stays inside the file.
func TestTruncations(t *testing.T) {
	for name, path := range goldens {
		src, err := os.ReadFile(filepath.Join("testdata", name)) //nolint:gosec // testdata
		if err != nil {
			t.Fatal(err)
		}
		for n := 0; n <= len(src); n += 7 {
			r := read(t, path, src[:n])
			for _, e := range r.Output.Entities {
				if e.Range.EndByte > n {
					t.Fatalf("%s[:%d]: range %+v", name, n, e.Range)
				}
			}
		}
	}
}

func TestCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := (manifest.Adapter{}).Extract(ctx, contract.Input{Path: repoPath(t, ".nvmrc"), Bytes: []byte("22")})
	if err == nil {
		t.Error("cancelled context gave no error")
	}
}

func TestModuleRoots(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("testdata", "Package.swift"))
	if err != nil {
		t.Fatal(err)
	}
	m := factMap(new(read(t, "kit/Package.swift", src)))
	want := map[string]string{
		"module_root:Core": "kit/Sources/Core", "module_root:Net": "kit/Sources/Networking",
		"module_root:plumb-cli": "kit/Sources/plumb-cli", "module_root:CoreTests": "kit/Tests/CoreTests",
		"swift.tools": "5.9", "package.name": "PlumbKit",
	}
	for k, v := range want {
		if m[k] != v {
			t.Errorf("%s = %q, want %q", k, m[k], v)
		}
	}
	if _, ok := m["module_root:Commented"]; ok {
		t.Error("commented target read")
	}
}
