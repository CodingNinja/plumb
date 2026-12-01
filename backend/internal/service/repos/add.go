package repos

import (
	"context"
	"errors"
	"os"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
)

// Adder is what the runtime offers repos.add (the daemon implements it).
type Adder interface {
	// AddRepo registers the repository or folder at the absolute path and starts reading it. The registration is
	// kept across restarts. It reports whether the folder was registered before.
	AddRepo(ctx context.Context, path string) (repoID, root string, alreadyAdded bool, err error)
}

// addOp registers a repository. The answer says plainly when nothing changed (the folder was added before).
func addOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.ReposAddParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	a, ok := kit.As[Adder](call.Runtime)
	if !ok {
		return nil, gen.NewApplicationError(gen.PlumbCodeUnavailable, "error.unavailable",
			"this Plumb cannot add repositories", false, nil)
	}
	id, root, already, err := a.AddRepo(ctx, p.Path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) || isNotAFolder(err) {
			return nil, &gen.RPCError{
				Code: int64(gen.ErrorCodeInvalidParams), Message: "That folder doesn't exist, or isn't a folder: " + p.Path,
				Data: &gen.ErrorData{PlumbCode: gen.PlumbCodeInvalidParams, MessageKey: "error.repos.add.not_a_folder",
					Details: map[string]string{"path": "path"}},
			}
		}
		return nil, err
	}
	return &gen.RepoAddResult{RepoID: id, RootPath: root, AlreadyAdded: already}, nil
}

// isNotAFolder matches the daemon's "not an existing folder" refusal without importing the daemon.
func isNotAFolder(err error) bool {
	type folderErr interface{ NotAFolder() bool }
	var f folderErr
	return errors.As(err, &f) && f.NotAFolder()
}
