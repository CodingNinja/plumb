package daemon

import (
	"context"
	"crypto/rand"
	"log/slog"
	"strings"
	"testing"

	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/service/kit"
)

// A background derive that finds the repository's queue full is not refused: it waits, the activity log says so
// (and how many snapshots wait), the wait is counted, and it is queued once there is room, as one job however many
// times it was asked for.
func TestBackgroundDeriveWaitsForAFullQueue(t *testing.T) {
	t.Parallel()
	d := &Daemon{events: newEvents(), ids: ids.NewV7(clock.System{}, rand.Reader)}
	rt := &RepoRuntime{
		d: d, ctx: context.Background(), changed: make(chan struct{}), log: slog.New(slog.DiscardHandler),
		queue:  make(chan *queued, 1),
		status: kit.Status{State: kit.StateIndexing, Phase: PhaseDerive},
	}
	t.Cleanup(rt.stopBackgroundTimer)
	rt.queue <- &queued{} // the queue is full

	if !rt.placeBackground(false, 3) {
		t.Fatal("placeBackground = false with a full queue: the snapshots still wait, so the repository is not done")
	}
	if !rt.placeBackground(false, 3) { // asked again while it waits: joins the same wait
		t.Fatal("a second ask while waiting returned false")
	}
	rt.mu.Lock()
	waits, queuedFlag := rt.bgFullWaits, rt.bgQueued
	rt.mu.Unlock()
	if waits != 1 || !queuedFlag {
		t.Fatalf("waits = %d, queued flag = %v, want 1 counted wait and the job held", waits, queuedFlag)
	}
	if got := activityText(rt, waitingLineID); !strings.Contains(got, "Waiting for a free moment to check 3 other") {
		t.Fatalf("activity line = %q, want it to say 3 other branches and worktrees wait for a free moment", got)
	}

	<-rt.queue // room appears; the held job is queued on its retry (queueBackground needs a pipeline, so ask directly)
	rt.stopBackgroundTimer()
	rt.mu.Lock()
	rt.bgTimer, rt.bgQueued = nil, false
	rt.mu.Unlock()
	if !rt.placeBackground(false, 3) {
		t.Fatal("placeBackground = false with room in the queue")
	}
	select {
	case q := <-rt.queue:
		if !q.background {
			t.Fatalf("queued %+v, want the background derive job", q)
		}
	default:
		t.Fatal("no background derive job was queued once there was room")
	}
	if got := activityText(rt, waitingLineID); got != textRoomFound {
		t.Fatalf("activity line = %q after the job was queued, want %q", got, textRoomFound)
	}
}

func activityText(rt *RepoRuntime, id string) string {
	r := rt.Activity()
	for _, e := range r.Events {
		if e.ID == id {
			return e.Text
		}
	}
	return ""
}
