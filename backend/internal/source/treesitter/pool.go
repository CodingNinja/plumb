//go:build cgo

package treesitter

/*
#include <stdint.h>
#include <stdlib.h>
*/
import "C"

import (
	"context"
	"runtime"
	"sync/atomic"
	"unsafe"

	ts "github.com/tree-sitter/go-tree-sitter"
)

// pooledParser is a parser for one grammar with its cancellation flag. The flag
// lives in C memory because the parser keeps the pointer between calls (cgo
// forbids C from holding Go pointers).
type pooledParser struct {
	parser *ts.Parser
	cancel *uintptr
	// spent marks a parser whose last parse did not finish with a tree. Such a
	// parser is never reused: a parse cancelled while tree-sitter balances the
	// finished tree sets canceled_balancing, which ts_parser_reset does not
	// clear, so the next parse jumps to the balancing step with no tree and
	// aborts the process ("Assertion failed: (self->finished_tree.ptr)",
	// go-tree-sitter v0.25.0; design/perf/pf-13-cancelled-parser.md).
	spent bool
}

func newPooledParser(lang *ts.Language) (*pooledParser, error) {
	p := ts.NewParser()
	err := p.SetLanguage(lang)
	if err != nil {
		p.Close()
		return nil, err
	}
	flag := (*uintptr)(C.calloc(1, C.size_t(unsafe.Sizeof(uintptr(0)))))
	// The replacement, ParseWithOptions with a progress callback, never releases
	// the callback's handle (one leak per parse in go-tree-sitter v0.25.0):
	// decisions/m3a-09-c-memory.md.
	p.SetCancellationFlag(flag) //nolint:staticcheck // SA1019: the non-deprecated callback API leaks per parse
	return &pooledParser{parser: p, cancel: flag}, nil
}

func (pp *pooledParser) close() {
	pp.parser.SetCancellationFlag(nil) //nolint:staticcheck // SA1019: see newPooledParser
	pp.parser.Close()
	C.free(unsafe.Pointer(pp.cancel))
}

// parse parses src, stopping early when ctx is done. It returns nil when the
// parse was cancelled, and then marks the parser spent so the pool closes it
// instead of reusing it. The caller closes the tree.
func (pp *pooledParser) parse(ctx context.Context, src []byte) *ts.Tree {
	if ctx.Err() != nil {
		return nil
	}
	atomic.StoreUintptr(pp.cancel, 0)
	flag := pp.cancel
	fired := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		atomic.StoreUintptr(flag, 1)
		close(fired)
	})
	tree := pp.parser.Parse(src, nil)
	if stop() {
		if tree == nil {
			pp.spent = true
		}
		return tree
	}
	pp.spent = true
	// The callback ran or is running: wait for it, so it cannot cancel the
	// parser's next use, and drop the tree, which may be cut short.
	<-fired
	if tree != nil {
		tree.Close()
	}
	return nil
}

// parserPool keeps at most GOMAXPROCS idle parsers for one grammar, so each
// concurrent extraction gets its own parser (they are not goroutine-safe) and
// no C memory is left to the garbage collector: a parser that does not fit is
// closed at once.
type parserPool struct {
	lang *ts.Language
	idle chan *pooledParser
}

func newParserPool(lang *ts.Language) *parserPool {
	return &parserPool{lang: lang, idle: make(chan *pooledParser, runtime.GOMAXPROCS(0))}
}

func (p *parserPool) get() (*pooledParser, error) {
	select {
	case pp := <-p.idle:
		return pp, nil
	default:
		return newPooledParser(p.lang)
	}
}

func (p *parserPool) put(pp *pooledParser) {
	if pp.spent {
		pp.close()
		return
	}
	pp.parser.Reset()
	select {
	case p.idle <- pp:
	default:
		pp.close()
	}
}

// drain closes every idle parser (tests use it to count C allocations).
func (p *parserPool) drain() {
	for {
		select {
		case pp := <-p.idle:
			pp.close()
		default:
			return
		}
	}
}
