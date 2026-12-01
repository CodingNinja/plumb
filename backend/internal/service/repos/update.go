package repos

import (
	"context"
	"errors"

	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
)

// Renamer is the runtime that can rename a repository (the daemon). A runtime without it answers unavailable.
type Renamer interface {
	// RenameRepo stores the name Plumb shows for the repository (repo.CleanDisplayName decides what is kept) and
	// answers the repository with its new name. The folder is never renamed.
	RenameRepo(ctx context.Context, repoID, name string) (kit.Repo, error)
}

// updateOp changes what the person may change about a repository (today its name). Every field is optional, so a
// later field needs no new op; the row it answers is also published on the repos topic, so the sidebar, scope pill,
// jump bar and menu bar follow.
func updateOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.ReposUpdateParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	bind(call.Catalogue)
	r, err := call.Runtime.Repo(ctx, p.RepoID)
	if err != nil {
		return nil, err
	}
	if p.Name != "" {
		rn, ok := kit.As[Renamer](call.Runtime)
		if !ok {
			return nil, gen.NewApplicationError(gen.PlumbCodeUnavailable, "error.unavailable",
				"this Plumb cannot rename repositories", false, nil)
		}
		if r, err = rn.RenameRepo(ctx, p.RepoID, p.Name); err != nil {
			if ne := NameError(err); ne != err {
				return nil, ne
			}
			return nil, err
		}
	}
	var cp confidentialParam
	if err := decode(&cp); err == nil && cp.Confidential != nil {
		cs, ok := kit.As[ConfidentialSetter](call.Runtime)
		if !ok {
			return nil, gen.NewApplicationError(gen.PlumbCodeUnavailable, "error.unavailable",
				"this Plumb cannot mark repositories confidential", false, nil)
		}
		if r, err = cs.SetConfidential(ctx, p.RepoID, *cp.Confidential); err != nil {
			return nil, err
		}
	}
	row, _, err := rowOf(ctx, r, counters(call.Runtime))
	if err != nil {
		return nil, err
	}
	call.Runtime.Events().Publish(ctx, kit.Event{
		Topic: gen.TopicRepos, Key: p.RepoID, Kind: gen.EventKindRepoUpdatedV1, Data: &row,
	})
	return &row, nil
}

// NameError turns repo.CleanDisplayName's refusals into the plain invalid-params answer clients show; any other
// error comes back as it is. The demo answers with it too.
func NameError(err error) error {
	var key, msg string
	switch {
	case errors.Is(err, repo.ErrDisplayNameEmpty):
		key, msg = "error.repos.update.name_empty", "A repository's name can't be empty."
	case errors.Is(err, repo.ErrDisplayNameTooLong):
		key, msg = "error.repos.update.name_too_long", "A repository's name can be at most 100 characters."
	default:
		return err
	}
	return &gen.RPCError{
		Code: int64(gen.ErrorCodeInvalidParams), Message: msg,
		Data: &gen.ErrorData{PlumbCode: gen.PlumbCodeInvalidParams, MessageKey: key, Details: map[string]string{"path": "name"}},
	}
}
