package content_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The content packages (AM1 §12 S33, S27, S14; design/plans/M3a-plan.md): pure
// functions of bytes and metadata, with no file, network, store, git, clock
// or randomness access.
var contentRoots = []string{"markdown", "adapters", "source"}

const module = "plumb.app/backend/internal/"

// bannedImports are forbidden in every content package: an exact path, or a
// path ending in "/" that bans the package and everything below it.
var bannedImports = []string{
	"os", "os/",
	"net", "net/",
	"database/sql", "database/sql/",
	"math/rand", "math/rand/",
	"syscall",
	module + "git", module + "git/",
	module + "watch", module + "watch/",
	module + "store", module + "store/",
	module + "indexer", module + "indexer/",
	module + "engines", module + "engines/",
	module + "service", module + "service/",
	module + "server", module + "server/",
	// S33: adapters get no clock; deadlines arrive in the context.
	module + "core/clock",
}

// bannedTimeFuncs read or wait on the wall clock (S14).
var bannedTimeFuncs = []string{"Now", "Since", "Until", "Sleep", "After", "AfterFunc", "Tick", "NewTimer", "NewTicker"}

// restrictedImports are allowed only under the given directory (relative to internal/, with a trailing "/").
var restrictedImports = []struct {
	path, allowedUnder, why string
}{
	{"C", "source/treesitter/", "cgo is allowed only in source/treesitter (behind //go:build cgo)"},
	{"github.com/tree-sitter/", "source/treesitter/", "tree-sitter is used only by source/treesitter"},
	{module + "protocol/gen", "markdown/render/", "only the render tree converter uses the generated plumb.v1 types"},
	{module + "protocol/gen/", "markdown/render/", "only the render tree converter uses the generated plumb.v1 types"},
}

type violation struct {
	pos token.Position
	msg string
}

func (v violation) String() string {
	return fmt.Sprintf("%s:%d: %s", v.pos.Filename, v.pos.Line, v.msg)
}

func matches(path, pattern string) bool {
	if strings.HasSuffix(pattern, "/") {
		return strings.HasPrefix(path, pattern)
	}
	return path == pattern
}

// checkFile returns the purity violations of one parsed file; rel is its
// slash path relative to backend/internal (for example "markdown/doc/doc.go").
func checkFile(fset *token.FileSet, rel string, f *ast.File) []violation {
	var out []violation
	timeNames := map[string]bool{}
	for _, imp := range f.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			out = append(out, violation{fset.Position(imp.Pos()), "unreadable import " + imp.Path.Value})
			continue
		}
		pos := fset.Position(imp.Pos())
		for _, b := range bannedImports {
			if matches(path, b) {
				out = append(out, violation{pos, fmt.Sprintf("imports %q (content code gets no file, network, store, git, clock or randomness access)", path)})
				break
			}
		}
		for _, r := range restrictedImports {
			if matches(path, r.path) && !strings.HasPrefix(rel, r.allowedUnder) {
				out = append(out, violation{pos, fmt.Sprintf("imports %q: %s", path, r.why)})
			}
		}
		if path == "time" {
			switch {
			case imp.Name == nil:
				timeNames["time"] = true
			case imp.Name.Name == ".":
				out = append(out, violation{pos, `dot-imports "time" (hides clock calls)`})
			case imp.Name.Name != "_":
				timeNames[imp.Name.Name] = true
			}
		}
	}
	if len(timeNames) > 0 {
		ast.Inspect(f, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if x, ok := sel.X.(*ast.Ident); ok && timeNames[x.Name] && slices.Contains(bannedTimeFuncs, sel.Sel.Name) {
				out = append(out, violation{fset.Position(sel.Pos()), fmt.Sprintf("uses time.%s (no clock in content code: take a context deadline or a work budget)", sel.Sel.Name)})
			}
			return true
		})
	}
	return out
}

// TestContentPurity parses every non-test Go file under internal/{markdown,adapters,source}.
func TestContentPurity(t *testing.T) {
	t.Parallel()
	// go test runs in backend/tests/content; the source tree is read through os.Root.
	internal, err := os.OpenRoot(filepath.Join("..", "..", "internal"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := internal.Close(); err != nil {
			t.Error(err)
		}
	})
	fsys := internal.FS()
	fset := token.NewFileSet()
	var violations []violation
	for _, root := range contentRoots {
		count := 0
		err := fs.WalkDir(fsys, root, func(rel string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == "testdata" {
					return fs.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(rel, ".go") || strings.HasSuffix(rel, "_test.go") {
				return nil
			}
			src, err := fs.ReadFile(fsys, rel)
			if err != nil {
				return err
			}
			f, err := parser.ParseFile(fset, rel, src, parser.ImportsOnly|parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			// ImportsOnly is enough to learn whether "time" is imported; parse the
			// whole file only then, to find the clock calls.
			if importsTime(f) {
				if f, err = parser.ParseFile(fset, rel, src, parser.SkipObjectResolution); err != nil {
					return err
				}
			}
			violations = append(violations, checkFile(fset, rel, f)...)
			count++
			return nil
		})
		if err != nil {
			t.Fatalf("walk internal/%s: %v", root, err)
		}
		if count == 0 {
			t.Errorf("internal/%s has no Go files: the purity check is looking in the wrong place", root)
		}
		t.Logf("internal/%s: %d files checked", root, count)
	}
	for _, v := range violations {
		t.Error(v)
	}
}

func importsTime(f *ast.File) bool {
	for _, imp := range f.Imports {
		if imp.Path.Value == `"time"` {
			return true
		}
	}
	return false
}

// TestContentPurityCatchesViolations proves the checker finds each kind of violation.
func TestContentPurityCatchesViolations(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, rel, src string
		want           int
	}{
		{"clean", "markdown/doc/a.go", `package a; import ("context"; "time"); func f(ctx context.Context) time.Duration { d, _ := ctx.Deadline(); _ = d; return time.Second }`, 0},
		{"os", "markdown/parse/a.go", `package a; import "os"; var _ = os.Args`, 1},
		{"os/exec", "adapters/manifest/a.go", `package a; import "os/exec"; var _ = exec.Command`, 1},
		{"net/http", "source/heuristic/a.go", `package a; import "net/http"; var _ = http.Get`, 1},
		{"database/sql", "adapters/config/a.go", `package a; import "database/sql"; var _ sql.DB`, 1},
		{"math/rand/v2", "markdown/fingerprint/a.go", `package a; import "math/rand/v2"; var _ = rand.N[int]`, 1},
		{"store", "adapters/registry/a.go", `package a; import _ "plumb.app/backend/internal/store/records"`, 1},
		{"git", "adapters/commitmsg/a.go", `package a; import _ "plumb.app/backend/internal/git"`, 1},
		{"clock", "markdown/parse/a.go", `package a; import _ "plumb.app/backend/internal/core/clock"`, 1},
		{"core ok", "markdown/parse/a.go", `package a; import _ "plumb.app/backend/internal/core"`, 0},
		{"time.Now", "markdown/parse/a.go", `package a; import "time"; var _ = time.Now()`, 1},
		{"aliased time", "markdown/parse/a.go", `package a; import tm "time"; func f() { tm.Sleep(1); _ = tm.NewTicker }`, 2},
		{"dot time", "markdown/parse/a.go", `package a; import . "time"; var _ = Second`, 1},
		{"cgo outside", "source/heuristic/a.go", `package a; import "C"`, 1},
		{"cgo inside", "source/treesitter/swift.go", `package a; import "C"`, 0},
		{"tree-sitter outside", "adapters/source/a.go", `package a; import _ "github.com/tree-sitter/go-tree-sitter"`, 1},
		{"tree-sitter inside", "source/treesitter/a.go", `package a; import _ "github.com/tree-sitter/go-tree-sitter"`, 0},
		{"gen outside render", "markdown/parse/a.go", `package a; import _ "plumb.app/backend/internal/protocol/gen"`, 1},
		{"gen in render", "markdown/render/a.go", `package a; import _ "plumb.app/backend/internal/protocol/gen"`, 0},
	}
	for _, c := range cases {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, c.rel, c.src, parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := checkFile(fset, c.rel, f); len(got) != c.want {
			t.Errorf("%s: %d violations %v, want %d", c.name, len(got), got, c.want)
		}
	}
}
