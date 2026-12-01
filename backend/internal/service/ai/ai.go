// Package ai serves the AI worker protocol and the AI read ops of plumb.v1 (AM1 §5.7, APP_DESIGN §11): a provider
// registers as a worker (ai.worker.register), subscribes to ai.jobs for offers, and answers with ai.job.claim,
// ai.job.progress and ai.job.complete; the daemon validates every answer before storing it as a hypothesis. Clients
// read results per subject (ai.results.get) and the router activity (ai.activity). A runtime without a router
// answers as AI off: nothing breaks.
package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"plumb.app/backend/internal/intelligence"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/protocol/session"
	"plumb.app/backend/internal/service/kit"
)

const version = "1"

// Host is what the runtime serves for these ops (the daemon implements it). A runtime without it has AI off.
type Host interface {
	AIRouter() *intelligence.Router
}

// Contributions are the constructors service.Register takes.
func Contributions() []func() kit.Contribution {
	op := func(method string, h kit.Handler) func() kit.Contribution {
		return func() kit.Contribution {
			return kit.Op{Pack: kit.CorePack, Version: version, Method: method, Handler: h}
		}
	}
	return []func() kit.Contribution{
		op(gen.MethodAiWorkerRegister, registerOp),
		op(gen.MethodAiWorkerConditions, conditionsOp),
		op(gen.MethodAiJobClaim, claimOp),
		op(gen.MethodAiJobProgress, progressOp),
		op(gen.MethodAiJobComplete, completeOp),
		op(gen.MethodAiActivity, activityOp),
		op(gen.MethodAiResultsGet, resultsOp),
		op(gen.MethodAiRequest, requestOp),
		func() kit.Contribution {
			return kit.Topic{Pack: kit.CorePack, Version: version, Topic: gen.TopicAiJobs, Source: jobsTopic}
		},
	}
}

func router(rt kit.Runtime) *intelligence.Router {
	if h, ok := kit.As[Host](rt); ok {
		return h.AIRouter()
	}
	return nil
}

func unavailable() error {
	return gen.NewApplicationError(gen.PlumbCodeUnavailable, "error.ai_unavailable", "On-device AI isn't running in this Plumb service.", false, nil)
}

func needRouter(rt kit.Runtime) (*intelligence.Router, error) {
	if r := router(rt); r != nil {
		return r, nil
	}
	return nil, unavailable()
}

// owned checks that the worker exists and belongs to the caller: one principal cannot drive another's worker.
func owned(r *intelligence.Router, call *kit.Call, workerID string) (intelligence.WorkerInfo, bool) {
	w, ok := r.Worker(workerID)
	if !ok || (call.Principal != nil && w.Principal != call.Principal.SubjectID) {
		return intelligence.WorkerInfo{}, false
	}
	return w, true
}

func conditions(c gen.AIConditions) intelligence.Conditions {
	return intelligence.Conditions{Ready: c.Ready, Reason: string(c.Reason), OnPower: c.OnPower, IdleSeconds: int(c.IdleSeconds)}
}

func taskInfos(tasks []intelligence.TaskID) []gen.AITaskInfo {
	out := make([]gen.AITaskInfo, 0, len(tasks))
	for _, t := range tasks {
		s, _ := intelligence.Lookup(t)
		out = append(out, gen.AITaskInfo{Task: gen.AITask(t), PromptVersion: int64(s.PromptVersion), OutputSchemaVersion: int64(s.OutputSchemaVersion), Tier: gen.AITier(s.Tier)})
	}
	return out
}

func registerOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.AiWorkerRegisterParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	r, err := needRouter(call.Runtime)
	if err != nil {
		return nil, err
	}
	info := intelligence.WorkerInfo{Provider: p.Provider, Model: p.Model, Generation: p.Generation, OnDevice: p.OnDevice,
		ContextTokens: int(p.ContextTokens), Conditions: conditions(p.Conditions)}
	if call.Principal != nil {
		info.Principal = call.Principal.SubjectID
	}
	for _, t := range p.Tasks {
		info.Tasks = append(info.Tasks, intelligence.TaskID(t))
	}
	id, err := r.Register(ctx, info)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", gen.ErrInvalidParams, err)
	}
	tasks := info.Tasks
	if len(tasks) == 0 {
		tasks = intelligence.Tasks()
	}
	return &gen.AIWorkerRegistration{WorkerID: id, LeaseSeconds: int64(intelligence.Lease / time.Second), Tasks: taskInfos(tasks)}, nil
}

func conditionsOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.AiWorkerConditionsParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	r, err := needRouter(call.Runtime)
	if err != nil {
		return nil, err
	}
	if _, ok := owned(r, call, p.WorkerID); !ok {
		return &gen.AIAck{Accepted: false}, nil
	}
	return &gen.AIAck{Accepted: r.SetConditions(ctx, p.WorkerID, conditions(p.Conditions)) == nil}, nil
}

// Offer converts a router offer to its wire form.
func Offer(o *intelligence.Offer) *gen.AIJobOffer {
	return &gen.AIJobOffer{JobID: o.JobID, Task: gen.AITask(o.Task), PromptVersion: int64(o.PromptVersion), OutputSchemaVersion: int64(o.OutputSchemaVersion),
		Tier: gen.AITier(o.Tier), Priority: gen.AIPriority(o.Priority.String()), Input: input(&o.Input)}
}

func input(in *intelligence.Input) gen.AIJobInput {
	out := gen.AIJobInput{Task: gen.AITask(in.Task), RepoID: in.RepoID, Subject: gen.AISubject{Kind: in.Subject.Kind, ID: in.Subject.ID},
		Audience: string(in.Audience), Evidence: make([]gen.AIEvidence, 0, len(in.Evidence))}
	if len(in.Payload) > 0 {
		var p gen.AIJobPayload
		if json.Unmarshal(in.Payload, &p) == nil {
			out.Payload = &p
		}
	}
	for _, e := range in.Evidence {
		out.Evidence = append(out.Evidence, gen.AIEvidence{Ref: e.Ref, Hash: e.Hash, Text: e.Text, Role: e.Role})
	}
	return out
}

func claimOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.AiJobClaimParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	r, err := needRouter(call.Runtime)
	if err != nil {
		return nil, err
	}
	if _, ok := owned(r, call, p.WorkerID); !ok {
		return &gen.AIJobClaimResult{Claimed: false}, nil
	}
	j, err := r.Claim(ctx, p.WorkerID, p.JobID)
	if errors.Is(err, intelligence.ErrNotClaimable) || errors.Is(err, intelligence.ErrUnknownWorker) {
		return &gen.AIJobClaimResult{Claimed: false}, nil
	}
	if err != nil {
		return nil, err
	}
	s, _ := intelligence.Lookup(j.Input.Task)
	return &gen.AIJobClaimResult{Claimed: true, Job: Offer(&intelligence.Offer{JobID: j.ID, Task: j.Input.Task, PromptVersion: s.PromptVersion,
		OutputSchemaVersion: s.OutputSchemaVersion, Tier: s.Tier, Priority: j.Priority, Input: j.Input})}, nil
}

func progressOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.AiJobProgressParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	r, err := needRouter(call.Runtime)
	if err != nil {
		return nil, err
	}
	if _, ok := owned(r, call, p.WorkerID); !ok {
		return &gen.AIAck{Accepted: false}, nil
	}
	if err := r.Progress(ctx, p.WorkerID, p.JobID); err != nil {
		return &gen.AIAck{Accepted: false}, nil
	}
	if p.Partial != "" {
		if err := r.SetPartial(p.WorkerID, p.JobID, p.Partial); err != nil {
			return &gen.AIAck{Accepted: false}, nil
		}
	}
	return &gen.AIAck{Accepted: true}, nil
}

// outputJSON picks the output field of task and encodes it in the task's schema (the wire and the validator share
// field names).
func outputJSON(task intelligence.TaskID, o *gen.AIOutput) (json.RawMessage, error) {
	if o == nil {
		return nil, errors.New("no output")
	}
	var v any
	switch task {
	case intelligence.TaskDocSummarize:
		v = o.Summary
	case intelligence.TaskChangeExplain:
		v = o.Change
	case intelligence.TaskAnswerCite:
		v = o.Answer
	case intelligence.TaskDuplicateAdjudicate:
		v = o.Duplicate
	case intelligence.TaskContradictionCheck:
		v = o.Contradiction
	case intelligence.TaskFixPromptDraft:
		v = o.FixPrompt
	}
	b, err := json.Marshal(v)
	if err != nil || string(b) == "null" {
		return nil, fmt.Errorf("the output has no %s field", task)
	}
	return b, nil
}

func completeOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.AiJobCompleteParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	r, err := needRouter(call.Runtime)
	if err != nil {
		return nil, err
	}
	if _, ok := owned(r, call, p.WorkerID); !ok {
		return &gen.AIJobCompleteResult{Accepted: false}, nil
	}
	c := intelligence.Completion{Status: intelligence.ResultStatus(p.Status), SkipReason: p.SkipReason, Retry: p.Retry,
		TokensIn: p.TokensIn, TokensOut: p.TokensOut, DurationMS: p.DurationMS}
	if c.Status == intelligence.StatusOK {
		j, found, err := r.Store().Job(ctx, p.JobID)
		if err != nil {
			return nil, err
		}
		if !found {
			return &gen.AIJobCompleteResult{Accepted: false}, nil
		}
		if c.Output, err = outputJSON(j.Input.Task, p.Output); err != nil {
			c.Status, c.SkipReason = intelligence.StatusFailed, intelligence.SkipRejected
		}
	}
	res, err := r.Complete(ctx, p.WorkerID, p.JobID, c)
	switch {
	case errors.Is(err, intelligence.ErrNotClaimable) || errors.Is(err, intelligence.ErrUnknownWorker):
		return &gen.AIJobCompleteResult{Accepted: false}, nil
	case err != nil:
		return nil, err
	case res == nil: // queued again (retry)
		return &gen.AIJobCompleteResult{Accepted: true}, nil
	}
	return &gen.AIJobCompleteResult{Accepted: true, Status: gen.AIResultStatus(res.Status), Dropped: int64(res.Dropped)}, nil
}

func repoMeta(ctx context.Context, call *kit.Call, repoID string) (gen.ResultMeta, error) {
	r, err := call.Runtime.Repo(ctx, repoID)
	if err != nil {
		return gen.ResultMeta{}, err
	}
	call.Track(r)
	snap, err := kit.ResolveScope(ctx, r, gen.Scope{RepoID: r.ID().String(), Kind: gen.ScopeKindDefault})
	if err != nil {
		return gen.ResultMeta{}, err
	}
	return kit.MetaOf(ctx, r, &snap)
}

func activityOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.AiActivityParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	meta, err := repoMeta(ctx, call, p.RepoID)
	if err != nil {
		return nil, err
	}
	res := &gen.AIActivityResult{Workers: []gen.AIWorkerInfo{}, Rows: []gen.AIActivityRow{}, Meta: meta}
	r := router(call.Runtime)
	if r == nil {
		return res, nil
	}
	q, run, err := r.Store().QueueCounts(ctx, p.RepoID)
	if err != nil {
		return nil, err
	}
	res.Queued, res.Running = int64(q), int64(run)
	if q > 0 && run == 0 {
		res.WaitingReason = gen.AIWaitReason(r.WaitReason(ctx, p.RepoID))
	}
	for _, w := range r.Workers() {
		res.Workers = append(res.Workers, gen.AIWorkerInfo{Provider: w.Provider, Model: w.Model, Generation: w.Generation, OnDevice: w.OnDevice,
			Conditions: gen.AIConditions{Ready: w.Conditions.Ready, Reason: gen.AIUnavailableReason(w.Conditions.Reason), OnPower: w.Conditions.OnPower,
				IdleSeconds: int64(w.Conditions.IdleSeconds)}})
	}
	limit := int(p.Limit)
	if limit <= 0 {
		limit = 50
	}
	acts, err := r.Store().Activities(ctx, p.RepoID, limit)
	if err != nil {
		return nil, err
	}
	for _, a := range acts {
		res.Rows = append(res.Rows, gen.AIActivityRow{At: a.At.UTC(), RepoID: a.RepoID, Task: gen.AITask(a.Task), Tier: gen.AITier(a.Tier),
			Route: a.Route, ModelGeneration: a.ModelGeneration, Outcome: a.Outcome, DurationMS: a.DurationMS})
	}
	return res, nil
}

// Availability is whether AI hypotheses can run for repoID ("" for all repositories) and, when not, why: the same
// answer ai.results.get gives, for other services' summaries (today.get's "AI hypotheses off" note).
func Availability(ctx context.Context, rt kit.Runtime, repoID string) gen.AIAvailability {
	return availability(ctx, router(rt), repoID)
}

func availability(ctx context.Context, r *intelligence.Router, repoID string) gen.AIAvailability {
	if r == nil {
		return gen.AIAvailability{Available: false, Reason: gen.AIUnavailableReasonDisabled}
	}
	ok, reason := r.Availability(ctx, repoID)
	if ok {
		return gen.AIAvailability{Available: true}
	}
	rs := gen.AIUnavailableReason(reason)
	if !rs.Known() {
		rs = gen.AIUnavailableReasonModelNotReady
	}
	return gen.AIAvailability{Available: false, Reason: rs}
}

func resultsOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.AiResultsGetParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	meta, err := repoMeta(ctx, call, p.RepoID)
	if err != nil {
		return nil, err
	}
	r := router(call.Runtime)
	res := &gen.AIResultsGetResult{Ai: availability(ctx, r, p.RepoID), Results: []gen.AISubjectResult{}, Meta: meta}
	if r == nil || !r.Policy(ctx, p.RepoID).Enabled {
		return res, nil // AI off: no results are shown, even ones cached earlier
	}
	views, err := r.Results(ctx, p.RepoID, intelligence.Subject{Kind: p.Subject.Kind, ID: p.Subject.ID})
	if err != nil {
		return nil, err
	}
	for i := range views {
		res.Results = append(res.Results, SubjectResult(&views[i]))
	}
	return res, nil
}

// SubjectResult converts one router view to its wire form. Only a validated (ok) output is sent.
func SubjectResult(v *intelligence.SubjectView) gen.AISubjectResult {
	out := gen.AISubjectResult{Task: gen.AITask(v.Task), Audience: string(v.Audience), Route: gen.AIRoute(v.Route), SkipReason: v.SkipReason,
		Basis: "hypothesis", Evidence: []string{}, UpdatedAt: v.UpdatedAt.UTC(), BytesSent: 0}
	if v.Result == nil {
		return out
	}
	res := v.Result
	out.Status, out.Provenance, out.ModelGeneration = gen.AIResultStatus(res.Status), res.Provenance(), res.ModelGeneration
	out.PromptVersion, out.CreatedAt, out.Dropped, out.Notes = int64(res.PromptVersion), res.CreatedAt.UTC(), int64(res.Dropped), res.Notes
	out.Refreshing = v.Refreshing
	if res.Evidence != nil {
		out.Evidence = res.Evidence
	}
	if res.Status == intelligence.StatusOK && len(res.Output) > 0 {
		out.Output = wireOutput(res.Task, res.Output)
	}
	return out
}

func wireOutput(task intelligence.TaskID, raw json.RawMessage) *gen.AIOutput {
	var o gen.AIOutput
	var err error
	switch task {
	case intelligence.TaskDocSummarize:
		o.Summary = new(gen.AIDocSummary)
		err = json.Unmarshal(raw, o.Summary)
	case intelligence.TaskChangeExplain:
		o.Change = new(gen.AIChangeExplanation)
		err = json.Unmarshal(raw, o.Change)
	case intelligence.TaskAnswerCite:
		o.Answer = new(gen.AICitedAnswer)
		err = json.Unmarshal(raw, o.Answer)
	case intelligence.TaskDuplicateAdjudicate:
		o.Duplicate = new(gen.AIDuplicateAdjudication)
		err = json.Unmarshal(raw, o.Duplicate)
	case intelligence.TaskContradictionCheck:
		o.Contradiction = new(gen.AIContradictionCheck)
		err = json.Unmarshal(raw, o.Contradiction)
	case intelligence.TaskFixPromptDraft:
		o.FixPrompt = new(gen.AIFixPromptDraft)
		err = json.Unmarshal(raw, o.FixPrompt)
	}
	if err != nil {
		return nil
	}
	return &o
}

// jobsTopic attaches a registered worker: each event offers one job; the worker is unregistered when the
// subscription ends, and the jobs it held are queued again. Subscribing again with the same worker takes over from
// the older subscription instead of failing (a reconnect whose old connection has not closed yet).
func jobsTopic(rt kit.Runtime) session.TopicSource {
	return session.TopicSourceFunc(func(ctx context.Context, req *session.TopicRequest) (*session.TopicStream, error) {
		p, ok := req.Params.(*gen.AIJobsTopicParams)
		if !ok {
			return nil, kit.MapError(ctx, rt.Logger(), gen.ErrInvalidParams)
		}
		r := router(rt)
		if r == nil {
			return nil, unavailable()
		}
		w, ok := r.Worker(p.WorkerID)
		if !ok || (req.Principal != nil && w.Principal != req.Principal.SubjectID) {
			return nil, gen.NewApplicationError(gen.PlumbCodeNotFound, "error.ai_worker_unknown", "That AI worker isn't registered; register again.", false, nil)
		}
		offers, detach, err := r.Attach(ctx, p.WorkerID)
		if err != nil {
			return nil, kit.MapError(ctx, rt.Logger(), err)
		}
		q, _, _ := r.Store().QueueCounts(ctx, "")
		id := p.WorkerID
		var rows []gen.AIJobRow
		for _, j := range r.Running(ctx, id) {
			rows = append(rows, gen.AIJobRow{JobID: j.JobID, Task: string(j.Task), State: gen.AIJobRowStateRunning, Partial: j.Partial})
		}
		return &session.TopicStream{
			Snapshot: &gen.AIJobsSnapshot{WorkerID: id, Queued: int64(q), Jobs: rows}, Cursor: "e0",
			// A newer subscription of the same worker (a client reconnecting) takes over; then this end detaches nothing.
			Release: detach,
			Run: func(ctx context.Context, sink *session.Sink) {
				n := 0
				for {
					select {
					case <-ctx.Done():
						return
					case o, ok := <-offers:
						if !ok {
							return
						}
						n++
						if !sink.Emit(ctx, gen.EventKindAiJobOfferV1, fmt.Sprintf("e%d", n), Offer(&o)) {
							return
						}
					}
				}
			},
		}, nil
	})
}
