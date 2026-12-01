package daemon

import (
	"slices"
	"sync"
	"time"

	"plumb.app/backend/internal/indexer/pipeline"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
)

// settledWindow is the shortest time between two findings.settled flushes of one repository: a repository with many
// snapshots settling in a burst (a cold start, a branch switch) wakes a window once every few seconds, not once per
// snapshot (decisions/b2-46-settled.md).
const settledWindow = 3 * time.Second

// settledBatch coalesces the settled reports of one repository: counts of one snapshot inside a window add up, and
// the first report after a quiet period goes out at once.
type settledBatch struct {
	mu      sync.Mutex
	pending map[string]*gen.FindingsSettled // by snapshot view id
	last    time.Time
	timer   *time.Timer
}

// onSettled is pipeline.Deps.Settled: one snapshot's checks finished and swapped their findings in.
func (rt *RepoRuntime) onSettled(s pipeline.Settled) {
	rt.pokeAI()
	b := &rt.settled
	view := s.Snapshot.ViewID()
	b.mu.Lock()
	if b.pending == nil {
		b.pending = map[string]*gen.FindingsSettled{}
	}
	e := b.pending[view]
	if e == nil {
		e = &gen.FindingsSettled{RepoID: rt.id.String(), Snapshot: view}
		b.pending[view] = e
	}
	e.Added += int64(s.Added)
	e.Removed += int64(s.Removed)
	e.Changed += int64(s.Changed)
	if b.timer != nil { // a flush is already scheduled: this report goes with it
		b.mu.Unlock()
		return
	}
	wait := max(settledWindow-rt.d.clk.Now().Sub(b.last), 0)
	if wait == 0 {
		b.mu.Unlock()
		rt.flushSettled()
		return
	}
	b.timer = time.AfterFunc(wait, rt.flushSettled)
	b.mu.Unlock()
}

// flushSettled publishes what has been coalesced, one event per snapshot, in view id order.
func (rt *RepoRuntime) flushSettled() {
	b := &rt.settled
	b.mu.Lock()
	out := b.pending
	b.pending, b.timer, b.last = nil, nil, rt.d.clk.Now()
	b.mu.Unlock()
	if rt.ctx == nil || rt.ctx.Err() != nil {
		return
	}
	views := make([]string, 0, len(out))
	for v := range out {
		views = append(views, v)
	}
	slices.Sort(views)
	for _, v := range views {
		rt.d.events.Publish(rt.ctx, kit.Event{
			Topic: gen.TopicFindingsSettled, Key: rt.id.String(), Kind: gen.EventKindFindingsSettledV1, Data: out[v],
		})
	}
}

// stopSettled drops a scheduled flush (the runtime is closing).
func (rt *RepoRuntime) stopSettled() {
	b := &rt.settled
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.timer != nil {
		b.timer.Stop()
		b.timer = nil
	}
	b.pending = nil
}
