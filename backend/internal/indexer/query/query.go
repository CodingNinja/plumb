package query

import (
	"errors"
	"log/slog"

	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/files"
)

// DefaultLimit is the size of a list result when the caller gives no limit; MaxLimit is the most any list returns (S10).
const (
	DefaultLimit = 50
	MaxLimit     = 500
)

// ErrDeps is the error of a New whose Deps lack something the service needs.
var ErrDeps = errors.New("query: invalid deps")

// Deps are what New needs.
type Deps struct {
	// RepoID names the repository the service answers for.
	RepoID repo.RepoID
	// Default is the snapshot a call reads when it names none (the repository's default snapshot).
	Default store.SnapshotKey
	// Files is the opened store bundle of the repository (files.Open).
	Files *files.Files
	// Source reads git objects; it never fetches or writes.
	Source repo.Source
	// Clock gives the time of a call (S14); it is never the as_of of derived data.
	Clock clock.Clock
	// Logger may be nil: it discards.
	Logger *slog.Logger
}

// Service answers the on-demand queries of one repository. It holds no mutable state, so it is safe for concurrent use.
// The API files of this package read the dependencies through s.d.
type Service struct {
	d Deps
}

// New returns a Service. Files, Source and Clock are required; a nil Logger discards.
func New(d Deps) (*Service, error) { //nolint:gocritic // hugeParam: built once per repository.
	switch {
	case d.Files == nil:
		return nil, errors.Join(ErrDeps, errors.New("deps files is nil"))
	case d.Source == nil:
		return nil, errors.Join(ErrDeps, errors.New("deps source is nil"))
	case d.Clock == nil:
		return nil, errors.Join(ErrDeps, errors.New("deps clock is nil"))
	}
	if d.Logger == nil {
		d.Logger = slog.New(slog.DiscardHandler)
	}
	return &Service{d: d}, nil
}

// Bound returns the effective size of a list result for a requested limit: DefaultLimit for a limit of zero or less,
// and never more than MaxLimit (S10).
func Bound(limit int) int {
	switch {
	case limit <= 0:
		return DefaultLimit
	case limit > MaxLimit:
		return MaxLimit
	}
	return limit
}
