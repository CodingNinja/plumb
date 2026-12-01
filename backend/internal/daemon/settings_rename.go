package daemon

import (
	"context"
	"fmt"

	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// RenameRepo implements the repos.update host: it stores the name Plumb shows for the repository (trimmed and
// checked by repo.CleanDisplayName) and answers the repository with its new name. The folder is never renamed.
func (d *Daemon) RenameRepo(ctx context.Context, repoID, name string) (kit.Repo, error) {
	clean, err := repo.CleanDisplayName(name)
	if err != nil {
		return nil, err
	}
	if _, err := d.Repo(ctx, repoID); err != nil {
		return nil, err
	}
	rid, err := ids.Parse(repoID)
	if err != nil {
		return nil, fmt.Errorf("%w: %q is not a repository id", kit.ErrRepoMissing, repoID)
	}
	if err := d.judg.UpdateJudgments(ctx, actor.LocalOwner(), func(tx store.JudgmentTx) error {
		return tx.SetRepositoryName(rid, clean)
	}); err != nil {
		return nil, fmt.Errorf("daemon: store repository name: %w", err)
	}
	if rt := d.Runtime(rid); rt != nil {
		rt.mu.Lock()
		rt.rec.DisplayName = clean
		rt.mu.Unlock()
	}
	return d.Repo(ctx, repoID)
}
