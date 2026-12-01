package integration

import (
	"context"
	"fmt"

	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/store"
)

// applyRelocations is the small wiring the daemon coordinator will own later: it reads the ledger's change feed
// from cursor, and for every upsert of a "repository" row it reads the repository's current root path from the
// ledger and hands it to update (the index's UpdateRootPath). It returns the cursor to continue from and how many
// repositories it handed over. It re-reads the ledger row rather than trusting the feed row, because the feed says
// only that something changed (S4).
func applyRelocations(ctx context.Context, feed store.ChangeFeed, ledger store.LedgerStore, cursor store.Cursor,
	update func(id repo.RepoID, root string) error,
) (store.Cursor, int, error) {
	handed := 0
	for {
		rows, next, err := feed.Since(ctx, store.Page{Cursor: cursor, Limit: store.MaxLimit})
		if err != nil {
			return cursor, handed, fmt.Errorf("read the ledger feed: %w", err)
		}
		for i := range rows {
			if rows[i].EntityKind != "repository" || rows[i].Op != store.OpUpsert {
				continue
			}
			var id repo.RepoID
			if err := id.UnmarshalText([]byte(rows[i].EntityID)); err != nil {
				return cursor, handed, fmt.Errorf("feed row %d: entity id %q: %w", rows[i].Seq, rows[i].EntityID, err)
			}
			r, err := ledger.Repository(ctx, id)
			if err != nil {
				return cursor, handed, fmt.Errorf("feed row %d: repository %s: %w", rows[i].Seq, id, err)
			}
			if err := update(id, r.RootPath); err != nil {
				return cursor, handed, err
			}
			handed++
		}
		if len(rows) == 0 || next == cursor {
			return next, handed, nil
		}
		cursor = next
	}
}
