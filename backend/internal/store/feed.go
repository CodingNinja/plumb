package store

import (
	"context"
	"time"
)

// Compaction limits of a change feed (APP_DESIGN §7.3.4): rows older than FeedRetention, or beyond the newest
// FeedMaxRowsPerRepo of a repository, are dropped.
const (
	FeedRetention      = 30 * 24 * time.Hour
	FeedMaxRowsPerRepo = 200_000
)

// ChangeFeed reads one database file's change feed (S4), the source of subscriptions, projections and sync
// (AM1 §5.5). A position is a Cursor (S9) that encodes the feed's epoch and a sequence number; the empty cursor
// starts after the last position compaction has passed.
//
// A cursor is expired (ErrCursorExpired; the protocol maps it to sub.reset cursor_expired) when it comes from
// another epoch of the feed (the index gets a new epoch on every rebuild), points past the feed's head, or points
// before rows that compaction has dropped. The caller then refetches its snapshot and starts from Head.
type ChangeFeed interface {
	// Since returns up to page.Limit changes after page.Cursor, oldest first, and the cursor to continue from.
	// The limit is normalised with Page.Normalize (S10). With no new changes it returns none and a cursor at the
	// same position.
	Since(ctx context.Context, page Page) ([]Change, Cursor, error)
	// Head returns the cursor after the newest change.
	Head(ctx context.Context) (Cursor, error)
	// Wait blocks until the feed has a change after cursor or ctx ends. It returns at once if one is already there.
	Wait(ctx context.Context, cursor Cursor) error
	// Compact drops changes older than olderThan and, per repository, all but the newest maxRows (0 or less means
	// FeedMaxRowsPerRepo). Cursors that pointed before a dropped row expire.
	Compact(ctx context.Context, olderThan time.Time, maxRows int) error
}
