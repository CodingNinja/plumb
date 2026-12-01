package shell

import (
	"context"

	"plumb.app/backend/internal/demo/host"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/protocol/session"
)

// The demo has no on-device AI (m89-01): AI is off, so a worker may register but is never offered a job, and every
// subject has no AI results. Every screen shows its deterministic data, as it does with AI off.

const demoWorker = "demo-worker"

func (h *handlers) AiWorkerRegister(context.Context, *gen.Principal, *gen.AiWorkerRegisterParams) (*gen.AIWorkerRegistration, error) {
	return &gen.AIWorkerRegistration{WorkerID: demoWorker, LeaseSeconds: 120, Tasks: []gen.AITaskInfo{}}, nil
}

func (h *handlers) AiWorkerConditions(context.Context, *gen.Principal, *gen.AiWorkerConditionsParams) (*gen.AIAck, error) {
	return &gen.AIAck{Accepted: true}, nil
}

func (h *handlers) AiJobClaim(context.Context, *gen.Principal, *gen.AiJobClaimParams) (*gen.AIJobClaimResult, error) {
	return &gen.AIJobClaimResult{Claimed: false}, nil
}

func (h *handlers) AiJobProgress(context.Context, *gen.Principal, *gen.AiJobProgressParams) (*gen.AIAck, error) {
	return &gen.AIAck{Accepted: false}, nil
}

func (h *handlers) AiJobComplete(context.Context, *gen.Principal, *gen.AiJobCompleteParams) (*gen.AIJobCompleteResult, error) {
	return &gen.AIJobCompleteResult{Accepted: false}, nil
}

func (h *handlers) AiActivity(_ context.Context, _ *gen.Principal, p *gen.AiActivityParams) (*gen.AIActivityResult, error) {
	return &gen.AIActivityResult{Workers: []gen.AIWorkerInfo{}, Rows: []gen.AIActivityRow{}, Meta: h.a.meta(p.RepoID)}, nil
}

func (h *handlers) AiResultsGet(_ context.Context, _ *gen.Principal, p *gen.AiResultsGetParams) (*gen.AIResultsGetResult, error) {
	return &gen.AIResultsGetResult{
		Ai:      gen.AIAvailability{Available: false, Reason: gen.AIUnavailableReasonDisabled},
		Results: []gen.AISubjectResult{}, Meta: h.a.meta(p.RepoID),
	}, nil
}

func (h *handlers) AiRequest(_ context.Context, _ *gen.Principal, p *gen.AiRequestParams) (*gen.AIRequestResult, error) {
	return &gen.AIRequestResult{
		Ai:    gen.AIAvailability{Available: false, Reason: gen.AIUnavailableReasonDisabled},
		Route: gen.AIRoute("skipped"), SkipReason: "ai_off", Meta: h.a.meta(p.RepoID),
	}, nil
}

func (a *Area) registerAITopic(r *host.Registry) {
	r.Topic(gen.TopicAiJobs, session.TopicSourceFunc(func(_ context.Context, req *session.TopicRequest) (*session.TopicStream, error) {
		id := demoWorker
		if p, ok := req.Params.(*gen.AIJobsTopicParams); ok && p.WorkerID != "" {
			id = p.WorkerID
		}
		return &session.TopicStream{Snapshot: &gen.AIJobsSnapshot{WorkerID: id}, Cursor: "e0"}, nil
	}))
}
