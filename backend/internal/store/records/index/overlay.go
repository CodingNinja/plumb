package index

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"iter"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
)

// Cursor lists of the overlay store.
const (
	listOverlayRows     = "overlay_rows"
	listSnapshotsByKind = "snapshots_by_kind"
)

// Overlays is the SQLite implementation of store.OverlayWriter and store.OverlayReader for one repository's index.
type Overlays struct {
	db   *infra.DB
	repo string
}

var (
	_ store.OverlayWriter = (*Overlays)(nil)
	_ store.OverlayReader = (*Overlays)(nil)
)

// NewOverlays returns the overlay store of repository repoID on db, which must be an opened index database with a
// writer lane; a read-only DB serves only the reader side. repoID is the repository the feed rows carry.
func NewOverlays(db *infra.DB, repoID string) (*Overlays, error) {
	if db == nil || db.Kind() != infra.KindIndex {
		return nil, errors.New("index: need an open index database")
	}
	if repoID == "" {
		return nil, errors.New("index: need a repository id")
	}
	return &Overlays{db: db, repo: repoID}, nil
}

// stepRecorder collects the checked writes of one Update, which is applied after the caller's function returns.
type stepRecorder struct {
	steps []contentStep
	err   error
}

func (r *stepRecorder) fail(err error) error {
	if r.err == nil {
		r.err = err
	}
	return err
}

func (r *stepRecorder) add(rows int, run func(*unit) error) {
	r.steps = append(r.steps, contentStep{rows: rows, run: run})
}

// applySteps runs the steps in order, in units of at most store.IndexUnitRows rows; a step is never split.
func applySteps(ctx context.Context, db *infra.DB, repoID string, steps []contentStep) error {
	var pending []contentStep
	rows := 0
	flush := func() error {
		batch := pending
		pending, rows = nil, 0
		if len(batch) == 0 {
			return nil
		}
		return db.Update(ctx, func(tx *infra.Tx) error {
			u := &unit{tx: tx, repo: repoID, snapshots: map[store.SnapshotKey]snapshotRow{}}
			for _, s := range batch {
				if err := s.run(u); err != nil {
					return err
				}
			}
			return nil
		})
	}
	for _, s := range steps {
		if rows > 0 && rows+s.rows > store.IndexUnitRows {
			if err := flush(); err != nil {
				return err
			}
		}
		pending, rows = append(pending, s), rows+s.rows
		if rows >= store.IndexUnitRows {
			if err := flush(); err != nil {
				return err
			}
		}
	}
	return flush()
}

type overlayRecorder struct{ stepRecorder }

var _ store.OverlayTx = (*overlayRecorder)(nil)

// Update implements store.OverlayWriter.
func (o *Overlays) Update(ctx context.Context, fn func(store.OverlayTx) error) error {
	rec := &overlayRecorder{}
	if err := fn(rec); err != nil {
		return err
	}
	if rec.err != nil {
		return rec.err
	}
	return applySteps(ctx, o.db, o.repo, rec.steps)
}

func checkKey(key store.SnapshotKey) error {
	if !key.Kind.Valid() {
		return fmt.Errorf("index: unknown snapshot kind %q", key.Kind)
	}
	_, _, err := snapshotLookup("", key)
	return err
}

// DeleteSnapshot implements store.OverlayTx.
func (r *overlayRecorder) DeleteSnapshot(key store.SnapshotKey) error {
	if err := checkKey(key); err != nil {
		return r.fail(err)
	}
	r.add(1, func(u *unit) error {
		s, err := u.snapshot(key)
		if err != nil {
			return err
		}
		var overlays, facts int
		if err := u.tx.QueryRow(`SELECT (SELECT count(*) FROM snapshots WHERE base_snapshot_id = ?),
			(SELECT count(*) FROM facts WHERE snapshot_id = ?)`, s.id, s.id).Scan(&overlays, &facts); err != nil {
			return err
		}
		if overlays > 0 {
			return fmt.Errorf("%w: %s", store.ErrSnapshotInUse, entityID(key))
		}
		// The foreign keys cascade to the snapshot's files, documents, link resolutions and the other per-snapshot
		// tables.
		if err := u.exec(`DELETE FROM snapshots WHERE id = ?`, s.id); err != nil {
			return err
		}
		delete(u.snapshots, key)
		view := feedView(key, s.primary)
		if facts > 0 {
			if err := u.emit(EntityFacts, entityID(key), view, store.OpDelete, ""); err != nil {
				return err
			}
		}
		return u.emit(EntitySnapshot, entityID(key), view, store.OpDelete, "")
	})
	return nil
}

// TouchSnapshot implements store.OverlayTx.
func (r *overlayRecorder) TouchSnapshot(key store.SnapshotKey, at time.Time) error {
	if err := checkKey(key); err != nil {
		return r.fail(err)
	}
	if at.IsZero() {
		return r.fail(errors.New("index: a snapshot's last use needs a time"))
	}
	ms := at.UTC().UnixMilli()
	r.add(1, func(u *unit) error {
		s, err := u.snapshot(key)
		if err != nil {
			return err
		}
		return u.exec(`UPDATE snapshots SET last_used_at = ? WHERE id = ?`, ms, s.id)
	})
	return nil
}

// readSnap is a snapshot as the reader sees it.
type readSnap struct {
	id          int64
	base        sql.NullInt64
	baseHasBase bool
}

func (o *Overlays) snap(ctx context.Context, key store.SnapshotKey) (readSnap, error) {
	return readSnapshot(ctx, o.db, o.repo, key)
}

func readSnapshot(ctx context.Context, db *infra.DB, repoID string, key store.SnapshotKey) (readSnap, error) {
	s, ok, err := lookupSnapshot(func(q string, a ...any) scanner { return db.Readers().QueryRowContext(ctx, q, a...) },
		repoID, key)
	if err != nil {
		return readSnap{}, err
	}
	if !ok {
		return readSnap{}, notFound("snapshot " + string(key.Kind) + ":" + key.Name)
	}
	out := readSnap{id: s.id}
	var deeper int
	if err := db.Readers().QueryRowContext(ctx, `SELECT s.base_snapshot_id, b.base_snapshot_id IS NOT NULL
		FROM snapshots s LEFT JOIN snapshots b ON b.id = s.base_snapshot_id WHERE s.id = ?`, s.id).
		Scan(&out.base, &deeper); err != nil {
		return readSnap{}, err
	}
	out.baseHasBase = deeper == 1
	return out, nil
}

const fileColumns = `path, content_oid, status, file_kind, language, adapter_id, byte_size, is_ignored_untracked,
	availability`

func scanFile(r interface{ Scan(...any) error }) (store.SnapshotFile, error) {
	var f store.SnapshotFile
	var path, status, kind, avail string
	var oid, lang, adapter sql.NullString
	var size sql.NullInt64
	var ignored int
	if err := r.Scan(&path, &oid, &status, &kind, &lang, &adapter, &size, &ignored, &avail); err != nil {
		return f, err
	}
	var err error
	if f.Path, err = core.ParseRepoPath(path); err != nil {
		return f, err
	}
	if oid.Valid {
		if f.Content, err = core.ParseContentOID(oid.String); err != nil {
			return f, err
		}
	}
	f.Status, f.Kind, f.Language, f.Adapter = store.FileStatus(status), store.FileKind(kind), lang.String, adapter.String
	f.IgnoredUntracked, f.Availability = ignored == 1, repo.Availability(avail)
	if size.Valid {
		v := size.Int64
		f.Size = &v
	}
	return f, nil
}

// EffectiveFiles implements store.OverlayReader.
func (o *Overlays) EffectiveFiles(ctx context.Context, key store.SnapshotKey) iter.Seq2[store.SnapshotFile, error] {
	return func(yield func(store.SnapshotFile, error) bool) {
		s, err := o.snap(ctx, key)
		if err == nil && s.baseHasBase {
			err = fmt.Errorf("%w: %s", store.ErrOverlayDepth, entityID(key))
		}
		if err != nil {
			yield(store.SnapshotFile{}, err)
			return
		}
		q, args := `SELECT `+fileColumns+` FROM snapshot_files WHERE snapshot_id = ? AND status != 'tombstone'
			ORDER BY path`, []any{s.id}
		if s.base.Valid {
			// The overlay's own rows, then the base's rows the overlay does not name (a tombstone names a path too),
			// merged in path order by the engine.
			q = `SELECT ` + fileColumns + ` FROM snapshot_files WHERE snapshot_id = ?1 AND status != 'tombstone'
				UNION ALL
				SELECT ` + fileColumns + ` FROM snapshot_files b WHERE b.snapshot_id = ?2 AND b.status != 'tombstone'
					AND NOT EXISTS (SELECT 1 FROM snapshot_files o WHERE o.snapshot_id = ?1 AND o.path = b.path)
				ORDER BY path`
			args = []any{s.id, s.base.Int64}
		}
		rows, err := o.db.Readers().QueryContext(ctx, q, args...)
		if err != nil {
			yield(store.SnapshotFile{}, err)
			return
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			f, err := scanFile(rows)
			if err != nil {
				yield(store.SnapshotFile{}, err)
				return
			}
			if !yield(f, nil) {
				return
			}
		}
		if err := rows.Err(); err != nil {
			yield(store.SnapshotFile{}, err)
		}
	}
}

// EffectiveFilesBetween implements store.OverlayReader.
func (o *Overlays) EffectiveFilesBetween(ctx context.Context, key store.SnapshotKey, from, to string, limit int) ([]store.SnapshotFile, error) {
	s, err := o.snap(ctx, key)
	if err == nil && s.baseHasBase {
		err = fmt.Errorf("%w: %s", store.ErrOverlayDepth, entityID(key))
	}
	if err != nil {
		return nil, err
	}
	// ?3 is the lower bound, ?4 the upper ("" = none), ?5 the limit.
	const bounds = ` AND path >= ?3 AND (?4 = '' OR path < ?4)`
	q, args := `SELECT `+fileColumns+` FROM snapshot_files WHERE snapshot_id = ?1 AND status != 'tombstone'`+bounds+
		` ORDER BY path LIMIT ?5`, []any{s.id, nil, from, to, limit}
	if s.base.Valid {
		q = `SELECT ` + fileColumns + ` FROM snapshot_files WHERE snapshot_id = ?1 AND status != 'tombstone'` + bounds + `
			UNION ALL
			SELECT ` + fileColumns + ` FROM snapshot_files b WHERE b.snapshot_id = ?2 AND b.status != 'tombstone'
				AND b.path >= ?3 AND (?4 = '' OR b.path < ?4)
				AND NOT EXISTS (SELECT 1 FROM snapshot_files o WHERE o.snapshot_id = ?1 AND o.path = b.path)
			ORDER BY path LIMIT ?5`
		args[1] = s.base.Int64
	}
	rows, err := o.db.Readers().QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []store.SnapshotFile
	for rows.Next() {
		f, err := scanFile(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// fileAt returns the row of path in snapshot id, tombstones included.
func (o *Overlays) fileAt(ctx context.Context, id int64, path core.RepoPath) (store.SnapshotFile, bool, error) {
	f, err := scanFile(o.db.Readers().QueryRowContext(ctx, `SELECT `+fileColumns+` FROM snapshot_files
		WHERE snapshot_id = ? AND path = ?`, id, path.String()))
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return store.SnapshotFile{}, false, nil
	case err != nil:
		return store.SnapshotFile{}, false, err
	}
	return f, true, nil
}

// EffectiveFile implements store.OverlayReader.
func (o *Overlays) EffectiveFile(ctx context.Context, key store.SnapshotKey, path core.RepoPath) (store.SnapshotFile, error) {
	s, err := o.snap(ctx, key)
	if err != nil {
		return store.SnapshotFile{}, err
	}
	if s.baseHasBase {
		return store.SnapshotFile{}, fmt.Errorf("%w: %s", store.ErrOverlayDepth, entityID(key))
	}
	missing := notFound("file " + path.String() + " in " + entityID(key))
	f, ok, err := o.fileAt(ctx, s.id, path)
	switch {
	case err != nil:
		return store.SnapshotFile{}, err
	case ok && f.Status == store.FileTombstone:
		return store.SnapshotFile{}, missing
	case ok:
		return f, nil
	case !s.base.Valid:
		return store.SnapshotFile{}, missing
	}
	f, ok, err = o.fileAt(ctx, s.base.Int64, path)
	switch {
	case err != nil:
		return store.SnapshotFile{}, err
	case !ok || f.Status == store.FileTombstone:
		return store.SnapshotFile{}, missing
	}
	return f, nil
}

// OverlayRows implements store.OverlayReader.
func (o *Overlays) OverlayRows(ctx context.Context, key store.SnapshotKey, p store.Page) ([]store.SnapshotFile, store.Cursor, error) {
	cur, err := decodeCursor(p.Cursor, listOverlayRows, 1)
	if err != nil {
		return nil, "", err
	}
	s, err := o.snap(ctx, key)
	if err != nil {
		return nil, "", err
	}
	after := ""
	if cur != nil {
		after = cur[0]
	}
	return pageOn(ctx, o.db.Readers(), p, `SELECT `+fileColumns+` FROM snapshot_files
		WHERE snapshot_id = ? AND path > ? ORDER BY path LIMIT ?`, []any{s.id, after},
		func(r *sql.Rows) (store.SnapshotFile, []string, error) {
			f, err := scanFile(r)
			return f, []string{f.Path.String()}, err
		}, func(last []string) store.Cursor { return encodeCursor(listOverlayRows, last...) })
}

// SnapshotsByKind implements store.OverlayReader.
func (o *Overlays) SnapshotsByKind(ctx context.Context, kind store.SnapshotKind, p store.Page) ([]store.Snapshot, store.Cursor, error) {
	if !kind.Valid() {
		return nil, "", fmt.Errorf("index: unknown snapshot kind %q", kind)
	}
	cur, err := decodeCursor(p.Cursor, listSnapshotsByKind, 1)
	if err != nil {
		return nil, "", err
	}
	after := ""
	if cur != nil {
		after = cur[0]
	}
	return pageOn(ctx, o.db.Readers(), p, `WITH s2 AS (SELECT s.*, `+snapshotKeyExpr+` AS skey FROM snapshots s
			WHERE s.repo_id = ?)
		SELECT s.kind, s.skey, tip.oid, base.kind, base.skey, mb.oid, s.includes_uncommitted, s.is_default,
			s.is_merged_into_default, s.ahead, s.behind, s.state, s.generation, s.last_used_at, s.indexed_at
		FROM s2 s LEFT JOIN commits tip ON tip.id = s.tip_commit_id LEFT JOIN s2 base ON base.id = s.base_snapshot_id
			LEFT JOIN commits mb ON mb.id = s.merge_base_commit_id
		WHERE s.kind = ? AND s.skey > ? ORDER BY s.skey LIMIT ?`, []any{o.repo, string(kind), after},
		func(r *sql.Rows) (store.Snapshot, []string, error) {
			s, err := scanSnapshot(r)
			return s, []string{s.Key.Name}, err
		}, func(last []string) store.Cursor { return encodeCursor(listSnapshotsByKind, last...) })
}

func scanSnapshot(r *sql.Rows) (store.Snapshot, error) {
	var s store.Snapshot
	var kind, name, state string
	var tip, baseKind, baseName, mb sql.NullString
	var unc, def, merged int
	var ahead, behind, lastUsed, indexed sql.NullInt64
	if err := r.Scan(&kind, &name, &tip, &baseKind, &baseName, &mb, &unc, &def, &merged, &ahead, &behind, &state,
		&s.Generation, &lastUsed, &indexed); err != nil {
		return s, err
	}
	s.Key = store.SnapshotKey{Kind: store.SnapshotKind(kind), Name: name}
	var err error
	if tip.Valid {
		if s.Tip, err = core.ParseObjectID(tip.String); err != nil {
			return s, err
		}
	}
	if mb.Valid {
		if s.MergeBase, err = core.ParseObjectID(mb.String); err != nil {
			return s, err
		}
	}
	if baseKind.Valid {
		s.Base = &store.SnapshotKey{Kind: store.SnapshotKind(baseKind.String), Name: baseName.String}
	}
	s.IncludesUncommitted, s.Default, s.MergedIntoDefault = unc == 1, def == 1, merged == 1
	s.Ahead, s.Behind, s.State = intPtr(ahead), intPtr(behind), store.SnapshotState(state)
	if lastUsed.Valid {
		s.LastUsedAt = millis(lastUsed.Int64)
	}
	if indexed.Valid {
		s.IndexedAt = millis(indexed.Int64)
	}
	return s, nil
}
