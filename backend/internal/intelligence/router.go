package intelligence

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"plumb.app/backend/internal/core/clock"
)

// Fallback is what the router does when no worker can run a task (§11.1 RepoAIPolicy.whenUnavailable).
type Fallback string

// The fallbacks.
const (
	FallbackQueue Fallback = "queue" // keep the job until a worker can run it (default)
	FallbackSkip  Fallback = "skip"  // answer skipped at once
)

// Policy is one repository's AI policy.
type Policy struct {
	// Enabled is false when AI is off (for the app or this repository): nothing is queued and every caller shows
	// its deterministic data.
	Enabled bool
	// OnDeviceOnly offers jobs only to workers that run on this Mac. v1: always true.
	OnDeviceOnly    bool
	WhenUnavailable Fallback
	// TasksOff lists the tasks the person switched off in Settings; Enqueue answers them skipped (SkipTaskOff).
	TasksOff map[TaskID]bool
}

// DefaultPolicy is v1's policy: on, on-device only, queue when no worker is ready.
var DefaultPolicy = Policy{Enabled: true, OnDeviceOnly: true, WhenUnavailable: FallbackQueue}

// PolicyFunc returns a repository's policy.
type PolicyFunc func(ctx context.Context, repoID string) Policy

// The skip reasons the router gives (an open set; clients show unknown ones generically).
const (
	SkipAIOff       = "ai_off"
	SkipNoWorker    = "no_worker"
	SkipNotRecorded = "not_recorded"
	SkipRejected    = "rejected"
	SkipAttempts    = "too_many_attempts"
)

// Conditions are what a worker reports about the Mac and its model (the scheduler's inputs, §11.5 v1).
type Conditions struct {
	// Ready is false while the model is unavailable (Apple Intelligence off, model downloading).
	Ready bool
	// Reason says why not ready, in the AIUnavailableReason words.
	Reason string
	// OnPower is true on AC power. Reported for the v1.1 Low Power Mode rules; the v1 scheduler ignores it.
	OnPower bool
	// IdleSeconds is how long the user has been away from the keyboard and mouse; the v1 scheduler ignores it.
	IdleSeconds int
}

// IdleAfter is how long the Mac had to be idle before background work ran (§11.5). Not applied in v1 (PO
// 2026-11-28); kept for the Low Power Mode rules to come.
const IdleAfter = 2 * time.Minute

// Allows is the v1 scheduler: every job runs as soon as the model is ready, on battery or on power, idle or not (PO
// 2026-11-28 dropped the power and idle rules of 2026-11-26). The priority stays an input for the Low Power Mode,
// thermal and budget rules of v1.1; pre-emption still lets interactive work go first.
func (c Conditions) Allows(p Priority) bool {
	return c.Ready
	// The 2026-11-26 rule, to bring back with Low Power Mode: background work only on power and after IdleAfter
	// without input (WaitReason then needs its "waiting_for_idle" case back too).
	//
	// if !c.Ready {
	// 	return false
	// }
	// if p <= PriorityVisible {
	// 	return true
	// }
	// return c.OnPower && time.Duration(c.IdleSeconds)*time.Second >= IdleAfter
}

// WorkerInfo is what a worker registers with (AM1 §5.7 ai.worker.register).
type WorkerInfo struct {
	// Provider names the provider ("apple.foundation-models", "replay", "null").
	Provider string
	// Model is the provider model id ("apple.fm.system.general"); Generation its model generation ("fm-26.4").
	Model, Generation string
	// OnDevice is true when the worker runs on this Mac and sends nothing anywhere.
	OnDevice bool
	// Tasks are the tasks it can run; empty means every catalogue task.
	Tasks []TaskID
	// ContextTokens is the model's context window, 0 if unknown.
	ContextTokens int
	Conditions    Conditions
	// Principal is the principal that registered it (activity rows).
	Principal string
}

func (w *WorkerInfo) runs(t TaskID) bool { return len(w.Tasks) == 0 || slices.Contains(w.Tasks, t) }

// Offer is one job offered to a worker (AM1 §5.7 ai.job.offer).
type Offer struct {
	JobID               string
	Task                TaskID
	PromptVersion       int
	OutputSchemaVersion int
	Tier                Tier
	Priority            Priority
	Input               Input
}

type worker struct {
	id     string
	info   WorkerInfo
	offers chan Offer
	// offered is the job offered and not yet claimed or declined; claimed the jobs it holds, with their priority
	// (pre-emption takes background claims back, preempt.go).
	offered   string
	offeredAt time.Time
	claimed   map[string]Priority
	// attached is true while the worker listens for offers (its ai.jobs subscription is open); attachment counts
	// the attaches, so only the newest subscription's end detaches the worker (Attach).
	attached   bool
	attachment int
}

// Router is the one way into on-device AI (§11.1): it checks the repository's policy, answers from the cache, keeps
// the job queue, offers jobs to the registered workers the policy allows, validates what they return, stores it,
// and logs every decision.
type Router struct {
	store  *Store
	clock  clock.Clock
	policy PolicyFunc
	log    *slog.Logger

	mu      sync.Mutex
	workers map[string]*worker
	order   []string // registration order: the first eligible worker is offered first
	stream  streamState
}

// Lease is how long a claim holds a job without progress; OfferTimeout how long an offer waits for a claim.
const (
	Lease        = 2 * time.Minute
	OfferTimeout = 30 * time.Second
	MaxAttempts  = 3
)

// NewRouter returns a router over store. A nil policy is DefaultPolicy for every repository.
func NewRouter(store *Store, clk clock.Clock, policy PolicyFunc, log *slog.Logger) *Router {
	if clk == nil {
		clk = clock.System{}
	}
	if policy == nil {
		policy = func(context.Context, string) Policy { return DefaultPolicy }
	}
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Router{store: store, clock: clk, policy: policy, log: log, workers: map[string]*worker{}}
}

// Policy returns a repository's AI policy.
func (r *Router) Policy(ctx context.Context, repoID string) Policy { return r.policy(ctx, repoID) }

// Availability says whether AI answers can appear for a repository now: ok is false with an AIUnavailableReason
// word ("disabled", "on_device_only", or the reason the best worker reported).
func (r *Router) Availability(ctx context.Context, repoID string) (ok bool, reason string) {
	p := r.policy(ctx, repoID)
	if !p.Enabled {
		return false, "disabled"
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	reason = "on_device_only"
	for _, id := range r.order {
		w := r.workers[id]
		if p.OnDeviceOnly && !w.info.OnDevice {
			continue
		}
		if w.info.Conditions.Ready {
			return true, ""
		}
		if w.info.Conditions.Reason != "" {
			reason = w.info.Conditions.Reason
		} else {
			reason = "model_not_ready"
		}
	}
	return false, reason
}

// Why queued jobs are not running (WaitReason); "" when nothing stops them.
const (
	WaitAIOff         = "ai_off"
	WaitNoWorker      = "no_worker"
	WaitModelNotReady = "model_not_ready"
)

// WaitReason says what keeps a repository's queued jobs from running now: AI is off, no worker the policy allows
// is connected, or no connected worker's model is ready. "" means a worker runs them now, one job at a time.
func (r *Router) WaitReason(ctx context.Context, repoID string) string {
	p := r.policy(ctx, repoID)
	if !p.Enabled {
		return WaitAIOff
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	connected := false
	for _, id := range r.order {
		w := r.workers[id]
		if !w.attached || (p.OnDeviceOnly && !w.info.OnDevice) {
			continue
		}
		connected = true
		if w.info.Conditions.Allows(PriorityBackfill) {
			return ""
		}
	}
	if !connected {
		return WaitNoWorker
	}
	return WaitModelNotReady
}

// Store returns the router's store.
func (r *Router) Store() *Store { return r.store }

func newID(prefix string) string {
	var b [12]byte
	_, _ = rand.Read(b[:])
	return prefix + hex.EncodeToString(b[:])
}

// ErrUnknownWorker means the worker id is not registered (it left, or the daemon restarted).
var ErrUnknownWorker = errors.New("intelligence: unknown worker; register again")

// Register adds a worker and returns its id. It is offered jobs once it attaches (Attach) and until Unregister.
func (r *Router) Register(ctx context.Context, info WorkerInfo) (string, error) {
	if info.Provider == "" || info.Model == "" || info.Generation == "" {
		return "", errors.New("intelligence: a worker needs a provider, a model and a model generation")
	}
	for _, t := range info.Tasks {
		if _, ok := Lookup(t); !ok {
			return "", fmt.Errorf("%w %q", ErrUnknownTask, t)
		}
	}
	if info.OnDevice {
		// A new model generation (a macOS update) supersedes the older generation's results: they keep showing,
		// marked refreshing, and are recomputed when someone looks at them (Results).
		if n, err := r.store.Supersede(ctx, info.Provider, info.Generation); err != nil {
			r.log.WarnContext(ctx, "intelligence: mark older model generation's results", "err", err)
		} else if n > 0 {
			r.log.InfoContext(ctx, "intelligence: a new model generation; older results refresh when viewed", "generation", info.Generation, "results", n)
		}
	}
	w := &worker{id: newID("w_"), info: info, offers: make(chan Offer, 1), claimed: map[string]Priority{}}
	r.mu.Lock()
	r.workers[w.id] = w
	r.order = append(r.order, w.id)
	r.mu.Unlock()
	return w.id, nil
}

// Attach starts the worker's offers: the returned channel carries them until the worker is detached. Call detach
// when the subscription ends: it unregisters the worker (its jobs go back to the queue) unless a newer Attach has
// taken over.
//
// A second Attach of the same worker takes over from the first, as a reconnecting client does when its old
// connection has not closed yet: the old channel closes (its subscription ends, and its detach does nothing), any
// unclaimed offer is offered again, and the jobs the worker claimed stay its own.
func (r *Router) Attach(ctx context.Context, id string) (offers <-chan Offer, detach func(), err error) {
	r.mu.Lock()
	w, ok := r.workers[id]
	if !ok {
		r.mu.Unlock()
		return nil, nil, ErrUnknownWorker
	}
	if w.attached {
		close(w.offers)
		w.offers, w.offered = make(chan Offer, 1), ""
		r.log.InfoContext(ctx, "intelligence: a worker attached again; the newer subscription takes over", "worker", id)
	}
	w.attached = true
	w.attachment++
	n, ch := w.attachment, w.offers
	r.mu.Unlock()
	r.Pump(ctx)
	return ch, func() { r.detach(context.Background(), id, n) }, nil
}

// detach unregisters the worker if attachment n is still its newest.
func (r *Router) detach(ctx context.Context, id string, n int) {
	r.mu.Lock()
	w, ok := r.workers[id]
	current := ok && w.attachment == n
	r.mu.Unlock()
	if current {
		r.Unregister(ctx, id)
	}
}

// Worker returns a registered worker's info; ok is false when it is not registered.
func (r *Router) Worker(id string) (WorkerInfo, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if w, ok := r.workers[id]; ok {
		return w.info, true
	}
	return WorkerInfo{}, false
}

// Unregister removes a worker; the jobs it held go back to the queue.
func (r *Router) Unregister(ctx context.Context, id string) {
	r.mu.Lock()
	w, ok := r.workers[id]
	if ok {
		delete(r.workers, id)
		r.order = slices.DeleteFunc(r.order, func(s string) bool { return s == id })
		close(w.offers)
	}
	r.mu.Unlock()
	if !ok {
		return
	}
	if err := r.store.ReleaseWorker(ctx, id); err != nil {
		r.log.WarnContext(ctx, "intelligence: release worker jobs", "worker", id, "err", err)
	}
	r.Pump(ctx)
}

// SetConditions records a worker's power, idle and model state, then offers what it now allows.
func (r *Router) SetConditions(ctx context.Context, id string, c Conditions) error {
	r.mu.Lock()
	w, ok := r.workers[id]
	if ok {
		w.info.Conditions = c
	}
	r.mu.Unlock()
	if !ok {
		return ErrUnknownWorker
	}
	r.Pump(ctx)
	return nil
}

// Workers lists the registered workers' info, in registration order.
func (r *Router) Workers() []WorkerInfo {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]WorkerInfo, 0, len(r.order))
	for _, id := range r.order {
		out = append(out, r.workers[id].info)
	}
	return out
}

// eligible reports whether w may run a job of task at priority for a repository with policy p.
func eligible(w *worker, task TaskID, prio Priority, p Policy) bool {
	return p.Enabled && (!p.OnDeviceOnly || w.info.OnDevice) && w.info.runs(task) && w.info.Conditions.Allows(prio)
}

// canEverRun reports whether any registered worker could run task under p once its conditions allow.
func (r *Router) canEverRun(task TaskID, p Policy) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, w := range r.workers {
		if (!p.OnDeviceOnly || w.info.OnDevice) && w.info.runs(task) {
			return true
		}
	}
	return false
}

// Enqueued is what Enqueue did with one input.
type Enqueued struct {
	Route      RouteKind
	SkipReason string
	// Result is the cached analysis when Route is cache.
	Result *Result
	JobID  string
}

// Enqueue routes one input (§11.1 IntelligenceRouter.run): AI off → nothing; a cache hit → the result at once;
// otherwise the job joins the queue (deduplicated on task and input hash) and is offered to the first worker the
// policy and the scheduler allow. prio < 0 means the task's default priority.
func (r *Router) Enqueue(ctx context.Context, in *Input, prio Priority) (Enqueued, error) {
	spec, err := in.Check()
	if err != nil {
		return Enqueued{}, err
	}
	if prio < 0 {
		prio = spec.DefaultPriority
	}
	pol := r.policy(ctx, in.RepoID)
	now := r.clock.Now()
	if !pol.Enabled {
		return Enqueued{Route: RouteSkipped, SkipReason: SkipAIOff}, nil
	}
	if !pol.TaskOn(in.Task) {
		return Enqueued{Route: RouteSkipped, SkipReason: SkipTaskOff}, nil
	}
	hash := in.Hash()
	bind := &SubjectResult{RepoID: in.RepoID, Task: in.Task, Subject: in.Subject, Audience: in.audience(), InputHash: hash, UpdatedAt: now}
	act := &Activity{At: now, RepoID: in.RepoID, Task: in.Task, Tier: spec.Tier}
	if res, ok, err := r.store.CachedResult(ctx, in.Task, spec.PromptVersion, hash, in.audience()); err != nil {
		return Enqueued{}, err
	} else if ok {
		bind.Route, bind.CacheKey = RouteCache, res.CacheKey
		act.Route, act.ModelGeneration, act.Outcome = string(RouteCache), res.ModelGeneration, "ok"
		_ = r.store.TouchResult(ctx, res.CacheKey, now)
		return Enqueued{Route: RouteCache, Result: res}, r.record(ctx, bind, act)
	}
	if pol.WhenUnavailable == FallbackSkip && !r.canEverRun(in.Task, pol) {
		bind.Route, bind.SkipReason = RouteSkipped, SkipNoWorker
		act.Route, act.Outcome = "skipped:"+SkipNoWorker, "skipped"
		return Enqueued{Route: RouteSkipped, SkipReason: SkipNoWorker}, r.record(ctx, bind, act)
	}
	j := &Job{ID: newID("j_"), Input: *in, InputHash: hash, Priority: prio, EnqueuedAt: now, State: JobQueued}
	added, err := r.store.PutJob(ctx, j)
	if err != nil {
		return Enqueued{}, err
	}
	bind.Route = RouteQueued
	act.Route, act.Outcome = string(RouteQueued), "queued"
	if !added {
		act = nil // the same input is queued already: one activity row per job
	}
	if err := r.record(ctx, bind, act); err != nil {
		return Enqueued{}, err
	}
	r.Pump(ctx)
	return Enqueued{Route: RouteQueued, JobID: j.ID}, nil
}

// EnqueueChanged is Enqueue for index-time work (§11.5, m89-01): it does nothing when the subject is already bound
// to this exact input (queued, running or answered), so a settle that leaves a document or finding as it was queues
// nothing and logs nothing. A skipped binding is retried. queued is false when nothing was done.
func (r *Router) EnqueueChanged(ctx context.Context, in *Input, prio Priority) (e Enqueued, queued bool, err error) {
	if _, err := in.Check(); err != nil {
		return Enqueued{}, false, err
	}
	binds, err := r.store.SubjectResults(ctx, in.RepoID, in.Subject)
	if err != nil {
		return Enqueued{}, false, err
	}
	hash, aud := in.Hash(), in.audience()
	for _, b := range binds {
		if b.Task == in.Task && b.Audience == aud && b.InputHash == hash && b.Route != RouteSkipped {
			return Enqueued{}, false, nil
		}
	}
	e, err = r.Enqueue(ctx, in, prio)
	return e, err == nil, err
}

func (r *Router) record(ctx context.Context, b *SubjectResult, a *Activity) error {
	if err := r.store.BindSubject(ctx, b); err != nil {
		return err
	}
	if a != nil {
		if err := r.store.AppendActivity(ctx, a); err != nil {
			r.log.WarnContext(ctx, "intelligence: router activity", "err", err) // activity is telemetry
		}
	}
	return nil
}

// offerFor is the offer of job j.
func offerFor(j *Job, spec *Spec) Offer {
	return Offer{JobID: j.ID, Task: j.Input.Task, PromptVersion: spec.PromptVersion, OutputSchemaVersion: spec.OutputSchemaVersion,
		Tier: spec.Tier, Priority: j.Priority, Input: j.Input}
}

// Pump offers runnable jobs to idle workers: each worker has at most one outstanding offer and runs at most one
// job at a time (§11.2: ≤ 1 in-flight on-device request). Then foreground work that is still waiting pre-empts
// background work (preempt.go).
func (r *Router) Pump(ctx context.Context) {
	now := r.clock.Now()
	jobs, err := r.store.Runnable(ctx, now, 64)
	if err != nil {
		r.log.WarnContext(ctx, "intelligence: read the queue", "err", err)
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	taken := map[string]bool{}
	for _, w := range r.workers {
		if w.offered != "" && now.Sub(w.offeredAt) < OfferTimeout {
			taken[w.offered] = true
		}
	}
	for _, id := range r.order {
		w := r.workers[id]
		if !w.attached || len(w.claimed) > 0 || (w.offered != "" && now.Sub(w.offeredAt) < OfferTimeout) {
			continue
		}
		w.offered = ""
		for _, j := range jobs {
			if taken[j.ID] {
				continue
			}
			spec, ok := Lookup(j.Input.Task)
			if !ok || !eligible(w, j.Input.Task, j.Priority, r.policy(ctx, j.Input.RepoID)) {
				continue
			}
			select {
			case w.offers <- offerFor(j, spec):
				w.offered, w.offeredAt, taken[j.ID] = j.ID, now, true
			default: // the worker has not read its last offer yet
			}
			break
		}
	}
	r.preemptLocked(ctx, now, jobs, taken)
}

// Claim gives a job to the worker that answers its offer first (AM1 §5.7 ai.job.claim).
func (r *Router) Claim(ctx context.Context, workerID, jobID string) (*Job, error) {
	r.mu.Lock()
	w, ok := r.workers[workerID]
	r.mu.Unlock()
	if !ok {
		return nil, ErrUnknownWorker
	}
	j, found, err := r.store.Job(ctx, jobID)
	if err != nil {
		return nil, err
	}
	if !found || !eligible(w, j.Input.Task, j.Priority, r.policy(ctx, j.Input.RepoID)) {
		return nil, ErrNotClaimable
	}
	now := r.clock.Now()
	j, err = r.store.ClaimJob(ctx, jobID, workerID, now, now.Add(Lease))
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	if w.offered == jobID {
		w.offered = ""
	}
	w.claimed[jobID] = j.Priority
	r.mu.Unlock()
	if !Foreground(j.Priority) {
		// Foreground work that arrived after this offer was made pre-empts it now, not after it finishes.
		r.Pump(ctx)
	}
	return j, nil
}

// Decline gives an offered job back without claiming it, so the next worker may be offered it.
func (r *Router) Decline(ctx context.Context, workerID, jobID string) {
	r.mu.Lock()
	if w, ok := r.workers[workerID]; ok && w.offered == jobID {
		w.offered = ""
	}
	r.mu.Unlock()
	r.Pump(ctx)
}

// Progress extends the claim of a job the worker is still running (AM1 §5.7 ai.job.progress).
func (r *Router) Progress(ctx context.Context, workerID, jobID string) error {
	return r.store.ExtendLease(ctx, jobID, workerID, r.clock.Now().Add(Lease))
}

// Completion is what a worker returns for a claimed job (AM1 §5.7 ai.job.complete).
type Completion struct {
	Status ResultStatus
	// Output is the task schema's JSON when Status is ok.
	Output     json.RawMessage
	SkipReason string
	// Retry, for a temporary failure (rate limited, model busy, pre-empted), puts the job back in the queue instead
	// of recording a result.
	Retry               bool
	TokensIn, TokensOut int64
	DurationMS          int64
}

// Complete validates and stores a worker's answer, settles every subject that waited on it, and logs the route.
// A validator rejection is stored as a failed analysis (never shown) and is not an error to the worker.
func (r *Router) Complete(ctx context.Context, workerID, jobID string, c Completion) (*Result, error) {
	r.mu.Lock()
	w, ok := r.workers[workerID]
	r.mu.Unlock()
	if !ok {
		return nil, ErrUnknownWorker
	}
	j, found, err := r.store.Job(ctx, jobID)
	if err != nil {
		return nil, err
	}
	if !found || j.State != JobClaimed || j.WorkerID != workerID {
		return nil, ErrNotClaimable
	}
	if !c.Status.Known() {
		return nil, fmt.Errorf("intelligence: unknown status %q", c.Status)
	}
	// The worker gives the claim up in memory before its answer is stored, so pre-emption (which only takes claims a
	// worker holds) cannot re-queue a job whose answer is being stored; a job pre-empted before this point was
	// re-queued and its late answer is refused, so no job runs to completion twice.
	r.mu.Lock()
	_, held := w.claimed[jobID]
	delete(w.claimed, jobID)
	r.mu.Unlock()
	if !held {
		return nil, ErrNotClaimable
	}
	defer func() {
		r.mu.Lock()
		delete(w.claimed, jobID)
		delete(r.stream.partial, jobID)
		r.mu.Unlock()
		r.Pump(ctx)
	}()
	spec, _ := Lookup(j.Input.Task)
	now := r.clock.Now()
	ctx = context.WithoutCancel(ctx) // the worker's answer is stored whole, even if its session ends meanwhile
	if c.Retry && c.Status != StatusOK && j.Attempts < MaxAttempts {
		r.clearPartial(jobID)
		return nil, r.store.ReleaseJob(ctx, jobID, now.Add(30*time.Second<<j.Attempts))
	}
	res := &Result{
		CacheKey: CacheKey{Task: j.Input.Task, PromptVersion: spec.PromptVersion, ProviderModelID: w.info.Model,
			ModelGeneration: w.info.Generation, InputHash: j.InputHash, Audience: j.Input.audience()}.Digest(),
		Task: j.Input.Task, PromptVersion: spec.PromptVersion, OutputSchemaVersion: spec.OutputSchemaVersion,
		Provider: w.info.Provider, ModelID: w.info.Model, ModelGeneration: w.info.Generation, InputHash: j.InputHash,
		Audience: j.Input.audience(), Status: c.Status, SkipReason: c.SkipReason, TokensIn: c.TokensIn, TokensOut: c.TokensOut,
		DurationMS: c.DurationMS, OnDevice: w.info.OnDevice, CreatedAt: now, LastHitAt: now, Input: &j.Input,
	}
	for _, e := range j.Input.Evidence {
		res.Evidence = append(res.Evidence, e.Ref)
	}
	if c.Retry && c.Status != StatusOK {
		res.Status, res.SkipReason = StatusSkipped, SkipAttempts
	}
	if res.Status == StatusOK {
		checked, err := spec.validate(&j.Input, c.Output)
		if err != nil {
			res.Status, res.SkipReason, res.Notes = StatusFailed, SkipRejected, []string{err.Error()}
		} else {
			res.Output, res.Dropped, res.Notes = checked.Output, checked.Dropped, checked.Notes
		}
	}
	if err := r.store.PutResult(ctx, res); err != nil {
		return nil, err
	}
	route, skip := RouteProvider, ""
	if res.Status != StatusOK {
		route, skip = RouteSkipped, res.SkipReason
		if skip == "" {
			skip = string(res.Status)
		}
	}
	if err := r.store.SettleSubjects(ctx, j.Input.Task, j.InputHash, j.Input.audience(), res.CacheKey, route, skip, now); err != nil {
		return nil, err
	}
	if err := r.store.DeleteJob(ctx, jobID); err != nil {
		return nil, err
	}
	actRoute := w.info.Provider
	if route == RouteSkipped {
		actRoute = "skipped:" + skip
	}
	if err := r.store.AppendActivity(ctx, &Activity{At: now, RepoID: j.Input.RepoID, Task: j.Input.Task, Tier: spec.Tier, Route: actRoute,
		ModelGeneration: w.info.Generation, Outcome: string(res.Status), DurationMS: c.DurationMS, PrincipalID: w.info.Principal}); err != nil {
		r.log.WarnContext(ctx, "intelligence: router activity", "err", err)
	}
	return res, nil
}

// SubjectView is one task's answer for a subject: the binding and, when it has one, the stored analysis.
type SubjectView struct {
	SubjectResult
	Result *Result
	// Refreshing is true while a newer model generation recomputes Result (an older generation's answer, shown
	// meanwhile).
	Refreshing bool
}

// Results returns every task's latest answer about a subject (ai.results.get).
func (r *Router) Results(ctx context.Context, repoID string, subj Subject) ([]SubjectView, error) {
	bs, err := r.store.SubjectResults(ctx, repoID, subj)
	if err != nil {
		return nil, err
	}
	out := make([]SubjectView, 0, len(bs))
	for _, b := range bs {
		v := SubjectView{SubjectResult: b}
		var res *Result
		var ok bool
		switch {
		case b.CacheKey != "":
			res, ok, err = r.store.Result(ctx, b.CacheKey)
		case b.Route == RouteQueued:
			// Recomputing on a newer generation: the older answer shows meanwhile.
			if spec, known := Lookup(b.Task); known {
				res, ok, err = r.store.SupersededResult(ctx, b.Task, spec.PromptVersion, b.InputHash, b.Audience)
			}
		}
		if err != nil {
			return nil, err
		}
		if ok {
			v.Result, v.Refreshing = res, res.Superseded
		}
		if ok && b.CacheKey != "" && res.Superseded {
			r.refresh(ctx, &b, res)
		}
		out = append(out, v)
	}
	return out, nil
}

// refresh queues the recompute of a superseded result someone is looking at, at visible priority (§11.2: lazily,
// most-viewed first: what is viewed is what is recomputed). The binding moves to queued; Results keeps showing the
// older answer until the new one is stored. A result stored without its input is recomputed when its subject next
// changes instead.
func (r *Router) refresh(ctx context.Context, b *SubjectResult, res *Result) {
	if res.Input == nil || res.Input.Task != b.Task {
		return
	}
	in := *res.Input
	in.RepoID, in.Subject, in.Audience = b.RepoID, b.Subject, b.Audience
	if in.Hash() != b.InputHash {
		return
	}
	if _, err := r.Enqueue(ctx, &in, PriorityVisible); err != nil {
		r.log.WarnContext(ctx, "intelligence: refresh a superseded result", "task", b.Task, "err", err)
	}
}
