package runner

import (
	"context"
	"sync"

	"plumb.app/backend/internal/git/contract"
)

// Budget is a context-aware counting semaphore for git processes (§8.5). Each Budget has its own lock; there is no
// lock shared between repositories. Waiters are served by lane (P0 first), first come first served within a lane.
type Budget struct {
	mu      sync.Mutex
	limit   int
	held    int
	waiters [4][]*waiter // by Lane.Rank
}

type waiter struct {
	ready   chan struct{}
	granted bool
}

// NewBudget returns a budget of limit slots (at least 1).
func NewBudget(limit int) *Budget {
	return &Budget{limit: max(limit, 1)}
}

// Acquire takes a slot, waiting in lane's queue while none is free. It returns ctx's error, holding nothing, when ctx
// is done first.
func (b *Budget) Acquire(ctx context.Context, lane contract.Lane) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	b.mu.Lock()
	if b.held < b.limit && b.queued() == 0 {
		b.held++
		b.mu.Unlock()
		return nil
	}
	w := &waiter{ready: make(chan struct{})}
	rank := lane.Rank()
	b.waiters[rank] = append(b.waiters[rank], w)
	b.mu.Unlock()

	select {
	case <-w.ready:
		return nil
	case <-ctx.Done():
		b.mu.Lock()
		granted := w.granted
		if !granted {
			queue := b.waiters[rank]
			for i, q := range queue {
				if q == w {
					b.waiters[rank] = append(queue[:i:i], queue[i+1:]...)
					break
				}
			}
		}
		b.mu.Unlock()
		if granted {
			// The slot arrived together with the cancellation: pass it on.
			b.Release()
		}
		return ctx.Err()
	}
}

// Release gives a slot back; the first waiter of the most urgent lane gets it directly.
func (b *Budget) Release() {
	b.mu.Lock()
	defer b.mu.Unlock()
	for rank, queue := range b.waiters {
		if len(queue) == 0 {
			continue
		}
		w := queue[0]
		b.waiters[rank] = queue[1:]
		w.granted = true
		close(w.ready)
		return
	}
	if b.held == 0 {
		panic("runner: Budget.Release without Acquire")
	}
	b.held--
}

// Held is the number of slots in use, for diagnostics and tests.
func (b *Budget) Held() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.held
}

func (b *Budget) queued() int {
	n := 0
	for _, queue := range b.waiters {
		n += len(queue)
	}
	return n
}
