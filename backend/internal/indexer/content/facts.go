package content

import (
	"context"
	"fmt"
	"slices"

	"plumb.app/backend/internal/store"
)

// replaceFacts makes the snapshot's stored facts exactly rows, plus the stored facts of the files that could not be
// read this time (their facts are unknown, not gone). It writes only when the facts differ from what is stored, and
// returns the number of facts the snapshot has afterwards.
func (p *Pass) replaceFacts(ctx context.Context, key store.SnapshotKey, rows []store.FactRecord, unavailable map[string]bool) (int, error) {
	var stored []store.FactRecord
	for page := (store.Page{Limit: store.MaxLimit}); ; {
		fs, next, err := p.d.Content.Facts(ctx, key, page)
		if err != nil {
			return 0, fmt.Errorf("content: stored facts of %s: %w", key.ViewID(), err)
		}
		stored = append(stored, fs...)
		if next == "" {
			break
		}
		page.Cursor = next
	}
	for _, f := range stored {
		if unavailable[f.SourcePath] {
			rows = append(rows, f)
		}
	}
	rows = sortFacts(rows)
	if slices.Equal(rows, stored) {
		return len(rows), nil
	}
	err := p.d.Content.Update(ctx, func(tx store.ContentTx) error { return tx.ReplaceFacts(key, rows) })
	if err != nil {
		return 0, fmt.Errorf("content: write facts of %s: %w", key.ViewID(), err)
	}
	return len(rows), nil
}
