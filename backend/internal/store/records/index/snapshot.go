package index

import (
	"database/sql"
	"errors"
	"fmt"
	"iter"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/store"
)

// scanner is what both Tx.QueryRow and sql.DB.QueryRowContext return.
type scanner interface{ Scan(dest ...any) error }

// snapshotLookup returns the query and arguments that find the snapshot named by key and report its id and whether
// it is the default. A snapshot is identified by what it follows, never by a database id (S8).
func snapshotLookup(repoID string, key store.SnapshotKey) (string, []any, error) {
	const head = `SELECT id, is_default FROM snapshots WHERE repo_id = ? AND kind = ?`
	k := string(key.Kind)
	switch key.Kind {
	case store.SnapshotBranch:
		if key.Name == "" {
			return "", nil, errors.New("index: a branch snapshot needs a ref name")
		}
		return head + ` AND ref_name = ?`, []any{repoID, k, key.Name}, nil
	case store.SnapshotWorktree:
		if key.Name == "" {
			return "", nil, errors.New("index: a worktree snapshot needs a worktree path")
		}
		return head + ` AND worktree_id = (SELECT id FROM worktrees WHERE repo_id = ? AND path = ?)`,
			[]any{repoID, k, repoID, key.Name}, nil
	case store.SnapshotCommit:
		if _, err := core.ParseObjectID(key.Name); err != nil {
			return "", nil, fmt.Errorf("index: a commit snapshot needs a commit oid: %w", err)
		}
		return head + ` AND tip_commit_id = (SELECT id FROM commits WHERE repo_id = ? AND oid = ?)`,
			[]any{repoID, k, repoID, key.Name}, nil
	case store.SnapshotFolder:
		return head, []any{repoID, k}, nil
	default:
		return "", nil, fmt.Errorf("index: unknown snapshot kind %q", key.Kind)
	}
}

// lookupSnapshot resolves key; ok is false if no such snapshot is stored.
func lookupSnapshot(row func(q string, args ...any) scanner, repoID string, key store.SnapshotKey) (snapshotRow, bool, error) {
	q, args, err := snapshotLookup(repoID, key)
	if err != nil {
		return snapshotRow{}, false, err
	}
	var s snapshotRow
	var def int
	switch err := row(q, args...).Scan(&s.id, &def); {
	case errors.Is(err, sql.ErrNoRows):
		return snapshotRow{}, false, nil
	case err != nil:
		return snapshotRow{}, false, err
	}
	s.primary = def == 1
	return s, true, nil
}

// snapshot finds a stored snapshot in this unit, or fails with ErrNotFound.
func (u *unit) snapshot(key store.SnapshotKey) (snapshotRow, error) {
	if s, ok := u.snapshots[key]; ok {
		return s, nil
	}
	s, ok, err := lookupSnapshot(func(q string, a ...any) scanner { return u.tx.QueryRow(q, a...) }, u.repo, key)
	if err != nil {
		return snapshotRow{}, err
	}
	if !ok {
		return snapshotRow{}, notFound("snapshot " + string(key.Kind) + ":" + key.Name)
	}
	u.snapshots[key] = s
	return s, nil
}

func feedView(key store.SnapshotKey, primary bool) string {
	if primary {
		return ViewPrimary
	}
	return key.ViewID()
}

func entityID(key store.SnapshotKey) string { return string(key.Kind) + ":" + key.Name }

//nolint:gocritic // hugeParam: the signature is store.IndexTx's, which takes the snapshot by value.
func (r *recorder) UpsertSnapshot(s store.Snapshot) error {
	if !s.Key.Kind.Valid() {
		return r.fail(fmt.Errorf("index: unknown snapshot kind %q", s.Key.Kind))
	}
	if _, _, err := snapshotLookup("", s.Key); err != nil {
		return r.fail(err)
	}
	if s.State == "" {
		s.State = store.SnapshotPending
	}
	if !s.State.Valid() {
		return r.fail(fmt.Errorf("index: unknown snapshot state %q", s.State))
	}
	tip := s.Tip
	if s.Key.Kind == store.SnapshotCommit {
		oid, _ := core.ParseObjectID(s.Key.Name) // checked by snapshotLookup
		if !tip.IsZero() && tip != oid {
			return r.fail(fmt.Errorf("index: commit snapshot %s has tip %s", s.Key.Name, tip))
		}
		tip = oid
	}
	r.step(1, func(u *unit) error { return u.upsertSnapshot(&s, tip) })
	return nil
}

func (u *unit) commitID(oid core.ObjectID, what string) (any, error) {
	if oid.IsZero() {
		return nil, nil //nolint:nilnil // a NULL column
	}
	var id int64
	switch err := u.tx.QueryRow(`SELECT id FROM commits WHERE repo_id = ? AND oid = ?`, u.repo, oid.String()).Scan(&id); {
	case errors.Is(err, sql.ErrNoRows):
		return nil, notFound(what + " commit " + oid.String())
	case err != nil:
		return nil, err
	}
	return id, nil
}

func (u *unit) upsertSnapshot(s *store.Snapshot, tip core.ObjectID) error {
	if err := u.requireRepository(); err != nil {
		return err
	}
	tipID, err := u.commitID(tip, "tip")
	if err != nil {
		return err
	}
	mergeBaseID, err := u.commitID(s.MergeBase, "merge base")
	if err != nil {
		return err
	}
	var baseID any
	if s.Base != nil {
		b, err := u.snapshot(*s.Base)
		if err != nil {
			return err
		}
		baseID = b.id
	}
	var worktreeID any
	var refName any
	switch s.Key.Kind {
	case store.SnapshotBranch:
		refName = s.Key.Name
	case store.SnapshotWorktree:
		var id int64
		switch err := u.tx.QueryRow(`SELECT id FROM worktrees WHERE repo_id = ? AND path = ?`, u.repo, s.Key.Name).Scan(&id); {
		case errors.Is(err, sql.ErrNoRows):
			return notFound("worktree " + s.Key.Name)
		case err != nil:
			return err
		}
		worktreeID = id
	case store.SnapshotCommit, store.SnapshotFolder: // no ref name or worktree
	}
	existing, found, err := lookupSnapshot(func(q string, a ...any) scanner { return u.tx.QueryRow(q, a...) }, u.repo, s.Key)
	if err != nil {
		return err
	}
	if s.Default {
		if err := u.demoteDefault(existing.id); err != nil {
			return err
		}
	}
	args := []any{
		boolInt(s.IncludesUncommitted), boolInt(s.Default), boolInt(s.MergedIntoDefault), nullInt(s.Ahead),
		nullInt(s.Behind), string(s.State), s.Generation, unixMilliOrNil(s.LastUsedAt), unixMilliOrNil(s.IndexedAt),
		tipID, baseID, mergeBaseID,
	}
	if found {
		_, err = u.tx.Exec(`UPDATE snapshots SET includes_uncommitted = ?, is_default = ?, is_merged_into_default = ?,
			ahead = ?, behind = ?, state = ?, generation = ?, last_used_at = ?, indexed_at = ?, tip_commit_id = ?,
			base_snapshot_id = ?, merge_base_commit_id = ? WHERE id = ?`, append(args, existing.id)...)
	} else {
		_, err = u.tx.Exec(`INSERT INTO snapshots(includes_uncommitted, is_default, is_merged_into_default, ahead,
			behind, state, generation, last_used_at, indexed_at, tip_commit_id, base_snapshot_id,
			merge_base_commit_id, repo_id, kind, ref_name, worktree_id) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?,
			?, ?, ?, ?)`, append(args, u.repo, string(s.Key.Kind), refName, worktreeID)...)
	}
	if err != nil {
		return err
	}
	delete(u.snapshots, s.Key)
	return u.emit(EntitySnapshot, entityID(s.Key), feedView(s.Key, s.Default), store.OpUpsert, "")
}

// demoteDefault clears is_default on the repository's default snapshot unless it is keep, and emits its change
// under the view it now belongs to.
func (u *unit) demoteDefault(keep int64) error {
	var id int64
	var kind string
	var name sql.NullString
	err := u.tx.QueryRow(`SELECT s.id, s.kind, CASE s.kind WHEN 'branch' THEN s.ref_name
			WHEN 'worktree' THEN (SELECT path FROM worktrees WHERE id = s.worktree_id)
			WHEN 'commit' THEN (SELECT oid FROM commits WHERE id = s.tip_commit_id) END
		FROM snapshots s WHERE s.repo_id = ? AND s.is_default = 1 AND s.id != ?`, u.repo, keep).Scan(&id, &kind, &name)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil
	case err != nil:
		return err
	}
	if err := u.exec(`UPDATE snapshots SET is_default = 0 WHERE id = ?`, id); err != nil {
		return err
	}
	key := store.SnapshotKey{Kind: store.SnapshotKind(kind), Name: name.String}
	delete(u.snapshots, key)
	return u.emit(EntitySnapshot, entityID(key), feedView(key, false), store.OpUpsert, "")
}

func (r *recorder) PutSnapshotFiles(key store.SnapshotKey, files iter.Seq[store.SnapshotFile]) error {
	if _, _, err := snapshotLookup("", key); err != nil {
		return r.fail(err)
	}
	r.queue(func(b *batcher) error {
		n := 0
		for f := range files {
			if err := validSnapshotFile(&f); err != nil {
				return err
			}
			if err := b.add(1, func(u *unit) error { n++; return u.putSnapshotFile(key, &f) }); err != nil {
				return err
			}
		}
		return b.add(0, func(u *unit) error { return u.emitSnapshot(key, n > 0) })
	})
	return nil
}

func validSnapshotFile(f *store.SnapshotFile) error {
	switch {
	case f.Path.IsZero():
		return errors.New("index: snapshot file needs a path")
	case !f.Status.Valid() || !f.Kind.Valid() || !f.Availability.Valid():
		return fmt.Errorf("index: snapshot file %s needs a valid status, kind and availability", f.Path)
	}
	return nil
}

func (u *unit) putSnapshotFile(key store.SnapshotKey, f *store.SnapshotFile) error {
	s, err := u.snapshot(key)
	if err != nil {
		return err
	}
	var size any
	if f.Size != nil {
		size = *f.Size
	}
	return u.exec(`INSERT INTO snapshot_files(snapshot_id, path, content_oid, status, file_kind, language, adapter_id,
			byte_size, is_ignored_untracked, availability) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(snapshot_id, path) DO UPDATE SET content_oid = excluded.content_oid, status = excluded.status,
			file_kind = excluded.file_kind, language = excluded.language, adapter_id = excluded.adapter_id,
			byte_size = excluded.byte_size, is_ignored_untracked = excluded.is_ignored_untracked,
			availability = excluded.availability`,
		s.id, f.Path.String(), nullStr(f.Content.String()), string(f.Status), string(f.Kind), nullStr(f.Language),
		nullStr(f.Adapter), size, boolInt(f.IgnoredUntracked), string(f.Availability))
}

// emitSnapshot appends the snapshot's change after a write to its files, if the write changed any.
func (u *unit) emitSnapshot(key store.SnapshotKey, changed bool) error {
	if !changed {
		return nil
	}
	s, err := u.snapshot(key)
	if err != nil {
		return err
	}
	return u.emit(EntitySnapshot, entityID(key), feedView(key, s.primary), store.OpUpsert, "")
}

func (r *recorder) DeleteSnapshotFiles(key store.SnapshotKey, paths iter.Seq[core.RepoPath]) error {
	if _, _, err := snapshotLookup("", key); err != nil {
		return r.fail(err)
	}
	r.queue(func(b *batcher) error {
		n := int64(0)
		for p := range paths {
			if err := b.add(1, func(u *unit) error {
				s, err := u.snapshot(key)
				if err != nil {
					return err
				}
				res, err := u.tx.Exec(`DELETE FROM snapshot_files WHERE snapshot_id = ? AND path = ?`, s.id, p.String())
				if err != nil {
					return err
				}
				k, _ := res.RowsAffected()
				n += k
				return nil
			}); err != nil {
				return err
			}
		}
		return b.add(0, func(u *unit) error { return u.emitSnapshot(key, n > 0) })
	})
	return nil
}

func unixMilliOrNil(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t.UTC().UnixMilli()
}
