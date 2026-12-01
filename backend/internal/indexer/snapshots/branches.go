package snapshots

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/core/settings"
	engine "plumb.app/backend/internal/engines/snapshots"
	"plumb.app/backend/internal/store"
)

// syncBranches selects the tracked branches (engines/snapshots), writes their snapshots and retires the branch
// snapshots that are no longer selected. The default snapshot is never touched.
func (b *Builder) syncBranches(ctx context.Context, st *state) []error {
	cands, err := b.candidates(ctx, st)
	if err != nil {
		return []error{err}
	}
	var sel []engine.Selection
	if st.policy != nil {
		sel = selectBranches(st.policy, cands, b.clock.Now().UnixMilli())
	} else {
		sel = engine.TrackedBranches(cands, b.clock.Now().UnixMilli())
	}
	tips := map[string]core.ObjectID{}
	for _, r := range st.refs {
		tips[r.Name] = r.OID
	}
	var errs []error
	keep := map[store.SnapshotKey]bool{st.def.Key: true}
	for _, s := range sel {
		key := store.SnapshotKey{Kind: store.SnapshotBranch, Name: s.Ref}
		keep[key] = true
		if err := b.syncBranch(ctx, st, key, tips[s.Ref]); err != nil {
			errs = append(errs, fmt.Errorf("snapshots: branch %s: %w", s.Ref, err))
		}
	}
	for _, key := range st.keysOf(store.SnapshotBranch) {
		if keep[key] {
			continue
		}
		b.logger.InfoContext(ctx, "snapshots: branch no longer tracked; snapshot retired", "ref", key.Name)
		if err := b.deleteSnapshot(ctx, key); err != nil {
			errs = append(errs, err)
		}
	}
	return errs
}

func (b *Builder) syncBranch(ctx context.Context, st *state, key store.SnapshotKey, tip core.ObjectID) error {
	rows, err := b.committed(ctx, st.def.Tip, tip)
	if err != nil {
		return err
	}
	rs, err := b.newRowSet(ctx, rows, b.newProbe(st, st.facts.WorktreeRoot))
	if err != nil {
		return err
	}
	rel := b.relate(ctx, st, tip)
	w := &want{
		snap: store.Snapshot{
			Key: key, Tip: tip, Base: &st.def.Key, MergeBase: rel.mergeBase,
			MergedIntoDefault: rel.mergedIntoMain, Ahead: rel.ahead, Behind: rel.behind,
		},
		files: sortedFiles(rs.files),
	}
	var existing *store.Snapshot
	if s, ok := st.existing[key]; ok {
		existing = &s
	}
	if err := b.reconcile(ctx, w, existing); err != nil {
		return err
	}
	return nil
}

// candidates describes every local branch except the default one for the selection engine.
func (b *Builder) candidates(ctx context.Context, st *state) ([]engine.Branch, error) {
	pinned := map[string]bool{}
	if b.d.Pins != nil {
		names, err := b.d.Pins.PinnedBranches(ctx)
		if err != nil {
			return nil, fmt.Errorf("snapshots: pins: %w", err)
		}
		for _, n := range names {
			pinned[n] = true
		}
	}
	inWorktree, skipped := map[string]bool{}, map[string]bool{}
	for _, wt := range st.worktrees {
		switch {
		case wt.Branch == "" || wt.Bare:
		case st.policy != nil && !st.included[wt.Path]:
			// a worktree the policy leaves out does not make its branch tracked
		case st.skipped[wt.Path]:
			skipped[wt.Branch] = true
		default:
			inWorktree[wt.Branch] = true
		}
	}
	var out []engine.Branch
	for _, r := range st.refs {
		if r.Kind != repo.RefBranch || r.Name == st.def.Key.Name || r.OID.IsZero() {
			continue
		}
		br := engine.Branch{
			Ref: r.Name, Tip: r.OID.String(), Pinned: pinned[r.Name], LinkedWorktree: inWorktree[r.Name],
			WorktreeSkipped: skipped[r.Name] && !inWorktree[r.Name],
		}
		if p := st.policy; p != nil {
			br.Pinned = br.Pinned || p.pinnedBranch(r.Name) || p.picked(store.SnapshotKey{Kind: store.SnapshotBranch, Name: r.Name})
			if p.Branches == settings.BranchesDefault || p.Branches == settings.BranchesAll {
				// Default tracks only pins; All tracks everything: neither needs the history questions below.
				out = append(out, br)
				continue
			}
		}
		if br.Merged = b.isMerged(ctx, st.def.Tip, r.OID); br.Merged {
			br.MergedAt = b.mergedAtOf(ctx, st.def.Tip, r.OID)
		} else if !br.Pinned && !br.LinkedWorktree {
			br.LastKnowledgeCommit = b.lastKnowledge(ctx, st.def.Tip, r.OID)
		}
		out = append(out, br)
	}
	return out, nil
}

// lastKnowledge is the committer time (Unix seconds) of the newest commit that is on tip but not on the default
// tip and touches a knowledge file; 0 if there is none. It walks only the branch's own commits. The answer is cached
// by tip alone: when the default only moves forward, the answer holds unless that commit has since been merged, which
// one ancestry question tells.
func (b *Builder) lastKnowledge(ctx context.Context, def, tip core.ObjectID) int64 {
	k := pair{tip: tip}
	if v, ok := b.knowledge.get(k); ok {
		if v.commit.IsZero() {
			return v.at
		}
		if in, err := b.d.Source.IsAncestor(ctx, v.commit, def); err == nil && !in {
			return v.at
		}
		// merged since, or unanswerable: walk again
	}
	var found knowledgeAt
	for c, err := range b.d.Source.Commits(ctx, repo.Range{Tips: []core.ObjectID{tip}, Exclude: []core.ObjectID{def}}) {
		if err != nil {
			b.logger.WarnContext(ctx, "snapshots: branch commits unreadable", "tip", tip.String(), "error", err)
			return 0
		}
		sc, err := b.d.Index.Commit(ctx, c.OID)
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			b.logger.WarnContext(ctx, "snapshots: stored commit unreadable", "commit", c.OID.String(), "error", err)
			return 0
		}
		if sc.TouchesKnowledge {
			found = knowledgeAt{at: c.CommittedAt.Unix(), commit: c.OID}
			break
		}
	}
	b.knowledge.put(k, found)
	return found.at
}

// mergedAtOf is when a merged branch joined the default branch (Unix seconds): the committer time of the commit on
// the default's first-parent line that has the tip as a parent (a merge commit), else of the oldest first-parent
// commit past the tip (a fast-forward), else of the tip itself. It walks only the commits since the branch. Once
// the default has a commit past the tip the answer never changes as the default moves on, so it is cached by tip.
func (b *Builder) mergedAtOf(ctx context.Context, def, tip core.ObjectID) int64 {
	k := pair{tip: tip}
	if v, ok := b.mergedAt.get(k); ok {
		return v
	}
	var at int64
	found, walked := false, false
	for c, err := range b.d.Source.Commits(ctx, repo.Range{Tips: []core.ObjectID{def}, Exclude: []core.ObjectID{tip}, FirstParent: true}) {
		if err != nil {
			b.logger.WarnContext(ctx, "snapshots: merge time unknown", "tip", tip.String(), "error", err)
			return 0
		}
		walked = true
		at = c.CommittedAt.Unix() // ends as the oldest commit of the range
		if slices.Contains(c.Parents, tip) {
			found = true
			break
		}
	}
	if !found && !walked {
		// The tip is the default tip itself: the answer changes when the default moves, so it is not cached.
		if sc, err := b.d.Index.Commit(ctx, tip); err == nil {
			return sc.Commit.CommittedAt.Unix()
		}
		return 0
	}
	b.mergedAt.put(k, at)
	return at
}
