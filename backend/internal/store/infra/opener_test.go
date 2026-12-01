package infra_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// opener is the one file allowed to call sql.Open (S41), relative to backend/.
const opener = "internal/store/infra/infra.go"

// TestSQLOpenOnlyInInfra parses every Go file under backend/ (except spikes/ and testdata) and fails on a call of
// database/sql's Open or OpenDB anywhere but the opener, so every database goes through OpenDB.
func TestSQLOpenOnlyInInfra(t *testing.T) {
	t.Parallel()
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		t.Fatalf("backend module root not found at %s: %v", root, err)
	}
	found := 0
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if d.IsDir() {
			if rel == "spikes" || d.Name() == "testdata" || (rel != "." && d.Name()[0] == '.') {
				return filepath.SkipDir
			}
			return nil
		}
		if filepath.Ext(path) != ".go" {
			return nil
		}
		calls, err := sqlOpenCalls(path)
		if err != nil {
			return err
		}
		for _, pos := range calls {
			if filepath.ToSlash(rel) == opener {
				found++
				continue
			}
			t.Errorf("%s:%d calls sql.Open: open databases with infra.OpenDB (AM1 §12 S41)", rel, pos.Line)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if found != 1 {
		t.Errorf("%s has %d sql.Open calls, want exactly 1 (is the scan still seeing it?)", opener, found)
	}
}

// sqlOpenCalls returns the positions of database/sql Open and OpenDB references in the file, under any import name.
func sqlOpenCalls(path string) ([]token.Position, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	name := ""
	for _, imp := range f.Imports {
		if p, err := strconv.Unquote(imp.Path.Value); err == nil && p == "database/sql" {
			name = "sql"
			if imp.Name != nil {
				name = imp.Name.Name
			}
		}
	}
	if name == "" || name == "_" {
		return nil, nil
	}
	var out []token.Position
	ast.Inspect(f, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if x, ok := sel.X.(*ast.Ident); ok && x.Name == name && (sel.Sel.Name == "Open" || sel.Sel.Name == "OpenDB") {
			out = append(out, fset.Position(sel.Pos()))
		}
		return true
	})
	return out, nil
}
