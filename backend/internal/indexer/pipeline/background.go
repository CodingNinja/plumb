package pipeline

import (
	"context"
	"slices"
	"sync"

	"plumb.app/backend/internal/store"
)

// Background derive (ix-02, decisions/ix-02-background-worktrees.md). A full run derives the priority snapshots at
// once (P1: the default, the active worktree and the snapshots the user picked lately) and leaves every other
// snapshot to the background (P3): the daemon queues one DeriveBackground job per snapshot, so file changes and the
// user's own jobs run between them, and a snapshot the user picks moves to the front (Prioritise). Until its derive
// has run a background snapshot reports BackgroundPending, which the service answers as "indexing", never as empty.
//
// Measured on telltale (handoffs/ix-02.md): every snapshot costs about 100 s of derive whatever its diff, and each
// of the three symbol tiers re-derived all 20 snapshots, so a cold index took about 2 h before the last snapshot was
// current. Now a tier re-derives only the priority snapshots; the others are derived once, after the last tier.

// pickedLimit bounds the snapshots a user pick keeps in the priority set: the most recent ones stay P1.
const pickedLimit = 4

// background is the queue of snapshots waiting for their background derive and the user's recent picks. It has its
// own lock: the service reads it while a run holds p.mu for minutes.
type background struct {
	mu      sync.Mutex
	pending []store.SnapshotKey // in derive order; picks move to the front
	total   int                 // the snapshots queued by the last full run (the others stage's total)
	picked  []store.SnapshotKey // most recent last, at most pickedLimit
}

func (b *background) isPending(key store.SnapshotKey) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Contains(b.pending, key)
}

func (b *background) isPicked(key store.SnapshotKey) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Contains(b.picked, key)
}

func (b *background) set(keys []store.SnapshotKey) {
	b.mu.Lock()
	defer b.mu.Unlock()
	// a pick still waiting keeps its place at the front, the latest pick first
	var front []store.SnapshotKey
	for _, k := range slices.Backward(b.picked) {
		if slices.Contains(keys, k) {
			front = append(front, k)
		}
	}
	rest := slices.DeleteFunc(slices.Clone(keys), func(k store.SnapshotKey) bool { return slices.Contains(front, k) })
	b.pending = append(front, rest...)
	b.total = len(b.pending)
}

// progress is how many of the queued snapshots are done, of how many.
func (b *background) progress() (done, total int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return max(b.total-len(b.pending), 0), b.total
}

func (b *background) next() (store.SnapshotKey, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.pending) == 0 {
		return store.SnapshotKey{}, false
	}
	return b.pending[0], true
}

func (b *background) done(key store.SnapshotKey) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.pending = slices.DeleteFunc(b.pending, func(k store.SnapshotKey) bool { return k == key })
}

func (b *background) keys() []store.SnapshotKey {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.pending)
}

// pick records key as the user's latest pick and moves it to the front of the queue; it reports whether key was
// waiting there.
func (b *background) pick(key store.SnapshotKey) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.picked = slices.DeleteFunc(b.picked, func(k store.SnapshotKey) bool { return k == key })
	b.picked = append(b.picked, key)
	if len(b.picked) > pickedLimit {
		b.picked = slices.Delete(b.picked, 0, len(b.picked)-pickedLimit)
	}
	i := slices.Index(b.pending, key)
	if i < 0 {
		return false
	}
	b.pending = slices.Insert(slices.Delete(b.pending, i, i+1), 0, key)
	return true
}

// BackgroundPending reports whether snapshot key waits for its background derive: its rows are there but its
// findings, Today and other derived rows are not yet.
func (p *Pipeline) BackgroundPending(key store.SnapshotKey) bool { return p.bg.isPending(key) }

// BackgroundLeft reports whether any snapshot waits for its background derive.
func (p *Pipeline) BackgroundLeft() bool {
	_, ok := p.bg.next()
	return ok
}

// BackgroundKeys is the snapshots waiting for their background derive, in the order they will be derived.
func (p *Pipeline) BackgroundKeys() []store.SnapshotKey { return p.bg.keys() }

// ResumeBackground sets the snapshots left waiting by an earlier process (the daemon keeps the list in the index's
// meta table), so a restart goes on where it stopped instead of indexing again.
func (p *Pipeline) ResumeBackground(keys []store.SnapshotKey) { p.bg.set(keys) }

// Prioritise makes snapshot key a priority snapshot (the user picked it in the Scope menu, or a request reads it):
// it is derived next, and later full runs and symbol tiers derive it at once. It reports whether key was waiting for
// its background derive (the caller then makes sure a DeriveBackground job is queued).
func (p *Pipeline) Prioritise(key store.SnapshotKey) bool { return p.bg.pick(key) }

// DeriveBackground derives the next snapshot waiting for the background (L1, reattach, L2) and publishes it; more
// says whether others wait. One snapshot per call is the batch: the daemon runs each call as its own job, so new
// file changes and the user's jobs never wait behind more than one snapshot. A snapshot that is gone (evicted, or no
// longer selected) is dropped without work. A failure clears the queue and makes the next run a full one, which
// queues the snapshots again.
func (p *Pipeline) DeriveBackground(ctx context.Context) (more bool, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	key, ok := p.bg.next()
	if !ok {
		return false, nil
	}
	done, total := p.bg.progress()
	p.stage(Stage{ID: StageOthers, Status: StageRunning, Done: int64(done), Total: int64(total), Count: int64(total), Current: SnapshotLabel(key)})
	p.report(PhaseDerive, int64(done), int64(total)) // the bar counts the queued snapshots, not this one's own work
	err = p.deriveBackground(ctx, key)
	p.count(func(c *Counters) {
		if err != nil {
			c.Failed++
		} else {
			c.BackgroundDerives++
		}
	})
	if err != nil {
		p.needFull = true
		p.bg.set(nil)
		return false, err
	}
	p.bg.done(key)
	more = p.BackgroundLeft()
	if done, total = p.bg.progress(); more {
		p.stage(Stage{ID: StageOthers, Status: StageRunning, Done: int64(done), Total: int64(total), Count: int64(total)})
		p.report(PhaseDerive, int64(done), int64(total))
	} else {
		p.report(PhaseDerive, int64(total), int64(total))
		p.stage(Stage{ID: StageOthers, Status: StageDone, Done: int64(total), Total: int64(total), Count: int64(total)})
	}
	return more, nil
}

func (p *Pipeline) deriveBackground(ctx context.Context, key store.SnapshotKey) error {
	st, err := p.passes(ctx)
	if err != nil {
		return err
	}
	snaps, err := listSnapshots(ctx, st.index)
	if err != nil {
		return err
	}
	def := defaultOf(snaps)
	i := slices.IndexFunc(snaps, func(s store.Snapshot) bool { return s.Key == key })
	if i < 0 || snaps[i].State == store.SnapshotEvicted || def == nil {
		return nil
	}
	p.notComputed = nil
	p.deriveStages = false // the others stage is reported by DeriveBackground, one snapshot at a time
	return p.deriveSnapshots(ctx, st, snaps[i:i+1], 1, def.Key, true, nil, true, false)
}
