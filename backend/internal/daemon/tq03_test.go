package daemon

import (
	"context"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/indexer/pipeline"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport/m2env"
)

// Each state that is not simply "up to date" says why in a plain sentence, with what to do next where there is one:
// failed says indexing stopped and that Plumb will try again, with no engine, stage or pipeline words.
func TestReasonForEachStateIsPlainAndSaysWhatToDo(t *testing.T) {
	t.Parallel()
	want := map[gen.IndexRunState]string{
		gen.IndexRunStateFailed:   "Indexing stopped before it finished. Plumb will try again when the files change.",
		gen.IndexRunStatePaused:   "Watching is paused, so new changes are not picked up. Resume it from the Plumb menu.",
		gen.IndexRunStateOffline:  "Plumb can't find this folder. Check that it is still there and that its drive is connected.",
		gen.IndexRunStateIdle:     "",
		gen.IndexRunStateIndexing: "",
	}
	for state, text := range want {
		if got := reasonFor(state); got != text {
			t.Errorf("reasonFor(%s) = %q, want %q", state, got, text)
		}
	}
	for state := range want {
		low := strings.ToLower(reasonFor(state))
		for _, jargon := range []string{"engine", "pipeline", "stage", "derive", "l2", "error", "panic", "snapshot"} {
			if strings.Contains(low, jargon) {
				t.Errorf("reasonFor(%s) = %q uses the word %q", state, reasonFor(state), jargon)
			}
		}
	}
}

// A repository whose last run failed shows the failed state with its reason, the stage that was under way marked as
// failed (still titled as work in progress, not "Read ..."), and the log's last line says indexing stopped.
func TestActivityOfAFailedRepository(t *testing.T) {
	t.Parallel()
	at := time.Unix(2000, 0)
	rt := &RepoRuntime{d: &Daemon{events: newEvents()}, id: m2env.NewID(), status: kit.Status{State: kit.StateFailed}}
	rt.act.now = func() time.Time { return at }
	rt.act.begin(false, true, "")
	rt.act.stage(pipeline.Stage{ID: pipeline.StageHistory, Status: pipeline.StageDone, Count: 10})
	rt.act.stage(pipeline.Stage{ID: pipeline.StageFiles, Status: pipeline.StageRunning, Done: 5, Total: 20})
	rt.act.stage(pipeline.Stage{ID: pipeline.StageChecking, Status: pipeline.StageWaiting})
	at = at.Add(4 * time.Second)
	rt.act.end(true)

	r := rt.Activity()
	if r.State != gen.IndexRunStateFailed || r.Reason != reasonFor(gen.IndexRunStateFailed) {
		t.Fatalf("state %s, reason %q", r.State, r.Reason)
	}
	byID := map[string]gen.IndexActivityStage{}
	for _, s := range r.Stages {
		byID[s.ID] = s
	}
	if s := byID[pipeline.StageFiles]; s.Status != gen.IndexStageStatusFailed || s.Title != "Reading files" {
		t.Errorf("the stage under way = %+v, want failed, titled \"Reading files\"", s)
	}
	if s := byID[pipeline.StageHistory]; s.Status != gen.IndexStageStatusDone || s.Title != "Read earlier history" {
		t.Errorf("a finished stage = %+v, want it left done", s)
	}
	if s := byID[pipeline.StageChecking]; s.Status != gen.IndexStageStatusWaiting {
		t.Errorf("a stage that never ran = %+v, want it left waiting, not done", s)
	}
	if n := len(r.Events); n == 0 || r.Events[n-1].Text != textStopped {
		t.Errorf("the log ends %+v, want %q", r.Events, textStopped)
	}
	for _, e := range r.Events {
		if e.Live {
			t.Errorf("line %+v is still ticking after the run failed", e)
		}
	}
	if err := r.Validate(); err != nil {
		t.Errorf("the failed repository's activity does not validate: %v", err)
	}
}

// settledRuntime is a RepoRuntime that publishes into a bus of its own, on a clock the test moves.
func settledRuntime(t *testing.T, clk *storetest.Clock) (*RepoRuntime, kit.Listener) {
	t.Helper()
	ctx := t.Context()
	d := &Daemon{clk: clk, events: newEvents()}
	rt := &RepoRuntime{d: d, id: m2env.NewID(), ctx: ctx}
	l := d.events.Listen(gen.TopicFindingsSettled, rt.id.String())
	t.Cleanup(l.Close)
	return rt, l
}

func report(branch string, added, removed, changed int) pipeline.Settled {
	return pipeline.Settled{Snapshot: store.SnapshotKey{Kind: store.SnapshotBranch, Name: branch}, Added: added, Removed: removed, Changed: changed}
}

func nextSettled(t *testing.T, l kit.Listener) *gen.FindingsSettled {
	t.Helper()
	select {
	case ev := <-l.C():
		if ev.Topic != gen.TopicFindingsSettled || ev.Kind != gen.EventKindFindingsSettledV1 {
			t.Fatalf("event %s/%s on the findings.settled topic", ev.Topic, ev.Kind)
		}
		return ev.Data.(*gen.FindingsSettled)
	case <-time.After(30 * time.Second): // a hang guard, not a budget
		t.Fatal("no findings.settled event")
		return nil
	}
}

func noSettled(t *testing.T, l kit.Listener) {
	t.Helper()
	select {
	case ev := <-l.C():
		t.Fatalf("unexpected event %+v", ev)
	default:
	}
}

// findings.settled is coalesced per repository (b2-46): the first report after a quiet period goes out at once, with
// its counts; reports inside the window wait and go out together, one event per snapshot with the counts added up;
// events leave in snapshot order; a report after the window goes out at once again.
func TestSettledFirstReportGoesOutAtOnceThenCoalesces(t *testing.T) {
	t.Parallel()
	clk := storetest.NewClock(storetest.Epoch)
	rt, l := settledRuntime(t, clk)

	rt.onSettled(report("refs/heads/main", 2, 1, 3))
	ev := nextSettled(t, l)
	if ev.RepoID != rt.id.String() || ev.Snapshot != "branch:refs/heads/main" || ev.Added != 2 || ev.Removed != 1 || ev.Changed != 3 {
		t.Fatalf("first report = %+v", ev)
	}
	if err := ev.Validate(); err != nil {
		t.Error(err)
	}

	// Inside the window: held back, then merged. The clock stands 2.9 s on, so the timer waits only 100 ms.
	clk.Advance(settledWindow - 100*time.Millisecond)
	rt.onSettled(report("refs/heads/main", 1, 0, 0))
	rt.onSettled(report("refs/heads/zeta", 0, 4, 0))
	rt.onSettled(report("refs/heads/main", 0, 2, 5))
	noSettled(t, l)
	got := []*gen.FindingsSettled{nextSettled(t, l), nextSettled(t, l)}
	if got[0].Snapshot != "branch:refs/heads/main" || got[0].Added != 1 || got[0].Removed != 2 || got[0].Changed != 5 {
		t.Errorf("merged main = %+v, want +1 -2 ~5", got[0])
	}
	if got[1].Snapshot != "branch:refs/heads/zeta" || got[1].Removed != 4 {
		t.Errorf("merged zeta = %+v, want -4", got[1])
	}
	noSettled(t, l)

	// A quiet period later the next report is not held.
	clk.Advance(10 * time.Second)
	rt.onSettled(report("refs/heads/main", 7, 0, 0))
	if ev := nextSettled(t, l); ev.Added != 7 {
		t.Errorf("report after a quiet period = %+v", ev)
	}
}

// A runtime that is closing drops what it had held back, and publishes nothing once its context ended.
func TestSettledStopDropsThePendingFlush(t *testing.T) {
	t.Parallel()
	clk := storetest.NewClock(storetest.Epoch)
	rt, l := settledRuntime(t, clk)
	rt.onSettled(report("refs/heads/main", 1, 0, 0))
	nextSettled(t, l)

	rt.onSettled(report("refs/heads/main", 3, 0, 0)) // inside the window: held, timer set for 3 s
	rt.stopSettled()
	rt.settled.mu.Lock()
	timer, pending := rt.settled.timer, len(rt.settled.pending)
	rt.settled.mu.Unlock()
	if timer != nil || pending != 0 {
		t.Errorf("after stop: timer %v, %d pending", timer, pending)
	}
	noSettled(t, l)

}

// Nothing leaves a runtime whose context has ended.
func TestSettledPublishesNothingAfterTheRuntimeEnded(t *testing.T) {
	t.Parallel()
	clk := storetest.NewClock(storetest.Epoch)
	rt, l := settledRuntime(t, clk)
	ctx, cancel := context.WithCancel(t.Context())
	rt.ctx = ctx
	cancel()
	rt.onSettled(report("refs/heads/main", 1, 0, 0))
	noSettled(t, l)
}
