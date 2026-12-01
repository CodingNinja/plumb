// Package enginepurity enforces never-break rule 1 (AM1 §4.4): engines are pure functions of their inputs.
//
// In any package under internal/engines it reports imports of time, os, net (and their subpackages), the store and
// git packages, math/rand, crypto/rand, cgo (import "C"), internal/indexer, internal/core/clock, internal/adapters,
// internal/protocol and internal/server, and every call to time.Now. Engines get their clock and their inputs as
// arguments.
//
// Allowed on purpose: engines may import other engines' packages (the engine graph is acyclic, which the Go
// compiler enforces) and the pure M3a packages under internal/markdown (fingerprint, claims, directives, lang).
//
// A waiver (//plumblint:ignore enginepurity <reason>) works as before; in engines it needs a lead decision.
package enginepurity

import (
	"go/ast"
	"go/types"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"

	"plumb.app/backend/tools/analyzers/scope"
)

// Analyzer is the engine purity check.
var Analyzer = &analysis.Analyzer{
	Name: "enginepurity",
	Doc:  "reports impure imports (time, os, net, store, git, math/rand, crypto/rand, cgo, indexer, clock, adapters, protocol, server) and time.Now in internal/engines",
	Run:  run,
}

// bannedReason returns why an engine may not import path, or "" when it may.
func bannedReason(path string) string {
	switch {
	case path == "time":
		return "engines get the clock as an argument"
	case path == "os" || strings.HasPrefix(path, "os/"):
		return "engines never touch the operating system"
	case path == "net" || strings.HasPrefix(path, "net/"):
		return "engines never use the network"
	case path == "math/rand" || path == "math/rand/v2":
		return "engines are deterministic: pass any randomness in"
	case path == "C":
		return "engines are pure Go: no cgo"
	case path == "crypto/rand":
		return "engines are deterministic: pass any randomness in"
	case scope.HasPathSegments(path, "internal/indexer"):
		return "engines sit below the indexer: the runner calls them, never the reverse"
	case scope.HasPathSegments(path, "internal/core/clock"):
		return "engines get time as data (L2Context.AsOf), never a clock"
	case scope.HasPathSegments(path, "internal/adapters"):
		return "engines read extracted facts from the store, never run adapters"
	case scope.HasPathSegments(path, "internal/protocol"):
		return "engines know nothing of the wire protocol"
	case scope.HasPathSegments(path, "internal/server"):
		return "engines know nothing of the server"
	case scope.HasPathSegments(path, "internal/store"):
		return "engines never read or write the store: they get inputs as arguments"
	case scope.HasPathSegments(path, "internal/git"):
		return "engines never run git: they get inputs as arguments"
	}
	return ""
}

func run(pass *analysis.Pass) (any, error) {
	if !scope.HasPathSegments(pass.Pkg.Path(), "internal/engines") {
		return nil, nil
	}
	for _, f := range pass.Files {
		for _, imp := range f.Imports {
			path, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				continue
			}
			if reason := bannedReason(path); reason != "" && !scope.Waived(pass.Fset, f, imp.Pos(), "enginepurity") {
				pass.Reportf(imp.Pos(), "engine package imports %q: %s", path, reason)
			}
		}
		// go/packages hands analyzers the cgo-processed file (no import "C" left): its real name is a build-cache
		// path, while line directives still show the source name.
		if pass.Fset.PositionFor(f.Package, false).Filename != pass.Fset.Position(f.Package).Filename &&
			!scope.Waived(pass.Fset, f, f.Package, "enginepurity") {
			pass.Reportf(f.Package, "engine package uses cgo: engines are pure Go")
		}
		ast.Inspect(f, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Now" {
				return true
			}
			if fn, ok := pass.TypesInfo.Uses[sel.Sel].(*types.Func); ok && fn.Pkg() != nil && fn.Pkg().Path() == "time" &&
				!scope.Waived(pass.Fset, f, sel.Pos(), "enginepurity") {
				pass.Reportf(sel.Pos(), "engine code calls time.Now: take the clock as an argument")
			}
			return true
		})
	}
	return nil, nil
}
