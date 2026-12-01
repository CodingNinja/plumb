package volumes

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"time"

	"plumb.app/backend/internal/core/change"
	"plumb.app/backend/internal/core/clock"
)

// PollingSource is a change.Source for volumes with no reliable native events (network volumes, §10.1): every
// change.PollInterval of the injected clock it emits one fast reconcile job for the whole repository.
type PollingSource struct {
	// Clock is the time source. Required.
	Clock clock.Clock
	// Interval overrides change.PollInterval; zero means the default.
	Interval time.Duration
}

var _ change.Source = (*PollingSource)(nil)

// jobBuffer is how many jobs may wait for the consumer. A full buffer already holds a reconcile that covers a newer
// one of the same kind, so further jobs are dropped (coalesced) instead of blocking the clock.
const jobBuffer = 8

// Watch starts polling t. Roots must be absolute and Exclusions within change.MaxExclusions.
func (s *PollingSource) Watch(ctx context.Context, t change.Target) (change.Subscription, error) { //nolint:gocritic // the change.Source interface takes the target by value
	if s.Clock == nil {
		return nil, errors.New("volumes: polling source has no clock")
	}
	if len(t.Roots) == 0 {
		return nil, errors.New("volumes: polling target has no roots")
	}
	for _, r := range t.Roots {
		if !filepath.IsAbs(r) {
			return nil, fmt.Errorf("volumes: root %q is not absolute", r)
		}
	}
	if len(t.Exclusions) > change.MaxExclusions {
		return nil, fmt.Errorf("volumes: %d exclusions, at most %d", len(t.Exclusions), change.MaxExclusions)
	}
	interval := s.Interval
	if interval <= 0 {
		interval = change.PollInterval
	}
	sub := &pollSub{
		target: t,
		jobs:   make(chan change.Job, jobBuffer),
		done:   make(chan struct{}),
		ended:  make(chan struct{}),
	}
	go sub.run(ctx, s.Clock, interval)
	return sub, nil
}

type pollSub struct {
	target change.Target
	jobs   chan change.Job
	done   chan struct{}
	ended  chan struct{}

	mu        sync.Mutex
	closed    bool
	closeOnce sync.Once
}

func (p *pollSub) run(ctx context.Context, clk clock.Clock, interval time.Duration) {
	defer close(p.ended)
	defer p.finish()
	next := clk.Now().Add(interval)
	for {
		timer := time.NewTimer(next.Sub(clk.Now()))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-p.done:
			timer.Stop()
			return
		case <-timer.C:
		}
		p.emit(change.Fast)
		next = next.Add(interval)
		if now := clk.Now(); !next.After(now) {
			next = now.Add(interval) // the process was suspended: one job, then a fresh period
		}
	}
}

// emit queues one job for the whole repository (empty Worktree and Paths) unless the subscription is closed or the
// buffer is full.
func (p *pollSub) emit(kind change.JobKind) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return
	}
	select {
	case p.jobs <- change.Job{Repo: p.target.Repo, Kind: kind, Lane: change.P2}:
	default:
	}
}

// finish closes the job channel; emit never sends after it.
func (p *pollSub) finish() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.closed {
		p.closed = true
		close(p.jobs)
	}
}

func (p *pollSub) Jobs() <-chan change.Job { return p.jobs }

// Trigger answers an outside event: a deep reconcile for Daily, a fast one for the rest. Unknown triggers are ignored.
func (p *pollSub) Trigger(t change.Trigger) {
	switch t {
	case change.Daily:
		p.emit(change.Deep)
	case change.Launch, change.Wake, change.Mount, change.Periodic:
		p.emit(change.Fast)
	}
}

// Checkpoint is zero: polling has nothing to replay.
func (p *pollSub) Checkpoint() change.Checkpoint { return change.Checkpoint{} }

func (p *pollSub) Close() error {
	p.closeOnce.Do(func() { close(p.done) })
	<-p.ended
	return nil
}
