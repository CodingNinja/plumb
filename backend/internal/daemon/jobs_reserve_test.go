package daemon_test

import (
	"errors"
	"testing"
	"time"

	"plumb.app/backend/internal/core/change"
	"plumb.app/backend/internal/daemon"
	"plumb.app/backend/internal/daemon/daemontest"
)

// Ticket pf-08: live jobs held every queue slot, so the runtime's own follow-ups (the next symbol tier, a background
// derive, an L2 refresh) were dropped with "job queue is full". Jobs from outside now stop short of the last slots,
// and a follow-up still gets one when they have filled the rest.
func TestFullQueueStillTakesTheRuntimesOwnFollowUps(t *testing.T) {
	env := daemontest.OpenPlain(t)
	ctx := t.Context()
	rt := env.Repo
	release, started := make(chan struct{}), make(chan struct{})
	if _, err := rt.Enqueue(ctx, change.Job{Kind: change.Fast, Lane: change.P2}, func(error) {
		close(started)
		<-release
	}); err != nil {
		t.Fatalf("Enqueue the blocking job: %v", err)
	}
	t.Cleanup(func() { close(release) })
	select {
	case <-started:
	case <-time.After(daemontest.WaitDeadline):
		t.Fatal("the blocking job did not run")
	}
	queued := 0
	for range daemon.QueueSize + 1 {
		_, err := rt.Enqueue(ctx, change.Job{Kind: change.Fast, Lane: change.P2}, nil)
		if errors.Is(err, daemon.ErrQueueFull) {
			break
		}
		if err != nil {
			t.Fatalf("Enqueue: %v", err)
		}
		queued++
	}
	if queued == 0 || queued >= daemon.QueueSize {
		t.Fatalf("outside jobs took %d of %d slots; want some, but not all", queued, daemon.QueueSize)
	}
	if _, err := rt.RefreshL2(ctx); err != nil {
		t.Fatalf("an L2 refresh with the queue full of outside jobs: %v (it must still be queued)", err)
	}
}
