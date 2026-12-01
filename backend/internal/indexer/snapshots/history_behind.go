package snapshots

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/store"
)

// A worktree's snapshot row points at its HEAD commit's row, which only the git ingest writes. A Sync lists the
// worktrees live from git, so a commit made after the run's ingest (or in a run that does not ingest, such as a
// status job or the periodic check) has no row yet. Before ticket pf-08 that failed the whole Sync, the run failed,
// and the next run became a full rerun (decisions/pf-08-unread-head-commit.md). Now such a worktree is left as it
// was and listed in UnreadHeads; the ingest that the commit's own git event queues (and the daemon's follow-up read)
// brings it up to date, which is what a cold run of the same state gives.

// headRead reports whether the index holds the commit row of head.
func (b *Builder) headRead(ctx context.Context, head core.ObjectID) (bool, error) {
	_, err := b.d.Index.Commit(ctx, head)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, store.ErrNotFound):
		return false, nil
	default:
		return false, fmt.Errorf("snapshots: HEAD commit %s: %w", head, err)
	}
}

// waitForHistory leaves wt's snapshot as it was (none, for a new worktree) and records its HEAD as unread.
func (b *Builder) waitForHistory(ctx context.Context, wt repo.Worktree) {
	b.logger.InfoContext(ctx, "snapshots: worktree's latest commit is not read from git yet; its snapshot waits for the next history read",
		"path", wt.Path, "head", wt.Head.String())
	b.unreadMu.Lock()
	if b.unread == nil {
		b.unread = map[string]core.ObjectID{}
	}
	b.unread[wt.Path] = wt.Head
	b.unreadMu.Unlock()
}

func (b *Builder) resetUnread() {
	b.unreadMu.Lock()
	clear(b.unread)
	b.unreadMu.Unlock()
}

// UnreadHeads lists the worktrees the last Sync left waiting for their HEAD commit, as "path@commit", sorted; empty
// when none.
func (b *Builder) UnreadHeads() []string {
	b.unreadMu.Lock()
	defer b.unreadMu.Unlock()
	out := make([]string, 0, len(b.unread))
	for _, p := range slices.Sorted(maps.Keys(b.unread)) {
		out = append(out, p+"@"+b.unread[p].String())
	}
	return out
}
