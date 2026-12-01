//go:build !cgo

package treesitter

import "plumb.app/backend/internal/source/contract"

// Highlighter returns nil: tree-sitter needs cgo, and the highlight package falls back to one plain run.
func Highlighter() contract.Highlighter { return nil }
