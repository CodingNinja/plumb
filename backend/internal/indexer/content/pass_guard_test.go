package content

import (
	"bytes"
	"context"
	"testing"
	"time"

	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/store/storetest"
)

func TestParseGuard(t *testing.T) {
	cases := []struct {
		size int
		want time.Duration
	}{
		{0, 500 * time.Millisecond},
		{300 << 10, 800 * time.Millisecond},
		{100 << 20, MaxParseTimeout},
	}
	for _, c := range cases {
		if got := ParseGuard(DefaultParseTimeout, c.size); got != c.want {
			t.Errorf("ParseGuard(%d) = %v, want %v", c.size, got, c.want)
		}
	}
	if got := ParseGuard(time.Minute, 1<<20); got != time.Minute {
		t.Errorf("a base above the cap must stay: got %v", got)
	}
}

// slowAdapter takes longer than the base guard to extract, as a 300 KB generated file did in the dogfood.
type slowAdapter struct {
	*fakeAdapter
	d time.Duration
}

func (a slowAdapter) Extract(ctx context.Context, in contract.Input) (contract.Output, error) {
	select {
	case <-time.After(a.d):
	case <-ctx.Done():
		return contract.Output{}, ctx.Err()
	}
	return a.fakeAdapter.Extract(ctx, in)
}

// TestLargeSlowParseIsNotDropped: a large file whose parse runs past the base 500 ms still gets its full row.
func TestLargeSlowParseIsNotDropped(t *testing.T) {
	e := telltale(t)
	p, err := New(&Deps{
		Source: e.spy, Index: e.r.Reader, Overlays: e.overlays, Content: e.contents, Selector: e.sel, Clock: e.clock,
	})
	storetest.NoErr(t, err, "New")
	data := bytes.Repeat([]byte("# generated\n"), 300<<10/12)
	a := slowAdapter{newFake("slow", false), DefaultParseTimeout + 100*time.Millisecond}
	path, err := core.ParseRepoPath("gen/big.md")
	storetest.NoErr(t, err, "path")
	ex := p.extract(t.Context(), job{l: &loaded{data: data}, adapter: a, path: path})
	if ex.timedOut || ex.failed || ex.rec == nil {
		t.Fatalf("a slow parse of %d bytes was dropped: %+v", len(data), ex)
	}
}
