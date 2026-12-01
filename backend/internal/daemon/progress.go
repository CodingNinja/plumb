package daemon

import (
	"sync"
	"time"

	"plumb.app/backend/internal/indexer/pipeline"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
)

// Index progress (mp-21). The pipeline reports the phase it runs and the files done of the phase's total every time a
// batch commits (pipeline.Deps.Progress). The runtime keeps the latest report in its status (so the index.progress
// topic snapshot and the repository summary carry the current counts for a client that connects mid-index) and
// publishes an index.progress event at most every progressInterval, and at once when the phase changes: a run of
// thousands of batches is a handful of events a second (S10 back-pressure), never one per batch.

// progressInterval is the least time between two index.progress events of one phase.
const progressInterval = 250 * time.Millisecond

// progressGate decides which reports are published: the first of a phase, a phase change, and one report per
// interval after that. A report it holds back is still in the status.
type progressGate struct {
	mu    sync.Mutex
	phase pipeline.Phase
	at    time.Time
	any   bool
	now   func() time.Time // nil means time.Now; tests set it
}

// admit reports whether a report of phase, made now, is published, and records it when it is.
func (g *progressGate) admit(phase pipeline.Phase) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := time.Now()
	if g.now != nil {
		now = g.now()
	}
	if g.any && phase == g.phase && now.Sub(g.at) < progressInterval {
		return false
	}
	g.any, g.phase, g.at = true, phase, now
	return true
}

// reset forgets the last published report: the next one is published (a job started).
func (g *progressGate) reset() {
	g.mu.Lock()
	g.any = false
	g.mu.Unlock()
}

// onProgress is the pipeline's progress callback: it records the report in the status and publishes it when the gate
// admits it. Reports that arrive when no job is running (a late report after the job ended) are dropped.
func (rt *RepoRuntime) onProgress(pr pipeline.Progress) {
	phase := gen.IndexPhase(pr.Phase)
	rt.mu.Lock()
	if rt.status.State != kit.StateIndexing || rt.closing {
		rt.mu.Unlock()
		return
	}
	rt.status.Phase, rt.status.Done, rt.status.Total = string(phase), pr.Done, pr.Total
	rt.mu.Unlock()
	if !rt.gate.admit(pr.Phase) {
		return
	}
	rt.mu.Lock()
	rt.notifyLocked()
	rt.mu.Unlock()
	rt.d.events.Publish(rt.ctx, kit.Event{
		Topic: gen.TopicIndexProgress, Key: rt.id.String(), Kind: gen.EventKindIndexProgressV1,
		Data: &gen.IndexProgress{RepoID: rt.id.String(), Phase: phase, Done: pr.Done, Total: pr.Total},
	})
}
