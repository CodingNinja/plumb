// Package maprange enforces the determinism rule (AM1 §4.4): Go randomises map iteration order, so a range over a
// map must not let that order reach output.
//
// It reports a range over a map whose body does any of the following without the order being fixed afterwards:
//   - appends to a slice that is not sorted (sort.* or slices.Sort*) later in the same function;
//   - concatenates onto a string with +=;
//   - sends on a channel, calls a function value (such as an iterator's yield), or writes with Write*, Print*,
//     Fprint* or Encode methods and functions.
//
// Collect keys with slices.Sorted(maps.Keys(m)) and range over those instead. Test files are skipped. A deliberate
// exception takes a //plumblint:ignore maprange <reason> comment.
package maprange

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"

	"plumb.app/backend/tools/analyzers/scope"
)

// Analyzer is the map-range determinism check.
var Analyzer = &analysis.Analyzer{
	Name: "maprange",
	Doc:  "reports a range over a map whose iteration order can reach output without sorting",
	Run:  run,
}

var outputNames = map[string]bool{
	"Write": true, "WriteString": true, "WriteByte": true, "WriteRune": true, "Encode": true, "EncodeElement": true,
	"Print": true, "Printf": true, "Println": true, "Fprint": true, "Fprintf": true, "Fprintln": true,
}

func run(pass *analysis.Pass) (any, error) {
	for _, f := range pass.Files {
		if scope.IsTestFile(pass.Fset, f) {
			continue
		}
		for _, decl := range f.Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			checkFunc(pass, f, fd.Body)
		}
	}
	return nil, nil
}

// checkFunc examines every map range in body; nested function literals are checked against their own body.
func checkFunc(pass *analysis.Pass, file *ast.File, body *ast.BlockStmt) {
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			checkFunc(pass, file, n.Body)
			return false
		case *ast.RangeStmt:
			if isMap(pass, n.X) {
				checkRange(pass, file, body, n)
			}
		}
		return true
	})
}

func isMap(pass *analysis.Pass, e ast.Expr) bool {
	t := pass.TypesInfo.TypeOf(e)
	if t == nil {
		return false
	}
	_, ok := t.Underlying().(*types.Map)
	return ok
}

func checkRange(pass *analysis.Pass, file *ast.File, fn *ast.BlockStmt, rs *ast.RangeStmt) {
	if scope.Waived(pass.Fset, file, rs.Pos(), "maprange") {
		return
	}
	var appended []string // slices appended to in the loop, as source text
	reason := ""
	ast.Inspect(rs.Body, func(n ast.Node) bool {
		if reason != "" {
			return false
		}
		switch n := n.(type) {
		case *ast.SendStmt:
			reason = "sends on a channel"
		case *ast.AssignStmt:
			if n.Tok == token.ADD_ASSIGN && len(n.Lhs) == 1 && isString(pass, n.Lhs[0]) {
				reason = "concatenates a string"
			}
		case *ast.CallExpr:
			reason = inspectCall(pass, n, &appended)
		}
		return true
	})
	if reason == "" {
		for _, target := range appended {
			if !sortedAfter(pass, fn, rs.End(), target) {
				reason = "appends to " + target + " without sorting it afterwards"
				break
			}
		}
	}
	if reason != "" {
		pass.Reportf(rs.For, "range over a map %s: map order is random, so sort the keys first (slices.Sorted(maps.Keys(m)))", reason)
	}
}

// inspectCall classifies one call in a map-range body, recording appended slices in appended.
func inspectCall(pass *analysis.Pass, call *ast.CallExpr, appended *[]string) string {
	switch fun := call.Fun.(type) {
	case *ast.Ident:
		switch obj := pass.TypesInfo.Uses[fun].(type) {
		case *types.Builtin:
			if obj.Name() == "append" && len(call.Args) > 0 {
				switch call.Args[0].(type) {
				case *ast.Ident, *ast.SelectorExpr:
					*appended = append(*appended, types.ExprString(call.Args[0]))
				}
			}
		case *types.Var:
			if _, isFunc := obj.Type().Underlying().(*types.Signature); isFunc {
				return "calls the function value " + fun.Name
			}
		}
	case *ast.SelectorExpr:
		if outputNames[fun.Sel.Name] {
			if _, isFunc := pass.TypesInfo.Uses[fun.Sel].(*types.Func); isFunc {
				return "writes output with " + fun.Sel.Name
			}
		}
	}
	return ""
}

func isString(pass *analysis.Pass, e ast.Expr) bool {
	t := pass.TypesInfo.TypeOf(e)
	if t == nil {
		return false
	}
	b, ok := t.Underlying().(*types.Basic)
	return ok && b.Info()&types.IsString != 0
}

// sortedAfter reports whether fn sorts the slice written as target in a call that starts after pos.
func sortedAfter(pass *analysis.Pass, fn *ast.BlockStmt, pos token.Pos, target string) bool {
	found := false
	ast.Inspect(fn, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || call.Pos() < pos || len(call.Args) == 0 || found {
			return !found
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		callee, ok := pass.TypesInfo.Uses[sel.Sel].(*types.Func)
		if !ok || callee.Pkg() == nil {
			return true
		}
		if isSorter(callee) {
			found = types.ExprString(call.Args[0]) == target
		}
		return true
	})
	return found
}

// isSorter reports whether fn is one of the standard sorting functions.
func isSorter(fn *types.Func) bool {
	switch fn.Pkg().Path() {
	case "slices":
		return strings.HasPrefix(fn.Name(), "Sort")
	case "sort":
		switch fn.Name() {
		case "Sort", "Stable", "Slice", "SliceStable", "Strings", "Ints", "Float64s":
			return true
		}
	}
	return false
}
