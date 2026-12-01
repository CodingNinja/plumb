package intelligence

import (
	"context"
	"time"

	"plumb.app/backend/internal/store/infra"
)

// Pre-emption (§11.2 "interactive work cancels it (job re-queued)", §11.5; fp-54a): a person waiting for an answer
// never queues behind bulk work. When a foreground job (interactive or visible: someone is looking at the screen
// that needs it) is runnable and the only workers that could run it are busy with background jobs, the router takes
// the background job back and offers the foreground one to that worker in the same pump.
//
// Cancellation is cooperative, never a kill: the background job goes back to the queue (its claim is released in the
// store), so the worker's next ai.job.progress or ai.job.complete for it is refused (ErrNotClaimable, accepted:
// false on the wire) and the worker drops that run and takes the offer it was sent. Pre-emption does not cost the job
// one of its MaxAttempts and adds no back-off: the job is runnable again at once and resumes as soon as a worker is
// free (the worker that ran the foreground job, when it completes).

// Foreground reports whether p is work a person is waiting on (interactive or visible). Foreground work runs whenever
// the model is ready (Conditions.Allows) and pre-empts background work.
func Foreground(p Priority) bool { return p <= PriorityVisible }

// busyInBackground reports whether w holds at least one claim and every claim it holds is background work.
func busyInBackground(w *worker) bool {
	if len(w.claimed) == 0 {
		return false
	}
	for _, p := range w.claimed {
		if Foreground(p) {
			return false
		}
	}
	return true
}

// heldLocked reports whether a worker holds jobID (claimed in memory). The caller holds r.mu.
func (r *Router) heldLocked(jobID string) bool {
	for _, w := range r.workers {
		if _, ok := w.claimed[jobID]; ok {
			return true
		}
	}
	return false
}

// preemptLocked is Pump's second pass: each runnable foreground job that no worker has been offered goes to the
// first attached worker that may run it but is busy with background work; that worker's background jobs go back to
// the queue first. jobs is the queue snapshot (most urgent first), taken the jobs on offer. The caller holds r.mu.
func (r *Router) preemptLocked(ctx context.Context, now time.Time, jobs []*Job, taken map[string]bool) {
	for _, j := range jobs {
		if !Foreground(j.Priority) {
			return // the snapshot is ordered by priority: no foreground job follows
		}
		if taken[j.ID] || r.heldLocked(j.ID) {
			continue
		}
		spec, ok := Lookup(j.Input.Task)
		if !ok {
			continue
		}
		pol := r.policy(ctx, j.Input.RepoID)
		var w *worker
		for _, id := range r.order {
			c := r.workers[id]
			if c.attached && busyInBackground(c) && (c.offered == "" || now.Sub(c.offeredAt) >= OfferTimeout) &&
				len(c.offers) < cap(c.offers) && eligible(c, j.Input.Task, j.Priority, pol) {
				w = c
				break
			}
		}
		if w == nil {
			continue
		}
		// The snapshot was read before r.mu: the job may have been claimed and answered since. Under r.mu no claim
		// of it can be in flight (a claim needs an offer, and an offer stays in taken until its claim is in memory),
		// so the store's word now is final.
		if ok, err := r.store.runnableNow(ctx, j.ID, now); err != nil || !ok {
			continue
		}
		if !r.releaseClaimsLocked(ctx, w) {
			continue
		}
		select {
		case w.offers <- offerFor(j, spec):
			w.offered, w.offeredAt, taken[j.ID] = j.ID, now, true
		default: // unreachable: the buffer had room and only Pump sends, under r.mu
		}
	}
}

// releaseClaimsLocked gives w's background jobs back to the queue for pre-emption and reports whether w is now free.
// A claim the store no longer gives to w (the job completed, or its lease ran out and another worker took it) is
// dropped from memory; a job that became foreground meanwhile (re-queued at a more urgent priority) is kept, and w
// is then not free. The caller holds r.mu.
func (r *Router) releaseClaimsLocked(ctx context.Context, w *worker) bool {
	free := true
	for jobID := range w.claimed {
		released, held, err := r.store.releasePreempted(ctx, jobID, w.id)
		switch {
		case err != nil:
			r.log.WarnContext(ctx, "intelligence: pre-empt a background job", "job", jobID, "worker", w.id, "err", err)
			free = false
		case released:
			delete(w.claimed, jobID)
			r.log.InfoContext(ctx, "intelligence: background job paused for work someone is waiting on; it resumes later",
				"job", jobID, "worker", w.id)
		case held:
			w.claimed[jobID] = PriorityInteractive // it is foreground now: never pre-empt it
			free = false
		default:
			delete(w.claimed, jobID)
		}
	}
	return free
}

// releasePreempted returns a background job that worker holds to the queue, runnable at once, and gives back the
// attempt its claim counted (pre-emption is not a failure). released is false when the job is not worker's to
// release; held is true then if worker still holds it (it became foreground work).
func (s *Store) releasePreempted(ctx context.Context, id, worker string) (released, held bool, err error) {
	err = s.cache.Update(ctx, func(tx *infra.Tx) error {
		res, err := tx.Exec(`UPDATE ai_jobs SET state = 'queued', worker_id = NULL, lease_until = NULL, not_before = NULL,
			attempts = MAX(attempts - 1, 0) WHERE id = ? AND state = 'claimed' AND worker_id = ? AND priority > ?`, id, worker, int(PriorityVisible))
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			released = true
			return nil
		}
		var n int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM ai_jobs WHERE id = ? AND state = 'claimed' AND worker_id = ?`, id, worker).Scan(&n); err != nil {
			return err
		}
		held = n > 0
		return nil
	})
	return released, held, err
}

// runnableNow reports whether job id may be claimed at now (Runnable's rule for one job).
func (s *Store) runnableNow(ctx context.Context, id string, now time.Time) (bool, error) {
	t := now.UnixMilli()
	var n int
	err := s.cache.Readers().QueryRowContext(ctx, `SELECT COUNT(*) FROM ai_jobs WHERE id = ?
		AND (state = 'queued' OR lease_until < ?) AND (not_before IS NULL OR not_before <= ?)`, id, t, t).Scan(&n)
	return n > 0, err
}
