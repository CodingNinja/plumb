package judge

import (
	"context"
	"errors"
	"fmt"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/protocol/dispatch"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

const version = "1"

// Contributions are the constructors service.Register takes: the judgment writes (annotate, refute, undo) and the
// decision watch switch (dw-01).
func Contributions() []func() kit.Contribution {
	op := func(method string, h kit.Handler) func() kit.Contribution {
		return func() kit.Contribution {
			return kit.Op{Pack: kit.CorePack, Version: version, Method: method, Handler: h, Limits: kit.Limits{Default: 1, Max: 1}}
		}
	}
	return []func() kit.Contribution{
		op(gen.MethodDocumentsAnnotate, annotateOp),
		op(gen.MethodRefutationsRecord, refutationOp),
		op(gen.MethodJudgmentsUndo, undoOp),
		op(gen.MethodDecisionsSetWatch, setWatchOp),
	}
}

// L2Refresher is implemented by a repository whose L2 output can be refreshed after a judgment (the daemon's
// RepoRuntime.RefreshL2). A repository without it is skipped.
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
func judgments(call *kit.Call) (store.JudgmentStore, error) {
	js, ok := kit.As[store.JudgmentStore](call.Runtime.Ledger())
	if !ok {
		return nil, errors.New("judge: the runtime's ledger is not a JudgmentStore")
	}
	return js, nil
}

// storeError maps the judgment store's errors that MapError does not know.
func storeError(err error) error {
	switch {
	case errors.Is(err, store.ErrConflict):
		return gen.NewApplicationError(gen.PlumbCodeConflict, "error.judgment_conflict",
			"a later judgment changed what this one wrote, or it was already undone", false, nil)
	case errors.Is(err, store.ErrActorNotAllowed):
		return fmt.Errorf("%w: %w", dispatch.ErrForbidden, err)
	case errors.Is(err, store.ErrInvalidJudgment):
		return fmt.Errorf("%w: %w", gen.ErrInvalidParams, err)
	}
	return err
}

// refresh pokes the repository's L2 hook. The judgment is already written: a hook that cannot run is logged, not
// an error of the write.
func refresh(ctx context.Context, call *kit.Call, r kit.Repo) {
	h, ok := kit.As[L2Refresher](r)
	if !ok {
		return
	}
	if _, err := h.RefreshL2(ctx); err != nil {
		call.Log.WarnContext(ctx, "judge: L2 refresh not queued", "repo", r.ID().String(), "err", err)
	}
}

// parseDoc parses a doc_uid; a malformed one is invalid_params.
func parseDoc(field, s string) (core.DocUID, error) {
	uid, err := core.ParseDocUID(s)
	if err != nil {
		return core.DocUID{}, fmt.Errorf("%w: %s: %w", gen.ErrInvalidParams, field, err)
	}
	return uid, nil
}

// inDefaultSnapshot checks that the default snapshot of r holds the document uid: a stale or invented uid is
// not_found, not a row in the ledger.
func inDefaultSnapshot(ctx context.Context, call *kit.Call, r kit.Repo, uid core.DocUID) error {
	_, snap, err := call.Scope(ctx, gen.Scope{RepoID: r.ID().String(), Kind: gen.ScopeKindDefault})
	if err != nil {
		return err
	}
	docs := r.Readers().Documents
	rec, err := docs.Document(ctx, uid)
	if err != nil {
		return err
	}
	for _, p := range rec.Paths {
		at, err := docs.DocumentAt(ctx, snap.Key, p.Path)
		switch {
		case errors.Is(err, store.ErrNotFound):
			continue
		case err != nil:
			return err
		case at.Doc == uid:
			return nil
		}
	}
	return fmt.Errorf("%w: document %s is not in the default snapshot", store.ErrNotFound, uid)
}

// repoOfDoc finds the repository a document write targets: _meta.repo_id when given, else the one registered
// repository whose index holds uid.
func repoOfDoc(ctx context.Context, call *kit.Call, metaRepo string, uid core.DocUID) (kit.Repo, error) {
	if metaRepo != "" {
		return call.Runtime.Repo(ctx, metaRepo)
	}
	for page := (store.Page{}).Normalize(); ; {
		repos, next, err := call.Runtime.Repos(ctx, page)
		if err != nil {
			return nil, err
		}
		for _, r := range repos {
			switch _, err := r.Readers().Documents.Document(ctx, uid); {
			case err == nil:
				return r, nil
			case !errors.Is(err, store.ErrNotFound):
				return nil, err
			}
		}
		if next == "" {
			return nil, fmt.Errorf("%w: document %s", store.ErrNotFound, uid)
		}
		page.Cursor = next
	}
}

// result builds the JudgmentResult of one write.
func result(id ids.ID, applied ...gen.AppliedJudgment) *gen.JudgmentResult {
	return &gen.JudgmentResult{JudgmentID: id.String(), Applied: applied}
}
