package runner

import (
	"context"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"plumb.app/backend/internal/core/clock"
)

// watchingPrefix is what `git fsmonitor--daemon status` prints, with exit 0, when a daemon watches the worktree
// (decisions/verify/V38.md, git 2.40.1).
const watchingPrefix = "fsmonitor-daemon is watching '"

// daemonWatching reads one `git fsmonitor--daemon status` result. Anything but exit 0 with the "is watching '"
// prefix counts as "no daemon".
func daemonWatching(exitCode int, stdout []byte) bool {
	return exitCode == 0 && strings.HasPrefix(string(stdout), watchingPrefix)
}

// Probe asks whether a daemon the user started already watches worktree. ok is false when the probe could not tell
// (it failed, timed out or was cancelled).
type Probe func(ctx context.Context, worktree string) (watching, ok bool)

// FsmonitorPolicy decides, per worktree, whether invocations carry `-c core.fsmonitor=false` (§10.1, §15.3 #3).
//
// A user's core.fsmonitor=true makes git start the builtin fsmonitor--daemon, which writes under .git/. Plumb must
// never start one, so the flag is left out only when the probe (itself run with core.fsmonitor=false) says a daemon
// already watches the worktree. Any doubt keeps the flag. Only definite "no daemon" answers are cached, for ttl on
// the injected clock: a stale "watching" answer could leave the flag out after the user stopped the daemon, and a
// plain `git status` would then start a new one. Concurrent questions about one worktree share one probe.
type FsmonitorPolicy struct {
	probe Probe
	clock clock.Clock
	ttl   time.Duration

	mu       sync.Mutex
	noDaemon map[string]time.Time // worktree -> when the "no daemon" answer was taken
	inFlight map[string]*probeCall
}

type probeCall struct {
	done     chan struct{}
	watching bool
}

// NewFsmonitorPolicy returns a policy that asks probe and caches "no daemon" answers for ttl on clk.
func NewFsmonitorPolicy(probe Probe, clk clock.Clock, ttl time.Duration) *FsmonitorPolicy {
	return &FsmonitorPolicy{
		probe:    probe,
		clock:    clk,
		ttl:      ttl,
		noDaemon: make(map[string]time.Time),
		inFlight: make(map[string]*probeCall),
	}
}

// MustDisable reports whether invocations in worktree must carry `-c core.fsmonitor=false`.
func (p *FsmonitorPolicy) MustDisable(ctx context.Context, worktree string) bool {
	key := filepath.Clean(worktree)
	p.mu.Lock()
	if at, ok := p.noDaemon[key]; ok && p.clock.Now().Sub(at) < p.ttl {
		p.mu.Unlock()
		return true
	}
	if call, ok := p.inFlight[key]; ok {
		p.mu.Unlock()
		select {
		case <-call.done:
			return !call.watching
		case <-ctx.Done():
			return true
		}
	}
	call := &probeCall{done: make(chan struct{})}
	p.inFlight[key] = call
	p.mu.Unlock()

	watching, ok := p.probe(ctx, key)
	call.watching = watching && ok

	p.mu.Lock()
	delete(p.inFlight, key)
	switch {
	case ok && !watching:
		p.noDaemon[key] = p.clock.Now()
	default:
		delete(p.noDaemon, key)
	}
	p.mu.Unlock()
	close(call.done)
	return !call.watching
}

// Invalidate forgets every cached answer, for example after the user starts or stops a daemon.
func (p *FsmonitorPolicy) Invalidate() {
	p.mu.Lock()
	defer p.mu.Unlock()
	clear(p.noDaemon)
}
