package daemon

import (
	"context"
	"fmt"
	"testing"
	"time"

	"plumb.app/backend/internal/indexer/pipeline"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
)

func testActivity(at *time.Time) *activity {
	return &activity{now: func() time.Time { return *at }}
}

// The model records a run's stage transitions: stages keep the order they were first reported in, waiting stays
// waiting until it runs, a running stage carries its counts and times, a done stage its count, and the words are plain.
func TestActivityRecordsStageTransitions(t *testing.T) {
	t.Parallel()
	at := time.Unix(1000, 0)
	a := testActivity(&at)
	a.begin(false, true, "")
	for _, id := range []string{pipeline.StageHistory, pipeline.StageFiles, pipeline.StageDocuments, pipeline.StageChecking} {
		a.stage(pipeline.Stage{ID: id, Status: pipeline.StageWaiting})
	}
	at = at.Add(time.Second)
	a.stage(pipeline.Stage{ID: pipeline.StageHistory, Status: pipeline.StageRunning, Done: 500})
	at = at.Add(12 * time.Second)
	if !a.stage(pipeline.Stage{ID: pipeline.StageHistory, Status: pipeline.StageDone, Count: 2171}) {
		t.Error("a status change must be reported as one (it is published at once)")
	}
	a.stage(pipeline.Stage{ID: pipeline.StageChecking, Status: pipeline.StageRunning, Subject: "main"})
	a.stage(pipeline.Stage{ID: pipeline.StageOthers, Status: pipeline.StageWaiting, Subject: "copies of the project", Count: 85})
	// A late "waiting" report never takes a running stage back.
	a.stage(pipeline.Stage{ID: pipeline.StageChecking, Status: pipeline.StageWaiting})

	var r gen.IndexActivityRepo
	a.fill(&r)
	got := map[string]gen.IndexActivityStage{}
	var order []string
	for _, s := range r.Stages {
		got[s.ID] = s
		order = append(order, s.ID)
	}
	want := []string{"history", "files", "documents", "checking", "others"}
	if fmt.Sprint(order) != fmt.Sprint(want) {
		t.Fatalf("stage order %v, want %v", order, want)
	}
	if h := got["history"]; h.Status != gen.IndexStageStatusDone || h.Count != 2171 || h.Unit != "commits" || h.Title != "Read earlier history" ||
		h.FinishedAt.Sub(h.StartedAt) != 12*time.Second {
		t.Errorf("history = %+v, want done, 2,171 commits, 12 s", h)
	}
	if c := got["checking"]; c.Status != gen.IndexStageStatusRunning || c.Title != "Checking main" || c.Detail != "claims, links, findings" {
		t.Errorf("checking = %+v, want running, titled in plain words with its detail", c)
	}
	if o := got["others"]; o.Status != gen.IndexStageStatusWaiting || o.Count != 85 || o.Title != "Other copies of the project" {
		t.Errorf("others = %+v, want 85 waiting", o)
	}
	if f := got["files"]; f.Status != gen.IndexStageStatusWaiting || !f.StartedAt.IsZero() {
		t.Errorf("files = %+v, want waiting with no start", f)
	}
}

// A stage that reads several tiers (the documents' files, then the other files) keeps counting up across them.
func TestActivityCountsAcrossTiers(t *testing.T) {
	t.Parallel()
	at := time.Unix(1000, 0)
	a := testActivity(&at)
	a.begin(false, false, "")
	for _, ev := range []pipeline.Stage{
		{ID: "files", Status: pipeline.StageRunning, Done: 0, Total: 100},
		{ID: "files", Status: pipeline.StageRunning, Done: 100, Total: 100},
		{ID: "files", Status: pipeline.StageRunning, Done: 0, Total: 50}, // the next tier
		{ID: "files", Status: pipeline.StageRunning, Done: 20, Total: 50},
	} {
		a.stage(ev)
	}
	var r gen.IndexActivityRepo
	a.fill(&r)
	if s := r.Stages[0]; s.Done != 120 || s.Total != 150 {
		t.Fatalf("files = %d of %d, want 120 of 150", s.Done, s.Total)
	}
	a.stage(pipeline.Stage{ID: "files", Status: pipeline.StageDone})
	a.fill(&r)
	if s := r.Stages[0]; s.Count != 120 || s.Unit != "files" {
		t.Fatalf("done files = %+v, want the files read as the count", s)
	}
}

// The event ring never holds more than maxActivityEvents, keeps the newest, drops an immediate repeat, and an
// unknown stage id is shown by a generic title instead of failing.
func TestActivityRingIsCappedAndUnknownStagesShow(t *testing.T) {
	t.Parallel()
	at := time.Unix(1000, 0)
	a := testActivity(&at)
	a.begin(false, false, "")
	for i := range 3 * maxActivityEvents {
		at = at.Add(time.Second)
		a.note(fmt.Sprintf("event %d", i))
		a.note(fmt.Sprintf("event %d", i)) // a repeat is not a second event
	}
	a.stage(pipeline.Stage{ID: "new_stage", Status: pipeline.StageRunning})
	var r gen.IndexActivityRepo
	a.fill(&r)
	if len(r.Events) != maxActivityEvents {
		t.Fatalf("%d events, want the ring capped at %d", len(r.Events), maxActivityEvents)
	}
	if last := r.Events[len(r.Events)-1].Text; last != fmt.Sprintf("event %d", 3*maxActivityEvents-1) {
		t.Errorf("newest event %q: the ring must keep the newest", last)
	}
	if r.Stages[0].Title == "" {
		t.Error("an unknown stage must still have a title")
	}
}

// Ending a run closes it: a stage under way is done (or failed when the run failed), and a whole-index run adds its
// start and end to the events; a small run adds none.
func TestActivityEndAndEvents(t *testing.T) {
	t.Parallel()
	at := time.Unix(1000, 0)
	a := testActivity(&at)
	a.begin(false, true, "")
	a.stage(pipeline.Stage{ID: "documents", Status: pipeline.StageRunning})
	at = at.Add(30 * time.Second)
	a.end(true)
	var r gen.IndexActivityRepo
	a.fill(&r)
	if r.Stages[0].Status != gen.IndexStageStatusFailed || r.FinishedAt.Sub(r.StartedAt) != 30*time.Second {
		t.Errorf("failed run: stage %v, took %v", r.Stages[0].Status, r.FinishedAt.Sub(r.StartedAt))
	}
	if n := len(r.Events); n != 3 || r.Events[2].Text != textStopped || r.Events[1].Live {
		t.Errorf("events %+v, want the run's start, the stage's start line (no longer ticking) and the stop", r.Events)
	}
	small := testActivity(&at)
	small.begin(false, false, "")
	small.end(false)
	small.fill(&r)
	if len(r.Events) != 0 {
		t.Errorf("a small run logged %+v, want nothing", r.Events)
	}
	said := testActivity(&at)
	said.begin(false, false, "Updating after files changed")
	said.end(false)
	said.begin(false, false, "Updating after files changed")
	said.fill(&r)
	if len(r.Events) != 1 || r.Events[0].Text != "Updating after files changed" {
		t.Errorf("a small run with a line logged %+v, want that line once", r.Events)
	}
}

// Count changes publish at most four times a second; a status change publishes at once.
func TestActivityPublishesAreThrottled(t *testing.T) {
	t.Parallel()
	d := &Daemon{events: newEvents()}
	at := time.Unix(1000, 0)
	rt := &RepoRuntime{
		d: d, ctx: context.Background(), changed: make(chan struct{}),
		status: kit.Status{State: kit.StateIndexing, Phase: PhaseCold},
	}
	rt.act.now = func() time.Time { return at }
	rt.agate.now = func() time.Time { return at }
	l := d.events.Listen(gen.TopicIndexProgress, rt.id.String())
	defer l.Close()
	rt.onStage(pipeline.Stage{ID: "files", Status: pipeline.StageRunning, Total: 1000})
	for i := 1; i <= 1000; i++ {
		at = at.Add(10 * time.Millisecond)
		rt.onStage(pipeline.Stage{ID: "files", Status: pipeline.StageRunning, Done: int64(i), Total: 1000})
	}
	rt.onStage(pipeline.Stage{ID: "files", Status: pipeline.StageDone})
	n := 0
	for drained := false; !drained; {
		select {
		case <-l.C():
			n++
		default:
			drained = true
		}
	}
	// Ten seconds at four a second is 40, plus the first and the status change at the end.
	if n < 10 || n > 45 {
		t.Fatalf("%d events for 1,000 count updates over 10 s, want about 40", n)
	}
}

// The repository's row says why it is paused, failed or offline in plain words, and nothing when it is fine.
func TestActivityRowStates(t *testing.T) {
	t.Parallel()
	cases := map[kit.RepoState]gen.IndexRunState{
		kit.StateIdle: gen.IndexRunStateIdle, kit.StateIndexing: gen.IndexRunStateIndexing, kit.StateFailed: gen.IndexRunStateFailed,
		kit.StateOffline: gen.IndexRunStateOffline, kit.StatePaused: gen.IndexRunStatePaused,
	}
	for in, want := range cases {
		rt := &RepoRuntime{d: &Daemon{events: newEvents()}, status: kit.Status{State: in}}
		r := rt.Activity()
		if r.State != want {
			t.Errorf("%s: state %s, want %s", in, r.State, want)
		}
		if (want == gen.IndexRunStateIdle || want == gen.IndexRunStateIndexing) != (r.Reason == "") {
			t.Errorf("%s: reason %q", in, r.Reason)
		}
		if r.Stages == nil || r.Events == nil {
			t.Errorf("%s: stages and events must be empty lists, not null", in)
		}
	}
}

// A big run's log is rolled up: a stage writes a start line and one progress line that updates in place and ends as
// the done line, a stage with no count keeps a ticking start line, and a small run writes no stage lines at all.
func TestActivityLogRollsUp(t *testing.T) {
	t.Parallel()
	at := time.Unix(1000, 0)
	a := testActivity(&at)
	a.begin(false, true, "")
	a.stage(pipeline.Stage{ID: pipeline.StageFiles, Status: pipeline.StageRunning, Total: 4310, Places: 3, Subject: "copies of the project"})
	for i := int64(1); i <= 20; i++ {
		at = at.Add(2 * time.Second)
		a.stage(pipeline.Stage{ID: pipeline.StageFiles, Status: pipeline.StageRunning, Done: i * 200, Total: 4310, Places: 3})
	}
	a.stage(pipeline.Stage{ID: pipeline.StageDocuments, Status: pipeline.StageRunning}) // no count: a ticking start line
	var r gen.IndexActivityRepo
	a.fill(&r)
	texts := map[string]gen.IndexActivityEvent{}
	for _, e := range r.Events {
		if e.ID != "" {
			texts[e.ID] = e
		}
	}
	if got := texts["files.start"].Text; got != "Reading 4,310 files in 3 copies of the project…" || texts["files.start"].Live {
		t.Errorf("start line %+v, want the total and the places, no longer ticking", texts["files.start"])
	}
	if got := texts["files.progress"]; got.Text != "Read 4,000 of 4,310 files" || !got.Live {
		t.Errorf("progress line %+v, want the latest count, live", got)
	}
	if got := texts["documents.start"]; got.Text != "Finding documents…" || !got.Live {
		t.Errorf("a stage with no count keeps a ticking start line, got %+v", got)
	}
	n := 0
	for _, e := range r.Events {
		if e.ID == "files.progress" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("%d progress lines for 20 updates, want one that updates in place", n)
	}
	at = at.Add(time.Second)
	a.stage(pipeline.Stage{ID: pipeline.StageFiles, Status: pipeline.StageDone})
	a.fill(&r)
	for _, e := range r.Events {
		if e.ID == "files.progress" && (e.Text != "Read 4,000 files · 41s" || e.Live) {
			t.Errorf("done line %+v, want the count and the time, no longer live", e)
		}
	}
	if !r.Large {
		t.Error("a whole-index run is large")
	}

	small := testActivity(&at)
	small.begin(false, false, "")
	small.stage(pipeline.Stage{ID: pipeline.StageFiles, Status: pipeline.StageRunning, Done: 1, Total: 2})
	small.fill(&r)
	if len(r.Events) != 0 || r.Large {
		t.Errorf("a small run wrote %+v (large %v), want no stage lines", r.Events, r.Large)
	}
}

// The checking stage reads as checks done of checks: "Checked 6 of 14 checks in main"; moved_at follows the count only.
func TestActivityChecksAndMovedAt(t *testing.T) {
	t.Parallel()
	at := time.Unix(1000, 0)
	a := testActivity(&at)
	a.begin(false, true, "")
	a.stage(pipeline.Stage{ID: pipeline.StageChecking, Status: pipeline.StageRunning, Subject: "main", Done: 6, Total: 14})
	started := at
	at = at.Add(15 * time.Second)
	a.stage(pipeline.Stage{ID: pipeline.StageChecking, Status: pipeline.StageRunning, Subject: "main", Done: 6, Total: 14}) // no movement
	var r gen.IndexActivityRepo
	a.fill(&r)
	st := r.Stages[0]
	if !st.MovedAt.Equal(started.UTC()) || st.Unit != "checks" || st.Done != 6 || st.Total != 14 {
		t.Errorf("stage %+v, want moved_at the last change, unit checks, 6 of 14", st)
	}
	var got string
	for _, e := range r.Events {
		if e.ID == "checking.progress" {
			got = e.Text
		}
	}
	if got != "Checked 6 of 14 checks in main" {
		t.Errorf("progress line %q", got)
	}
}
