package reattach

import (
	"context"
	"errors"
	"fmt"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/store"
)

// CaptureAnchors writes, for each uid, an anchor of the document as the default snapshot shows it now: path,
// content oid, normalized_sha256 and the 16-value MinHash prefix (all zero when the content has no signature).
// Judgment writers call it whenever they write a ledger row for a document (§9.1.2). Every anchor of one call
// carries the same captured_at (Deps.Now); a repeat with the same values is a no-op. A uid the default snapshot
// does not show fails with store.ErrNotFound, and nothing is captured for it.
func (p *Pass) CaptureAnchors(ctx context.Context, uids ...core.DocUID) error {
	if len(uids) == 0 {
		return nil
	}
	snap, err := p.defaultSnapshot(ctx)
	if err != nil {
		return err
	}
	at := p.d.Now().UTC()
	anchors := make([]store.Anchor, 0, len(uids))
	for _, uid := range uids {
		a, err := p.anchorOf(ctx, snap.Key, uid)
		if err != nil {
			return err
		}
		a.CapturedAt = at
		anchors = append(anchors, a)
	}
	for i := range anchors {
		if err := p.d.Ledger.CaptureAnchor(ctx, p.d.RepoID, &anchors[i]); err != nil {
			return fmt.Errorf("reattach: capture anchor of %s: %w", anchors[i].Doc, err)
		}
	}
	return nil
}

func (p *Pass) anchorOf(ctx context.Context, key store.SnapshotKey, uid core.DocUID) (store.Anchor, error) {
	d, err := p.d.Docs.Document(ctx, uid)
	if err != nil {
		return store.Anchor{}, fmt.Errorf("reattach: document %s: %w", uid, err)
	}
	// A document's current path is the one nothing has taken away; an uncommitted document has no stored path
	// and lives at its origin path.
	path := d.OriginPath
	for i := range d.Paths {
		if d.Paths[i].To.IsZero() {
			path = d.Paths[i].Path
		}
	}
	row, err := p.d.Docs.DocumentAt(ctx, key, path)
	if err != nil || row.Doc != uid || row.Content.IsZero() {
		if err == nil {
			err = store.ErrNotFound
		}
		return store.Anchor{}, fmt.Errorf("reattach: %s is not shown at %s by the default snapshot: %w", uid, path, err)
	}
	a := store.Anchor{Doc: uid, Path: path, ContentOID: row.Content, MinHash: make([]uint32, store.AnchorMinHashValues)}
	c, err := p.d.Content.Content(ctx, row.Content)
	switch {
	case err == nil:
		a.NormalizedSHA256 = c.NormalizedSHA256
		if pre := store.AnchorPrefix(c.MinHash); pre != nil {
			a.MinHash = pre
		}
	case errors.Is(err, store.ErrNotFound):
		return store.Anchor{}, fmt.Errorf("reattach: content %s of %s is not extracted yet: %w", row.Content, uid, err)
	default:
		return store.Anchor{}, fmt.Errorf("reattach: content %s: %w", row.Content, err)
	}
	return a, nil
}
