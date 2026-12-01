package daemon

import (
	"context"
	"fmt"
	"path/filepath"

	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/core/ids"
	cs "plumb.app/backend/internal/core/settings"
	"plumb.app/backend/internal/protocol/dispatch"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

var _ dispatch.AccessSource = (*Daemon)(nil)

// AgentAccess implements dispatch.AccessSource: what the person lets agents do in the repository named by id or by
// a folder inside it. The answer is cached per repository and dropped when that repository's settings change.
func (d *Daemon) AgentAccess(ctx context.Context, repoID, repoPath string) (string, string) {
	if repoID == "" {
		if repoPath == "" {
			return "", ""
		}
		r, ok := rootOf(d.spoolRoots(ctx), filepath.Clean(repoPath))
		if !ok {
			return "", ""
		}
		repoID = r.repo.String()
	}
	if v, ok := d.settings.access.Load(repoID); ok {
		return repoID, v.(string)
	}
	view, err := d.Settings(ctx, cs.ScopeRepo, repoID)
	if err != nil {
		return "", "" // not a registered repository: nothing to protect
	}
	mode := cs.String(cs.Map(view.Values), cs.AgentsAccess)
	if mode == "" {
		mode = cs.AgentsReadPropose
	}
	d.settings.access.Store(repoID, mode)
	return repoID, mode
}

// SetConfidential implements repos.ConfidentialSetter: it stores the flag on the repository's row and answers the
// repository with it.
func (d *Daemon) SetConfidential(ctx context.Context, repoID string, confidential bool) (kit.Repo, error) {
	if _, err := d.Repo(ctx, repoID); err != nil {
		return nil, err
	}
	rid, err := ids.Parse(repoID)
	if err != nil {
		return nil, fmt.Errorf("%w: %q is not a repository id", kit.ErrRepoMissing, repoID)
	}
	if err := d.led.Update(ctx, actor.LocalOwner(), func(tx store.LedgerTx) error {
		return tx.SetRepositoryConfidential(rid, confidential)
	}); err != nil {
		return nil, fmt.Errorf("daemon: store confidential flag: %w", err)
	}
	if rt := d.Runtime(rid); rt != nil {
		rt.mu.Lock()
		rt.rec.IsConfidential = confidential
		rt.mu.Unlock()
	}
	return d.Repo(ctx, repoID)
}
