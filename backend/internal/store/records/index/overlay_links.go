package index

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
)

// EntityLinkResolutions is the feed entity of one content's link resolutions in one snapshot (S4): the entity id is
// the content oid and the view the snapshot's.
const EntityLinkResolutions = "link_resolutions"

// Cursor lists of the link resolution store.
const (
	listResolutions    = "link_resolutions"
	listResolutionsFor = "link_resolutions_for"
	listInbound        = "link_inbound"
)

// LinkResolutions is the SQLite implementation of store.LinkResolutionWriter and store.LinkResolutionReader for one
// repository's index.
type LinkResolutions struct {
	db   *infra.DB
	repo string
}

var (
	_ store.LinkResolutionWriter = (*LinkResolutions)(nil)
	_ store.LinkResolutionReader = (*LinkResolutions)(nil)
)

// NewLinkResolutions returns the link resolution store of repository repoID on db, which must be an opened index
// database with a writer lane; a read-only DB serves only the reader side.
func NewLinkResolutions(db *infra.DB, repoID string) (*LinkResolutions, error) {
	if db == nil || db.Kind() != infra.KindIndex {
		return nil, errors.New("index: need an open index database")
	}
	if repoID == "" {
		return nil, errors.New("index: need a repository id")
	}
	return &LinkResolutions{db: db, repo: repoID}, nil
}

type linkRecorder struct{ stepRecorder }

var _ store.LinkResolutionTx = (*linkRecorder)(nil)

// Update implements store.LinkResolutionWriter.
func (l *LinkResolutions) Update(ctx context.Context, fn func(store.LinkResolutionTx) error) error {
	rec := &linkRecorder{}
	if err := fn(rec); err != nil {
		return err
	}
	if rec.err != nil {
		return rec.err
	}
	return applySteps(ctx, l.db, l.repo, rec.steps)
}

// ReplaceResolutions implements store.LinkResolutionTx.
func (r *linkRecorder) ReplaceResolutions(key store.SnapshotKey, content core.ContentOID, res []store.LinkResolution) error {
	if err := checkKey(key); err != nil {
		return r.fail(err)
	}
	if content.IsZero() {
		return r.fail(errors.New("index: link resolutions need a content oid"))
	}
	seen := map[int]bool{}
	for i := range res {
		x := &res[i]
		switch {
		case !x.Status.Valid():
			return r.fail(fmt.Errorf("index: unknown link status %q", x.Status))
		case x.Link.ContentOID != content:
			return r.fail(fmt.Errorf("index: resolution of a link of %s given for %s", x.Link.ContentOID, content))
		case x.Link.Ordinal < 0:
			return r.fail(fmt.Errorf("index: link ordinal %d", x.Link.Ordinal))
		case seen[x.Link.Ordinal]:
			return r.fail(fmt.Errorf("index: two resolutions of link %d of %s", x.Link.Ordinal, content))
		}
		seen[x.Link.Ordinal] = true
	}
	res = slices.Clone(res)
	slices.SortFunc(res, func(a, b store.LinkResolution) int { return a.Link.Ordinal - b.Link.Ordinal })
	r.add(max(1, len(res)), func(u *unit) error {
		snap, err := u.snapshot(key)
		if err != nil {
			return err
		}
		ids, err := linkIDs(u, content)
		if err != nil {
			return err
		}
		if err := clearResolutions(u, snap.id, content); err != nil {
			return err
		}
		for i := range res {
			x := &res[i]
			if x.Link.Ordinal >= len(ids) {
				return fmt.Errorf("index: link %d of %s: the content has %d links", x.Link.Ordinal, content, len(ids))
			}
			var candidates any
			if len(x.Candidates) > 0 {
				b, err := json.Marshal(x.Candidates)
				if err != nil {
					return err
				}
				candidates = string(b)
			}
			if err := u.exec(`INSERT INTO link_resolutions(snapshot_id, link_id, status, target_doc_id,
					target_file_path, target_symbol_key, candidates, renamed_to) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
				snap.id, ids[x.Link.Ordinal], string(x.Status), nullStr(x.TargetDoc.String()),
				nullStr(x.TargetFile.String()), nullStr(x.TargetSymbolKey), candidates,
				nullStr(x.RenamedTo.String())); err != nil {
				return err
			}
		}
		if len(res) == 0 {
			return u.emit(EntityLinkResolutions, content.String(), feedView(key, snap.primary), store.OpDelete, "")
		}
		return u.emit(EntityLinkResolutions, content.String(), feedView(key, snap.primary), store.OpUpsert,
			resolutionsHash(res))
	})
	return nil
}

// DeleteResolutions implements store.LinkResolutionTx.
func (r *linkRecorder) DeleteResolutions(key store.SnapshotKey, content core.ContentOID) error {
	if err := checkKey(key); err != nil {
		return r.fail(err)
	}
	if content.IsZero() {
		return r.fail(errors.New("index: link resolutions need a content oid"))
	}
	r.add(1, func(u *unit) error {
		snap, err := u.snapshot(key)
		if err != nil {
			return err
		}
		if err := clearResolutions(u, snap.id, content); err != nil {
			return err
		}
		return u.emit(EntityLinkResolutions, content.String(), feedView(key, snap.primary), store.OpDelete, "")
	})
	return nil
}

// linkIDs returns the row ids of the content's links in ordinal order, or ErrNotFound for an unknown content.
func linkIDs(u *unit, content core.ContentOID) ([]int64, error) {
	var cid int64
	switch err := u.tx.QueryRow(`SELECT id FROM contents WHERE content_oid = ?`, content.String()).Scan(&cid); {
	case errors.Is(err, sql.ErrNoRows):
		return nil, notFound("content " + content.String())
	case err != nil:
		return nil, err
	}
	rows, err := u.tx.Query(`SELECT id FROM links WHERE content_id = ? ORDER BY id`, cid)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func clearResolutions(u *unit, snapshotID int64, content core.ContentOID) error {
	return u.exec(`DELETE FROM link_resolutions WHERE snapshot_id = ? AND link_id IN
		(SELECT l.id FROM links l JOIN contents c ON c.id = l.content_id WHERE c.content_oid = ?)`,
		snapshotID, content.String())
}

// resolutionsHash is the hash of the resolutions in ordinal order.
func resolutionsHash(res []store.LinkResolution) string {
	h := sha256.New()
	for i := range res {
		x := &res[i]
		_, _ = fmt.Fprintf(h, "%d\x00%s\x00%s\x00%s\x00%s\x00%s\x00%s\n", x.Link.Ordinal, x.Status, x.TargetDoc, x.TargetFile,
			x.TargetSymbolKey, strings.Join(x.Candidates, "\x01"), x.RenamedTo)
	}
	return hex.EncodeToString(h.Sum(nil))
}

const resolutionColumns = `r.status, r.target_doc_id, r.target_file_path, r.target_symbol_key, r.candidates,
	r.renamed_to`

func scanResolution(r *sql.Rows) (store.LinkResolution, error) {
	var x store.LinkResolution
	var oid, status string
	var n int
	var doc, file, symbol, candidates, renamed sql.NullString
	if err := r.Scan(&oid, &n, &status, &doc, &file, &symbol, &candidates, &renamed); err != nil {
		return x, err
	}
	co, err := core.ParseContentOID(oid)
	if err != nil {
		return x, err
	}
	x.Link, x.Status, x.TargetSymbolKey = store.LinkKey{ContentOID: co, Ordinal: n}, store.LinkStatus(status), symbol.String
	if doc.Valid {
		if x.TargetDoc, err = core.ParseDocUID(doc.String); err != nil {
			return x, err
		}
	}
	if file.Valid {
		if x.TargetFile, err = core.ParseRepoPath(file.String); err != nil {
			return x, err
		}
	}
	if renamed.Valid {
		if x.RenamedTo, err = core.ParseRepoPath(renamed.String); err != nil {
			return x, err
		}
	}
	if candidates.Valid {
		if err := json.Unmarshal([]byte(candidates.String), &x.Candidates); err != nil {
			return x, err
		}
	}
	return x, nil
}

const ordinalOf = `(SELECT count(*) FROM links k WHERE k.content_id = l.content_id AND k.id < l.id)`

// Resolutions implements store.LinkResolutionReader.
func (l *LinkResolutions) Resolutions(ctx context.Context, key store.SnapshotKey, p store.Page) ([]store.LinkResolution, store.Cursor, error) {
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
	s, err := readSnapshot(ctx, l.db, l.repo, key)
	if err != nil {
		return nil, "", err
	}
	// The cursor's link is found once, so the page query seeks past it by id instead of counting per row.
	afterID := int64(0) // link row ids start at 1
	if cur != nil {
		switch err := l.db.Readers().QueryRowContext(ctx, `SELECT l.id FROM links l JOIN contents c ON c.id = l.content_id
			WHERE c.content_oid = ? ORDER BY l.id LIMIT 1 OFFSET ?`, afterOID, after).Scan(&afterID); {
		case errors.Is(err, sql.ErrNoRows):
			afterID = math.MaxInt64 // the link is gone: continue with the next oid
		case err != nil:
			return nil, "", err
		}
	}
	// The ordinal is counted outside the limit, so only the page's rows pay for it.
	return pageOn(ctx, l.db.Readers(), p, `SELECT oid, (SELECT count(*) FROM links k WHERE k.content_id = cid
			AND k.id < lid), status, doc, file, symbol, candidates, renamed
		FROM (SELECT c.content_oid AS oid, c.id AS cid, l.id AS lid, r.status AS status, r.target_doc_id AS doc,
				r.target_file_path AS file, r.target_symbol_key AS symbol, r.candidates AS candidates,
				r.renamed_to AS renamed
			FROM link_resolutions r JOIN links l ON l.id = r.link_id JOIN contents c ON c.id = l.content_id
			WHERE r.snapshot_id = ? AND c.content_oid >= ? AND (c.content_oid > ? OR l.id > ?)
			ORDER BY c.content_oid, l.id LIMIT ?) ORDER BY oid, lid`, []any{s.id, afterOID, afterOID, afterID},
		func(r *sql.Rows) (store.LinkResolution, []string, error) {
			x, err := scanResolution(r)
			return x, []string{x.Link.ContentOID.String(), strconv.Itoa(x.Link.Ordinal)}, err
		}, func(last []string) store.Cursor { return encodeCursor(listResolutions, last...) })
}

// ResolutionsFor implements store.LinkResolutionReader.
func (l *LinkResolutions) ResolutionsFor(ctx context.Context, key store.SnapshotKey, content core.ContentOID,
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
	s, err := readSnapshot(ctx, l.db, l.repo, key)
	if err != nil {
		return nil, "", err
	}
	return l.resolutionsFor(ctx, s.id, content, after, p)
}

// resolutionsFor lists the resolutions snapshot id holds for content's links past ordinal after (-1: from the first).
func (l *LinkResolutions) resolutionsFor(ctx context.Context, snapshotID int64, content core.ContentOID, after int,
	p store.Page,
) ([]store.LinkResolution, store.Cursor, error) {
	var cid int64
	switch err := l.db.Readers().QueryRowContext(ctx, `SELECT id FROM contents WHERE content_oid = ?`,
		content.String()).Scan(&cid); {
	case errors.Is(err, sql.ErrNoRows):
		return nil, "", notFound("content " + content.String())
	case err != nil:
		return nil, "", err
	}
	afterID := int64(0) // link row ids start at 1
	if after >= 0 {
		switch err := l.db.Readers().QueryRowContext(ctx, `SELECT id FROM links WHERE content_id = ? ORDER BY id
			LIMIT 1 OFFSET ?`, cid, after).Scan(&afterID); {
		case errors.Is(err, sql.ErrNoRows):
			return nil, "", nil // past the last link
		case err != nil:
			return nil, "", err
		}
	}
	return pageOn(ctx, l.db.Readers(), p, `SELECT ?, `+ordinalOf+`, `+resolutionColumns+`
		FROM link_resolutions r JOIN links l ON l.id = r.link_id
		WHERE r.snapshot_id = ? AND l.content_id = ? AND l.id > ? ORDER BY l.id LIMIT ?`,
		[]any{content.String(), snapshotID, cid, afterID}, func(r *sql.Rows) (store.LinkResolution, []string, error) {
			x, err := scanResolution(r)
			return x, []string{strconv.Itoa(x.Link.Ordinal)}, err
		}, func(last []string) store.Cursor { return encodeCursor(listResolutionsFor, last...) })
}

// InboundSources implements store.LinkResolutionReader.
func (l *LinkResolutions) InboundSources(ctx context.Context, key store.SnapshotKey, path string,
	p store.Page,
) ([]core.ContentOID, store.Cursor, error) {
	cur, err := decodeCursor(p.Cursor, listInbound, 1)
	if err != nil {
		return nil, "", err
	}
	after := ""
	if cur != nil {
		after = cur[0]
	}
	s, err := readSnapshot(ctx, l.db, l.repo, key)
	if err != nil {
		return nil, "", err
	}
	// The resolutions of the snapshot whose target file is the path (link_resolutions_target). A stored link holds its
	// target as written, relative to wherever its content sits, so only a resolution says where it points in this
	// snapshot; a link that resolved to nothing there (missing_file) still names the path it looked for. The match
	// ignores ASCII case, so a case_mismatch resolution (which names the existing file) is found from the path the
	// link wrote too (decisions/m3b-27-path-independent-content.md).
	return pageOn(ctx, l.db.Readers(), p, `SELECT DISTINCT c.content_oid AS oid FROM link_resolutions r
			JOIN links l ON l.id = r.link_id JOIN contents c ON c.id = l.content_id
			WHERE r.snapshot_id = ?2 AND r.target_file_path = ?1 COLLATE NOCASE AND c.content_oid > ?3
		ORDER BY oid LIMIT ?4`, []any{path, s.id, after},
		func(r *sql.Rows) (core.ContentOID, []string, error) {
			var oid string
			if err := r.Scan(&oid); err != nil {
				return core.ContentOID{}, nil, err
			}
			o, err := core.ParseContentOID(oid)
			return o, []string{oid}, err
		}, func(last []string) store.Cursor { return encodeCursor(listInbound, last...) })
}
