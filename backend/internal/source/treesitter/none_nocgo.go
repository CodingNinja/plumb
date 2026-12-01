//go:build !cgo

// Package treesitter extracts code symbols and comments with the tree-sitter
// grammars of the 6 v1 families (APP_DESIGN §10.4, AM1 §4.2, V55). The
// grammars are C, so the extractors exist only in cgo builds: this build has
// none, and the source adapter falls back to the heuristic extractor.
package treesitter

import "plumb.app/backend/internal/source/contract"

// All returns no extractors: tree-sitter needs cgo.
func All() []contract.Extractor { return nil }
