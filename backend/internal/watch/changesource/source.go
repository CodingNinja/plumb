// Package changesource implements change.Source (AM1 §12 S28) for a repository on a local disk: one watch stream
// over the worktrees and the git common dir through the watch backend of this OS (m0b-04), the planner (m2-go-15)
// that turns events into jobs, and the reconcile triggers. Network volumes, a backend that is unavailable in this
// build and a backend that fails to start fall back to polling (m2-go-13). An offline volume starts nothing until a
// mount trigger. The hookup to the daemon and the persistence of the checkpoint belong to later tasks.
package changesource

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"plumb.app/backend/internal/core/change"
	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/watch"
	"plumb.app/backend/internal/watch/planner"
	"plumb.app/backend/internal/watch/volumes"
)

// Source is a change.Source. The zero value is not usable: Clock is required.
type Source struct {
	// Clock is the time source for the planner and for polling. Required.
	Clock clock.Clock
	// Backend overrides watch.Default().
	Backend watch.Backend
	// Polling overrides the polling fallback; the default is a volumes.PollingSource on Clock.
	Polling change.Source
	// Availability overrides volumes.Availability (tests simulate an unmounted volume with it).
	Availability func(root string) repo.Availability
	// IgnorePatterns are the planner's prefilter patterns (see planner.NewIgnoreTrie); .git is always ignored.
	IgnorePatterns []string
}

var _ change.Source = (*Source)(nil)

// jobBuffer is how many jobs wait for the consumer before the loop (and so the event stream) waits.
const jobBuffer = 64

// Watch starts watching t. Roots are resolved through EvalSymlinks first, because FSEvents reports real paths;
// jobs name the resolved roots. The stream covers the roots plus the common dir when it lies outside them.
func (s *Source) Watch(ctx context.Context, t change.Target) (change.Subscription, error) { //nolint:gocritic // the change.Source interface takes the target by value
	if s.Clock == nil {
		return nil, errors.New("changesource: no clock")
	}
	if len(t.Roots) == 0 {
		return nil, errors.New("changesource: target has no roots")
	}
	if len(t.Exclusions) > change.MaxExclusions {
		return nil, fmt.Errorf("changesource: %d exclusions, at most %d", len(t.Exclusions), change.MaxExclusions)
	}
	for _, p := range append(append([]string{t.CommonDir}, t.Roots...), t.Exclusions...) {
		if p != "" && !filepath.IsAbs(p) {
			return nil, fmt.Errorf("changesource: path %q is not absolute", p)
		}
	}
	if t.Volume == repo.VolumeNetwork {
		return s.polling().Watch(ctx, t)
	}
	backend := s.Backend
	if backend == nil {
		backend = watch.Default()
	}
	if backend.Available() != nil {
		return s.polling().Watch(ctx, t)
	}

	roots := resolveAll(t.Roots)
	common := ""
	if t.CommonDir != "" {
		common = resolve(t.CommonDir)
	}
	trie, err := planner.NewIgnoreTrie(s.IgnorePatterns)
	if err != nil {
		return nil, fmt.Errorf("changesource: %w", err)
	}
	pl, err := planner.New(&planner.Config{Repo: t.Repo, Roots: roots, CommonDir: common, Ignore: trie, Clock: s.Clock})
	if err != nil {
		return nil, fmt.Errorf("changesource: %w", err)
	}

	sctx, cancel := context.WithCancel(ctx)
	sub := &subscription{
		src:      s,
		target:   t,
		backend:  backend,
		pl:       pl,
		opts:     watch.Options{Roots: streamRoots(roots, common), Exclusions: resolveAll(t.Exclusions)},
		ctx:      sctx,
		cancel:   cancel,
		jobs:     make(chan change.Job, jobBuffer),
		triggers: make(chan change.Trigger, 8),
		ended:    make(chan struct{}),
	}
	if t.Since != nil {
		since := watch.Resume(*t.Since)
		sub.opts.Since = &since
		sub.replayOK.Store(true)
		sub.safe = *t.Since
	}
	if s.offline(roots) {
		// An offline volume starts no stream and emits nothing until a mount trigger.
		sub.state = stateOffline
	} else if err := sub.startStream(); err != nil {
		cancel()
		return s.polling().Watch(ctx, t)
	}
	go sub.run()
	return sub, nil
}

func (s *Source) polling() change.Source {
	if s.Polling != nil {
		return s.Polling
	}
	return &volumes.PollingSource{Clock: s.Clock}
}

func (s *Source) offline(roots []string) bool {
	avail := s.Availability
	if avail == nil {
		avail = volumes.Availability
	}
	return slices.ContainsFunc(roots, func(r string) bool { return avail(r) == repo.OfflineVolume })
}

// resolve returns p with symlinks resolved, or p cleaned when it does not resolve (it may not exist yet).
func resolve(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return filepath.Clean(p)
}

func resolveAll(ps []string) []string {
	out := make([]string, 0, len(ps))
	for _, p := range ps {
		if r := resolve(p); !slices.Contains(out, r) {
			out = append(out, r)
		}
	}
	return out
}

// streamRoots is the roots plus the common dir when no root contains it. The order is the order of Checkpoint.Volumes.
func streamRoots(roots []string, common string) []string {
	out := slices.Clone(roots)
	if common == "" {
		return out
	}
	for _, r := range roots {
		if common == r || (len(common) > len(r) && common[:len(r)] == r && common[len(r)] == filepath.Separator) {
			return out
		}
	}
	return append(out, common)
}

type streamState int

const (
	stateOffline streamState = iota
	stateRunning
)

type subscription struct {
	src     *Source
	target  change.Target
	backend watch.Backend
	pl      *planner.Planner // owned by run
	opts    watch.Options

	ctx      context.Context
	cancel   context.CancelFunc
	jobs     chan change.Job
	triggers chan change.Trigger
	ended    chan struct{}
	poll     change.Subscription // set and read by run only; closed with the subscription

	replayOK  atomic.Bool // a replay was asked for and not refused
	closeOnce sync.Once

	mu     sync.Mutex
	state  streamState
	stream *watch.Stream
	safe   change.Checkpoint // the point every earlier event has been turned into a delivered job
	maxID  uint64            // highest event id the loop has seen
}

func (u *subscription) startStream() error {
	st, err := u.backend.Watch(u.ctx, u.opts)
	if err != nil {
		return err
	}
	res := st.Resume()
	u.mu.Lock()
	defer u.mu.Unlock()
	u.stream, u.state = st, stateRunning
	if u.opts.Since == nil || !u.replayOK.Load() {
		u.safe = change.Checkpoint{EventID: res.EventID, Volumes: res.Volumes}
	} else {
		u.safe.Volumes = res.Volumes
	}
	u.maxID = u.safe.EventID
	return nil
}

func (u *subscription) events() <-chan []watch.Event {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.stream == nil {
		return nil
	}
	return u.stream.Events()
}

// run is the only goroutine that touches the planner and sends jobs.
func (u *subscription) run() {
	defer close(u.ended)
	defer close(u.jobs)
	defer u.stopStream()
	defer func() {
		if u.poll != nil {
			_ = u.poll.Close()
		}
	}()
	events := u.events()
	var pollJobs <-chan change.Job // set once the stream died and polling took over
	for {
		var timerC <-chan time.Time
		var timer *time.Timer
		if d, ok := u.pl.NextDeadline(); ok {
			timer = time.NewTimer(max(d.Sub(u.src.Clock.Now()), 0))
			timerC = timer.C
		}
		var keepGoing bool
		select {
		case <-u.ctx.Done():
		case batch, ok := <-events:
			if ok {
				keepGoing = u.push(batch)
			} else if u.ctx.Err() == nil {
				// The backend ended the stream on its own: tell the consumer, then poll instead.
				pollJobs, keepGoing = u.fallBackToPolling()
				events = nil
			}
		case j, ok := <-pollJobs:
			if !ok {
				pollJobs = nil
				break
			}
			keepGoing = u.emit([]change.Job{j})
		case t := <-u.triggers:
			keepGoing = u.trigger(t)
			events = u.events()
		case <-timerC:
			keepGoing = u.emit(u.pl.Poll().Jobs)
		}
		if timer != nil {
			timer.Stop()
		}
		if !keepGoing {
			return
		}
		u.markSafe()
	}
}

// fallBackToPolling drops the dead stream, asks for a replay-impossible reconcile and starts the polling source.
func (u *subscription) fallBackToPolling() (<-chan change.Job, bool) {
	u.stopStream()
	u.mu.Lock()
	u.stream = nil
	u.mu.Unlock()
	u.replayOK.Store(false)
	if !u.emit([]change.Job{{Repo: u.target.Repo, Kind: change.ReplayImpossible, Lane: change.P1}}) {
		return nil, false
	}
	sub, err := u.src.polling().Watch(u.ctx, u.target)
	if err != nil {
		return nil, true
	}
	u.poll = sub
	return sub.Jobs(), true
}

func (u *subscription) push(batch []watch.Event) bool {
	var ids uint64
	for i := range batch {
		ids = max(ids, batch[i].ID)
		if batch[i].Flags.Any(watch.ReplayUnavailable | watch.EventIDsWrapped) {
			u.replayOK.Store(false)
		}
	}
	u.mu.Lock()
	u.maxID = max(u.maxID, ids)
	u.mu.Unlock()
	return u.emit(u.pl.Push(batch).Jobs)
}

// trigger feeds the reconcile table. A mount trigger on an offline volume that has come back starts the stream.
func (u *subscription) trigger(t change.Trigger) bool {
	u.mu.Lock()
	offline := u.state == stateOffline
	u.mu.Unlock()
	if offline {
		if t != change.Mount || u.src.offline(u.opts.Roots) {
			return true
		}
		if err := u.startStream(); err != nil {
			return u.emit([]change.Job{{Repo: u.target.Repo, Kind: change.ReplayImpossible, Lane: change.P1}})
		}
	}
	return u.emit(planner.JobsForTrigger(u.target.Repo, t, u.replayOK.Load()))
}

// emit sends the jobs; it returns false when the subscription ended meanwhile.
func (u *subscription) emit(jobs []change.Job) bool {
	for i := range jobs {
		select {
		case u.jobs <- jobs[i]:
		case <-u.ctx.Done():
			return false
		}
	}
	return true
}

// markSafe records the checkpoint when nothing waits in the planner: every event up to maxID is now a delivered job.
func (u *subscription) markSafe() {
	if _, waiting := u.pl.NextDeadline(); waiting {
		return
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	u.safe.EventID = max(u.safe.EventID, u.maxID)
}

func (u *subscription) stopStream() {
	u.mu.Lock()
	st := u.stream
	u.mu.Unlock()
	if st != nil {
		_ = st.Close()
	}
}

func (u *subscription) Jobs() <-chan change.Job { return u.jobs }

// Trigger queues t for the loop; when the queue is full or the subscription closed the call returns at once (a full
// queue already holds triggers that cover it).
func (u *subscription) Trigger(t change.Trigger) {
	if !t.Valid() {
		return
	}
	select {
	case u.triggers <- t:
	case <-u.ended:
	default:
	}
}

// Checkpoint is the point to resume from after the jobs delivered so far: events the planner still holds back are
// not covered, so a restart replays them. Zero when the backend cannot replay.
func (u *subscription) Checkpoint() change.Checkpoint {
	if !u.backend.Capabilities().Replay {
		return change.Checkpoint{}
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	c := u.safe
	c.Volumes = slices.Clone(c.Volumes)
	return c
}

func (u *subscription) Close() error {
	u.closeOnce.Do(u.cancel)
	<-u.ended
	return nil
}
