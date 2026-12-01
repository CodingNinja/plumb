//go:build cgo

package treesitter

import (
	"bytes"
	"context"
	"math/rand/v2"
	"runtime"
	"sync"
	"testing"
	"time"

	"plumb.app/backend/internal/source/contract"
)

// TestCancelledParsesUnderLoad cancels pooled parses at random points, from
// many goroutines at once, and checks that every parser the pool hands out
// still parses. A parse cancelled while tree-sitter balances the finished tree
// leaves the C parser half done in a way ts_parser_reset does not clear; reusing
// that parser aborted the process (SIGABRT, "Assertion failed:
// (self->finished_tree.ptr)", pf-13). The pool must never hand one out again.
func TestCancelledParsesUnderLoad(t *testing.T) {
	g := loadRegistry().grammars[contract.Go]
	var src bytes.Buffer
	src.WriteString("package p\n")
	for src.Len() < 64<<10 {
		src.WriteString("func F(a, b int) int { return a + b*2 }\nvar x = []int{1, 2, 3, 4, 5, 6, 7, 8}\n")
	}
	workers := 2 * runtime.GOMAXPROCS(0)
	const rounds = 15
	var wg sync.WaitGroup
	for w := range workers {
		wg.Go(func() {
			rng := rand.New(rand.NewPCG(uint64(w), 13))
			for range rounds {
				// Time a full parse under the current load (it also shows the
				// pooled parser still works), then cancel the next one close to
				// its end, where the balancing runs.
				start := time.Now()
				if !parseOnce(t, g, context.Background(), src.Bytes()) {
					t.Error("a pooled parser returned no tree after a cancelled parse")
					return
				}
				d := time.Since(start)
				after := d*7/10 + time.Duration(rng.Int64N(int64(d)*6/10+1))
				ctx, cancel := context.WithTimeout(context.Background(), after)
				parseOnce(t, g, ctx, src.Bytes())
				cancel()
			}
		})
	}
	wg.Wait()
}

// parseOnce parses src with a pooled parser and reports whether it got a tree.
func parseOnce(t *testing.T, g *grammar, ctx context.Context, src []byte) bool {
	t.Helper()
	pp, err := g.parsers.get()
	if err != nil {
		t.Fatal(err)
	}
	defer g.parsers.put(pp)
	tree := pp.parse(ctx, src)
	if tree == nil {
		return false
	}
	tree.Close()
	return true
}
