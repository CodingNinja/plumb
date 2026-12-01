package index

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strconv"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/store"
)

// EffectiveLinkResolutions reads link resolutions through an overlay (§10.2, depth ≤ 1): a content's resolutions in
// an overlay are the overlay's own rows when it holds any for that content, else its base's. The base's rows count
// only for contents the links pass resolves in the overlay: those of its effective knowledge files (snapshot_files,
// not snapshot_documents, which can list a document at a path the overlay tombstones). The links pass stores in an overlay only what differs from the
// base (decisions/lead-77-overlay-derive-reuse.md), so this is what a full computation of the overlay gives. On a
// full snapshot it reads exactly what LinkResolutions does.
//
// It is the reader for consumers of resolutions (derive engines, the service layer). The links pass itself reads
// LinkResolutions, which shows only the rows written for the snapshot.
type EffectiveLinkResolutions struct{ l *LinkResolutions }

var _ store.LinkResolutionReader = (*EffectiveLinkResolutions)(nil)

// Effective returns the read-through reader over l.
func (l *LinkResolutions) Effective() *EffectiveLinkResolutions {
	return &EffectiveLinkResolutions{l: l}
}

// overlay returns the snapshot of key and, for an overlay, its base's id (0 for a full snapshot).
func (e *EffectiveLinkResolutions) overlay(ctx context.Context, key store.SnapshotKey) (readSnap, int64, error) {
	s, err := readSnapshot(ctx, e.l.db, e.l.repo, key)
	if err != nil {
		return s, 0, err
	}
	if s.baseHasBase {
		return s, 0, fmt.Errorf("%w: %s", store.ErrOverlayDepth, entityID(key))
	}
	if !s.base.Valid {
		return s, 0, nil
	}
	return s, s.base.Int64, nil
}

// ResolutionsFor implements store.LinkResolutionReader: the overlay's rows for the content if it holds any, else the
// base's. The caller names a content the snapshot shows.
func (e *EffectiveLinkResolutions) ResolutionsFor(ctx context.Context, key store.SnapshotKey, content core.ContentOID,
	p store.Page,
) ([]store.LinkResolution, store.Cursor, error) {
	cur, err := decodeCursor(p.Cursor, listResolutionsFor, 1)
	if err != nil {
		return nil, "", err
	}
	after := -1
	if cur != nil {
		if after, err = strconv.Atoi(cur[0]); err != nil || after < 0 {
			return nil, "", fmt.Errorf("%w: %q", store.ErrInvalidCursor, string(p.Cursor))
		}
	}
	s, base, err := e.overlay(ctx, key)
	if err != nil {
		return nil, "", err
	}
	id := s.id
	if base != 0 {
		var own int
		if err := e.l.db.Readers().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM link_resolutions r
				JOIN links l ON l.id = r.link_id JOIN contents c ON c.id = l.content_id
				WHERE r.snapshot_id = ? AND c.content_oid = ?)`, s.id, content.String()).Scan(&own); err != nil {
			return nil, "", err
		}
		if own == 0 {
			var shown int
			if err := e.l.db.Readers().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM contents c
					WHERE c.content_oid = ?3 AND `+shownIn+`)`, s.id, base, content.String()).Scan(&shown); err != nil {
				return nil, "", err
			}
			if shown == 0 {
				return nil, "", nil // the overlay does not show it: the links pass resolves nothing for it
			}
			id = base
		}
	}
	return e.l.resolutionsFor(ctx, id, content, after, p)
}

// shownIn holds when overlay ?1 (base ?2) shows content c as a knowledge file: in one of its own rows, or in a base
// row at a path the overlay does not name. It is the set the links pass resolves (the effective files).
const shownIn = `(EXISTS (SELECT 1 FROM snapshot_files f WHERE f.snapshot_id = ?1 AND f.content_oid = c.content_oid
		AND f.status != 'tombstone' AND f.file_kind = 'knowledge' AND f.is_ignored_untracked = 0)
	OR EXISTS (SELECT 1 FROM snapshot_files b WHERE b.snapshot_id = ?2 AND b.content_oid = c.content_oid
		AND b.status != 'tombstone' AND b.file_kind = 'knowledge' AND b.is_ignored_untracked = 0
		AND NOT EXISTS (SELECT 1 FROM snapshot_files o WHERE o.snapshot_id = ?1 AND o.path = b.path)))`

// inheritedFrom is the condition under which a base row (alias r, its link l, its content c) shows in overlay ?1:
// the overlay shows the content and holds no resolution of its own for it.
const inheritedFrom = shownIn + ` AND NOT EXISTS (SELECT 1 FROM link_resolutions o JOIN links ol ON ol.id = o.link_id
		WHERE o.snapshot_id = ?1 AND ol.content_id = c.id)`

// Resolutions implements store.LinkResolutionReader: the overlay's own rows, then (merged in order) the base's rows
// of the contents it shows (shownIn) and does not hold.
func (e *EffectiveLinkResolutions) Resolutions(ctx context.Context, key store.SnapshotKey, p store.Page) ([]store.LinkResolution, store.Cursor, error) {
	s, base, err := e.overlay(ctx, key)
	if err != nil {
		return nil, "", err
	}
	if base == 0 {
		return e.l.Resolutions(ctx, key, p)
	}
	cur, err := decodeCursor(p.Cursor, listResolutions, 2)
	if err != nil {
		return nil, "", err
	}
	afterOID, after := "", -1
	if cur != nil {
		if after, err = strconv.Atoi(cur[1]); err != nil || after < 0 {
			return nil, "", fmt.Errorf("%w: %q", store.ErrInvalidCursor, string(p.Cursor))
		}
		afterOID = cur[0]
	}
	afterID := int64(0)
	if cur != nil {
		switch err := e.l.db.Readers().QueryRowContext(ctx, `SELECT l.id FROM links l JOIN contents c ON c.id = l.content_id
			WHERE c.content_oid = ? ORDER BY l.id LIMIT 1 OFFSET ?`, afterOID, after).Scan(&afterID); {
		case errors.Is(err, sql.ErrNoRows):
			afterID = math.MaxInt64
		case err != nil:
			return nil, "", err
		}
	}
	const cols = `c.content_oid AS oid, c.id AS cid, l.id AS lid, r.status AS status, r.target_doc_id AS doc,
		r.target_file_path AS file, r.target_symbol_key AS symbol, r.candidates AS candidates, r.renamed_to AS renamed
		FROM link_resolutions r JOIN links l ON l.id = r.link_id JOIN contents c ON c.id = l.content_id`
	const past = `c.content_oid >= ?3 AND (c.content_oid > ?3 OR l.id > ?4)`
	return pageOn(ctx, e.l.db.Readers(), p, `SELECT oid, (SELECT count(*) FROM links k WHERE k.content_id = cid
			AND k.id < lid), status, doc, file, symbol, candidates, renamed
		FROM (SELECT `+cols+` WHERE r.snapshot_id = ?1 AND `+past+`
			UNION ALL
			SELECT `+cols+` WHERE r.snapshot_id = ?2 AND `+past+` AND `+inheritedFrom+`
			ORDER BY oid, lid LIMIT ?5) ORDER BY oid, lid`, []any{s.id, base, afterOID, afterID},
		func(r *sql.Rows) (store.LinkResolution, []string, error) {
			x, err := scanResolution(r)
			return x, []string{x.Link.ContentOID.String(), strconv.Itoa(x.Link.Ordinal)}, err
		}, func(last []string) store.Cursor { return encodeCursor(listResolutions, last...) })
}

// InboundSources implements store.LinkResolutionReader: the sources among the overlay's own rows and among the
// base's rows it inherits.
func (e *EffectiveLinkResolutions) InboundSources(ctx context.Context, key store.SnapshotKey, path string,
	p store.Page,
) ([]core.ContentOID, store.Cursor, error) {
	s, base, err := e.overlay(ctx, key)
	if err != nil {
		return nil, "", err
	}
	if base == 0 {
		return e.l.InboundSources(ctx, key, path, p)
	}
	cur, err := decodeCursor(p.Cursor, listInbound, 1)
	if err != nil {
		return nil, "", err
	}
	after := ""
	if cur != nil {
		after = cur[0]
	}
	const from = `FROM link_resolutions r JOIN links l ON l.id = r.link_id JOIN contents c ON c.id = l.content_id`
	return pageOn(ctx, e.l.db.Readers(), p, `SELECT DISTINCT oid FROM (
			SELECT c.content_oid AS oid `+from+` WHERE r.snapshot_id = ?1 AND r.target_file_path = ?3 COLLATE NOCASE
			UNION ALL
			SELECT c.content_oid AS oid `+from+` WHERE r.snapshot_id = ?2 AND r.target_file_path = ?3 COLLATE NOCASE
				AND `+inheritedFrom+`)
		WHERE oid > ?4 ORDER BY oid LIMIT ?5`, []any{s.id, base, path, after},
		func(r *sql.Rows) (core.ContentOID, []string, error) {
			var oid string
			if err := r.Scan(&oid); err != nil {
				return core.ContentOID{}, nil, err
			}
			o, err := core.ParseContentOID(oid)
			return o, []string{oid}, err
		}, func(last []string) store.Cursor { return encodeCursor(listInbound, last...) })
}
