package repos

import (
	"context"
	"errors"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// PrioritiseContributions are the constructors service.Register takes for index.prioritise.
func PrioritiseContributions() []func() kit.Contribution {
	return []func() kit.Contribution{func() kit.Contribution {
		return kit.Op{Pack: kit.CorePack, Version: version, Method: gen.MethodIndexPrioritise, Handler: prioritiseOp, Limits: kit.Limits{}}
	}}
}

// prioritiseOp moves the copy of the repository that holds a file to the front of the queue of work Plumb does in
// the background, for when the person or an agent is waiting on that file. The queue is per snapshot (branch or
// working copy), so the file's snapshot is the working copy the person is in, else the default branch. Position 1
// means it was waiting and is now next; 0 means nothing was waiting for it (it is being read or already read).
func prioritiseOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.IndexPrioritiseParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	r, err := call.Runtime.Repo(ctx, p.RepoID)
	if err != nil {
		return nil, err
	}
	d, ok := kit.As[kit.SnapshotDeriver](r)
	if !ok {
		return &gen.IndexPrioritiseResult{Position: 0}, nil
	}
	id := r.ID().String()
	snap, err := kit.ResolveScope(ctx, r, gen.Scope{RepoID: id, Kind: gen.ScopeKindWorkingTree})
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			return nil, err
		}
		if snap, err = kit.ResolveScope(ctx, r, gen.Scope{RepoID: id, Kind: gen.ScopeKindDefault}); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return &gen.IndexPrioritiseResult{Position: 0}, nil
			}
			return nil, err
		}
	}
	waiting := d.SnapshotDeriving(snap.Key)
	d.PrioritiseSnapshot(snap.Key)
	if waiting {
		return &gen.IndexPrioritiseResult{Position: 1}, nil
	}
	return &gen.IndexPrioritiseResult{Position: 0}, nil
}
