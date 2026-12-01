package pipeline

import (
	"context"
	"fmt"
	"time"

	"plumb.app/backend/internal/indexer/outline"
	recindex "plumb.app/backend/internal/store/records/index"
)

// StageOutline is reading when each document was first added, over all history (indexing-limits.md 7). Count is the
// commits that touched a document.
const StageOutline = "outline"

// outlineStage is the knowledge outline pass: one path-limited `git log` over all history (P3), stored as origin
// rows in the index's meta. It runs whatever the history window is, so a document added three years ago on a
// repository whose edge is twelve months back still shows "first seen three years ago". It is cheap enough to run
// again each time: an outline whose newest commit is unchanged is not written again. A cancelled pass writes nothing
// and the next run starts it again. A source that cannot list the outline (no local git) leaves the pass out.
func (p *Pipeline) outlineStage(ctx context.Context, st *passes) error {
	src, ok := p.d.Source.(outline.Source)
	if !ok || st == nil || st.db == nil {
		return nil
	}
	t0 := time.Now()
	p.stage(Stage{ID: StageOutline, Status: StageRunning})
	res, err := outline.Collect(ctx, src.Outline(ctx))
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// the outline is a refinement: a failure leaves the edge standing in as the origin, and says so in the log
		p.log.WarnContext(ctx, "pipeline: knowledge outline failed", "err", err)
		p.stage(Stage{ID: StageOutline, Status: StageWaiting})
		return nil
	}
	m, err := recindex.NewMeta(st.db)
	if err != nil {
		return err
	}
	if raw, ok, err := m.Outline(ctx); err == nil && ok {
		if old, ok := outline.Decode(raw); ok && old.Newest == res.Newest && old.Commits == res.Commits {
			p.stage(Stage{ID: StageOutline, Status: StageDone, Count: int64(res.Commits)})
			return nil
		}
	}
	raw, err := res.Encode()
	if err != nil {
		return fmt.Errorf("pipeline: encode outline: %w", err)
	}
	if err := m.SetOutline(ctx, raw); err != nil {
		return err
	}
	p.stage(Stage{ID: StageOutline, Status: StageDone, Count: int64(res.Commits)})
	p.log.InfoContext(ctx, "pipeline: knowledge outline", "docs", len(res.Docs), "commits", res.Commits, "ms", time.Since(t0).Milliseconds())
	return nil
}

// Outline reads the knowledge outline (ok false before the first pass finished): each document's first-seen and
// last-changed commit and date over all history.
func (p *Pipeline) Outline(ctx context.Context) (outline.Result, bool, error) {
	p.cmu.Lock()
	st := p.st
	p.cmu.Unlock()
	if st == nil || st.db == nil {
		return outline.Result{}, false, nil
	}
	m, err := recindex.NewMeta(st.db)
	if err != nil {
		return outline.Result{}, false, err
	}
	raw, ok, err := m.Outline(ctx)
	if err != nil || !ok {
		return outline.Result{}, false, err
	}
	res, ok := outline.Decode(raw)
	return res, ok, nil
}
