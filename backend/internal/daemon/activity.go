package daemon

import (
	"fmt"
	"sync"
	"time"

	"plumb.app/backend/internal/indexer/pipeline"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store/files"
)

// Index activity (b2-22): a small per-repository model of what the index run is doing, for the sidebar's activity
// popover. It is fed from the pipeline's stage and note hooks (pipeline/activity.go) and the runtime's own job
// boundaries, and served by the index.activity op (service/repos). It holds the latest run's stage list (status,
// counts, times) and a ring of at most maxActivityEvents user-meaningful events; it is not a log, and never grows.
//
// Publishing is the existing index.progress topic: a stage change publishes one event there, at most four a second
// (activityInterval), and a client asks index.activity again when index.progress moves.

// maxActivityEvents is the size of the event ring.
const maxActivityEvents = 30

// activityInterval is the least time between two publishes caused by a count moving; a stage changing status is
// published at once.
const activityInterval = 250 * time.Millisecond

// stageRow is one stage of the run.
type stageRow struct {
	id, subject string
	status      gen.IndexStageStatus
	// done and total are the units of the current tier; base and baseTotal hold the finished tiers of a stage that
	// reads several (the files of documents, then the other files), so the count keeps climbing across them.
	done, total, base, baseTotal int64
	count                        int64
	places                       int64 // snapshots the stage covers (files in several worktrees)
	current                      string
	started, finished, moved     time.Time // moved is when done or total last changed
	statusLine                   bool      // the stage's progress line exists
}

// activity is the model of one repository.
type activity struct {
	mu       sync.Mutex
	now      func() time.Time
	big      bool      // the latest run is a whole-index run (cold or deep), worth a start and an end event
	started  time.Time // the latest run's start; zero before any run
	finished time.Time // zero while it runs
	stages   []*stageRow
	events   []gen.IndexActivityEvent // the log, oldest first, at most maxActivityEvents
}

// clock is the model's time: the daemon's clock, or the system's for a model built without one.
func (a *activity) clock() time.Time {
	if a.now != nil {
		return a.now()
	}
	return time.Now()
}

// begin starts a run: the stage list is cleared. A run that continues the previous one (the lazy source tiers of a
// cold index) keeps it. A small run writes one line, what (what it is doing, activity_copy.go), so the popover never
// says "Indexing" with nothing to explain it; the same line twice in a row is written once.
func (a *activity) begin(continues, big bool, what string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if continues && !a.started.IsZero() {
		a.finished = time.Time{}
		return
	}
	a.started, a.finished, a.stages, a.big = a.clock(), time.Time{}, nil, big
	switch {
	case big:
		a.addLocked(textStarted)
	case what != "":
		a.addLocked(what)
	}
}

// end closes the run. failed marks the stage that was under way as failed.
func (a *activity) end(failed bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.clock()
	a.finished = now
	if a.big {
		if failed {
			a.addLocked(textStopped)
		} else {
			a.addLocked(textFinished)
		}
	}
	for _, s := range a.stages {
		switch s.status {
		case gen.IndexStageStatusRunning:
			if failed {
				s.status = gen.IndexStageStatusFailed
				a.settleLocked(s.id)
			} else {
				s.status, s.finished = gen.IndexStageStatusDone, now
				a.logStageLocked(s, false, now)
			}
		case gen.IndexStageStatusWaiting:
			if !failed { // a stage that never had work to do is simply done
				s.status, s.started, s.finished = gen.IndexStageStatusDone, now, now
			}
		case gen.IndexStageStatusDone, gen.IndexStageStatusFailed:
		}
	}
}

// settleLocked stops the ticking of a stage's lines (the run stopped under them).
func (a *activity) settleLocked(id string) {
	for i := range a.events {
		if a.events[i].ID == id+".start" || a.events[i].ID == id+".progress" {
			a.events[i].Live = false
		}
	}
}

// stage applies one pipeline stage report and says whether the status changed (a change is published at once).
func (a *activity) stage(ev pipeline.Stage) (statusChanged bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.clock()
	var s *stageRow
	for _, r := range a.stages {
		if r.id == ev.ID {
			s = r
			break
		}
	}
	if s == nil {
		s = &stageRow{id: ev.ID, status: gen.IndexStageStatus(ev.Status)}
		a.stages = append(a.stages, s)
		statusChanged = true
	}
	if ev.Subject != "" {
		s.subject = ev.Subject
	}
	if ev.Places > 0 {
		s.places = ev.Places
	}
	if ev.Current != "" {
		s.current = ev.Current
	}
	want := gen.IndexStageStatus(ev.Status)
	switch {
	case want == gen.IndexStageStatusWaiting && s.status != gen.IndexStageStatusWaiting:
		// A report that the stage is waiting never takes it back (a re-declared plan).
	case want != s.status:
		s.status, statusChanged = want, true
	}
	if ev.Count > 0 {
		s.count = ev.Count
	}
	startedNow := s.started.IsZero() && s.status != gen.IndexStageStatusWaiting
	switch s.status {
	case gen.IndexStageStatusRunning:
		if s.started.IsZero() {
			s.started = now
		}
		s.finished = time.Time{}
		if ev.Done < s.done || (ev.Total != s.total && s.total > 0 && s.done >= s.total) { // a new tier began
			s.base, s.baseTotal = s.base+s.done, s.baseTotal+s.total
		}
		if ev.Done != s.done || ev.Total != s.total || s.moved.IsZero() {
			s.moved = now
		}
		s.done, s.total = ev.Done, ev.Total
	case gen.IndexStageStatusDone:
		if s.started.IsZero() {
			s.started = now
		}
		if s.finished.IsZero() {
			s.finished = now
		}
		if s.count == 0 {
			s.count = s.base + s.done // a counted stage reports what it read
		}
	case gen.IndexStageStatusWaiting, gen.IndexStageStatusFailed:
	}
	a.logStageLocked(s, startedNow, now)
	return statusChanged
}

// logStageLocked writes the stage's few log lines (a big run only; a file save is not worth a log): one when it starts,
// one progress line that updates in place and becomes the done line, so the log reads like a console and stays short.
func (a *activity) logStageLocked(s *stageRow, startedNow bool, now time.Time) {
	if !a.big {
		return
	}
	switch s.status {
	case gen.IndexStageStatusRunning:
		if startedNow {
			a.upsertLocked(s.id+".start", startText(s), true, now)
		}
		if s.done > 0 || s.total > 0 {
			if !s.statusLine {
				s.statusLine = true
				a.upsertLocked(s.id+".start", startText(s), false, now) // the start line stops ticking: the progress line does
			}
			a.upsertLocked(s.id+".progress", progressText(s), true, now)
		}
	case gen.IndexStageStatusDone:
		a.upsertLocked(s.id+".start", startText(s), false, now)
		a.upsertLocked(s.id+".progress", doneText(s, s.finished.Sub(s.started)), false, now)
	case gen.IndexStageStatusWaiting, gen.IndexStageStatusFailed:
	}
}

// upsertLocked writes the line with this id: a new line at the end, or the text of the existing one, in place.
func (a *activity) upsertLocked(id, text string, live bool, now time.Time) {
	for i := range a.events {
		if a.events[i].ID == id {
			a.events[i].Text, a.events[i].Live = text, live
			return
		}
	}
	a.appendLocked(gen.IndexActivityEvent{ID: id, At: now.UTC(), Text: text, Live: live})
}

// waitingLineID is the id of the log line that says the other branches and worktrees are waiting for a free moment.
const waitingLineID = "others.waiting"

// textRoomFound is that line once the wait is over.
const textRoomFound = "Checking the other branches and worktrees again"

// waitingText says that n snapshots wait because Plumb is busy with other changes.
func waitingText(n int) string {
	if n == 1 {
		return "Waiting for a free moment to check 1 other branch or worktree"
	}
	return fmt.Sprintf("Waiting for a free moment to check %s other branches and worktrees", group(int64(n)))
}

// waitingForRoom says, in the log, that the snapshots still to check wait for a free moment (their job found the
// repository's queue full) and for how many. The line is rewritten in place, so a retry does not add another.
func (a *activity) waitingForRoom(n int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.upsertLocked(waitingLineID, waitingText(n), false, a.clock())
}

// roomFound replaces the waiting line once the job is queued.
func (a *activity) roomFound() {
	a.mu.Lock()
	defer a.mu.Unlock()
	for i := range a.events {
		if a.events[i].ID == waitingLineID && a.events[i].Text != textRoomFound {
			a.events[i].Text = textRoomFound
		}
	}
}

// note records an event.
func (a *activity) note(text string) {
	if text == "" {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.addLocked(text)
}

func (a *activity) addLocked(text string) {
	if n := len(a.events); n > 0 && a.events[n-1].ID == "" && a.events[n-1].Text == text {
		return
	}
	a.appendLocked(gen.IndexActivityEvent{At: a.clock().UTC(), Text: text})
}

// appendLocked adds a line at the end and drops the oldest past the cap.
func (a *activity) appendLocked(e gen.IndexActivityEvent) {
	a.events = append(a.events, e)
	if over := len(a.events) - maxActivityEvents; over > 0 {
		a.events = append(a.events[:0], a.events[over:]...)
	}
}

// fill writes the model into r: the times, the stages in order and the events.
func (a *activity) fill(r *gen.IndexActivityRepo) {
	a.mu.Lock()
	defer a.mu.Unlock()
	r.StartedAt, r.FinishedAt = a.started.UTC(), a.finished.UTC()
	r.Stages = make([]gen.IndexActivityStage, 0, len(a.stages))
	for _, s := range a.stages {
		out := gen.IndexActivityStage{
			ID: s.id, Title: stageTitle(s.id, s.status, s.subject), Status: s.status,
			Done: s.base + s.done, Total: s.baseTotal + s.total, Count: s.count,
			StartedAt: s.started.UTC(), FinishedAt: s.finished.UTC(), MovedAt: s.moved.UTC(),
		}
		if s.status == gen.IndexStageStatusRunning && s.current != "" {
			out.Detail = "Now: " + s.current
		}
		if w, ok := stageCopy[s.id]; ok {
			if out.Detail == "" {
				out.Detail = w.detail
			}
			out.Unit = w.unit
		}
		if s.id == pipeline.StageOthers {
			out.Unit = s.subject
		}
		if s.status == gen.IndexStageStatusRunning && out.Total > 0 {
			out.Total = max(out.Total, out.Done)
		}
		r.Stages = append(r.Stages, out)
	}
	r.Events = append([]gen.IndexActivityEvent{}, a.events...)
	r.Large = a.big
}

// activityPhase is the throttle key of the publishes a stage's count causes.
const activityPhase pipeline.Phase = "activity"

// onStage is the pipeline's stage callback: it updates the model and publishes a change (at once for a status
// change, throttled for a count moving).
func (rt *RepoRuntime) onStage(ev pipeline.Stage) {
	changed := rt.act.stage(ev)
	rt.publishActivity(changed)
}

// onNote is the pipeline's note callback.
func (rt *RepoRuntime) onNote(n pipeline.Note) {
	rt.act.note(noteText(n))
	rt.publishActivity(true)
}

// publishActivity tells subscribers the activity moved, as an index.progress event with the current counts: clients
// that show the activity ask index.activity again when index.progress moves. A forced publish is not throttled but
// still counts against the next unforced one.
func (rt *RepoRuntime) publishActivity(force bool) {
	if admitted := rt.agate.admit(activityPhase); !admitted && !force {
		return
	}
	rt.mu.Lock()
	closing, st := rt.closing, rt.statusLocked()
	rt.mu.Unlock()
	if closing || st.State != kit.StateIndexing {
		return
	}
	rt.d.events.Publish(rt.ctx, kit.Event{
		Topic: gen.TopicIndexProgress, Key: rt.id.String(), Kind: gen.EventKindIndexProgressV1,
		Data: &gen.IndexProgress{RepoID: rt.id.String(), Phase: phaseOf(st.Phase), Done: max(st.Done, 0), Total: max(st.Total, 0)},
	})
}

func phaseOf(s string) gen.IndexPhase {
	if p := gen.IndexPhase(s); p.Known() {
		return p
	}
	return gen.IndexPhaseIdentify
}

// Activity is the repository's index.activity row: the model plus the state and the plain-words reason.
func (rt *RepoRuntime) Activity() gen.IndexActivityRepo {
	rt.mu.Lock()
	st := rt.statusLocked()
	name := rt.rec.DisplayName
	rt.mu.Unlock()
	r := gen.IndexActivityRepo{RepoID: rt.id.String(), Name: name, LastIndexedAt: st.IndexedAt.UTC()}
	switch st.State {
	case kit.StateIndexing:
		r.State = gen.IndexRunStateIndexing
	case kit.StatePaused:
		r.State = gen.IndexRunStatePaused
	case kit.StateOffline:
		r.State = gen.IndexRunStateOffline
	case kit.StateFailed:
		r.State = gen.IndexRunStateFailed
	case kit.StateNeedsUpgrade:
		r.State = gen.IndexRunStateNeedsUpgrade
	case kit.StateNewerVersion:
		r.State = gen.IndexRunStateNewerVersion
	case kit.StateIdle:
		r.State = gen.IndexRunStateIdle
	default:
		r.State = gen.IndexRunStateIdle
	}
	r.Reason = reasonFor(r.State)
	if r.State == gen.IndexRunStateNeedsUpgrade && st.LastError == string(files.ReasonUpgradeFailed) {
		r.Reason = reasonAfterFailedRebuild
	}
	rt.act.fill(&r)
	return r
}
