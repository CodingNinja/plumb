package daemon

import (
	"context"
	"fmt"
)

// RefreshL2 queues an L2 refresh of the repository and returns the job's id: the hook a judgment write pokes so
// engine output catches up with it (decisions/mp-12-l2-refresh-hook.md). The job runs M4's L2 pass (Pipeline.DeriveL2:
// re-attachment, the L2 engines over every snapshot and the publish). The ledger-feed listener (l2feed.go) calls it for
// every judgment row of the repository, however it was written.
//
// A refresh asked for while another is still waiting in the queue gets that one's id: the waiting job reads the
// ledger when it runs, so it already sees every judgment written before then.
func (rt *RepoRuntime) RefreshL2(context.Context) (string, error) {
	rt.l2mu.Lock()
	defer rt.l2mu.Unlock()
	if rt.l2Queued != "" {
		return rt.l2Queued, nil
	}
	q := &queued{l2: true}
	q.done = func(error) {
		rt.l2mu.Lock()
		defer rt.l2mu.Unlock()
		if rt.l2Queued == q.id {
			rt.l2Queued = ""
		}
	}
	id, err := rt.enqueue(q)
	if err != nil {
		return "", err
	}
	rt.l2Queued = id
	return id, nil
}

// refreshL2 runs one L2 refresh job on the pipeline.
func (rt *RepoRuntime) refreshL2() error {
	rt.l2mu.Lock()
	rt.l2Queued = "" // a refresh asked for from now on must queue its own: this one is reading the ledger
	rt.l2Start = rt.d.clk.Now()
	rt.l2mu.Unlock()
	p := rt.pipeline()
	if p == nil {
		return ErrClosed
	}
	if err := p.DeriveL2(rt.ctx); err != nil {
		return fmt.Errorf("daemon: L2 refresh: %w", err)
	}
	return nil
}
