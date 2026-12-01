package intelligence

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/store/infra"
	"plumb.app/backend/internal/store/schema/activity"
	"plumb.app/backend/internal/store/schema/cache"
)

// fakeClock is a clock the test moves by hand; these tests never move it, so offers never time out and a job's
// not_before can only pass if it is unset.
type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }

var _ clock.Clock = (*fakeClock)(nil)

// scaled multiplies a hang deadline by PLUMB_TEST_DEADLINE_FACTOR (default 1).
func scaled(d time.Duration) time.Duration {
	if f, err := strconv.ParseFloat(os.Getenv("PLUMB_TEST_DEADLINE_FACTOR"), 64); err == nil && f > 0 {
		return time.Duration(float64(d) * f)
	}
	return d
}

func preemptRouter(t *testing.T) *Router {
	t.Helper()
	dir := t.TempDir()
	clk := &fakeClock{t: time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)}
	c, err := infra.OpenDB(t.Context(), filepath.Join(dir, "cache.sqlite"), infra.KindCache, infra.OpenOptions{Clock: clk, Migrations: cache.Migrations()})
	if err != nil {
		t.Fatal(err)
	}
	a, err := infra.OpenDB(t.Context(), filepath.Join(dir, "activity.sqlite"), infra.KindActivity, infra.OpenOptions{Clock: clk, Migrations: activity.Migrations()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close(); _ = a.Close() })
	s, err := NewStore(c, a)
	if err != nil {
		t.Fatal(err)
	}
	return NewRouter(s, clk, nil, nil)
}

// idleOnPower lets background work run (Conditions.Allows).
var idleOnPower = Conditions{Ready: true, OnPower: true, IdleSeconds: 600}

func fakeWorkerInfo(tasks ...TaskID) WorkerInfo {
	return WorkerInfo{Provider: "apple.foundation-models", Model: "apple.fm.system.general", Generation: "fm-26.4", OnDevice: true,
		Tasks: tasks, Conditions: idleOnPower}
}

func attachWorker(t *testing.T, r *Router, info WorkerInfo) (string, <-chan Offer) {
	t.Helper()
	id, err := r.Register(t.Context(), info)
	if err != nil {
		t.Fatal(err)
	}
	offers, _, err := r.Attach(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return id, offers
}

// pending returns the offer waiting for the worker; ok is false when there is none. Offers are sent inside the
// router call that makes them, so no wait is needed.
func pending(offers <-chan Offer) (Offer, bool) {
	select {
	case o := <-offers:
		return o, true
	default:
		return Offer{}, false
	}
}

func questionInput(area string) *Input {
	return &Input{Task: TaskAnswerCite, RepoID: "r1", Subject: Subject{Kind: "area", ID: area}, Evidence: []Evidence{
		{Ref: "doc:" + area + "#S0", Text: "The indexer streams history in pages."},
	}}
}

// okOutput is a valid answer for each task the tests use.
func okOutput(task TaskID) json.RawMessage {
	if task == TaskAnswerCite {
		return json.RawMessage(`{"sentences":[{"text":"It streams history in pages.","sources":[0]}],"insufficient":false}`)
	}
	return json.RawMessage(`{"one_liner":"The indexer streams history in pages.","key_sentences":[0]}`)
}

func storedJob(t *testing.T, r *Router, id string) *Job {
	t.Helper()
	j, ok, err := r.store.Job(t.Context(), id)
	if err != nil || !ok {
		t.Fatalf("job %s: found %v, %v", id, ok, err)
	}
	return j
}

// a1: background summarise running on the only worker; a question arrives; the summary goes back to the queue
// without losing an attempt, the worker gets the question in the same pump, and the summary resumes after.
func TestPreemptInteractiveTakesTheOnlyWorker(t *testing.T) {
	ctx := t.Context()
	r := preemptRouter(t)
	w, offers := attachWorker(t, r, fakeWorkerInfo())

	if _, err := r.Enqueue(ctx, summaryInput("d1"), PriorityBackfill); err != nil {
		t.Fatal(err)
	}
	bg, ok := pending(offers)
	if !ok || bg.Task != TaskDocSummarize {
		t.Fatalf("background summary not offered: %+v %v", bg, ok)
	}
	if _, err := r.Claim(ctx, w, bg.JobID); err != nil {
		t.Fatal(err)
	}
	if j := storedJob(t, r, bg.JobID); j.State != JobClaimed || j.Attempts != 1 {
		t.Fatalf("claimed summary: state %s attempts %d", j.State, j.Attempts)
	}

	q, err := r.Enqueue(ctx, questionInput("indexer"), -1) // answer.cite: interactive by default
	if err != nil || q.Route != RouteQueued {
		t.Fatalf("question: %+v %v", q, err)
	}
	fg, ok := pending(offers)
	if !ok || fg.Task != TaskAnswerCite || fg.Priority != PriorityInteractive {
		t.Fatalf("the question did not reach the busy worker in the same pump: %+v %v", fg, ok)
	}
	if j := storedJob(t, r, bg.JobID); j.State != JobQueued || j.WorkerID != "" || j.Attempts != 0 || !j.NotBefore.IsZero() {
		t.Fatalf("pre-empted summary should be queued at once with its attempt given back: %+v", j)
	}

	// The worker learns through the normal path: its heartbeat and its late answer are refused, and neither costs
	// the summary an attempt.
	if err := r.Progress(ctx, w, bg.JobID); !errors.Is(err, ErrNotClaimable) {
		t.Fatalf("progress on a pre-empted job: %v", err)
	}
	if _, err := r.Complete(ctx, w, bg.JobID, Completion{Status: StatusOK, Output: okOutput(TaskDocSummarize)}); !errors.Is(err, ErrNotClaimable) {
		t.Fatalf("late answer of a pre-empted job accepted: %v", err)
	}
	if _, err := r.Complete(ctx, w, bg.JobID, Completion{Status: StatusSkipped, Retry: true}); !errors.Is(err, ErrNotClaimable) {
		t.Fatalf("late retry of a pre-empted job accepted: %v", err)
	}
	if j := storedJob(t, r, bg.JobID); j.State != JobQueued || j.Attempts != 0 {
		t.Fatalf("late calls changed the queued summary: %+v", j)
	}

	if _, err := r.Claim(ctx, w, fg.JobID); err != nil {
		t.Fatal(err)
	}
	if o, ok := pending(offers); ok {
		t.Fatalf("offer %s while the question runs", o.JobID)
	}
	res, err := r.Complete(ctx, w, fg.JobID, Completion{Status: StatusOK, Output: okOutput(TaskAnswerCite)})
	if err != nil || res.Status != StatusOK {
		t.Fatalf("question answer: %+v %v", res, err)
	}

	again, ok := pending(offers)
	if !ok || again.JobID != bg.JobID {
		t.Fatalf("the summary did not resume after the question: %+v %v", again, ok)
	}
	if _, err := r.Claim(ctx, w, again.JobID); err != nil {
		t.Fatal(err)
	}
	if j := storedJob(t, r, bg.JobID); j.Attempts != 1 {
		t.Fatalf("resumed summary on attempt %d, want 1", j.Attempts)
	}
	res, err = r.Complete(ctx, w, bg.JobID, Completion{Status: StatusOK, Output: okOutput(TaskDocSummarize)})
	if err != nil || res.Status != StatusOK {
		t.Fatalf("summary answer: %+v %v", res, err)
	}
	if q, run, err := r.store.QueueCounts(ctx, ""); err != nil || q != 0 || run != 0 {
		t.Fatalf("queue after both answers: %d queued, %d running (%v)", q, run, err)
	}
	views, err := r.Results(ctx, "r1", Subject{Kind: "doc", ID: "d1"})
	if err != nil || len(views) != 1 || views[0].Result == nil || views[0].Result.Status != StatusOK {
		t.Fatalf("summary not stored: %+v %v", views, err)
	}
}

// Foreground work never pre-empts foreground work, and a worker that cannot run the waiting task keeps its job.
func TestPreemptOnlyBackgroundAndOnlyEligible(t *testing.T) {
	ctx := t.Context()
	t.Run("visible is not pre-empted", func(t *testing.T) {
		r := preemptRouter(t)
		w, offers := attachWorker(t, r, fakeWorkerInfo())
		if _, err := r.Enqueue(ctx, summaryInput("d1"), PriorityVisible); err != nil {
			t.Fatal(err)
		}
		o, _ := pending(offers)
		if _, err := r.Claim(ctx, w, o.JobID); err != nil {
			t.Fatal(err)
		}
		if _, err := r.Enqueue(ctx, questionInput("indexer"), PriorityInteractive); err != nil {
			t.Fatal(err)
		}
		if extra, ok := pending(offers); ok {
			t.Fatalf("visible work was pre-empted for %s", extra.JobID)
		}
		if j := storedJob(t, r, o.JobID); j.State != JobClaimed {
			t.Fatalf("visible job state %s", j.State)
		}
	})
	t.Run("worker that cannot run the question keeps its job", func(t *testing.T) {
		r := preemptRouter(t)
		w, offers := attachWorker(t, r, fakeWorkerInfo(TaskDocSummarize))
		if _, err := r.Enqueue(ctx, summaryInput("d1"), PriorityBackfill); err != nil {
			t.Fatal(err)
		}
		o, _ := pending(offers)
		if _, err := r.Claim(ctx, w, o.JobID); err != nil {
			t.Fatal(err)
		}
		if _, err := r.Enqueue(ctx, questionInput("indexer"), PriorityInteractive); err != nil {
			t.Fatal(err)
		}
		if extra, ok := pending(offers); ok {
			t.Fatalf("worker offered %s it cannot run", extra.JobID)
		}
		if j := storedJob(t, r, o.JobID); j.State != JobClaimed || j.Attempts != 1 {
			t.Fatalf("summary state %s attempts %d", j.State, j.Attempts)
		}
	})
	t.Run("a question that arrives before the claim pre-empts at the claim", func(t *testing.T) {
		r := preemptRouter(t)
		w, offers := attachWorker(t, r, fakeWorkerInfo())
		if _, err := r.Enqueue(ctx, summaryInput("d1"), PriorityBackfill); err != nil {
			t.Fatal(err)
		}
		bg, _ := pending(offers) // offered, not yet claimed
		if _, err := r.Enqueue(ctx, questionInput("indexer"), PriorityInteractive); err != nil {
			t.Fatal(err)
		}
		if _, err := r.Claim(ctx, w, bg.JobID); err != nil {
			t.Fatal(err)
		}
		fg, ok := pending(offers)
		if !ok || fg.Task != TaskAnswerCite {
			t.Fatalf("question not offered at the background claim: %+v %v", fg, ok)
		}
		if j := storedJob(t, r, bg.JobID); j.State != JobQueued || j.Attempts != 0 {
			t.Fatalf("summary state %s attempts %d", j.State, j.Attempts)
		}
	})
}

// a2: two workers, rounds of two background jobs pre-empted by two questions, with the enqueuer and the workers
// running concurrently (run with -race). Every job completes exactly once, every background job is pre-empted
// exactly once, nothing is left in the queue. A question's run waits until both questions of its round are claimed,
// so the second question always meets a worker busy in the background (an idle worker would rightly take it
// without pre-emption).
func TestPreemptRepeatedNoJobLostOrRunTwice(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	r := preemptRouter(t)
	const rounds, workers = 10, 2
	total := rounds * workers * 2

	var (
		mu        sync.Mutex
		completed = map[string]int{}  // input hash → accepted answers
		preempted = map[string]int{}  // background job → times pre-empted
		started   = map[string]bool{} // background jobs whose first run began
	)
	var done atomic.Int64
	allDone := make(chan struct{})
	firstRuns := make(chan string, total)
	questionRuns := make(chan string, total)
	questionGo := make(chan struct{}, total)
	var wg sync.WaitGroup
	deadline := scaled(30 * time.Second)

	work := func(id string, offers <-chan Offer) {
		defer wg.Done()
		var next *Offer
		for {
			var o Offer
			if next != nil {
				o, next = *next, nil
			} else {
				select {
				case o = <-offers:
				case <-ctx.Done():
					return
				}
			}
			j, err := r.Claim(ctx, id, o.JobID)
			if err != nil {
				r.Decline(ctx, id, o.JobID)
				continue
			}
			mu.Lock()
			first := !Foreground(j.Priority) && !started[j.ID]
			if first {
				started[j.ID] = true // marked at the claim: the job may be resumed by the other worker at once
			}
			mu.Unlock()
			if first {
				// The first run of a background job is long: it runs until the router hands the worker other work,
				// which only happens by pre-emption. Then its heartbeat and its late answer must both be refused.
				firstRuns <- j.ID
				select {
				case n := <-offers:
					next = &n
				case <-ctx.Done():
					return
				}
				if err := r.Progress(ctx, id, j.ID); !errors.Is(err, ErrNotClaimable) {
					t.Errorf("heartbeat of pre-empted %s: %v", j.ID, err)
				}
				if _, err := r.Complete(ctx, id, j.ID, Completion{Status: StatusOK, Output: okOutput(j.Input.Task)}); !errors.Is(err, ErrNotClaimable) {
					t.Errorf("late answer of pre-empted %s: %v", j.ID, err)
				}
				mu.Lock()
				preempted[j.ID]++
				mu.Unlock()
				continue
			}
			if Foreground(j.Priority) {
				questionRuns <- j.ID
				select {
				case <-questionGo:
				case <-ctx.Done():
					return
				}
			}
			if err := r.Progress(ctx, id, j.ID); err != nil {
				t.Errorf("heartbeat of %s: %v", j.ID, err)
			}
			res, err := r.Complete(ctx, id, j.ID, Completion{Status: StatusOK, Output: okOutput(j.Input.Task)})
			if err != nil || res.Status != StatusOK {
				t.Errorf("answer of %s: %+v %v", j.ID, res, err)
				continue
			}
			mu.Lock()
			completed[j.InputHash]++
			mu.Unlock()
			if done.Add(1) == int64(total) {
				close(allDone)
			}
		}
	}
	for range workers {
		id, offers := attachWorker(t, r, fakeWorkerInfo())
		wg.Add(1)
		go work(id, offers)
	}

	enqueueErr := make(chan error, 1)
	go func() {
		for round := range rounds {
			for k := range workers {
				if _, err := r.Enqueue(ctx, summaryInput(fmt.Sprintf("d%d-%d", round, k)), PriorityBackfill); err != nil {
					enqueueErr <- err
					return
				}
			}
			for range workers {
				select {
				case <-firstRuns:
				case <-ctx.Done():
					return
				}
			}
			for k := range workers {
				if _, err := r.Enqueue(ctx, questionInput(fmt.Sprintf("a%d-%d", round, k)), PriorityInteractive); err != nil {
					enqueueErr <- err
					return
				}
			}
			for range workers {
				select {
				case <-questionRuns:
				case <-ctx.Done():
					return
				}
			}
			for range workers {
				questionGo <- struct{}{}
			}
		}
	}()

	select {
	case <-allDone:
	case err := <-enqueueErr:
		t.Fatal(err)
	case <-time.After(deadline):
		mu.Lock()
		t.Errorf("hang: %d of %d jobs answered after %s; pre-empted %d", done.Load(), total, deadline, len(preempted))
		mu.Unlock()
		dumpQueue(t, r)
	}
	cancel()
	wg.Wait()

	if len(completed) != total {
		t.Errorf("%d distinct jobs answered, want %d", len(completed), total)
	}
	for h, n := range completed {
		if n != 1 {
			t.Errorf("job %s answered %d times", h, n)
		}
	}
	if len(preempted) != rounds*workers {
		t.Errorf("%d background jobs pre-empted, want %d", len(preempted), rounds*workers)
	}
	for id, n := range preempted {
		if n != 1 {
			t.Errorf("background job %s pre-empted %d times", id, n)
		}
	}
	if q, run, err := r.store.QueueCounts(context.Background(), ""); err != nil || q != 0 || run != 0 {
		t.Errorf("queue left: %d queued, %d running (%v)", q, run, err)
	}
}

// dumpQueue logs the queue and each worker's state (for a hang).
func dumpQueue(t *testing.T, r *Router) {
	t.Helper()
	rows, err := r.store.cache.Readers().Query(`SELECT ` + jobCols + ` FROM ai_jobs`)
	if err != nil {
		t.Log(err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		if j, err := scanJob(rows); err == nil {
			t.Logf("job %s task %s prio %d state %s worker %s attempts %d", j.ID, j.Input.Task, j.Priority, j.State, j.WorkerID, j.Attempts)
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, id := range r.order {
		w := r.workers[id]
		t.Logf("worker %s offered %q claimed %v buffered %d", id, w.offered, w.claimed, len(w.offers))
	}
}
