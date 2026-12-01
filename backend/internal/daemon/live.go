package daemon

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"

	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/core/change"
	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
	recledger "plumb.app/backend/internal/store/records/ledger"
	"plumb.app/backend/internal/watch/changesource"
)

// LiveOptions configure Live.
type LiveOptions struct {
	// Source detects a repository's changes (S28). Nil means a changesource.Source (the OS watch backend with the
	// planner, falling back to polling) timed by Clock.
	Source change.Source
	// Clock times the default Source's planner (debounce, storms, polling). Nil means the daemon's clock.
	Clock clock.Clock
}

// Live returns the Config.Watch of live updates (APP_DESIGN §10.1): each repository's changes become jobs on its
// runtime's queue, the watcher checkpoint is stored in the index after the jobs it covers are applied, and watching
// paused or resumed is kept per repository in the ledger (JudgmentStore.SetRepositoryWatching), so a paused
// repository stays paused across restarts.
func Live(o LiveOptions) func(ctx context.Context, rt *RepoRuntime) (Watcher, error) {
	return func(ctx context.Context, rt *RepoRuntime) (Watcher, error) {
		src := o.Source
		if src == nil {
			clk := o.Clock
			if clk == nil {
				clk = rt.d.clk
			}
			src = &changesource.Source{Clock: clk}
		}
		judge, err := rt.d.judgments()
		if err != nil {
			return nil, err
		}
		w := &liveWatcher{rt: rt, src: src, judge: judge}
		if err := w.start(ctx); err != nil {
			return nil, err
		}
		return w, nil
	}
}

// judgments is the ledger's judgment store: the Ledger handle itself when it is one, else one built over it.
func (d *Daemon) judgments() (store.JudgmentStore, error) {
	if js, ok := kit.As[store.JudgmentStore](d.Ledger()); ok {
		return js, nil
	}
	js, err := recledger.NewJudgments(d.ledger, d.clk, d.ids)
	if err != nil {
		return nil, fmt.Errorf("daemon: judgment store: %w", err)
	}
	return js, nil
}

// liveWatcher is one repository's live updates: a change.Subscription while watching, none while paused.
type liveWatcher struct {
	rt    *RepoRuntime
	src   change.Source
	judge store.JudgmentStore

	opMu sync.Mutex // serialises start, SetPaused and Close

	mu     sync.Mutex
	paused bool
	closed bool
	run    *liveRun // nil while paused, closed, or after a failed start

	cpMu  sync.Mutex
	saved change.Checkpoint // the checkpoint last stored in the index
	dirty bool              // a job failed: store no checkpoint until a whole-repository job succeeds
}

// liveRun is one subscription and the goroutine that feeds its jobs to the runtime.
type liveRun struct {
	sub  change.Subscription
	stop chan struct{}
	done chan struct{}
}

var _ Watcher = (*liveWatcher)(nil)

// start reads the persisted watching state and starts watching unless it is paused.
func (w *liveWatcher) start(ctx context.Context) error {
	w.opMu.Lock()
	defer w.opMu.Unlock()
	settings, err := w.judge.RepositorySettings(ctx, w.rt.id)
	if err != nil {
		return fmt.Errorf("daemon: watching state of %s: %w", w.rt.id, err)
	}
	w.mu.Lock()
	w.paused = settings.WatchingPaused
	w.mu.Unlock()
	if settings.WatchingPaused {
		w.rt.log.InfoContext(ctx, "daemon: watching is paused")
		return nil
	}
	return w.startRun(ctx)
}

// SetPaused stores the state in the ledger first, then stops or starts the subscription. Resuming starts it from
// the stored checkpoint, so changes made while paused are replayed (or reconciled when replay is impossible).
func (w *liveWatcher) SetPaused(ctx context.Context, paused bool) error {
	w.opMu.Lock()
	defer w.opMu.Unlock()
	w.mu.Lock()
	closed, was, running := w.closed, w.paused, w.run != nil
	w.mu.Unlock()
	if closed {
		return ErrClosed
	}
	if was == paused && (paused || running) {
		return nil
	}
	if was != paused {
		err := w.judge.UpdateJudgments(ctx, actor.LocalOwner(), func(tx store.JudgmentTx) error {
			return tx.SetRepositoryWatching(w.rt.id, paused)
		})
		if err != nil {
			return fmt.Errorf("daemon: store watching paused=%v for %s: %w", paused, w.rt.id, err)
		}
		w.mu.Lock()
		w.paused = paused
		w.mu.Unlock()
	}
	if paused {
		w.rt.log.InfoContext(ctx, "daemon: watching paused")
		return w.stopRun()
	}
	w.rt.log.InfoContext(ctx, "daemon: watching resumed")
	return w.startRun(ctx)
}

// Paused reports the stored state.
func (w *liveWatcher) Paused() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.paused
}

// Close stops watching for good; the stored state is unchanged.
func (w *liveWatcher) Close() error {
	w.opMu.Lock()
	defer w.opMu.Unlock()
	w.mu.Lock()
	w.closed = true
	w.mu.Unlock()
	return w.stopRun()
}

// startRun subscribes from the stored checkpoint and runs the launch rule (§10.1: replay since the checkpoint, else
// a fast reconcile). The subscription lives on the runtime's context, not on ctx (a request's). The caller
// holds opMu.
func (w *liveWatcher) startRun(ctx context.Context) error {
	t, err := w.target(ctx)
	if err != nil {
		return err
	}
	sub, err := w.src.Watch(w.rt.ctx, t) //nolint:contextcheck // the subscription outlives the request that resumed it: it lives on the runtime's context
	if err != nil {
		return fmt.Errorf("daemon: watch %s: %w", w.rt.id, err)
	}
	r := &liveRun{sub: sub, stop: make(chan struct{}), done: make(chan struct{})}
	w.cpMu.Lock()
	if t.Since != nil {
		w.saved = *t.Since
	}
	w.dirty = false
	w.cpMu.Unlock()
	w.mu.Lock()
	w.run = r
	w.mu.Unlock()
	if t.Since == nil {
		w.launchReconcile(r)
	} else {
		r.sub.Trigger(change.Launch)
	}
	go w.pump(r)
	w.rt.log.InfoContext(ctx, "daemon: watching", "roots", len(t.Roots), "replay", t.Since != nil)
	return nil
}

// launchReconcile queues the launch trigger's fast reconcile without a checkpoint to replay from (§10.1) at once,
// before the pump starts: it is then ahead of every live job, and a caller waiting for the runtime to be idle
// (the start job, which starts the watcher) also waits for it. With a full queue the subscription's launch trigger
// queues it instead.
func (w *liveWatcher) launchReconcile(r *liveRun) {
	rt := w.rt
	job := change.Job{Kind: change.Fast, Lane: change.P2}
	cp := r.sub.Checkpoint()
	covered := len(r.sub.Jobs()) == 0 // nothing was received yet, so only jobs still buffered could escape cp
	_, err := rt.Enqueue(rt.ctx, job, func(err error) { w.applied(r, &job, cp, covered, err) })
	switch {
	case err == nil, errors.Is(err, ErrClosed):
	default:
		r.sub.Trigger(change.Launch)
	}
}

// stopRun ends the subscription and waits for its goroutine. The caller holds opMu.
func (w *liveWatcher) stopRun() error {
	w.mu.Lock()
	r := w.run
	w.run = nil
	w.mu.Unlock()
	if r == nil {
		return nil
	}
	close(r.stop)
	err := r.sub.Close()
	<-r.done
	return err
}

// target is what to watch: the stored worktrees (the main checkout when none is stored), the git common dir, the
// volume kind, and the stored checkpoint to resume from.
func (w *liveWatcher) target(ctx context.Context) (change.Target, error) {
	rt := w.rt
	idx := rt.Index()
	t := change.Target{Repo: rt.id, Volume: repo.VolumeLocal}
	root := rt.Record().RootPath
	rec, err := idx.Repository(ctx)
	switch {
	case err == nil:
		t.CommonDir = rec.Facts.CommonDir
		if rec.Volume != "" {
			t.Volume = rec.Volume
		}
		if rec.Facts.WorktreeRoot != "" {
			root = rec.Facts.WorktreeRoot
		}
	case errors.Is(err, store.ErrNotFound):
	default:
		return t, fmt.Errorf("daemon: repository row of %s: %w", rt.id, err)
	}
	page := store.Page{Limit: store.MaxLimit}
	for {
		wts, next, err := idx.Worktrees(ctx, page)
		if err != nil {
			return t, fmt.Errorf("daemon: worktrees of %s: %w", rt.id, err)
		}
		for i := range wts {
			if !wts[i].Bare && !wts[i].Prunable && wts[i].Path != "" {
				t.Roots = append(t.Roots, wts[i].Path)
			}
		}
		if next == "" || len(wts) == 0 {
			break
		}
		page.Cursor = next
	}
	if len(t.Roots) == 0 {
		t.Roots = []string{root}
	}
	cp, ok, err := idx.Checkpoint(ctx)
	switch {
	case err == nil && ok && cp.EventID != 0:
		t.Since = &cp
	case err == nil, errors.Is(err, store.ErrNotFound):
	default:
		return t, fmt.Errorf("daemon: watcher checkpoint of %s: %w", rt.id, err)
	}
	return t, nil
}

// pump feeds the subscription's jobs, in order, to the runtime's queue until the run stops or the subscription
// ends. A job carries the subscription's checkpoint only when no later job was already delivered (the channel is
// empty after the checkpoint was read), so the stored checkpoint never covers a job that has not been applied.
func (w *liveWatcher) pump(r *liveRun) {
	defer close(r.done)
	jobs := r.sub.Jobs()
	for {
		select {
		case <-r.stop:
			return
		case job, ok := <-jobs:
			if !ok {
				return
			}
			cp := r.sub.Checkpoint()
			covered := len(jobs) == 0
			done := func(err error) { w.applied(r, &job, cp, covered, err) }
			if !w.enqueue(&job, done, r.stop) {
				return
			}
		}
	}
}

// enqueue queues job on the runtime, waiting for room while the queue is full (S10: the subscription's own buffer
// then fills and the watch stream waits). It reports false when the run stopped or the runtime closed.
func (w *liveWatcher) enqueue(job *change.Job, done func(error), stop <-chan struct{}) bool {
	rt := w.rt
	for {
		rt.mu.Lock()
		changed := rt.changed // taken before Enqueue, so a job finishing in between still wakes us
		rt.mu.Unlock()
		_, err := rt.Enqueue(rt.ctx, *job, done)
		switch {
		case err == nil:
			return true
		case !errors.Is(err, ErrQueueFull):
			if !errors.Is(err, ErrClosed) {
				rt.log.WarnContext(rt.ctx, "daemon: live job not queued", "kind", string(job.Kind), "err", err)
			}
			return false
		}
		select {
		case <-changed:
		case <-stop:
			return false
		}
	}
}

// applied runs on the job goroutine after a live job. A success stores the checkpoint the job carries; a failure
// stops storing checkpoints (a restart replays the failed job's events) and asks for a fast reconcile, which clears
// that once it succeeds.
func (w *liveWatcher) applied(r *liveRun, job *change.Job, cp change.Checkpoint, covered bool, err error) {
	rt := w.rt
	if errors.Is(err, ErrClosed) {
		return
	}
	w.cpMu.Lock()
	defer w.cpMu.Unlock()
	if err != nil {
		if !w.dirty {
			w.dirty = true
			r.sub.Trigger(change.Periodic)
		}
		return
	}
	if w.dirty && !wholeRepository(job) {
		return
	}
	w.dirty = false
	if !covered || cp.EventID == 0 || sameCheckpoint(&cp, &w.saved) {
		return
	}
	iw, ok := kit.As[store.IndexWriter](rt.Index())
	if !ok {
		rt.log.ErrorContext(rt.ctx, "daemon: the index cannot store the watcher checkpoint")
		return
	}
	if err := iw.Update(rt.ctx, func(tx store.IndexTx) error { return tx.RecordCheckpoint(cp) }); err != nil {
		if rt.ctx.Err() == nil {
			rt.log.WarnContext(rt.ctx, "daemon: store watcher checkpoint", "err", err)
		}
		return
	}
	w.saved = cp
}

// wholeRepository reports whether job reconciles the whole repository, and so covers every earlier change.
func wholeRepository(job *change.Job) bool {
	switch job.Kind {
	case change.Deep, change.ReplayImpossible:
		return true
	case change.Fast:
		return len(job.Paths) == 0
	default:
		return false
	}
}

func sameCheckpoint(a, b *change.Checkpoint) bool {
	return a.EventID == b.EventID && slices.Equal(a.Volumes, b.Volumes)
}
