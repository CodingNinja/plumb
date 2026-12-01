package snapshots

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/store"
)

// want is the state a snapshot should have after a Sync. Generation and the times are the builder's to set.
type want struct {
	snap  store.Snapshot
	files []store.SnapshotFile // sorted by path
}

// reconcile makes the stored snapshot equal to w and writes only the difference: the snapshot row if one of its
// fields moved (generation +1), the rows that are new or differ, and the deletion of rows that are gone. A snapshot
// that already equals w writes nothing and keeps its generation.
func (b *Builder) reconcile(ctx context.Context, w *want, existing *store.Snapshot) error {
	key := w.snap.Key
	var stored []store.SnapshotFile
	if existing != nil {
		var err error
		stored, err = listAll(func(p store.Page) ([]store.SnapshotFile, store.Cursor, error) {
			return b.d.Overlays.OverlayRows(ctx, key, p)
		})
		if err != nil {
			return fmt.Errorf("snapshots: stored rows of %s: %w", key.ViewID(), err)
		}
	}
	put, del := diffRows(stored, w.files)
	fieldsMoved := existing == nil || fieldsDiffer(existing, &w.snap)
	if !fieldsMoved && len(put) == 0 && len(del) == 0 {
		return nil
	}
	now := b.clock.Now()
	snap := w.snap
	snap.State = store.SnapshotReady
	snap.IndexedAt = now
	snap.LastUsedAt = now
	snap.Generation = 1
	if existing != nil {
		snap.Generation = existing.Generation + 1
		snap.LastUsedAt = existing.LastUsedAt
	}
	if err := b.d.Index.Update(ctx, func(tx store.IndexTx) error { return tx.UpsertSnapshot(snap) }); err != nil {
		return fmt.Errorf("snapshots: snapshot %s: %w", key.ViewID(), err)
	}
	for chunk := range slices.Chunk(put, store.IndexUnitRows) {
		if err := b.d.Index.Update(ctx, func(tx store.IndexTx) error {
			return tx.PutSnapshotFiles(key, slices.Values(chunk))
		}); err != nil {
			return fmt.Errorf("snapshots: rows of %s: %w", key.ViewID(), err)
		}
	}
	for chunk := range slices.Chunk(del, store.IndexUnitRows) {
		if err := b.d.Index.Update(ctx, func(tx store.IndexTx) error {
			return tx.DeleteSnapshotFiles(key, slices.Values(chunk))
		}); err != nil {
			return fmt.Errorf("snapshots: delete rows of %s: %w", key.ViewID(), err)
		}
	}
	return nil
}

// diffRows returns the wanted rows that are new or differ from the stored ones, and the stored paths that are not
// wanted any more. Both inputs are sorted by path.
func diffRows(stored, wanted []store.SnapshotFile) (put []store.SnapshotFile, del []core.RepoPath) {
	have := make(map[core.RepoPath]*store.SnapshotFile, len(stored))
	for i := range stored {
		have[stored[i].Path] = &stored[i]
	}
	for i := range wanted {
		f := &wanted[i]
		if h, ok := have[f.Path]; !ok || !sameFile(h, f) {
			put = append(put, *f)
		}
		delete(have, f.Path)
	}
	for p := range have {
		del = append(del, p)
	}
	slices.SortFunc(del, func(a, c core.RepoPath) int { return strings.Compare(a.String(), c.String()) })
	return put, del
}

func sameFile(a, b *store.SnapshotFile) bool {
	return a.Path == b.Path && a.Content == b.Content && a.Status == b.Status && a.Kind == b.Kind &&
		a.Language == b.Language && a.Adapter == b.Adapter && a.IgnoredUntracked == b.IgnoredUntracked &&
		a.Availability == b.Availability && sameInt64(a.Size, b.Size)
}

func sameInt64(a, b *int64) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func sameInt(a, b *int) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func fieldsDiffer(have, want *store.Snapshot) bool {
	sameBase := have.Base == want.Base || (have.Base != nil && want.Base != nil && *have.Base == *want.Base)
	return have.Tip != want.Tip || !sameBase || have.MergeBase != want.MergeBase ||
		have.IncludesUncommitted != want.IncludesUncommitted || have.Default != want.Default ||
		have.MergedIntoDefault != want.MergedIntoDefault || !sameInt(have.Ahead, want.Ahead) ||
		!sameInt(have.Behind, want.Behind) || have.State != store.SnapshotReady
}

// deleteSnapshot evicts a snapshot and forgets what the builder knew about it.
func (b *Builder) deleteSnapshot(ctx context.Context, key store.SnapshotKey) error {
	err := b.d.Overlays.Update(ctx, func(tx store.OverlayTx) error { return tx.DeleteSnapshot(key) })
	if err != nil {
		return fmt.Errorf("snapshots: evict %s: %w", key.ViewID(), err)
	}
	delete(b.builtAgainst, key)
	return nil
}
