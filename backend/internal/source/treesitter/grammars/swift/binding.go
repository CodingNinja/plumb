//go:build cgo

// Package swift is the tree-sitter-swift grammar, vendored because no
// published Go module of it both commits its generated parser and passes
// `go mod tidy` (decisions/m3a-09-swift-vendored.md). The C sources are the
// generated files of github.com/alex-pinkus/tree-sitter-swift tag
// 0.7.4-with-generated-files (commit 82bb3a533e08), unchanged; LICENSE is
// that repository's MIT licence.
package swift

// #cgo CFLAGS: -std=c11
// typedef struct TSLanguage TSLanguage;
// const TSLanguage *tree_sitter_swift(void);
import "C"

import "unsafe"

// Language returns the grammar's TSLanguage pointer for tree_sitter.NewLanguage.
func Language() unsafe.Pointer {
	return unsafe.Pointer(C.tree_sitter_swift())
}
