package intelligence

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Provider names of the in-process workers.
const (
	NullProvider   = "null"
	ReplayProvider = "replay"
)

// Performer is an in-process worker: the Null and Replay providers (and, v1.x, hosted providers inside plumbd).
// The Mac app's Foundation Models worker speaks the same protocol over plumb.v1 instead.
type Performer interface {
	Info() WorkerInfo
	Perform(ctx context.Context, o Offer) Completion
}

// RunLocal registers p and runs every offer it gets until ctx ends: claim, perform, complete. It returns when ctx
// is done (the worker is unregistered then).
func (r *Router) RunLocal(ctx context.Context, p Performer) error {
	id, err := r.Register(ctx, p.Info())
	if err != nil {
		return err
	}
	defer r.Unregister(context.WithoutCancel(ctx), id)
	offers, _, err := r.Attach(ctx, id)
	if err != nil {
		return err
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case o, ok := <-offers:
			if !ok {
				return nil
			}
			if _, err := r.Claim(ctx, id, o.JobID); err != nil {
				r.Decline(ctx, id, o.JobID)
				continue
			}
			c := p.Perform(ctx, o)
			if _, err := r.Complete(ctx, id, o.JobID, c); err != nil && !errors.Is(err, ErrNotClaimable) {
				r.log.WarnContext(ctx, "intelligence: complete", "provider", p.Info().Provider, "job", o.JobID, "err", err)
			}
		}
	}
}

// Tick re-offers what time has released (expired offers and leases, retry back-off) every interval until ctx ends.
func (r *Router) Tick(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			r.Pump(ctx)
		}
	}
}

// Null is the AI-off provider (§11.1 NullIntelligence): it answers every job "unavailable", so tests can prove that
// every caller copes with no AI.
type Null struct{}

// Info implements Performer.
func (Null) Info() WorkerInfo {
	return WorkerInfo{Provider: NullProvider, Model: "null", Generation: "null", OnDevice: true, Conditions: Conditions{Ready: true, OnPower: true, IdleSeconds: 1 << 20}}
}

// Perform implements Performer.
func (Null) Perform(context.Context, Offer) Completion {
	return Completion{Status: StatusUnavailable, SkipReason: "null_provider"}
}

// Replay is the CI provider (§11.1 ReplayProvider, §11.12): it answers each job with the output recorded for its
// task, prompt version and input hash, so a prompt or schema change without re-recorded outputs fails the eval.
// Recordings live at <Dir>/<task>/v<prompt version>/<input hash>.json, holding the output JSON.
type Replay struct {
	Dir string
}

// ReplayModel and ReplayGeneration identify replayed results in the cache key.
const (
	ReplayModel      = "replay"
	ReplayGeneration = "replay-1"
)

// Info implements Performer.
func (Replay) Info() WorkerInfo {
	return WorkerInfo{Provider: ReplayProvider, Model: ReplayModel, Generation: ReplayGeneration, OnDevice: true,
		Conditions: Conditions{Ready: true, OnPower: true, IdleSeconds: 1 << 20}}
}

// RecordingPath is where the output of in under the task's current prompt version is recorded.
func (p Replay) RecordingPath(in *Input) string {
	spec, _ := Lookup(in.Task)
	v := 0
	if spec != nil {
		v = spec.PromptVersion
	}
	return filepath.Join(p.Dir, string(in.Task), fmt.Sprintf("v%d", v), in.Hash()+".json")
}

// Record writes output as the recording for in (used to re-record after a prompt change).
func (p Replay) Record(in *Input, output json.RawMessage) error {
	path := p.RecordingPath(in)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, output, 0o644)
}

// Perform implements Performer.
func (p Replay) Perform(_ context.Context, o Offer) Completion {
	b, err := os.ReadFile(p.RecordingPath(&o.Input))
	if err != nil {
		return Completion{Status: StatusSkipped, SkipReason: SkipNotRecorded}
	}
	return Completion{Status: StatusOK, Output: b}
}
