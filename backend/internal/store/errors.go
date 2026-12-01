package store

import "errors"

// Errors every backend returns, wrapped with context; callers test them with errors.Is.
var (
	// ErrNotFound reports that the named record does not exist.
	ErrNotFound = errors.New("store: not found")
	// ErrInvalidCursor reports a cursor this store never issued, or one for a different list.
	ErrInvalidCursor = errors.New("store: invalid cursor")
	// ErrCursorExpired reports a cursor that was valid but can no longer be continued (for example, the data it
	// pointed into was compacted); the caller starts the list again.
	ErrCursorExpired = errors.New("store: cursor expired")
)
