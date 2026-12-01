// Package ai_test is the AI replay eval (APP_DESIGN §11.12, make eval-replay): every v1 task's recorded output is
// replayed through the router and the evidence validator, and a worker drives the plumb.v1 worker ops end to end.
// A prompt or schema version bump without re-recorded outputs fails here (the recording path carries the version).
// Re-record with: go test ./tests/ai -run TestAIEvalReplay -update
package ai_test

import (
	"context"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"
	"time"

	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/intelligence"
	"plumb.app/backend/internal/protocol/gen"
	svcai "plumb.app/backend/internal/service/ai"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store/infra"
	"plumb.app/backend/internal/store/schema/activity"
	"plumb.app/backend/internal/store/schema/cache"
)

var update = flag.Bool("update", false, "re-record the replay outputs from testdata/inputs.json")

type fixture struct {
	Input    intelligence.Input `json:"input"`
	Recorded json.RawMessage    `json:"recorded"`
}

func fixtures(t *testing.T) []fixture {
	t.Helper()
	b, err := os.ReadFile("testdata/inputs.json")
	if err != nil {
		t.Fatal(err)
	}
	var fs []fixture
	if err := json.Unmarshal(b, &fs); err != nil {
		t.Fatal(err)
	}
	return fs
}

func newRouter(t *testing.T) *intelligence.Router {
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
	s, err := intelligence.NewStore(c, a)
	if err != nil {
		t.Fatal(err)
	}
	return intelligence.NewRouter(s, clk, nil, nil)
}

// TestAIEvalReplay replays every task's recording: each must route, validate and come back as an ok hypothesis
// with nothing dropped.
func TestAIEvalReplay(t *testing.T) {
	rep := intelligence.Replay{Dir: "testdata/replay"}
	fs := fixtures(t)
	if *update {
		_ = os.RemoveAll(rep.Dir)
		for i := range fs {
			if err := rep.Record(&fs[i].Input, fs[i].Recorded); err != nil {
				t.Fatal(err)
			}
		}
	}
	r := newRouter(t)
	for i := range fs {
		if e, err := r.Enqueue(t.Context(), &fs[i].Input, intelligence.PriorityInteractive); err != nil || e.Route != intelligence.RouteQueued {
			t.Fatalf("%s: enqueue %+v %v", fs[i].Input.Task, e, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { _ = r.RunLocal(ctx, rep); close(done) }()
	deadline := time.Now().Add(10 * time.Second) // catches a hang; not a timing check
	for time.Now().Before(deadline) {
		if q, run, _ := r.Store().QueueCounts(t.Context(), ""); q+run == 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	<-done
	seen := map[intelligence.TaskID]bool{}
	for i := range fs {
		in := &fs[i].Input
		views, err := r.Results(t.Context(), in.RepoID, in.Subject)
		if err != nil || len(views) != 1 || views[0].Result == nil {
			t.Fatalf("%s: no result: %+v %v", in.Task, views, err)
		}
		res := views[0].Result
		if res.Status != intelligence.StatusOK || res.Dropped != 0 {
			t.Errorf("%s: status %s (%s), dropped %d, notes %v", in.Task, res.Status, res.SkipReason, res.Dropped, res.Notes)
		}
		w := svcai.SubjectResult(&views[0])
		if w.Basis != "hypothesis" || w.Output == nil || w.BytesSent != 0 {
			t.Errorf("%s: wire result %+v", in.Task, w)
		}
		seen[in.Task] = true
	}
	for _, task := range intelligence.Tasks() {
		if !seen[task] {
			t.Errorf("task %s has no replay fixture", task)
		}
	}
}

// aiRuntime is a runtime with only the AI host: the worker ops need nothing else.
type aiRuntime struct {
	kit.Runtime
	r *intelligence.Router
}

func (a aiRuntime) AIRouter() *intelligence.Router { return a.r }

func ops() map[string]kit.Handler {
	out := map[string]kit.Handler{}
	for _, f := range svcai.Contributions() {
		if op, ok := f().(kit.Op); ok {
			out[op.Method] = op.Handler
		}
	}
	return out
}

func call(t *testing.T, rt kit.Runtime, method string, params any) any {
	t.Helper()
	raw, _ := json.Marshal(params)
	call := &kit.Call{Method: method, Runtime: rt, Principal: &gen.Principal{SubjectID: "user:local", Kind: gen.PrincipalKindUser}}
	res, err := ops()[method](t.Context(), call, func(into any) error { return json.Unmarshal(raw, into) })
	if err != nil {
		t.Fatalf("%s: %v", method, err)
	}
	return res
}

// TestAIWorkerProtocol drives register, offers, claim and complete as the Mac app's worker would.
func TestAIWorkerProtocol(t *testing.T) {
	r := newRouter(t)
	rt := aiRuntime{r: r}
	fs := fixtures(t)
	in := &fs[4].Input // contradiction.check
	if _, err := r.Enqueue(t.Context(), in, intelligence.PriorityInteractive); err != nil {
		t.Fatal(err)
	}
	meta := map[string]any{"idempotency_key": "k1"}
	reg := call(t, rt, gen.MethodAiWorkerRegister, map[string]any{"provider": "apple.foundation-models", "model": "apple.fm.system.general",
		"generation": "fm-26.4", "on_device": true, "conditions": map[string]any{"ready": true, "on_power": false, "idle_seconds": 0}, "_meta": meta}).(*gen.AIWorkerRegistration)
	if len(reg.Tasks) != 6 {
		t.Fatalf("registration offers %d tasks", len(reg.Tasks))
	}
	offers, _, err := r.Attach(t.Context(), reg.WorkerID) // what subscribing to ai.jobs does
	if err != nil {
		t.Fatal(err)
	}
	var o intelligence.Offer
	select {
	case o = <-offers:
	default:
		t.Fatal("an interactive job was not offered while the user is active")
	}
	claim := call(t, rt, gen.MethodAiJobClaim, map[string]any{"worker_id": reg.WorkerID, "job_id": o.JobID, "_meta": meta}).(*gen.AIJobClaimResult)
	if !claim.Claimed || claim.Job == nil || len(claim.Job.Input.Evidence) != 2 {
		t.Fatalf("claim %+v", claim)
	}
	var out gen.AIContradictionCheck
	_ = json.Unmarshal(fs[4].Recorded, &out)
	done := call(t, rt, gen.MethodAiJobComplete, map[string]any{"worker_id": reg.WorkerID, "job_id": o.JobID, "status": "ok",
		"output": map[string]any{"contradiction": out}, "_meta": meta}).(*gen.AIJobCompleteResult)
	if !done.Accepted || done.Status != gen.AIResultStatusOk {
		t.Fatalf("complete %+v", done)
	}
	views, _ := r.Results(t.Context(), in.RepoID, in.Subject)
	if len(views) != 1 || views[0].Result == nil || views[0].Result.Provenance() != "on-device · fm-26.4 · prompt v1" {
		t.Fatalf("result %+v", views)
	}
	again := call(t, rt, gen.MethodAiJobComplete, map[string]any{"worker_id": reg.WorkerID, "job_id": o.JobID, "status": "ok", "_meta": meta}).(*gen.AIJobCompleteResult)
	if again.Accepted {
		t.Fatal("a finished job was accepted twice")
	}
}
