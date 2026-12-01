package daemon

import "fmt"

// The progressive first scan (§16, decisions/mp-23-progressive-first-scan.md). A cold index publishes its documents,
// contents, links and derived rows in stages (pipeline.Deps.Progressive) and leaves the source files' symbols as
// tiers. Each tier is a queued job of its own, so a user's change waits behind at most one tier, and the next tier is
// queued only when the previous one finished: the work is lazy and in the background.

// queueSymbols queues the next symbol tier when the pipeline has one pending and none is queued already. It reports
// whether tiers are pending and a tier job is queued (or was already), so the index is not complete yet.
func (rt *RepoRuntime) queueSymbols() bool {
	p := rt.pipeline()
	if p == nil || !p.SymbolsPending() {
		return false
	}
	rt.mu.Lock()
	already := rt.symbolsQueued
	rt.symbolsQueued = true
	rt.mu.Unlock()
	if already {
		return true
	}
	q := &queued{symbols: true}
	if _, err := rt.enqueue(q); err != nil {
		rt.mu.Lock()
		rt.symbolsQueued = false
		rt.mu.Unlock()
		rt.log.InfoContext(rt.ctx, "daemon: symbol tier not queued", "err", err)
		return false
	}
	return true
}

// indexSymbols runs one symbol tier. After the last one the index is complete, so the versions are recorded (the
// cold job did not, see coldIfNeeded).
func (rt *RepoRuntime) indexSymbols() error {
	rt.mu.Lock()
	rt.symbolsQueued = false // this job left the queue: the next tier is queued when it succeeds (run)
	rt.mu.Unlock()
	p := rt.pipeline()
	if p == nil {
		return ErrClosed
	}
	if !p.SymbolsPending() {
		return nil // a failed run dropped the plan: the next run is a full one, nothing is complete to record
	}
	more, err := p.IndexSymbols(rt.ctx)
	if err != nil {
		return fmt.Errorf("daemon: symbol tier: %w", err)
	}
	if more {
		return nil
	}
	return storeVersions(rt.ctx, rt.x.DB(), p.Versions())
}
