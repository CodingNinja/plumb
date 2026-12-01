package derive

import (
	"context"

	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/integrity"
	"plumb.app/backend/internal/indexer/diskfacts"
	"plumb.app/backend/internal/store"
)

// A file can be in the working copy and not in git: removed from git and kept (`git rm --cached`), listed in
// .gitignore or .git/info/exclude, or simply not committed yet. The index lists tracked files, so such a file looks
// missing to it, and when it was once tracked history even shows a deletion. Before any engine calls a path missing
// or deleted it asks the disk of the copy the snapshot shows (integrity.Tree.Disk).

// copyRoot returns the folder on this machine to ask about paths env's snapshot does not list, and whether that
// folder is the snapshot's own copy.
//
//   - A checked-out copy is its own folder. A branch is the folder that has it checked out (the main checkout
//     first). A snapshot keyed by another name for the same commit (the remote's default branch) is the folder whose
//     HEAD is the snapshot's tip. These are the snapshot's own copy.
//   - A branch nobody has checked out (the remote's default branch once local work is a commit ahead of it; any
//     other branch) has no copy. The main checkout still answers the one question that does not depend on the
//     commit: is this path kept out of git on this machine (ignored, or on disk and untracked)? A file that is on
//     disk there because that checkout's branch tracks it says nothing about this snapshot, so it does not count
//     (borrowedDisk).
func copyRoot(ctx context.Context, env *Env) (root string, own bool) {
	if env.Key.Kind == store.SnapshotWorktree {
		return env.Key.Name, true
	}
	if env.Index == nil || env.Key.Kind != store.SnapshotBranch {
		return "", false
	}
	wts, err := pageAll(func(p store.Page) ([]repo.Worktree, store.Cursor, error) { return env.Index.Worktrees(ctx, p) })
	if err != nil {
		return "", false
	}
	pick := func(match func(*repo.Worktree) bool) string {
		best := ""
		for i := range wts {
			w := &wts[i]
			if w.Bare || w.Prunable || w.Path == "" || !match(w) {
				continue
			}
			if w.Main {
				return w.Path
			}
			if best == "" {
				best = w.Path
			}
		}
		return best
	}
	if root := pick(func(w *repo.Worktree) bool { return w.Branch == env.Key.Name }); root != "" {
		return root, true
	}
	if snaps, err := pageAll(func(p store.Page) ([]store.Snapshot, store.Cursor, error) { return env.Index.Snapshots(ctx, p) }); err == nil {
		for i := range snaps {
			if tip := snaps[i].Tip; snaps[i].Key == env.Key && !tip.IsZero() {
				if root := pick(func(w *repo.Worktree) bool { return w.Head == tip }); root != "" {
					return root, true
				}
			}
		}
	}
	return pick(func(w *repo.Worktree) bool { return w.Main }), false
}

// copyDisk is the integrity.Disk of env's snapshot: nil when no folder can answer. Answers are remembered, so a path
// named by many documents is looked up once.
func copyDisk(ctx context.Context, env *Env) integrity.Disk {
	root, own := copyRoot(ctx, env)
	if root == "" {
		return nil
	}
	return &diskLookup{c: diskfacts.New(root), borrowed: !own, seen: map[string]integrity.DiskState{}}
}

type diskLookup struct {
	c *diskfacts.Checker
	// borrowed is true when the folder is not the snapshot's own copy (copyRoot): a file git tracks there belongs
	// to that copy's branch and is not evidence about this snapshot.
	borrowed bool
	seen     map[string]integrity.DiskState
}

// Lookup implements integrity.Disk.
func (d *diskLookup) Lookup(p string) integrity.DiskState {
	if s, ok := d.seen[p]; ok {
		return s
	}
	s := integrity.DiskState(d.c.Lookup(p))
	if d.borrowed && s == integrity.DiskState(diskfacts.Untracked) && d.c.Tracked(p) {
		s = ""
	}
	d.seen[p] = s
	return s
}
