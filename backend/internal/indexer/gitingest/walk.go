package gitingest

import (
	"context"
	"fmt"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
)

// limit is the stop condition of one history walk: the walk reads commits newest first and stops before the first
// commit the limit rejects. Counts include commits written by earlier walks (base), so Max bounds the whole index.
type limit struct {
	all      bool
	cutoff   time.Time
	min, max int
}

// stops says whether the walk must stop before writing the next commit (written so far, committed at committedAt).
func (l limit) stops(written int, committedAt time.Time) bool {
	if l.all {
		return false
	}
	if l.max > 0 && written >= l.max {
		return true
	}
	return !l.cutoff.IsZero() && written >= l.min && committedAt.Before(l.cutoff)
}

// limitOf turns a window into a limit at now; a stored cutoff (the edge never slides) wins over a fresh one.
func limitOf(w Window, now, storedCutoff time.Time) limit {
	if w.All {
		return limit{all: true}
	}
	l := limit{min: w.Min, max: w.Max}
	switch {
	case !storedCutoff.IsZero():
		l.cutoff = storedCutoff
	case w.Days > 0:
		l.cutoff = now.AddDate(0, 0, -w.Days)
	}
	return l
}

// reach is the oldest commit one pass of a walk wrote, and whether the stop condition ended that pass.
type reach struct {
	oldest  repo.Commit
	has     bool
	stopped bool
}

func (g *Ingester) reachOf() *reach {
	r := g.reached[g.pass]
	if r == nil {
		r = &reach{}
		g.reached[g.pass] = r
	}
	return r
}

func (g *Ingester) noteReach(c *repo.Commit) {
	r := g.reachOf()
	if !r.has || !c.CommittedAt.After(r.oldest.CommittedAt) {
		r.oldest, r.has = *c, true
	}
}

func (g *Ingester) markStopped() { g.reachOf().stopped = true }

// saveWalkEdge records where the walk that just ran reached: the oldest commit of its passes, and per pass (the
// default ref, and "*" for every other ref) the cursor a later walk resumes from.
func (g *Ingester) saveWalkEdge(ctx context.Context, w Window, lim limit, total int) {
	e := Edge{Complete: true, Cutoff: lim.cutoff, Setting: w.Setting, Commits: g.walked, Total: total, Cursors: map[string]string{}}
	var oldest *repo.Commit
	for pass, r := range g.reached {
		if r.stopped {
			e.Complete = false
		}
		if !r.has {
			continue
		}
		e.Cursors[pass] = r.oldest.OID.String()
		if oldest == nil || r.oldest.CommittedAt.Before(oldest.CommittedAt) {
			c := r.oldest
			oldest = &c
		}
	}
	if oldest != nil {
		e.Commit, e.Date = oldest.OID.String(), oldest.CommittedAt
	}
	g.saveEdge(ctx, e)
}

// deepen goes on from the edge when the history setting now reaches further back than the edge does (the person
// chose a longer window or all history): it walks from the parents of the edge commit, newest first, to the new
// stop condition, and moves the edge back. The edge never moves forward, and nothing deepens on its own.
func (g *Ingester) deepen(ctx context.Context) error {
	stored, ok := g.loadEdge(ctx)
	if !ok || stored.Complete || stored.Commit == "" {
		return nil
	}
	w, total := g.window(ctx)
	if w.Setting == stored.Setting {
		return nil
	}
	lim := limitOf(w, g.clock.Now(), time.Time{})
	if !lim.all && (lim.cutoff.IsZero() || (!stored.Cutoff.IsZero() && !lim.cutoff.Before(stored.Cutoff))) {
		return nil // not further back than the edge
	}
	lim.min = 0
	edgeOID, err := core.ParseObjectID(stored.Commit)
	if err != nil {
		return nil
	}
	var parents []core.ObjectID
	g.walks.Add(1)
	for c, err := range g.src.Commits(ctx, repo.Range{Tips: []core.ObjectID{edgeOID}, MaxCount: 1}) {
		if err != nil {
			return fmt.Errorf("gitingest: edge commit: %w", err)
		}
		parents = resumeTips(c)
		break
	}
	g.lim, g.walked, g.reached, g.pass = &lim, stored.Commits, map[string]*reach{}, "*"
	defer func() { g.lim, g.reached = nil, nil }()
	if len(parents) > 0 {
		if err := g.putCommits(ctx, repo.Range{Tips: parents}, nil); err != nil {
			return err
		}
	}
	e := stored
	e.Setting, e.Cutoff, e.Total, e.Commits, e.Complete = w.Setting, lim.cutoff, total, g.walked, true
	if r := g.reached["*"]; r != nil {
		e.Complete = !r.stopped
		if r.has {
			e.Commit, e.Date = r.oldest.OID.String(), r.oldest.CommittedAt
			e.Cursors = map[string]string{"*": e.Commit}
		}
	}
	g.saveEdge(ctx, e)
	return nil
}

// loadEdge reads the stored edge (zero when there is none or no store).
func (g *Ingester) loadEdge(ctx context.Context) (Edge, bool) {
	if g.edge != nil {
		return *g.edge, true
	}
	if g.deps.Edge == nil {
		return Edge{}, false
	}
	e, ok, err := g.deps.Edge.Load(ctx)
	if err != nil || !ok {
		return Edge{}, false
	}
	g.edge = &e
	return e, true
}

// saveEdge remembers and stores e.
func (g *Ingester) saveEdge(ctx context.Context, e Edge) {
	g.edge = &e
	if g.deps.Edge == nil {
		return
	}
	if err := g.deps.Edge.Save(ctx, e); err != nil {
		g.logger.WarnContext(ctx, "gitingest: history edge not stored", "error", err)
	}
}

// window resolves the walk window for this run, with the commit count when the source can give it (-1 otherwise).
func (g *Ingester) window(ctx context.Context) (Window, int) {
	total := -1
	if cc, ok := g.src.(CommitCounter); ok {
		if n, err := cc.CountCommits(ctx); err == nil {
			total = n
		}
	}
	if g.deps.Window == nil {
		return Window{All: true}, total
	}
	return g.deps.Window(ctx, total), total
}

// resumeTips are the commits to walk on from the edge commit: its parents (none means the edge commit is a root, so
// there is nothing before it).
func resumeTips(c repo.Commit) []core.ObjectID { return c.Parents }
