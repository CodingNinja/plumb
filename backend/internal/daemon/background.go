package daemon

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"time"

	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/indexer/pipeline"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
)

// Background derive (ix-02, decisions/ix-02-background-worktrees.md): a full run derives the default branch, the
// active worktree and the user's recent picks, and leaves the other snapshots to one background job each, queued
// after the source tiers. Each job is one snapshot, so a file change or a user's job waits for at most one snapshot's
// derive. While snapshots wait the repository stays indexing (phase derive), but its first index counts as done
// (IndexedAt is set), so the default branch's answers are not "still indexing"; a waiting snapshot answers indexing
// (kit.SnapshotDeriver) and a read of it moves it to the front.

// PhaseDerive is the job phase of a background derive (a protocol IndexPhase, so clients show its word).
const PhaseDerive = "derive"

var _ kit.SnapshotDeriver = (*RepoRuntime)(nil)

// queueBackground queues a background derive job when snapshots wait for one and none is queued; it reports whether
// snapshots wait.
func (rt *RepoRuntime) queueBackground() bool { return rt.queueBg(false) }

// queueBg is queueBackground; urgent (a snapshot the user asked for) skips the scheduler's hold-back and replaces
// a retry that is waiting.
func (rt *RepoRuntime) queueBg(urgent bool) bool {
	p := rt.pipeline()
	if p == nil || !p.BackgroundLeft() {
		return false
	}
	return rt.placeBackground(urgent, len(p.BackgroundKeys()))
}

// bgRetryDelay is how long a background derive waits to try again when the repository's queue was full.
var bgRetryDelay = 2 * time.Second

// placeBackground queues the background derive job, or holds it for a retry; it reports true because snapshots wait
// (n of them). One job stands for all the waiting snapshots (it derives the next one), so a second ask while one is
// queued or waiting to retry joins it instead of adding another. A full queue does not refuse the job: it waits and
// tries again in a moment, the activity line says so, and the count of waits is kept (bgFullWaits).
func (rt *RepoRuntime) placeBackground(urgent bool, n int) bool {
	rt.mu.Lock()
	if urgent && rt.bgTimer != nil && rt.bgTimer.Stop() {
		rt.bgTimer, rt.bgQueued = nil, false
	}
	already := rt.bgQueued
	rt.bgQueued = true
	rt.mu.Unlock()
	if already {
		return true
	}
	if !urgent {
		if d := rt.d.sched.delay(rt, rt.hasBackgroundWork); d > 0 {
			rt.holdBackground(d)
			return true
		}
	}
	if _, err := rt.enqueue(&queued{background: true}); err != nil {
		if errors.Is(err, ErrQueueFull) {
			rt.mu.Lock()
			rt.bgFullWaits++
			rt.mu.Unlock()
			rt.act.waitingForRoom(n)
			rt.log.DebugContext(rt.ctx, "daemon: the queue is full, background derive waits for room", "snapshots", n)
			rt.holdBackground(bgRetryDelay)
			return true
		}
		rt.mu.Lock()
		rt.bgQueued = false
		rt.mu.Unlock()
		rt.log.InfoContext(rt.ctx, "daemon: background derive not queued", "err", err)
		return false
	}
	rt.act.roomFound()
	return true
}

// holdBackground keeps the background derive (queued in name: bgQueued) out of the queue for d, then queues it
// again, which asks the scheduler once more.
func (rt *RepoRuntime) holdBackground(d time.Duration) {
	rt.log.DebugContext(rt.ctx, "daemon: background derive held back for the repository being viewed", "delay", d)
	rt.mu.Lock()
	rt.bgTimer = time.AfterFunc(d, func() {
		rt.mu.Lock()
		rt.bgTimer, rt.bgQueued = nil, false
		closing := rt.closing
		rt.mu.Unlock()
		if !closing && rt.ctx.Err() == nil {
			rt.queueBackground()
		}
	})
	rt.mu.Unlock()
}

// stopBackgroundTimer drops a held-back retry (the runtime is closing).
func (rt *RepoRuntime) stopBackgroundTimer() {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if rt.bgTimer != nil {
		rt.bgTimer.Stop()
		rt.bgTimer = nil
	}
}

// hasBackgroundWork reports whether repository id has background snapshots left to derive (the scheduler asks it of
// the repository being viewed).
func (rt *RepoRuntime) hasBackgroundWork(id string) bool {
	rid, err := ids.Parse(id)
	if err != nil {
		return false
	}
	other := rt.d.Runtime(rid)
	if other == nil {
		return false
	}
	p := other.pipeline()
	return p != nil && p.BackgroundLeft()
}

// deriveBackground runs one background derive job: the next waiting snapshot.
func (rt *RepoRuntime) deriveBackground() error {
	rt.mu.Lock()
	rt.bgQueued = false // this job left the queue: run queues the next one
	rt.mu.Unlock()
	defer rt.d.sched.begin(rt.id.String())()
	p := rt.pipeline()
	if p == nil {
		return ErrClosed
	}
	if _, err := p.DeriveBackground(rt.ctx); err != nil {
		return fmt.Errorf("daemon: background derive: %w", err)
	}
	return nil
}

// SnapshotDeriving reports whether snapshot key waits for its background derive (kit.SnapshotDeriver).
func (rt *RepoRuntime) SnapshotDeriving(key store.SnapshotKey) bool {
	p := rt.pipeline()
	return p != nil && p.BackgroundPending(key)
}

// PrioritiseSnapshot makes key a priority snapshot and, when it waits, derives it next (kit.SnapshotDeriver).
func (rt *RepoRuntime) PrioritiseSnapshot(key store.SnapshotKey) {
	p := rt.pipeline()
	if p == nil {
		return
	}
	if p.Prioritise(key) {
		rt.log.InfoContext(rt.ctx, "daemon: snapshot prioritised", "snapshot", key.ViewID())
		rt.queueBg(true)
	}
}

// bgKey is a snapshot key as the meta table stores it.
type bgKey struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

// saveBackground records the waiting snapshots in the index's meta table when they changed since the last save.
func (rt *RepoRuntime) saveBackground(p *pipeline.Pipeline) {
	keys := p.BackgroundKeys()
	out := make([]bgKey, 0, len(keys))
	for _, k := range keys {
		out = append(out, bgKey{Kind: string(k.Kind), Name: k.Name})
	}
	raw, err := json.Marshal(out, json.Deterministic(true))
	if err != nil || string(raw) == rt.bgSaved {
		return
	}
	m, err := recindex.NewMeta(rt.x.DB())
	if err == nil {
		err = m.Set(rt.ctx, recindex.MetaBackgroundDerive, string(raw))
	}
	if err != nil {
		rt.log.InfoContext(rt.ctx, "daemon: background derive list not saved", "err", err)
		return
	}
	rt.bgSaved = string(raw)
}

// resumeBackground hands the snapshots an earlier process left waiting to the pipeline; an unreadable list counts
// as none (the snapshots are derived by the next full run instead).
func (rt *RepoRuntime) resumeBackground(ctx context.Context, p *pipeline.Pipeline) error {
	m, err := recindex.NewMeta(rt.x.DB())
	if err != nil {
		return err
	}
	raw, ok, err := m.Get(ctx, recindex.MetaBackgroundDerive)
	if err != nil || !ok {
		return err
	}
	var in []bgKey
	if json.Unmarshal([]byte(raw), &in) != nil {
		return nil
	}
	keys := make([]store.SnapshotKey, 0, len(in))
	for _, k := range in {
		keys = append(keys, store.SnapshotKey{Kind: store.SnapshotKind(k.Kind), Name: k.Name})
	}
	p.ResumeBackground(keys)
	rt.bgSaved = raw
	if len(keys) > 0 {
		rt.log.InfoContext(ctx, "daemon: resuming background derive", "snapshots", len(keys))
	}
	return nil
}
