package snapshots

import (
	"context"
	"errors"
	"fmt"
	"maps"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	engine "plumb.app/backend/internal/engines/snapshots"
	"plumb.app/backend/internal/store"
)

// Change classes of a knowledge file against the merge base.
const (
	classAdded    = 'A'
	classModified = 'M'
	classMissing  = 'D'
)

// NotYetInMain lists what each tracked branch and worktree has that the default branch does not: the knowledge files
// added, modified and missing (deleted) since the merge base, which is Diff(merge base, tip) plus, for a worktree,
// its uncommitted rows. The stored overlay is against the default tip, so it also shows what the default changed
// since the merge base; these counts leave that out. Rows that differ nowhere are left out, except a recently
// merged branch. The order is engines/snapshots.Sort.
func (b *Builder) NotYetInMain(ctx context.Context) ([]engine.NotYetInMain, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	snaps, err := listAll(func(p store.Page) ([]store.Snapshot, store.Cursor, error) { return b.d.Index.Snapshots(ctx, p) })
	if err != nil {
		return nil, fmt.Errorf("snapshots: list snapshots: %w", err)
	}
	wts, err := b.d.Source.Worktrees(ctx)
	if err != nil {
		return nil, fmt.Errorf("snapshots: worktrees: %w", err)
	}
	branchOf := map[string]string{}
	for _, wt := range wts {
		branchOf[wt.Path] = wt.Branch
	}
	asOf := b.clock.Now()
	var rows []engine.NotYetInMain
	for i := range snaps {
		s := &snaps[i]
		if s.Default || s.State == store.SnapshotEvicted ||
			(s.Key.Kind != store.SnapshotBranch && s.Key.Kind != store.SnapshotWorktree) {
			continue
		}
		cls, err := b.sinceMergeBase(ctx, s)
		if err != nil {
			if s.Key.Kind == store.SnapshotWorktree {
				b.logger.WarnContext(ctx, "snapshots: worktree skipped in not-yet-in-main", "path", s.Key.Name, "error", err)
				continue
			}
			return nil, err
		}
		row := engine.NotYetInMain{SnapshotKey: s.Key.ViewID(), Ahead: deref(s.Ahead), Behind: deref(s.Behind)}
		for _, c := range cls {
			switch c {
			case classAdded:
				row.Added++
			case classModified:
				row.Modified++
			case classMissing:
				row.Missing++
			}
		}
		if s.Key.Kind == store.SnapshotBranch {
			row.Kind, row.Ref, row.RecentlyMerged = engine.KindBranch, s.Key.Name, s.MergedIntoDefault
		} else {
			row.Kind, row.Ref, row.WorktreePath = engine.KindWorktree, branchOf[s.Key.Name], s.Key.Name
		}
		if !row.RecentlyMerged && row.Added+row.Modified+row.Missing == 0 && row.Ahead == 0 {
			continue
		}
		if sc, err := b.d.Index.Commit(ctx, s.Tip); err == nil {
			row.AgentKind = sc.Commit.AgentKind
			row.AgeSeconds = max(0, int64(asOf.Sub(sc.Commit.CommittedAt).Seconds()))
		} else if !errors.Is(err, store.ErrNotFound) {
			return nil, fmt.Errorf("snapshots: tip commit of %s: %w", s.Key.ViewID(), err)
		}
		rows = append(rows, row)
	}
	engine.Sort(rows)
	return rows, nil
}

func deref(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

// sinceMergeBase returns the knowledge files that differ between the snapshot's merge base and its tip, by path,
// with their class. A worktree's uncommitted rows are laid over it. The git answer is cached by (merge base, tip).
func (b *Builder) sinceMergeBase(ctx context.Context, s *store.Snapshot) (map[core.RepoPath]byte, error) {
	if s.MergeBase.IsZero() {
		// Diff from the zero id would diff against the empty tree and report every knowledge file as added.
		b.logger.WarnContext(ctx, "snapshots: merge base unknown (shallow history?); committed counts left at 0",
			"snapshot", s.Key.ViewID())
		cls := map[core.RepoPath]byte{}
		if s.Key.Kind != store.SnapshotWorktree {
			return cls, nil
		}
		return b.layerUncommitted(ctx, s, cls)
	}
	k := pair{s.MergeBase, s.Tip}
	cls, ok := b.classes.get(k)
	if !ok {
		cls = map[core.RepoPath]byte{}
		for c, err := range b.d.Source.Diff(ctx, s.MergeBase, s.Tip) {
			if err != nil {
				return nil, fmt.Errorf("snapshots: diff %s..%s: %w", s.MergeBase, s.Tip, err)
			}
			if classify(c.Path) != store.FileKnowledge {
				continue
			}
			switch c.Status {
			case repo.Added, repo.Copied:
				cls[c.Path] = classAdded
			case repo.Deleted:
				cls[c.Path] = classMissing
			case repo.Renamed:
				cls[c.Path] = classAdded
				if classify(c.OldPath) == store.FileKnowledge {
					cls[c.OldPath] = classMissing
				}
			default:
				cls[c.Path] = classModified
			}
		}
		b.classes.put(k, cls)
	}
	if s.Key.Kind != store.SnapshotWorktree {
		return cls, nil
	}
	return b.layerUncommitted(ctx, s, cls)
}

// layerUncommitted lays the worktree's uncommitted changes, read live from its status, over the committed classes:
// an untracked file is added, a modified one modified (still added if the branch added it), a deleted one missing
// (or nothing if the branch added it).
func (b *Builder) layerUncommitted(ctx context.Context, s *store.Snapshot, cls map[core.RepoPath]byte) (map[core.RepoPath]byte, error) {
	facts, err := b.d.Source.Facts(ctx)
	if err != nil {
		return nil, fmt.Errorf("snapshots: facts: %w", err)
	}
	st := &state{algo: core.HashSHA1}
	if facts.ObjectFormat == repo.SHA256 {
		st.algo = core.HashSHA256
	}
	rs := &rowSet{files: map[core.RepoPath]store.SnapshotFile{}, isNew: map[core.RepoPath]bool{}}
	if err := b.addStatus(ctx, st, repo.Worktree{Path: s.Key.Name}, rs); err != nil {
		return nil, err
	}
	out := make(map[core.RepoPath]byte, len(cls))
	maps.Copy(out, cls)
	for p, f := range rs.files {
		if f.Kind != store.FileKnowledge {
			continue
		}
		switch f.Status {
		case store.FileUntracked:
			if _, ok := out[p]; !ok {
				out[p] = classAdded
			}
		case store.FileModified:
			if out[p] != classAdded {
				out[p] = classModified
			}
		case store.FileTombstone:
			if out[p] == classAdded {
				delete(out, p)
			} else {
				out[p] = classMissing
			}
		case store.FileClean:
		}
	}
	return out, nil
}
