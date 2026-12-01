// Package scope holds the small helpers shared by the Plumb analyzers: which packages a rule applies to and how a
// single finding is waived.
package scope

import (
	"go/ast"
	"go/token"
	"strings"
)

// HasPathSegments reports whether the slash-separated segments in seq appear contiguously in importPath, for
// example HasPathSegments("plumb.app/backend/internal/engines/x", "internal/engines") is true. A "_test" suffix and
// the " [...]" variant text that go vet adds to test packages are ignored.
func HasPathSegments(importPath, seq string) bool {
	if i := strings.Index(importPath, " ["); i >= 0 {
		importPath = importPath[:i]
	}
	importPath = strings.TrimSuffix(importPath, "_test")
	return strings.Contains("/"+importPath+"/", "/"+seq+"/")
}

// IsTestFile reports whether f is a Go test file.
func IsTestFile(fset *token.FileSet, f *ast.File) bool {
	return strings.HasSuffix(fset.Position(f.Pos()).Filename, "_test.go")
}

// Waived reports whether the line holding pos, or the line directly above it, carries a comment of the form
//
//	//plumblint:ignore <analyzer> <reason>
//
// A waiver without a reason does not count: every exception has to say why.
func Waived(fset *token.FileSet, f *ast.File, pos token.Pos, analyzer string) bool {
	line := fset.Position(pos).Line
	prefix := "//plumblint:ignore " + analyzer + " "
	for _, group := range f.Comments {
		for _, c := range group.List {
			cl := fset.Position(c.Slash).Line
			if cl != line && cl != line-1 {
				continue
			}
			if strings.HasPrefix(c.Text, prefix) && strings.TrimSpace(strings.TrimPrefix(c.Text, prefix)) != "" {
				return true
			}
		}
	}
	return false
}
