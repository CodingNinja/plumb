package store

import (
	"context"
	"errors"
	"slices"
)

// RetentionChoices are the retention periods in days a user may pick for activity history (APP_DESIGN §9.1: 30, 90
// or 365); the default is 90. Exact copies of sent payloads always go after 30 days, whatever is chosen.
var RetentionChoices = []int{30, 90, 365}

// DefaultRetentionDays is the retention of a new activity database.
const DefaultRetentionDays = 90

// ErrInvalidRetention reports a retention outside RetentionChoices.
var ErrInvalidRetention = errors.New("store: retention must be 30, 90 or 365 days")

// ValidRetention reports whether days is one of RetentionChoices.
func ValidRetention(days int) bool { return slices.Contains(RetentionChoices, days) }

// PruneResult says what one Prune removed.
type PruneResult struct {
	// RetentionDays is the retention the run applied.
	RetentionDays int
	// Deleted counts the rows removed from each table, keyed by table name; tables with no expired row are absent.
	Deleted map[string]int64
}

// Total returns the number of rows removed from all tables.
func (r PruneResult) Total() int64 {
	var n int64
	for _, c := range r.Deleted {
		n += c
	}
	return n
}

// ActivityLog is the high-volume telemetry store (activity.sqlite, APP_DESIGN §9.6). It is safe to delete and is
// excluded from backups; this interface holds only its retention (the append and query methods belong to the
// features that write and read telemetry). Writes follow the unit-of-work contract of this package and run on the
// activity file's lane (S31).
type ActivityLog interface {
	// Prune deletes what is older than the retention, as of the store's injected clock (S14): a row exactly as old
	// as the retention is kept. It deletes in bounded batches, each one lane unit, so the lane is never held for
	// long (S10), and may be called at any time; the daily job calls it once a day.
	Prune(ctx context.Context) (PruneResult, error)
	// Retention returns the retention in days: 90 until SetRetention says otherwise.
	Retention(ctx context.Context) (int, error)
	// SetRetention stores a retention of 30, 90 or 365 days; any other value is ErrInvalidRetention. It does not
	// prune; the next Prune applies it.
	SetRetention(ctx context.Context, days int) error
}
