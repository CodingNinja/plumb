package findings

import (
	"context"
	"strings"

	"plumb.app/backend/internal/engines/attention"
	"plumb.app/backend/internal/store"
)

// heldByQuietStart is the set of finding fingerprints the attention engine held back from Today during the
// repository's quiet start (APP_DESIGN 4.5.3: "184 findings are waiting in Findings"): its finding items whose payload
// carries held_by_quiet_start. One paged read of the snapshot's attention items; empty outside the quiet start, since
// the engine marks nothing held then. Not measured on a large repository.
func heldByQuietStart(ctx context.Context, fr store.FindingReader, key store.SnapshotKey) (map[string]bool, error) {
	held := map[string]bool{}
	for page := (store.Page{Limit: store.MaxLimit}); ; {
		items, next, err := fr.AttentionItems(ctx, key, page)
		if err != nil {
			return nil, err
		}
		for i := range items {
			if items[i].Kind == attention.KindFinding && attention.IsHeld(items[i].Payload) {
				held[strings.TrimPrefix(items[i].ItemKey, findingKeyPrefix)] = true
			}
		}
		if next == "" {
			return held, nil
		}
		page.Cursor = next
	}
}
