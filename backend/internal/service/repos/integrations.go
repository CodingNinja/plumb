package repos

import (
	"context"
	"errors"
	"os"
	"time"

	"plumb.app/backend/internal/integrations"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// IntegrationsContributions are the ops of the Integrations tab: what Plumb set up in a repository, and taking it out.
func IntegrationsContributions() []func() kit.Contribution {
	op := func(method string, h kit.Handler) func() kit.Contribution {
		return func() kit.Contribution {
			return kit.Op{Pack: kit.CorePack, Version: version, Method: method, Handler: h}
		}
	}
	return []func() kit.Contribution{
		op(gen.MethodReposIntegrations, integrationsOp),
		op(gen.MethodReposRemoveIntegration, removeIntegrationOp),
	}
}

// IndexSizer is the runtime that knows the disk space a repository's index uses. Without it the size answers 0.
type IndexSizer interface {
	IndexSizeBytes(ctx context.Context, repoID string) (int64, error)
}

// ReconcileTimer is the runtime that knows when a repository was last checked against its folder.
type ReconcileTimer interface {
	LastReconciledAt(ctx context.Context, repoID string) (time.Time, error)
}

func integrationsOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.ReposIntegrationsParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	bind(call.Catalogue)
	r, err := call.Runtime.Repo(ctx, p.RepoID)
	if err != nil {
		return nil, err
	}
	home, _ := os.UserHomeDir()
	res := &gen.RepoIntegrations{Items: []gen.RepoIntegrationItem{}}
	for _, it := range integrations.List(r.Record().RootPath, home) {
		res.Items = append(res.Items, gen.RepoIntegrationItem{
			ID: it.ID, Kind: gen.RepoIntegrationKind(it.Kind), Title: it.Title, Where: it.Where, Status: it.Status,
			InstalledByPlumb: it.InstalledByPlumb, Removable: it.Removable,
		})
	}
	snaps, err := snapshots(ctx, r)
	if err != nil {
		return nil, err
	}
	res.Index.Snapshots = int64(len(snaps))
	if sz, ok := kit.As[IndexSizer](call.Runtime); ok {
		if n, err := sz.IndexSizeBytes(ctx, p.RepoID); err == nil {
			res.Index.SizeBytes = n
		}
	}
	if rt, ok := kit.As[ReconcileTimer](call.Runtime); ok {
		if t, err := rt.LastReconciledAt(ctx, p.RepoID); err == nil {
			res.Index.LastReconciledAt = t.UTC()
		}
	}
	if res.Index.LastReconciledAt.IsZero() {
		res.Index.LastReconciledAt = r.Status().IndexedAt.UTC()
	}
	res.Index.AsOf = res.Index.LastReconciledAt
	if def := defaultSnapshot(snaps); def != nil {
		if scores, ok := kit.As[store.ScoreReader](r.Index()); ok {
			if rm, err := scores.RunMeta(ctx, def.Key); err == nil {
				res.Index.AsOf, res.Index.LedgerHash = rm.AsOf.UTC(), rm.LedgerHash
			}
		}
		if res.Meta, err = kit.MetaOf(ctx, r, def); err != nil {
			return nil, err
		}
	} else {
		res.Meta = gen.ResultMeta{SnapshotID: r.ID().String() + "@0"}
	}
	if len(res.Index.LedgerHash) > 12 {
		res.Index.LedgerHash = res.Index.LedgerHash[:12]
	}
	return res, nil
}

func removeIntegrationOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.ReposRemoveIntegrationParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	bind(call.Catalogue)
	r, err := call.Runtime.Repo(ctx, p.RepoID)
	if err != nil {
		return nil, err
	}
	home, _ := os.UserHomeDir()
	diff, err := integrations.Remove(r.Record().RootPath, home, p.ItemID, p.Preview)
	switch {
	case errors.Is(err, integrations.ErrUnknown):
		return nil, gen.NewApplicationError(gen.PlumbCodeNotFound, "error.not_found", "That connection isn't listed for this repository.", false, nil)
	case errors.Is(err, integrations.ErrNotRemovable):
		return nil, gen.NewApplicationError(gen.PlumbCodeForbidden, "error.forbidden", "Plumb didn't set this up, or it is shared with other repositories, so it can't be removed here.", false, nil)
	case err != nil:
		return nil, gen.NewApplicationError(gen.PlumbCodeUnavailable, "error.unavailable", "Plumb couldn't change the file: "+err.Error(), true, nil)
	}
	return &gen.RepoRemoveIntegrationResult{Removed: !p.Preview, DiffPreview: diff}, nil
}
