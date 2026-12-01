package repos

import (
	"context"
	"path/filepath"
	"slices"
	"strings"

	"plumb.app/backend/internal/core/repo"
	cs "plumb.app/backend/internal/core/settings"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	svcsettings "plumb.app/backend/internal/service/settings"
	"plumb.app/backend/internal/store"
)

// notIndexedRows are the branches and worktrees the repository's settings leave out (b2-31): listed after the
// others with state not_indexed, so the Scope menu can say so and offer "Index now" (indexable) instead of letting
// them vanish. Only a runtime that serves settings has a policy; others list nothing here. The cost is one read of
// the stored refs and one worktree list, whatever the number of branches.
func notIndexedRows(ctx context.Context, rt kit.Runtime, r kit.Repo, all []store.Snapshot, defaultBranch string) []gen.ScopeRow {
	h, ok := kit.As[svcsettings.Host](rt)
	if !ok {
		return nil
	}
	v, err := h.Settings(ctx, cs.ScopeRepo, r.ID().String())
	if err != nil {
		return nil
	}
	indexable := cs.String(cs.Map(v.Values), cs.IndexOthers) != cs.OthersNever
	have := map[store.SnapshotKey]bool{}
	for i := range all {
		have[all[i].Key] = true
	}
	id := r.ID().String()
	var rows []gen.ScopeRow
	if wts, err := r.Source().Worktrees(ctx); err == nil {
		for _, wt := range wts {
			if wt.Bare || wt.Head.IsZero() || have[store.SnapshotKey{Kind: store.SnapshotWorktree, Name: wt.Path}] {
				continue
			}
			rows = append(rows, gen.ScopeRow{
				Scope: gen.Scope{RepoID: id, Kind: gen.ScopeKindWorktree, Name: wt.Path, Commit: wt.Head.String()},
				Label: filepath.Base(wt.Path), State: gen.ScopeRowStateNotIndexed, Indexable: indexable, HeadCommit: wt.Head.String(),
			})
		}
	}
	var branches []gen.ScopeRow
	page := store.Page{Limit: store.MaxLimit}
	for {
		refs, next, err := r.Index().Refs(ctx, page)
		if err != nil {
			break
		}
		for _, ref := range refs {
			name := strings.TrimPrefix(ref.Name, "refs/heads/")
			if ref.Kind != repo.RefBranch || ref.OID.IsZero() || name == defaultBranch || have[store.SnapshotKey{Kind: store.SnapshotBranch, Name: ref.Name}] {
				continue
			}
			branches = append(branches, gen.ScopeRow{
				Scope: gen.Scope{RepoID: id, Kind: gen.ScopeKindBranch, Name: name, Commit: ref.OID.String()},
				Label: name, State: gen.ScopeRowStateNotIndexed, Indexable: indexable, HeadCommit: ref.OID.String(),
			})
		}
		if next == "" {
			break
		}
		page.Cursor = next
	}
	slices.SortFunc(rows, func(a, b gen.ScopeRow) int { return strings.Compare(a.Label, b.Label) })
	slices.SortFunc(branches, func(a, b gen.ScopeRow) int { return strings.Compare(a.Label, b.Label) })
	return append(rows, branches...)
}
