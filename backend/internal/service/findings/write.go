package findings

import (
	"context"
	"errors"
	"fmt"

	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/protocol/dispatch"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// L2Refresher is implemented by a repository whose L2 output can be refreshed after a judgment (the daemon's
// RepoRuntime.RefreshL2, which runs M4's derive L2). A repository without it is skipped.
type L2Refresher interface {
	RefreshL2(ctx context.Context) (jobID string, err error)
}

// humanActor is the store actor of a user principal. Any other principal kind is forbidden: only a human judges.
func humanActor(p *gen.Principal) (actor.Actor, error) {
	if p == nil || p.Kind != gen.PrincipalKindUser {
		return actor.Actor{}, fmt.Errorf("%w: only a user changes truth", dispatch.ErrForbidden)
	}
	return actor.Actor{Org: actor.OrgID(p.OrgID), Subject: actor.SubjectID(p.SubjectID), Kind: actor.Human}, nil
}

// judgments is the runtime's JudgmentStore.
func judgments(rt kit.Runtime) (store.JudgmentStore, error) {
	js, ok := kit.As[store.JudgmentStore](rt.Ledger())
	if !ok {
		return nil, fmt.Errorf("%w: the ledger is not a JudgmentStore", errNoEngineStores)
	}
	return js, nil
}

// refresh asks the repository to catch its L2 output up with the judgment just written. The judgment is stored: a
// hook that cannot run is logged, not an error of the write.
func refresh(ctx context.Context, call *kit.Call, r kit.Repo) {
	h, ok := kit.As[L2Refresher](r)
	if !ok {
		return
	}
	if _, err := h.RefreshL2(ctx); err != nil {
		call.Log.WarnContext(ctx, "findings: L2 refresh not queued", "repo", r.ID().String(), "err", err)
	}
}

// storeError maps the judgment store's errors that kit.MapError does not know.
func storeError(err error) error {
	switch {
	case errors.Is(err, store.ErrConflict):
		return gen.NewApplicationError(gen.PlumbCodeConflict, "error.judgment_conflict",
			"a later judgment changed what this one wrote", false, nil)
	case errors.Is(err, store.ErrActorNotAllowed):
		return fmt.Errorf("%w: %w", dispatch.ErrForbidden, err)
	case errors.Is(err, store.ErrInvalidJudgment):
		return fmt.Errorf("%w: %w", gen.ErrInvalidParams, err)
	}
	return err
}
