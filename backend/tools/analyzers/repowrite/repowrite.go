// Package repowrite enforces never-break rule 3 (AM1 §4.4): Plumb never writes to a repository.
//
// Calls that create, modify or remove files (os.Create, os.WriteFile, os.Remove, os.OpenFile with a write flag,
// the same methods on *os.Root, and the like) are allowed only in packages under internal/store, internal/spool
// and internal/datadir. Test files are exempt, because they work in temporary directories.
package repowrite

import (
	"go/ast"
	"go/constant"
	"go/types"

	"golang.org/x/tools/go/analysis"

	"plumb.app/backend/tools/analyzers/scope"
)

// Analyzer is the repository write ban.
var Analyzer = &analysis.Analyzer{
	Name: "repowrite",
	Doc:  "reports file-writing calls outside internal/store, internal/spool and internal/datadir",
	Run:  run,
}

var allowedPackages = []string{"internal/store", "internal/spool", "internal/datadir"}

var (
	osWriters = map[string]bool{
		"Create": true, "CreateTemp": true, "WriteFile": true, "Remove": true, "RemoveAll": true, "Rename": true,
		"Mkdir": true, "MkdirAll": true, "MkdirTemp": true, "Truncate": true, "Chmod": true, "Chown": true,
		"Lchown": true, "Chtimes": true, "Symlink": true, "Link": true,
	}
	ioutilWriters = map[string]bool{"WriteFile": true, "TempFile": true, "TempDir": true}
	rootWriters   = map[string]bool{
		"Create": true, "Remove": true, "RemoveAll": true, "Rename": true, "Mkdir": true, "MkdirAll": true,
		"Chmod": true, "Chown": true, "Lchown": true, "Chtimes": true, "Symlink": true, "Link": true, "WriteFile": true,
	}
	writeFlagNames = []string{"O_WRONLY", "O_RDWR", "O_APPEND", "O_CREATE", "O_EXCL", "O_TRUNC"}
)

func run(pass *analysis.Pass) (any, error) {
	for _, p := range allowedPackages {
		if scope.HasPathSegments(pass.Pkg.Path(), p) {
			return nil, nil
		}
	}
	for _, f := range pass.Files {
		if scope.IsTestFile(pass.Fset, f) {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if name := writerName(pass, call); name != "" && !scope.Waived(pass.Fset, f, call.Pos(), "repowrite") {
				pass.Reportf(call.Pos(), "%s writes to the file system: only internal/store, internal/spool and internal/datadir may do that", name)
			}
			return true
		})
	}
	return nil, nil
}

// writerName returns a display name when call writes to the file system, else "".
func writerName(pass *analysis.Pass, call *ast.CallExpr) string {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return ""
	}
	fn, ok := pass.TypesInfo.Uses[sel.Sel].(*types.Func)
	if !ok || fn.Pkg() == nil {
		return ""
	}
	sig, _ := fn.Type().(*types.Signature)
	name := fn.Name()
	switch {
	case sig != nil && sig.Recv() != nil:
		if fn.Pkg().Path() != "os" || !isOSRoot(sig.Recv().Type()) {
			return ""
		}
		if rootWriters[name] || (name == "OpenFile" && openFileWrites(pass, fn.Pkg(), call)) {
			return "os.Root." + name
		}
	case fn.Pkg().Path() == "os":
		if osWriters[name] || (name == "OpenFile" && openFileWrites(pass, fn.Pkg(), call)) {
			return "os." + name
		}
	case fn.Pkg().Path() == "io/ioutil":
		if ioutilWriters[name] {
			return "ioutil." + name
		}
	}
	return ""
}

func isOSRoot(t types.Type) bool {
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	named, ok := t.(*types.Named)
	return ok && named.Obj().Name() == "Root" && named.Obj().Pkg() != nil && named.Obj().Pkg().Path() == "os"
}

// openFileWrites reports whether the flag argument of an OpenFile call (os.OpenFile(name, flag, perm) or
// root.OpenFile(name, flag, perm)) may write. A flag that is not a compile-time constant is treated as writing,
// because it cannot be shown to be read-only. The flag bits come from the os package the code was checked against,
// so they are right for the target platform.
func openFileWrites(pass *analysis.Pass, osPkg *types.Package, call *ast.CallExpr) bool {
	if len(call.Args) < 2 {
		return true
	}
	tv, ok := pass.TypesInfo.Types[call.Args[1]]
	if !ok || tv.Value == nil {
		return true
	}
	flags, exact := constant.Int64Val(constant.ToInt(tv.Value))
	if !exact {
		return true
	}
	for _, flagName := range writeFlagNames {
		c, ok := osPkg.Scope().Lookup(flagName).(*types.Const)
		if !ok {
			return true
		}
		bit, exact := constant.Int64Val(constant.ToInt(c.Val()))
		if !exact || flags&bit != 0 {
			return true
		}
	}
	return false
}
