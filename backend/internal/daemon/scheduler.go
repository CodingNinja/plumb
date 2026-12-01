package daemon

import (
	"context"
	"errors"
	"log/slog"
	"runtime"
	"sync"
	"time"

	"plumb.app/backend/internal/core/qos"
)

// The background scheduler (decisions/b2-46-settled.md, on ix-02's background derive). Each repository runs its jobs
// one at a time on its own queue; this decides when a repository may queue its next background snapshot derive, so
// hundreds of repositories do not all index their other worktrees at once:
//   - the repository the client is viewing (SetViewing; else the one most recently asked for) goes first and is
//     never held back;
//   - any other repository waits while the viewed one still has snapshots to derive, while the machine is busy
//     (1-minute load above busyLoadPerCPU per CPU) and while another repository's derive is running.
//
// A held-back repository tries again after the delay: its status stays "indexing" meanwhile, nothing is dropped.
const (
	busyLoadPerCPU = 0.75
	focusDelay     = 5 * time.Second  // the viewed repository still has snapshots to derive
	busyDelay      = 20 * time.Second // the machine is busy
	turnDelay      = 3 * time.Second  // another repository's derive is running
)

type scheduler struct {
	mu      sync.Mutex
	viewing string // set by the client
	asked   string // the repository most recently read
	running int    // background derives running in repositories other than the focus
	load    loadCache
}

// touch records that a client asked for repository id.
func (s *scheduler) touch(id string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.asked = id
	s.mu.Unlock()
}

// setViewing records the repository the client shows ("" clears it: the most recently asked one counts).
func (s *scheduler) setViewing(id string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.viewing = id
	s.mu.Unlock()
}

// focus is the repository to serve first.
func (s *scheduler) focus() string {
	if s == nil {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.viewing != "" {
		return s.viewing
	}
	return s.asked
}

// delay says how long repository rt waits before it queues a background derive; 0 means now. focusBusy says whether
// the focus repository has snapshots left to derive.
func (s *scheduler) delay(rt *RepoRuntime, focusBusy func(id string) bool) time.Duration {
	if s == nil {
		return 0
	}
	id := rt.id.String()
	f := s.focus()
	if f == "" || f == id {
		return 0
	}
	if focusBusy(f) {
		return focusDelay
	}
	if l, ok := s.load.get(rt.d.clk.Now()); ok && l > busyLoadPerCPU*float64(runtime.NumCPU()) {
		return busyDelay
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running > 0 {
		return turnDelay
	}
	return 0
}

// begin and end bracket a background derive of repository id that is not the focus.
func (s *scheduler) begin(id string) (end func()) {
	if s == nil {
		return func() {}
	}
	if s.focus() == id {
		return func() {}
	}
	s.mu.Lock()
	s.running++
	s.mu.Unlock()
	return func() {
		s.mu.Lock()
		s.running--
		s.mu.Unlock()
	}
}

// atIndexPriority runs fn, one indexing job, on an OS thread of its own at the indexing priority (qos.RunLowered: the
// utility QoS on macOS) and returns when fn returns. The app's reads run in the default class, so when the machine is
// busy the OS gives them the CPU and the disk first and the job waits (ticket pf-03: a read must not slow down because
// the indexer runs). If the priority cannot be changed, fn runs at the default one; the first failure is logged.
func atIndexPriority(ctx context.Context, log *slog.Logger, fn func()) {
	if err := qos.RunLowered(fn); err != nil && !errors.Is(err, errors.ErrUnsupported) {
		lowerFailed.Do(func() {
			log.WarnContext(ctx, "daemon: indexing could not lower its thread priority; it runs at the default priority", "err", err)
		})
	}
}

var lowerFailed sync.Once
