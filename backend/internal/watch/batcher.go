package watch

import (
	"sync/atomic"
	"time"
)

// batcher turns pushes from an OS source into delivered batches. A batch is held for latency after its first event
// (zero: deliver at once), events for the same path inside one batch are merged, and while the consumer is slow new
// events keep merging into the pending batch instead of blocking the source. Past maxPending events the batch
// collapses to MustScanSubDirs|UserDropped for each root.
type batcher struct {
	in      chan []Event
	out     chan []Event
	done    chan struct{}
	quit    chan struct{}
	latency time.Duration
	roots   []string
	limit   int
	lastID  atomic.Uint64
}

func newBatcher(latency time.Duration, roots []string, startID uint64) *batcher {
	return newBatcherLimit(latency, roots, startID, maxPending)
}

func newBatcherLimit(latency time.Duration, roots []string, startID uint64, limit int) *batcher {
	b := &batcher{
		in:      make(chan []Event),
		out:     make(chan []Event),
		done:    make(chan struct{}),
		quit:    make(chan struct{}),
		latency: latency,
		roots:   roots,
		limit:   limit,
	}
	b.lastID.Store(startID)
	go b.run()
	return b
}

// push hands events to the batcher. It returns false once the batcher has stopped.
func (b *batcher) push(evs []Event) bool {
	if len(evs) == 0 {
		return true
	}
	select {
	case b.in <- evs:
		return true
	case <-b.done:
		return false
	}
}

// close stops the batcher and closes out; pending events are dropped.
func (b *batcher) close() {
	select {
	case <-b.quit:
	default:
		close(b.quit)
	}
	<-b.done
}

type pendingBatch struct {
	events     []Event
	index      map[string]int
	overflowed bool
}

func (p *pendingBatch) add(evs []Event, limit int, roots []string) {
	if p.overflowed {
		return
	}
	if p.index == nil {
		p.index = make(map[string]int)
	}
	for _, e := range evs {
		if i, ok := p.index[e.Path]; ok && mergeable(p.events[i], e) {
			p.events[i] = merge(p.events[i], e)
			continue
		}
		if len(p.events) >= limit {
			p.events = rootsEvents(roots, MustScanSubDirs|UserDropped)
			p.overflowed = true
			return
		}
		p.index[e.Path] = len(p.events)
		p.events = append(p.events, e)
	}
}

// mergeable: renames stay separate events so their pairing survives; everything else for one path merges.
func mergeable(a, b Event) bool {
	return !a.Flags.Any(ItemRenamed) && !b.Flags.Any(ItemRenamed)
}

func merge(a, b Event) Event {
	a.Flags |= b.Flags
	a.ID = max(a.ID, b.ID)
	if b.FileID != 0 {
		a.FileID = b.FileID
	}
	return a
}

func (b *batcher) run() {
	defer close(b.done)
	defer close(b.out)
	var (
		pending pendingBatch
		timer   *time.Timer
		timerC  <-chan time.Time
		ready   bool
	)
	for {
		var out chan []Event
		if ready && len(pending.events) > 0 {
			out = b.out
		}
		select {
		case <-b.quit:
			if timer != nil {
				timer.Stop()
			}
			return
		case evs := <-b.in:
			pending.add(evs, b.limit, b.roots)
			if !ready && timerC == nil {
				if b.latency <= 0 {
					ready = true
				} else {
					timer = time.NewTimer(b.latency)
					timerC = timer.C
				}
			}
		case <-timerC:
			timerC = nil
			ready = true
		case out <- pending.events:
			var last uint64
			for _, e := range pending.events {
				last = max(last, e.ID)
			}
			if last > b.lastID.Load() {
				b.lastID.Store(last)
			}
			pending = pendingBatch{}
			ready = false
		}
	}
}
