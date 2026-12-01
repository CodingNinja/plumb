package intelligence

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/store/infra"
	"plumb.app/backend/internal/store/schema/activity"
	"plumb.app/backend/internal/store/schema/cache"
)

func testRouter(t *testing.T, pol PolicyFunc) *Router {
	t.Helper()
	dir := t.TempDir()
	clk := clock.System{}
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
	return NewRouter(s, clk, pol, nil)
}

func summaryInput(doc string) *Input {
	return &Input{Task: TaskDocSummarize, RepoID: "r1", Subject: Subject{Kind: "doc", ID: doc}, Evidence: []Evidence{
		{Ref: "doc:" + doc + "#S0", Text: "The indexer streams history in pages."},
		{Ref: "doc:" + doc + "#S1", Text: "We might move to events later."},
	}}
}

func TestAIValidatorCitationsAndHedges(t *testing.T) {
	in := summaryInput("d1")
	ok := `{"one_liner":"The indexer streams history in pages.","key_sentences":[0,7]}`
	got, err := Validate(in, json.RawMessage(ok))
	if err != nil || got.Dropped != 1 {
		t.Fatalf("bad citation should be dropped, not reject: %v %+v", err, got)
	}
	upgrade := `{"one_liner":"The project moves to events.","key_sentences":[1]}`
	if _, err := Validate(in, json.RawMessage(upgrade)); !errors.Is(err, ErrRejected) {
		t.Fatalf("certainty upgrade accepted: %v", err)
	}
	none := `{"one_liner":"Something.","key_sentences":[9]}`
	if _, err := Validate(in, json.RawMessage(none)); !errors.Is(err, ErrRejected) {
		t.Fatalf("uncited summary accepted: %v", err)
	}
	ans := &Input{Task: TaskAnswerCite, RepoID: "r1", Subject: Subject{Kind: "area", ID: "indexer"}, Evidence: in.Evidence}
	got, err = Validate(ans, json.RawMessage(`{"sentences":[{"text":"It streams history.","sources":[0]},{"text":"It uses events.","sources":[1]},{"text":"Uncited.","sources":[]}],"insufficient":false}`))
	if err != nil {
		t.Fatal(err)
	}
	var a CitedAnswer
	_ = json.Unmarshal(got.Output, &a)
	if len(a.Sentences) != 1 || got.Dropped != 2 {
		t.Fatalf("answer kept %d sentences, dropped %d", len(a.Sentences), got.Dropped)
	}
	con := &Input{Task: TaskContradictionCheck, RepoID: "r1", Subject: Subject{Kind: "finding", ID: "f1"}, Evidence: []Evidence{
		{Ref: "a", Text: "Polling runs every 5 seconds.", Role: "a"}, {Ref: "b", Text: "We use push events, never polling.", Role: "b"}}}
	if _, err := Validate(con, json.RawMessage(`{"verdict":"contradict","decisive_quote":"never polling","cited_evidence":[1]}`)); err != nil {
		t.Fatalf("exact quote refused: %v", err)
	}
	if _, err := Validate(con, json.RawMessage(`{"verdict":"contradict","decisive_quote":"polling is banned","cited_evidence":[1]}`)); !errors.Is(err, ErrRejected) {
		t.Fatalf("invented quote accepted: %v", err)
	}
}

func TestAIOffQueuesNothing(t *testing.T) {
	r := testRouter(t, func(context.Context, string) Policy { return Policy{} })
	e, err := r.Enqueue(t.Context(), summaryInput("d1"), -1)
	if err != nil || e.Route != RouteSkipped || e.SkipReason != SkipAIOff {
		t.Fatalf("AI off: %+v %v", e, err)
	}
	if q, _, _ := r.Store().QueueCounts(t.Context(), ""); q != 0 {
		t.Fatalf("AI off queued %d jobs", q)
	}
}

func TestAIReplayRoundTripAndCache(t *testing.T) {
	r := testRouter(t, nil)
	rep := Replay{Dir: t.TempDir()}
	in := summaryInput("d1")
	if err := rep.Record(in, json.RawMessage(`{"one_liner":"The indexer streams history in pages.","key_sentences":[0]}`)); err != nil {
		t.Fatal(err)
	}
	e, err := r.Enqueue(t.Context(), in, -1)
	if err != nil || e.Route != RouteQueued {
		t.Fatalf("enqueue: %+v %v", e, err)
	}
	if again, _ := r.Enqueue(t.Context(), in, -1); again.Route != RouteQueued {
		t.Fatalf("duplicate: %+v", again)
	}
	if q, _, _ := r.Store().QueueCounts(t.Context(), "r1"); q != 1 {
		t.Fatalf("dedup: %d jobs", q)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { _ = r.RunLocal(ctx, rep); close(done) }()
	deadline := time.Now().Add(5 * time.Second)
	var views []SubjectView
	for time.Now().Before(deadline) { // a deadline for a hang, not a timing check
		views, _ = r.Results(t.Context(), "r1", in.Subject)
		acts, _ := r.Store().Activities(t.Context(), "r1", 10)
		if len(views) == 1 && views[0].Route == RouteProvider && len(acts) == 2 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	<-done
	if len(views) != 1 || views[0].Result == nil || views[0].Result.Status != StatusOK {
		t.Fatalf("no replayed result: %+v", views)
	}
	if p := views[0].Result.Provenance(); p != "replay · replay-1 · prompt v1" {
		t.Fatalf("provenance %q", p)
	}
	// The same content under another document is a cache hit.
	in2 := summaryInput("d1")
	in2.Subject.ID = "d2"
	if e, _ := r.Enqueue(t.Context(), in2, -1); e.Route != RouteCache {
		t.Fatalf("second subject not served from cache: %+v", e)
	}
	acts, _ := r.Store().Activities(t.Context(), "r1", 10)
	if len(acts) != 3 {
		t.Fatalf("activity rows %d: %+v", len(acts), acts)
	}
}

func TestAIOnDeviceOnlyAndScheduler(t *testing.T) {
	r := testRouter(t, nil)
	in := summaryInput("d1")
	if _, err := r.Enqueue(t.Context(), in, PriorityBackfill); err != nil {
		t.Fatal(err)
	}
	cloud := WorkerInfo{Provider: "hosted", Model: "m", Generation: "g", OnDevice: false, Conditions: Conditions{Ready: true, OnPower: true, IdleSeconds: 999}}
	cid, _ := r.Register(t.Context(), cloud)
	offers, _, _ := r.Attach(t.Context(), cid)
	select {
	case o := <-offers:
		t.Fatalf("off-device worker offered %s under on-device only", o.JobID)
	default:
	}
	busy := WorkerInfo{Provider: "apple.foundation-models", Model: "apple.fm.system.general", Generation: "fm-26.4", OnDevice: true,
		Conditions: Conditions{Ready: true, OnPower: true, IdleSeconds: 10}}
	id, _ := r.Register(t.Context(), busy)
	offers2, _, _ := r.Attach(t.Context(), id)
	// v1 offers background work while the user is active too (PO 2026-11-28; Conditions.Allows).
	_ = r.SetConditions(t.Context(), id, Conditions{Ready: true, OnPower: true, IdleSeconds: 200})
	select {
	case o := <-offers2:
		if _, err := r.Claim(t.Context(), id, o.JobID); err != nil {
			t.Fatal(err)
		}
		res, err := r.Complete(t.Context(), id, o.JobID, Completion{Status: StatusOK, Output: json.RawMessage(`{"one_liner":"Moves to events.","key_sentences":[1]}`)})
		if err != nil || res.Status != StatusFailed {
			t.Fatalf("certainty upgrade stored as %v (%v)", res, err)
		}
	default:
		t.Fatal("ready on-device worker: no offer")
	}
}

func TestAIEnqueueChangedOnlyOnce(t *testing.T) {
	r := testRouter(t, nil)
	ctx := t.Context()
	if _, q, err := r.EnqueueChanged(ctx, summaryInput("d1"), -1); err != nil || !q {
		t.Fatalf("first enqueue: %v %v", q, err)
	}
	if _, q, err := r.EnqueueChanged(ctx, summaryInput("d1"), -1); err != nil || q {
		t.Fatalf("an unchanged subject was queued again: %v %v", q, err)
	}
	changed := summaryInput("d1")
	changed.Evidence[0].Text = "The indexer streams history in larger pages."
	if _, q, err := r.EnqueueChanged(ctx, changed, -1); err != nil || !q {
		t.Fatalf("a changed subject was not queued: %v %v", q, err)
	}
	if n, _, _ := r.Store().QueueCounts(ctx, "r1"); n != 2 {
		t.Fatalf("queued %d jobs, want 2", n)
	}
}

// TestAIOffParksQueuedJobs: a job queued while AI was on is not offered once AI is turned off for its repository,
// and is offered again when it is turned back on.
func TestAIOffParksQueuedJobs(t *testing.T) {
	var off atomic.Bool
	r := testRouter(t, func(context.Context, string) Policy {
		p := DefaultPolicy
		p.Enabled = !off.Load()
		return p
	})
	if _, err := r.Enqueue(t.Context(), summaryInput("d1"), PriorityInteractive); err != nil {
		t.Fatal(err)
	}
	off.Store(true)
	fm := WorkerInfo{Provider: "apple.foundation-models", Model: "apple.fm.system.general", Generation: "fm-26.4", OnDevice: true,
		Conditions: Conditions{Ready: true, OnPower: true, IdleSeconds: 999}}
	id, _ := r.Register(t.Context(), fm)
	offers, _, _ := r.Attach(t.Context(), id)
	select {
	case o := <-offers:
		t.Fatalf("offered %s with AI off", o.JobID)
	default:
	}
	off.Store(false)
	_ = r.SetConditions(t.Context(), id, fm.Conditions)
	select {
	case <-offers:
	default:
		t.Fatal("AI back on: no offer")
	}
}

// TestAIGenerationChangeRefreshesWhenViewed: a newer model generation supersedes the older answer; it keeps
// showing (refreshing) while its recompute is queued on view, and the new generation's answer replaces it.
func TestAIGenerationChangeRefreshesWhenViewed(t *testing.T) {
	r := testRouter(t, nil)
	in := summaryInput("d1")
	run := func(gen string) string {
		t.Helper()
		w := WorkerInfo{Provider: "apple.foundation-models", Model: "apple.fm.system.general", Generation: gen, OnDevice: true,
			Conditions: Conditions{Ready: true, OnPower: true, IdleSeconds: 999}}
		id, err := r.Register(t.Context(), w)
		if err != nil {
			t.Fatal(err)
		}
		offers, _, _ := r.Attach(t.Context(), id)
		t.Cleanup(func() { r.Unregister(context.Background(), id) })
		return func() string {
			select {
			case o := <-offers:
				if _, err := r.Claim(t.Context(), id, o.JobID); err != nil {
					t.Fatal(err)
				}
				out := `{"one_liner":"The indexer streams history in pages (` + gen + `).","key_sentences":[0]}`
				if res, err := r.Complete(t.Context(), id, o.JobID, Completion{Status: StatusOK, Output: json.RawMessage(out)}); err != nil || res.Status != StatusOK {
					t.Fatalf("%s: complete %+v %v", gen, res, err)
				}
				r.Unregister(t.Context(), id)
				return gen
			default:
				return ""
			}
		}()
	}
	if _, err := r.Enqueue(t.Context(), in, PriorityInteractive); err != nil {
		t.Fatal(err)
	}
	if run("fm-26.0") == "" {
		t.Fatal("no offer for the first generation")
	}
	view := func() SubjectView {
		t.Helper()
		vs, err := r.Results(t.Context(), "r1", in.Subject)
		if err != nil || len(vs) != 1 || vs[0].Result == nil {
			t.Fatalf("results: %+v %v", vs, err)
		}
		return vs[0]
	}
	if v := view(); v.Refreshing || v.Result.ModelGeneration != "fm-26.0" {
		t.Fatalf("before the update: %+v", v)
	}
	// A macOS update: the worker comes back on a new generation. Nothing is queued until someone looks.
	w := WorkerInfo{Provider: "apple.foundation-models", Model: "apple.fm.system.general", Generation: "fm-26.4", OnDevice: true}
	id, _ := r.Register(t.Context(), w)
	r.Unregister(t.Context(), id)
	if q, _, _ := r.Store().QueueCounts(t.Context(), "r1"); q != 0 {
		t.Fatalf("%d jobs queued before anyone looked", q)
	}
	if v := view(); !v.Refreshing || v.Result.ModelGeneration != "fm-26.0" {
		t.Fatalf("viewed after the update: %+v", v)
	}
	if v := view(); !v.Refreshing || v.Route != RouteQueued {
		t.Fatalf("while recomputing: %+v", v)
	}
	if q, _, _ := r.Store().QueueCounts(t.Context(), "r1"); q != 1 {
		t.Fatalf("%d jobs queued after a view, want 1", q)
	}
	if run("fm-26.4") == "" {
		t.Fatal("no offer for the recompute")
	}
	if v := view(); v.Refreshing || v.Result.ModelGeneration != "fm-26.4" {
		t.Fatalf("after the recompute: %+v", v)
	}
}
