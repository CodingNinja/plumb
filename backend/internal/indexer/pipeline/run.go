package pipeline

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"time"

	"plumb.app/backend/internal/core/change"
	"plumb.app/backend/internal/indexer/links"
	"plumb.app/backend/internal/indexer/reattach"
	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
)

// run takes pl's steps for j in order; the first failure stops it. Snapshots derived before the failure stay
// published (each is complete); the next run derives in full. The caller holds p.mu.
func (p *Pipeline) run(ctx context.Context, j *Job, pl plan) error {
	err := p.steps(ctx, j, pl)
	if err != nil {
		p.needFull = true
		return err
	}
	p.needFull = false
	return nil
}

// steps are the run: the M3b passes, derive L1 over what changed, reattach, derive L2 and publish per snapshot (§8.6 S5-S7).
func (p *Pipeline) steps(ctx context.Context, j *Job, pl plan) error {
	if p.sym.historyPending() {
		// The documents are the tip tree's and only the default snapshot is indexed (stages.go, backfill): an
		// incremental run has nothing whole to compare with, so every run until the backfill lands is a full one.
		p.needFull = true
	}
	if p.needFull && pl.scoped {
		// A scoped run derives only one worktree, so it cannot repair what a failed (or never-completed) run left
		// half derived elsewhere: it runs as a deep job (§10.0 invariant: incremental = cold).
		p.log.InfoContext(ctx, "pipeline: the last run did not complete; running a scoped job as a deep job", "kind", string(j.Kind))
		pl, _ = planFor(change.Deep)
	}
	st, err := p.passes(ctx)
	if err != nil {
		return err
	}
	p.ingestTook = 0
	p.deriveStages = true
	var before map[store.SnapshotKey]*snapState
	synced := false
	if j.Periodic && pl.scoped && j.Worktree == "" && !p.needFull {
		// The 10-minute safety check: when it finds nothing new it ends here, silently (quiet.go).
		quiet, b, err := p.quietCheck(ctx, st, j, pl)
		if err != nil {
			return err
		}
		if quiet {
			return nil
		}
		before, synced = b, true
	}
	p.report(PhaseIdentify, 0, 0)
	// A progressive full run ingests git itself, tip first, so its first publish does not wait for the history walk.
	staged := p.d.Progressive && (pl.full || p.needFull) && !pl.scoped
	full := pl.full || p.needFull
	if pl.ingest && !staged && !full {
		// Before the git ingest: it rewrites the default snapshot's file rows, so a capture after it would not see
		// what the new commits changed there, and the default's code and manifest files would never be derived
		// again (§15.3 #7). An ingest job is never scoped, so this captures every snapshot.
		if before, err = p.captureBefore(ctx, st, j, pl); err != nil {
			return err
		}
	}
	if pl.ingest && !staged {
		t0 := time.Now()
		if err := st.ingest.Ingest(ctx); err != nil {
			return fmt.Errorf("pipeline: git ingest: %w", err)
		}
		p.ingestTook = time.Since(t0)
		p.count(func(c *Counters) { c.Ingests++ })
	}
	if pl.scoped && j.Worktree != "" {
		w, err := p.worktreeOf(ctx, j.Worktree)
		if err != nil {
			return err
		}
		jj := *j
		jj.Worktree = w
		j = &jj
	}
	if staged {
		return p.stagedRun(ctx, st, j, pl)
	}
	p.stage(Stage{ID: StageFiles, Status: StageWaiting})
	p.stage(Stage{ID: StageDocuments, Status: StageWaiting})
	p.stage(Stage{ID: StageChecking, Status: StageWaiting})
	if !full && before == nil {
		if before, err = p.captureBefore(ctx, st, j, pl); err != nil {
			return err
		}
	}
	if !synced {
		if err := p.sync(ctx, st, j, pl); err != nil {
			if pl.scoped && j.Worktree != "" && errors.Is(err, store.ErrNotFound) {
				// The worktree's HEAD is a commit the index does not hold yet: a commit changed its files and HEAD,
				// and this fast job ran before the git job. Its sync wrote nothing (the snapshot upsert fails first),
				// so it runs as that git job (ingest, then every snapshot) instead of failing and turning the next
				// job into a whole first scan again (decisions/pf-11-never-settles.md).
				p.log.InfoContext(ctx, "pipeline: a working copy is on a commit not read yet; reading git first", "worktree", j.Worktree)
				gp, _ := planFor(change.GitMetadata)
				return p.steps(ctx, j, gp)
			}
			return err
		}
	}
	snaps, err := listSnapshots(ctx, st.index)
	if err != nil {
		return err
	}
	def := defaultOf(snaps)
	targets := p.targets(snaps, def, j, pl)
	p.planTargets(ctx, snaps, targets, keyOf(def))
	pendingMatch := p.sym.indexedMatch()
	p.report(PhaseParse, 0, 0)
	p.stage(Stage{ID: StageFiles, Status: StageRunning})
	// The same counted pass as a cold run's tiers (progress.go), so this stage reports files done of its total too.
	match := pendingMatch
	if match == nil {
		match = func(*store.SnapshotFile) bool { return true }
	}
	if err := p.ingestTier(ctx, st, targets, match, nil, StageFiles); err != nil {
		return err
	}
	if !pl.scoped && def != nil {
		if _, err := st.content.MarkGenerated(ctx, def.Key); err != nil {
			return fmt.Errorf("pipeline: generated detection: %w", err)
		}
	}
	p.stage(Stage{ID: StageFiles, Status: StageDone})
	p.report(PhaseIdentify, 0, 0)
	// The documents pass is one step, so its count is the documents there were before and the documents there are
	// after: a small run's stage reads 0 of 3 and then 3 of 3 instead of showing no count at all.
	docsBefore := countDocuments(ctx, st, keyOf(def))
	p.report(PhaseIdentify, 0, docsBefore)
	p.stage(Stage{ID: StageDocuments, Status: StageRunning, Total: docsBefore})
	if err := st.docsPass.Run(ctx); err != nil {
		return fmt.Errorf("pipeline: documents: %w", err)
	}
	p.count(func(c *Counters) { c.DocsRuns++ })
	docs := countDocuments(ctx, st, keyOf(def))
	p.report(PhaseIdentify, docs, docs)
	p.stage(Stage{ID: StageDocuments, Status: StageDone, Done: docs, Total: docs, Count: docs})
	p.report(PhaseDerive, 0, 0)
	if err := p.links(ctx, st, targets, def); err != nil {
		return err
	}
	// Contents no snapshot shows any more and lineage did not ask for go, so the index holds what a cold run of
	// the same state holds (§15.3 #7; decisions/m3b-27-path-independent-content.md).
	if err := p.dropUnreferenced(ctx, st); err != nil {
		return err
	}
	var defKey store.SnapshotKey
	if def != nil {
		defKey = def.Key
	}
	// L1, reattach and L2 per snapshot, the default first, publishing as each finishes (derive.go).
	if err := p.deriveAndPublish(ctx, st, targets, defKey, full, before, true); err != nil {
		return err
	}
	p.rememberRun(ctx, st, j)
	return nil
}

// dropUnreferenced removes what no snapshot shows any more: first the claims of every (content, doc) pair no
// snapshot holds (with the evidence they owned), then the contents no snapshot shows and lineage did not ask for.
// A cold run of the same state never wrote either (§15.3 #7).
func (p *Pipeline) dropUnreferenced(ctx context.Context, st *passes) error {
	cs, err := recindex.NewClaims(st.db, p.d.RepoID.String())
	if err != nil {
		return fmt.Errorf("pipeline: claims store: %w", err)
	}
	if err := cs.Update(ctx, func(tx store.ClaimTx) error { return tx.DropUnheld() }); err != nil {
		return fmt.Errorf("pipeline: drop claims no snapshot shows: %w", err)
	}
	keep := st.docsPass.Asked()
	if err := st.contents.Update(ctx, func(tx store.ContentTx) error { return tx.DropUnreferenced(keep) }); err != nil {
		return fmt.Errorf("pipeline: drop unreferenced contents: %w", err)
	}
	return nil
}

// sync brings the snapshot rows up to date: only the named worktree for a status-driven job, everything otherwise.
func (p *Pipeline) sync(ctx context.Context, st *passes, j *Job, pl plan) error {
	var why *change.Job
	if pl.scoped {
		c := j.Change()
		why = &c
	}
	if err := st.snaps.Sync(ctx, why); err != nil {
		return fmt.Errorf("pipeline: snapshots: %w", err)
	}
	p.count(func(c *Counters) { c.Syncs++ })
	return nil
}

// targets are the snapshots a run's content and links passes visit: the default snapshot first, then the others
// in key order; for a status-driven job that names a worktree only that worktree's snapshot. A status job naming none
// (every reconcile trigger) runs the full snapshots sync, so it covers every non-evicted snapshot.
func (p *Pipeline) targets(snaps []store.Snapshot, def *store.Snapshot, j *Job, pl plan) []store.Snapshot {
	var out []store.Snapshot
	for i := range snaps {
		s := &snaps[i]
		switch {
		case pl.scoped && j.Worktree != "":
			if !namesWorktree(s.Key, j.Worktree) {
				continue
			}
		case s.State == store.SnapshotEvicted:
			continue
		}
		out = append(out, *s)
	}
	slices.SortFunc(out, func(a, b store.Snapshot) int {
		if da, db := def != nil && a.Key == def.Key, def != nil && b.Key == def.Key; da != db {
			if da {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(a.Key.Kind, b.Key.Kind), cmp.Compare(a.Key.Name, b.Key.Name))
	})
	return out
}

// links resolves the links of each target: in full for the default snapshot, the active worktree and any full
// snapshot; for other overlays what they show differently, storing only the resolutions that differ from the
// default's (§10.2; derive and the service read them through recindex.EffectiveLinkResolutions). Both scopes sweep
// the rows of contents the snapshot no longer shows; links.Paths does not, so a job's paths are not used as a scope
// (decisions/m3b-23-pipeline-runs.md).
func (p *Pipeline) links(ctx context.Context, st *passes, targets []store.Snapshot, def *store.Snapshot) error {
	if len(targets) == 0 {
		return nil
	}
	var defKey store.SnapshotKey
	if def != nil {
		defKey = def.Key
	}
	lp, err := links.New(&links.Deps{
		Overlays: st.overlays, Content: st.contents, Docs: st.docs, Resolutions: st.links, Ignore: p.d.Source,
		Default: defKey, SymbolsPending: p.sym.awaited(), Logger: p.log,
	})
	if err != nil {
		return fmt.Errorf("pipeline: links pass: %w", err)
	}
	active, err := p.activeWorktree(ctx)
	if err != nil {
		return err
	}
	for i := range targets {
		t := &targets[i]
		scope := links.Overlay()
		switch {
		case p.storeAll, t.Key == defKey, t.Base == nil, t.Key.Kind == store.SnapshotWorktree && resolved(t.Key.Name) == active:
			scope = links.Full()
		}
		if err := lp.Run(ctx, t.Key, scope); err != nil {
			return fmt.Errorf("pipeline: links of %s: %w", t.Key.ViewID(), err)
		}
		p.count(func(c *Counters) { c.LinkRuns++ })
	}
	return nil
}

// worktreeOf returns the worktree path, as the source lists it, that a job's root names. Jobs name symlink-resolved
// roots (changesource) while `git worktree list` reports the paths git recorded, so both are compared resolved. A
// root that names no worktree gives "": the run then covers every worktree.
func (p *Pipeline) worktreeOf(ctx context.Context, root string) (string, error) {
	wts, err := p.d.Source.Worktrees(ctx)
	if err != nil {
		return "", fmt.Errorf("pipeline: worktrees: %w", err)
	}
	want := resolved(root)
	for i := range wts {
		if wts[i].Path == root || resolved(wts[i].Path) == want {
			return wts[i].Path, nil
		}
	}
	p.log.InfoContext(ctx, "pipeline: the job names no known worktree; covering every worktree", "worktree", root)
	return "", nil
}

func resolved(path string) string {
	if r, err := filepath.EvalSymlinks(path); err == nil {
		return r
	}
	return filepath.Clean(path)
}

func (p *Pipeline) activeWorktree(ctx context.Context) (string, error) {
	if p.d.ActiveWorktree != "" {
		return resolved(p.d.ActiveWorktree), nil
	}
	f, err := p.d.Source.Facts(ctx)
	if err != nil {
		return "", fmt.Errorf("pipeline: facts: %w", err)
	}
	return resolved(f.WorktreeRoot), nil
}

// reattach runs L2 over the ledger, or logs why it is skipped.
func (p *Pipeline) reattach(ctx context.Context, st *passes, asOf time.Time) (reattach.Result, error) {
	skip := func(reason string) (reattach.Result, error) {
		p.log.InfoContext(ctx, "pipeline: reattach skipped", "reason", reason)
		p.count(func(c *Counters) { c.ReattachSkipped++ })
		return reattach.Result{}, nil
	}
	row, err := p.ledger.Repository(ctx, p.d.RepoID)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return skip("the repository is not registered in the ledger")
	case err != nil:
		return reattach.Result{}, fmt.Errorf("pipeline: ledger repository: %w", err)
	}
	anchors, _, err := p.ledger.Anchors(ctx, p.d.RepoID, store.Page{Limit: 1})
	if err != nil {
		return reattach.Result{}, fmt.Errorf("pipeline: ledger anchors: %w", err)
	}
	if len(anchors) == 0 {
		return skip("the ledger holds no anchors for the repository")
	}
	rp, err := reattach.New(&reattach.Deps{
		RepoID: p.d.RepoID, Org: row.OrgID, Index: st.index, Docs: st.docs, Content: st.contents, Ledger: p.ledger,
		Now: p.d.Clock.Now, Logger: p.log, HistoryDeepened: p.historyDeepened,
	})
	if err != nil {
		return reattach.Result{}, fmt.Errorf("pipeline: reattach pass: %w", err)
	}
	res, err := rp.Run(ctx, asOf)
	if err != nil {
		return reattach.Result{}, fmt.Errorf("pipeline: reattach: %w", err)
	}
	p.count(func(c *Counters) { c.Reattached++ })
	return res, nil
}

// listSnapshots reads every snapshot row, page by page (S10).
func listSnapshots(ctx context.Context, r store.IndexReader) ([]store.Snapshot, error) {
	var out []store.Snapshot
	page := store.Page{Limit: store.MaxLimit}
	for {
		rows, next, err := r.Snapshots(ctx, page)
		if err != nil {
			return nil, fmt.Errorf("pipeline: snapshots: %w", err)
		}
		out = append(out, rows...)
		if next == "" {
			return out, nil
		}
		page.Cursor = next
	}
}

func defaultOf(snaps []store.Snapshot) *store.Snapshot {
	for i := range snaps {
		if snaps[i].Default {
			return &snaps[i]
		}
	}
	return nil
}

// namesWorktree reports whether a scoped job that names worktree covers the snapshot key: the worktree's own
// snapshot, or the folder snapshot of a plain folder (whose one "worktree" is the folder).
func namesWorktree(key store.SnapshotKey, worktree string) bool {
	return key.Kind == store.SnapshotFolder || (key.Kind == store.SnapshotWorktree && key.Name == worktree)
}

// keyOf is the key of a snapshot that may be nil (a zero key then).
func keyOf(s *store.Snapshot) store.SnapshotKey {
	if s == nil {
		return store.SnapshotKey{}
	}
	return s.Key
}
