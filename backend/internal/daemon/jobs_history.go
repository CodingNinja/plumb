package daemon

import (
	"strings"

	"plumb.app/backend/internal/core/change"
)

// internalReserve is how many queue slots only the runtime's own follow-up jobs may take: the start job, the index
// rebuild, an L2 refresh, the next symbol tier, a background derive and a history read. Each of those is coalesced to
// at most one waiting job, so they always fit. Jobs from outside (live updates, reconciles, settings re-indexes) stop
// at QueueSize-internalReserve and wait for room there (ticket pf-08: plumbd.log showed 352 symbol tiers, 18
// background derives and dozens of L2 refreshes dropped because live jobs held every slot).
const internalReserve = 6

// internal reports whether q is one of the runtime's own follow-up jobs (see internalReserve).
func (q *queued) internal() bool {
	return q.open || q.upgrade || q.l2 || q.symbols || q.background || q.history
}

// queueHistoryRead runs on the job goroutine after a job that completed. When that run left a working copy as it
// was because its HEAD commit is newer than the history the index has read (a commit landed after the run's git
// read, or the run did not read git at all: snapshots.Builder.UnreadHeads), it queues one git-metadata job, which
// reads the new commits and brings that working copy up to date. Before ticket pf-08 such a run failed outright and
// the next run became a full rerun (decisions/pf-08-unread-head-commit.md).
//
// The same set of unread HEADs queues at most one read: a HEAD the history read cannot reach (a detached commit no
// branch points at) would otherwise queue a read after every job. A new commit changes the set and queues again.
func (rt *RepoRuntime) queueHistoryRead() {
	p := rt.pipeline()
	if p == nil {
		return
	}
	key := strings.Join(p.UnreadHeads(), "\n")
	rt.mu.Lock()
	if key == "" {
		rt.historyTried = ""
		rt.mu.Unlock()
		return
	}
	if key == rt.historyTried || rt.historyQueued {
		rt.mu.Unlock()
		return
	}
	rt.historyTried, rt.historyQueued = key, true
	rt.mu.Unlock()
	q := &queued{history: true, job: change.Job{Repo: rt.id, Kind: change.GitMetadata, Lane: change.P1}}
	if _, err := rt.enqueue(q); err != nil {
		rt.mu.Lock()
		rt.historyQueued, rt.historyTried = false, ""
		rt.mu.Unlock()
		rt.log.InfoContext(rt.ctx, "daemon: history read not queued", "err", err)
		return
	}
	rt.log.InfoContext(rt.ctx, "daemon: a working copy's latest commit is not read yet; history read queued", "job", q.id)
}
