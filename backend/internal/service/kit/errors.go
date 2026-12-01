package kit

import (
	"context"
	"errors"
	"log/slog"

	"plumb.app/backend/internal/protocol/dispatch"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/store"
)

// Errors the runtime and the areas return, wrapped with context; MapError turns them into catalogue plumb_codes.
var (
	// ErrRepoMissing: the repository is not registered, or its folder is offline or gone.
	ErrRepoMissing = errors.New("service: repository missing")
	// ErrBlobUnavailable: the object is not available locally (a partial clone never fetched it, a dataless file).
	ErrBlobUnavailable = errors.New("service: blob unavailable")
	// ErrScopeCommitUnsupported: scope kind commit (view at a commit) is not served yet.
	ErrScopeCommitUnsupported = errors.New("service: scope kind commit is not supported yet")
	// ErrNeedsUpgrade: the repository's saved results must be rebuilt before it can do this (repos.upgradeIndex).
	ErrNeedsUpgrade = errors.New("service: the repository's saved results need rebuilding first")
	// ErrNoUpgradeNeeded: the repository's saved results are current, so there is nothing to rebuild.
	ErrNoUpgradeNeeded = errors.New("service: the repository's saved results are up to date")
	// ErrNewerVersion: the repository's saved results were made by a newer version of Plumb; update Plumb.
	ErrNewerVersion = errors.New("service: the repository was read by a newer version of Plumb")
)

// MapError turns a handler's error into what the dispatcher sends. Errors the dispatcher already maps (an
// *gen.RPCError, gen.ErrInvalidParams, dispatch.ErrForbidden, context cancellation and deadlines) pass through.
// Anything unknown is logged with its cause and answered as unavailable without it: a cause never reaches the
// client's message.
func MapError(ctx context.Context, log *slog.Logger, err error) error {
	if err == nil {
		return nil
	}
	var rpcErr *gen.RPCError
	switch {
	case errors.As(err, &rpcErr), errors.Is(err, gen.ErrInvalidParams), errors.Is(err, dispatch.ErrForbidden),
		errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return err
	case errors.Is(err, ErrScopeCommitUnsupported):
		return invalidParams("scope.commit_unsupported", "scope kind commit is not supported yet", "scope.kind")
	case errors.Is(err, store.ErrInvalidCursor):
		return invalidParams("cursor.invalid", "the cursor was not issued for this request", "cursor")
	case errors.Is(err, store.ErrNotFound):
		return gen.NewApplicationError(gen.PlumbCodeNotFound, "error.not_found", "not found", false, nil)
	case errors.Is(err, store.ErrCursorExpired):
		return gen.NewApplicationError(gen.PlumbCodeStaleSnapshot, "error.stale_snapshot",
			"the data changed since the cursor was issued; start the list again", false, nil)
	case errors.Is(err, ErrRepoMissing):
		return gen.NewApplicationError(gen.PlumbCodeRepoMissing, "error.repo_missing",
			"the repository is not registered or its folder is not available", false, nil)
	case errors.Is(err, ErrNeedsUpgrade):
		return gen.NewApplicationError(gen.PlumbCodeConflict, "error.index_needs_upgrade",
			"this project was read by an older version of Plumb; rebuild it first", false, nil)
	case errors.Is(err, ErrNoUpgradeNeeded):
		return gen.NewApplicationError(gen.PlumbCodeConflict, "error.index_no_upgrade_needed",
			"this project's results are up to date", false, nil)
	case errors.Is(err, ErrNewerVersion):
		return gen.NewApplicationError(gen.PlumbCodeConflict, "error.index_newer_version",
			"this project was read by a newer version of Plumb; update Plumb", false, nil)
	case errors.Is(err, ErrBlobUnavailable):
		return gen.NewApplicationError(gen.PlumbCodeBlobUnavailable, "error.blob_unavailable",
			"the content is not available on this machine", true, nil)
	}
	log.ErrorContext(ctx, "service op failed", slog.Any("error", err))
	return gen.NewApplicationError(gen.PlumbCodeUnavailable, "error.unavailable", "the service could not answer", true, nil)
}

// invalidParams is a -32602 error with a specific message_key; details.path names the member.
func invalidParams(messageKey, message, path string) *gen.RPCError {
	return &gen.RPCError{
		Code:    int64(gen.ErrorCodeInvalidParams),
		Message: message,
		Data: &gen.ErrorData{
			PlumbCode: gen.PlumbCodeInvalidParams, MessageKey: messageKey, Details: map[string]string{"path": path},
		},
	}
}
