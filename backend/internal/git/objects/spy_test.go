package objects

import (
	"context"
	"iter"
	"sync/atomic"

	"plumb.app/backend/internal/git/contract"
)

// spyRunner counts Records streams that started and that were fully unwound (the runner stops git and reaps it
// before its iterator returns, so "finished" means the process has ended).
type spyRunner struct {
	contract.Runner
	started, finished atomic.Int32
}

func (s *spyRunner) Records(ctx context.Context, inv contract.Invocation, sep byte) iter.Seq2[[]byte, error] { //nolint:gocritic // hugeParam: contract.Runner takes Invocation by value.
	return func(yield func([]byte, error) bool) {
		s.started.Add(1)
		defer s.finished.Add(1)
		for rec, err := range s.Runner.Records(ctx, inv, sep) {
			if !yield(rec, err) {
				return
			}
		}
	}
}
