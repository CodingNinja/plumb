package daemon

import (
	"context"

	"plumb.app/backend/internal/datadir"
)

// writeReposFile publishes <data>/run/repos.json for plumb-hook (fp-01): the realpath of every registered repository
// root and of every worktree root the index knows. The hook records an event only when its folder lies within one of
// them, and records nothing while the file is missing. The list comes from the same roots the spool ingester matches
// (spoolRoots: no git), and the file is rewritten only when the list changes. The spool loop calls it at start and on
// every pass, so a repository added, removed or given a new worktree is reflected within one spoolInterval.
func (d *Daemon) writeReposFile(ctx context.Context) (bool, error) {
	roots := d.spoolRoots(ctx)
	list := make([]string, 0, len(roots))
	for _, r := range roots {
		list = append(list, r.real)
	}
	return datadir.WriteRepos(d.dataDir, list)
}

// refreshReposFile is writeReposFile for the spool loop: a failure is logged and the hook keeps the last list.
func (d *Daemon) refreshReposFile(ctx context.Context) {
	if _, err := d.writeReposFile(ctx); err != nil && ctx.Err() == nil {
		d.log.WarnContext(ctx, "daemon: hook repository list", "err", err)
	}
}
