package claims

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

const (
	overlaysDefault, overlaysMax = 500, 1000
	docUIDField                  = "doc_uid"
)

// overlaysOp is documents.overlays: the pins of every registered kit.OverlayProvider (claims, findings) over one
// document's content, sorted by position, a page at a time. The reader asks for this op for every document it
// opens; a document with nothing to pin answers an empty list.
func overlaysOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.DocumentsOverlaysParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	r, snap, err := call.Scope(ctx, p.Scope)
	if err != nil {
		return nil, err
	}
	page, err := call.Page(p.Cursor, p.Limit)
	if err != nil {
		return nil, err
	}
	offset, err := strconv.Atoi(string(page.Cursor))
	if page.Cursor != "" && (err != nil || offset < 0) {
		return nil, fmt.Errorf("%w: cursor", store.ErrInvalidCursor)
	}
	uid, err := core.ParseDocUID(p.DocUID)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", gen.ErrInvalidParams, docUIDField, err)
	}
	rec, err := docIn(ctx, r, &snap, uid)
	if err != nil {
		return nil, err
	}
	res := &gen.DocumentOverlays{DocUID: p.DocUID, ContentOid: rec.Content.String(), Overlays: []gen.ReaderOverlay{}}
	if res.Meta, err = kit.MetaOf(ctx, r, &snap); err != nil {
		return nil, err
	}
	var all []gen.ReaderOverlay
	if !rec.Content.IsZero() {
		for _, prov := range kit.All[kit.OverlayProvider](call.Catalogue) {
			pins, err := allPages(func(pg store.Page) ([]gen.ReaderOverlay, store.Cursor, error) {
				return prov.Overlays(ctx, r, snap, uid, rec.Content, pg)
			})
			if err != nil {
				return nil, fmt.Errorf("overlay provider %s: %w", prov.Key().ID, err)
			}
			all = append(all, pins...)
		}
	}
	rank := map[gen.OverlayKind]int{gen.OverlayKindClaim: 0, gen.OverlayKindFinding: 1, gen.OverlayKindReference: 2}
	slices.SortStableFunc(all, func(a, b gen.ReaderOverlay) int {
		if a.Range.StartOffset != b.Range.StartOffset {
			return int(a.Range.StartOffset - b.Range.StartOffset)
		}
		return rank[a.OverlayKind] - rank[b.OverlayKind]
	})
	if offset > len(all) {
		return nil, fmt.Errorf("%w: cursor is beyond the end of the overlays", store.ErrInvalidCursor)
	}
	end := min(offset+page.Limit, len(all))
	res.Overlays = append(res.Overlays, all[offset:end]...)
	if end < len(all) {
		res.NextCursor = call.Next(store.Cursor(strconv.Itoa(end)))
	}
	return res, nil
}
