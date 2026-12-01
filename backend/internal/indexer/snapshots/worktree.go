package snapshots

import (
	"context"
	"fmt"
	"path/filepath"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	engine "plumb.app/backend/internal/engines/snapshots"
	"plumb.app/backend/internal/store"
)

// relation is how a tip stands against the default tip.
type relation struct {
	mergeBase      core.ObjectID
	ahead, behind  *int
	mergedIntoMain bool
}

// relate asks the commit graph how tip relates to the default tip. A question git cannot answer (a shallow boundary
// cuts the history) leaves its field unknown; it never fails the snapshot, and it never fetches.
func (b *Builder) relate(ctx context.Context, st *state, tip core.ObjectID) relation {
	var r relation
	def := st.def.Tip
	if base, ok, err := b.d.Source.MergeBase(ctx, def, tip); err != nil {
		b.logger.WarnContext(ctx, "snapshots: merge base unknown", "tip", tip.String(), "error", err)
	} else if ok {
		r.mergeBase = base
	}
	if ahead, behind, err := b.d.Source.AheadBehind(ctx, def, tip); err != nil {
		b.logger.WarnContext(ctx, "snapshots: ahead/behind unknown", "tip", tip.String(), "error", err)
	} else {
		r.ahead, r.behind = &ahead, &behind
	}
	r.mergedIntoMain = b.isMerged(ctx, def, tip)
	return r
}

// isMerged reports whether tip is reachable from the default tip. An unanswerable question counts as not merged.
func (b *Builder) isMerged(ctx context.Context, def, tip core.ObjectID) bool {
	k := pair{def, tip}
	if v, ok := b.merged.get(k); ok {
		return v
	}
	v, err := b.d.Source.IsAncestor(ctx, tip, def)
	if err != nil {
		b.logger.WarnContext(ctx, "snapshots: ancestry unknown", "tip", tip.String(), "error", err)
		return false
	}
	b.merged.put(k, v)
	return v
}

// syncWorktree writes the worktree's snapshot: an overlay of the default snapshot holding Diff(default tip, HEAD)
// and the worktree's status.
func (b *Builder) syncWorktree(ctx context.Context, st *state, wt repo.Worktree) error {
	if wt.Bare || wt.Head.IsZero() {
		return nil // no HEAD commit to show
	}
	if wt.Prunable {
		b.logger.InfoContext(ctx, "snapshots: worktree is prunable (its folder is gone); left as it was", "path", wt.Path)
		return nil
	}
	if read, err := b.headRead(ctx, wt.Head); err != nil {
		return err
	} else if !read {
		b.waitForHistory(ctx, wt) // its snapshot needs the HEAD commit's row: left as it was until git is read again
		return nil
	}
	if b.skippable(ctx, st, wt) {
		return b.skipWorktree(ctx, st, wt)
	}
	delete(st.skipped, wt.Path)
	rows, err := b.committed(ctx, st.def.Tip, wt.Head)
	if err != nil {
		return err
	}
	rs, err := b.newRowSet(ctx, rows, b.newProbe(st, wt.Path))
	if err != nil {
		return err
	}
	if err := b.addStatus(ctx, st, wt, rs); err != nil {
		return err
	}
	rel := b.relate(ctx, st, wt.Head)
	key := store.SnapshotKey{Kind: store.SnapshotWorktree, Name: wt.Path}
	w := &want{
		snap: store.Snapshot{
			Key: key, Tip: wt.Head, Base: &st.def.Key, MergeBase: rel.mergeBase, IncludesUncommitted: true,
			MergedIntoDefault: rel.mergedIntoMain, Ahead: rel.ahead, Behind: rel.behind,
		},
		files: sortedFiles(rs.files),
	}
	var existing *store.Snapshot
	if s, ok := st.existing[key]; ok {
		existing = &s
	}
	if err := b.reconcile(ctx, w, existing); err != nil {
		return fmt.Errorf("worktree snapshot: %w", err)
	}
	return nil
}

// skippable reports whether the worktree gets no snapshot: its HEAD is merged into the default tip and it is clean
// (PO decision 2026-11-27, engines/snapshots Worktree.Skipped). The ancestry answer is cached; the status is read only
// for a merged worktree, and only until the first change that counts. A question git cannot answer keeps the worktree.
func (b *Builder) skippable(ctx context.Context, st *state, wt repo.Worktree) bool {
	w := engine.Worktree{Path: wt.Path, Branch: wt.Branch, Main: wt.Main, Open: sameDir(wt.Path, st.facts.WorktreeRoot)}
	if w.Main || w.Open {
		return false
	}
	if w.Merged = b.isMerged(ctx, st.def.Tip, wt.Head); !w.Merged {
		return false
	}
	clean, err := b.clean(ctx, wt)
	if err != nil {
		b.logger.WarnContext(ctx, "snapshots: worktree status unknown; worktree kept", "path", wt.Path, "error", err)
		return false
	}
	w.Clean = clean
	return w.Skipped()
}

// clean reports whether the worktree has no tracked change and no untracked knowledge file. Untracked files that are
// not knowledge (build output, logs) do not count: they would not show in any scope, and a finished agent worktree
// is full of them.
func (b *Builder) clean(ctx context.Context, wt repo.Worktree) (bool, error) {
	for e, err := range b.d.Source.Status(ctx, wt.Path) {
		if err != nil {
			return false, err
		}
		if e.Kind != repo.StatusUntracked || classify(e.Path) == store.FileKnowledge {
			return false, nil
		}
	}
	return true, nil
}

// skipWorktree gives a merged, clean worktree its lightweight row: the snapshot row in state evicted, so it stays
// listed (the scope menu shows it as merged, nothing new) while it has no overlay rows, documents or facts. A worktree
// that had a snapshot loses it through the normal eviction. The row costs no git work beyond the ancestry answer
// (the merge base of a merged HEAD is the HEAD itself, and it is 0 commits ahead).
func (b *Builder) skipWorktree(ctx context.Context, st *state, wt repo.Worktree) error {
	key := store.SnapshotKey{Kind: store.SnapshotWorktree, Name: wt.Path}
	st.skipped[wt.Path] = true
	have, exists := st.existing[key]
	if exists && have.State == store.SnapshotEvicted && have.Tip == wt.Head {
		return nil
	}
	if exists && have.State != store.SnapshotEvicted {
		b.logger.InfoContext(ctx, "snapshots: worktree is merged and clean; snapshot retired", "path", wt.Path)
		if err := b.deleteSnapshot(ctx, key); err != nil {
			return err
		}
		exists = false
	}
	zero := 0
	now := b.clock.Now()
	snap := store.Snapshot{
		Key: key, Tip: wt.Head, Base: &st.def.Key, MergeBase: wt.Head, MergedIntoDefault: true, Ahead: &zero,
		State: store.SnapshotEvicted, Generation: 1, IndexedAt: now, LastUsedAt: now,
	}
	if exists {
		snap.Generation = have.Generation + 1
		snap.LastUsedAt = have.LastUsedAt
	}
	if err := b.d.Index.Update(ctx, func(tx store.IndexTx) error { return tx.UpsertSnapshot(snap) }); err != nil {
		return fmt.Errorf("worktree row: snapshot %s: %w", key.ViewID(), err)
	}
	st.existing[key] = snap
	return nil
}

// sameDir reports whether two folder paths are the same folder, symlinks resolved when they exist.
func sameDir(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	if a == b {
		return true
	}
	ra, errA := filepath.EvalSymlinks(a)
	rb, errB := filepath.EvalSymlinks(b)
	return errA == nil && errB == nil && ra == rb
}

// syncFolder writes the one snapshot of a plain folder (no git: facts.CommonDir is ""): the default snapshot, kind
// folder, with no tip and no base, whose rows are the folder's files as they are on disk. Every row is untracked,
// which is what makes the content pass read the bytes from disk and hash them (there is no object store). A second
// sync of an unchanged folder writes nothing.
func (b *Builder) syncFolder(ctx context.Context, st *state) error {
	root := st.facts.WorktreeRoot
	rs := &rowSet{files: map[core.RepoPath]store.SnapshotFile{}, isNew: map[core.RepoPath]bool{}}
	if err := b.addStatus(ctx, st, repo.Worktree{Path: root, Main: true}, rs); err != nil {
		return err
	}
	key := store.SnapshotKey{Kind: store.SnapshotFolder}
	w := &want{
		snap:  store.Snapshot{Key: key, Default: true, IncludesUncommitted: true},
		files: sortedFiles(rs.files),
	}
	var existing *store.Snapshot
	if s, ok := st.existing[key]; ok {
		existing = &s
	}
	if err := b.reconcile(ctx, w, existing); err != nil {
		return fmt.Errorf("folder snapshot: %w", err)
	}
	return nil
}

// dropGoneWorktrees deletes the snapshots of worktrees that git no longer lists (removed or pruned). A prunable
// worktree is still listed, so it keeps its snapshot.
func (b *Builder) dropGoneWorktrees(ctx context.Context, st *state) []error {
	listed := map[string]bool{}
	for _, wt := range st.worktrees {
		listed[wt.Path] = true
	}
	var errs []error
	for _, key := range st.keysOf(store.SnapshotWorktree) {
		if listed[key.Name] {
			continue
		}
		b.logger.InfoContext(ctx, "snapshots: worktree no longer exists; snapshot removed", "path", key.Name)
		if err := b.deleteSnapshot(ctx, key); err != nil {
			errs = append(errs, err)
		}
	}
	return errs
}

// leaveOut removes the snapshot of a worktree the policy leaves out (its overlay, or the lightweight row of a merged
// one). It costs nothing when there is none.
func (b *Builder) leaveOut(ctx context.Context, st *state, wt repo.Worktree) error {
	key := store.SnapshotKey{Kind: store.SnapshotWorktree, Name: wt.Path}
	delete(st.skipped, wt.Path)
	if _, ok := st.existing[key]; !ok {
		return nil
	}
	b.logger.InfoContext(ctx, "snapshots: worktree left out by the repository's settings; snapshot removed", "path", wt.Path)
	if err := b.deleteSnapshot(ctx, key); err != nil {
		return err
	}
	delete(st.existing, key)
	return nil
}
