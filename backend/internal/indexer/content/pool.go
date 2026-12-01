package content

import (
	"context"
	"runtime"
	"sync"

	"plumb.app/backend/internal/core/qos"
)

// maxWorkers caps the parse pool (AM1 S10).
const maxWorkers = 8

// defaultWorkers is min(GOMAXPROCS-1, 8), at least 1.
func defaultWorkers() int {
	return min(max(runtime.GOMAXPROCS(0)-1, 1), maxWorkers)
}

// runPool applies fn to every element of in on at most workers goroutines, each on an OS thread at the indexing
// priority (qos.LowerThread), and returns the results in the order of in, whatever the scheduling. Work is handed out
// through a channel of capacity workers, so at most 2*workers elements are in flight beyond what is queued. When ctx is cancelled no new element starts, all
// goroutines are finished before runPool returns, and the error is ctx's.
func runPool[In, Out any](ctx context.Context, workers int, in []In, fn func(ctx context.Context, i int, in In) Out) ([]Out, error) {
	out := make([]Out, len(in))
	if len(in) == 0 {
		return out, ctx.Err()
	}
	workers = max(1, min(workers, len(in)))
	jobs := make(chan int, workers)
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			// Parsing is indexing work: it runs below the app's reads (ticket pf-03). The worker's thread is
			// lowered for good and dies with the worker; if it cannot be lowered, the worker runs at the default
			// priority, which changes nothing but speed.
			_ = qos.LowerThread()
			for i := range jobs {
				if ctx.Err() != nil {
					continue // drain without working
				}
				out[i] = fn(ctx, i, in[i])
			}
		})
	}
feed:
	for i := range in {
		select {
		case jobs <- i:
		case <-ctx.Done():
			break feed
		}
	}
	close(jobs)
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
