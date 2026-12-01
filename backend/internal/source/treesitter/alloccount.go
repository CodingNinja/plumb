//go:build cgo

package treesitter

/*
#include <stdlib.h>
*/
import "C"

import (
	"sync"
	"unsafe"

	ts "github.com/tree-sitter/go-tree-sitter"
)

// allocCounter is a tree-sitter allocator that counts the live blocks it
// handed out, so the leak test can show that parsing, querying and walking
// return every block (go test cannot use cgo in _test.go files). Blocks
// allocated before it was installed are freed normally and not counted.
type allocCounter struct {
	mu   sync.Mutex
	live map[unsafe.Pointer]struct{}
}

func installAllocCounter() *allocCounter {
	a := &allocCounter{live: make(map[unsafe.Pointer]struct{})}
	ts.SetAllocator(a.malloc, a.calloc, a.realloc, a.free)
	return a
}

// uninstallAllocCounter restores the default allocator; blocks still live are
// libc blocks and are freed normally.
func uninstallAllocCounter() { ts.SetAllocator(nil, nil, nil, nil) }

func (a *allocCounter) liveBlocks() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.live)
}

func (a *allocCounter) track(p unsafe.Pointer) unsafe.Pointer {
	if p != nil {
		a.mu.Lock()
		a.live[p] = struct{}{}
		a.mu.Unlock()
	}
	return p
}

func (a *allocCounter) malloc(size uint) unsafe.Pointer { return a.track(C.malloc(C.size_t(size))) }

func (a *allocCounter) calloc(num, size uint) unsafe.Pointer {
	return a.track(C.calloc(C.size_t(num), C.size_t(size)))
}

func (a *allocCounter) realloc(p unsafe.Pointer, size uint) unsafe.Pointer {
	a.mu.Lock()
	_, ours := a.live[p]
	delete(a.live, p)
	a.mu.Unlock()
	q := C.realloc(p, C.size_t(size))
	if q == nil && size > 0 && ours {
		a.track(p) // realloc failed: the old block is still live
		return nil
	}
	if ours || p == nil {
		return a.track(q)
	}
	return q
}

func (a *allocCounter) free(p unsafe.Pointer) {
	a.mu.Lock()
	delete(a.live, p)
	a.mu.Unlock()
	C.free(p)
}
