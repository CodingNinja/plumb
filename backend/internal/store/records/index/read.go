package index

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/change"
	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/store"
)

// page runs a keyset-paged query: q must take its arguments, then the row limit, as its last parameter. scan reads
// one row and returns the sort key parts of that row for the next cursor. The page fetches one row beyond the
// limit to know whether another page follows.
func page[T any](ctx context.Context, x *Index, list string, p store.Page, q string, args []any,
	scan func(*sql.Rows) (T, []string, error),
) ([]T, store.Cursor, error) {
	p = p.Normalize()
	rows, err := x.db.Readers().QueryContext(ctx, q, append(args, p.Limit+1)...)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = rows.Close() }()
	var out []T
	var last []string
	for rows.Next() {
		item, key, err := scan(rows)
		if err != nil {
			return nil, "", err
		}
		if len(out) == p.Limit {
			return out, encodeCursor(list, last...), rows.Close()
		}
		out, last = append(out, item), key
	}
	return out, "", rows.Err()
}

func (x *Index) row(ctx context.Context) func(q string, args ...any) scanner {
	return func(q string, args ...any) scanner { return x.db.Readers().QueryRowContext(ctx, q, args...) }
}

// Repository implements store.IndexReader.
func (x *Index) Repository(ctx context.Context) (store.RepositoryRecord, error) {
	var (
		rec                                         store.RepositoryRecord
		commonDir, format, defRef, rootOID, promise sql.NullString
		shallow, partial, sparse, was               int
		gen                                         int64
		volume, watch                               string
	)
	err := x.db.Readers().QueryRowContext(ctx, `SELECT root_path, git_common_dir, object_format, default_ref,
			root_commit_oid, generation, is_shallow, was_shallow, is_partial_clone, promisor_remotes, is_sparse,
			volume_kind, watch_mode FROM repositories WHERE id = ?`, x.repo).
		Scan(&rec.Facts.WorktreeRoot, &commonDir, &format, &defRef, &rootOID, &gen, &shallow, &was, &partial,
			&promise, &sparse, &volume, &watch)
	if errors.Is(err, sql.ErrNoRows) {
		return rec, notFound("repository")
	}
	if err != nil {
		return rec, err
	}
	if rec.ID, err = ids.Parse(x.repo); err != nil {
		return rec, err
	}
	rec.Facts.CommonDir, rec.Facts.ObjectFormat = commonDir.String, repo.ObjectFormat(format.String)
	rec.Facts.DefaultRef = defRef.String
	if rootOID.Valid {
		if rec.Facts.RootCommit, err = core.ParseObjectID(rootOID.String); err != nil {
			return rec, err
		}
	}
	rec.Facts.Shallow, rec.Facts.PartialClone, rec.Facts.Sparse = shallow == 1, partial == 1, sparse == 1
	if promise.Valid {
		if err := json.Unmarshal([]byte(promise.String), &rec.Facts.PromisorRemotes); err != nil {
			return rec, fmt.Errorf("index: promisor remotes: %w", err)
		}
	}
	rec.Volume, rec.Watch, rec.Generation, rec.WasShallow = repo.VolumeKind(volume), repo.WatchMode(watch), gen, was == 1
	return rec, nil
}

// Worktrees implements store.IndexReader.
func (x *Index) Worktrees(ctx context.Context, p store.Page) ([]repo.Worktree, store.Cursor, error) {
	key, err := decodeCursor(p.Cursor, listWorktrees, 1)
	if err != nil {
		return nil, "", err
	}
	after := ""
	if key != nil {
		after = key[0]
	}
	return page(ctx, x, listWorktrees, p, `SELECT path, is_main, head_ref, head_oid, is_locked, is_prunable
		FROM worktrees WHERE repo_id = ? AND path > ? ORDER BY path LIMIT ?`, []any{x.repo, after},
		func(rows *sql.Rows) (repo.Worktree, []string, error) {
			var w repo.Worktree
			var main, locked, prunable int
			var ref, oid sql.NullString
			if err := rows.Scan(&w.Path, &main, &ref, &oid, &locked, &prunable); err != nil {
				return w, nil, err
			}
			w.Main, w.Locked, w.Prunable, w.Branch = main == 1, locked == 1, prunable == 1, ref.String
			if oid.Valid {
				var err error
				if w.Head, err = core.ParseObjectID(oid.String); err != nil {
					return w, nil, err
				}
			}
			w.Detached = ref.String == "" && oid.Valid
			return w, []string{w.Path}, nil
		})
}

// Refs implements store.IndexReader.
func (x *Index) Refs(ctx context.Context, p store.Page) ([]repo.Ref, store.Cursor, error) {
	key, err := decodeCursor(p.Cursor, listRefs, 1)
	if err != nil {
		return nil, "", err
	}
	after := ""
	if key != nil {
		after = key[0]
	}
	return page(ctx, x, listRefs, p, `SELECT name, oid, kind, upstream FROM refs
		WHERE repo_id = ? AND name > ? ORDER BY name LIMIT ?`, []any{x.repo, after},
		func(rows *sql.Rows) (repo.Ref, []string, error) {
			var r repo.Ref
			var oid, kind string
			var up sql.NullString
			if err := rows.Scan(&r.Name, &oid, &kind, &up); err != nil {
				return r, nil, err
			}
			r.Kind, r.Upstream = repo.RefKind(kind), up.String
			var err error
			r.OID, err = core.ParseObjectID(oid)
			return r, []string{r.Name}, err
		})
}

const commitColumns = `c.oid, c.parent_oids, c.tree_oid, c.author_name, c.author_email, c.author_time,
	c.committer_time, c.subject, c.body, c.trailers, c.agent_kind, c.agent_rule, c.touches_knowledge, c.is_reachable,
	(SELECT count(*) FROM commit_files f WHERE f.commit_id = c.id)`

func scanCommit(rows interface{ Scan(...any) error }) (store.StoredCommit, error) {
	var sc store.StoredCommit
	var oid, parents, tree, subject string
	var name, email, body, trailers, kind, rule sql.NullString
	var authored sql.NullInt64
	var committed int64
	var knowledge, reachable int
	if err := rows.Scan(&oid, &parents, &tree, &name, &email, &authored, &committed, &subject, &body, &trailers,
		&kind, &rule, &knowledge, &reachable, &sc.FileCount); err != nil {
		return sc, err
	}
	c := &sc.Commit
	var err error
	if c.OID, err = core.ParseObjectID(oid); err != nil {
		return sc, err
	}
	if c.Tree, err = core.ParseObjectID(tree); err != nil {
		return sc, err
	}
	for p := range strings.FieldsSeq(parents) {
		po, err := core.ParseObjectID(p)
		if err != nil {
			return sc, err
		}
		c.Parents = append(c.Parents, po)
	}
	c.AuthorName, c.AuthorEmail, c.Subject, c.Body = name.String, email.String, subject, body.String
	c.AgentKind, c.AgentRule = kind.String, rule.String
	if authored.Valid {
		c.AuthoredAt = time.Unix(authored.Int64, 0).UTC()
	}
	c.CommittedAt = time.Unix(committed, 0).UTC()
	if trailers.Valid {
		if err := json.Unmarshal([]byte(trailers.String), &c.Trailers); err != nil {
			return sc, fmt.Errorf("index: trailers of %s: %w", oid, err)
		}
	}
	sc.TouchesKnowledge, sc.Reachable = knowledge == 1, reachable == 1
	return sc, nil
}

// Commits implements store.IndexReader.
func (x *Index) Commits(ctx context.Context, p store.Page) ([]store.StoredCommit, store.Cursor, error) {
	key, err := decodeCursor(p.Cursor, listCommits, 2)
	if err != nil {
		return nil, "", err
	}
	// Start before the newest possible commit unless the cursor names the last one returned.
	at, oid := int64(1<<62), "\xff"
	if key != nil {
		if at, err = strconv.ParseInt(key[0], 10, 64); err != nil {
			return nil, "", fmt.Errorf("%w: %q", store.ErrInvalidCursor, string(p.Cursor))
		}
		oid = key[1]
	}
	return page(ctx, x, listCommits, p, `SELECT `+commitColumns+` FROM commits c WHERE c.repo_id = ? AND c.is_reachable = 1
		AND (c.committer_time < ? OR (c.committer_time = ? AND c.oid < ?))
		ORDER BY c.committer_time DESC, c.oid DESC LIMIT ?`, []any{x.repo, at, at, oid},
		func(rows *sql.Rows) (store.StoredCommit, []string, error) {
			sc, err := scanCommit(rows)
			return sc, []string{strconv.FormatInt(sc.Commit.CommittedAt.Unix(), 10), sc.Commit.OID.String()}, err
		})
}

// Commit implements store.IndexReader.
func (x *Index) Commit(ctx context.Context, oid core.ObjectID) (store.StoredCommit, error) {
	sc, err := scanCommit(x.db.Readers().QueryRowContext(ctx, `SELECT `+commitColumns+` FROM commits c
		WHERE c.repo_id = ? AND c.oid = ?`, x.repo, oid.String()))
	if errors.Is(err, sql.ErrNoRows) {
		return sc, notFound("commit " + oid.String())
	}
	return sc, err
}

// CommitFiles implements store.IndexReader.
func (x *Index) CommitFiles(ctx context.Context, oid core.ObjectID, p store.Page) ([]store.CommitFile, store.Cursor, error) {
	key, err := decodeCursor(p.Cursor, listCommitFiles, 1)
	if err != nil {
		return nil, "", err
	}
	var id int64
	switch err := x.db.Readers().QueryRowContext(ctx, `SELECT id FROM commits WHERE repo_id = ? AND oid = ?`, x.repo,
		oid.String()).Scan(&id); {
	case errors.Is(err, sql.ErrNoRows):
		return nil, "", notFound("commit " + oid.String())
	case err != nil:
		return nil, "", err
	}
	after := ""
	if key != nil {
		after = key[0]
	}
	return page(ctx, x, listCommitFiles, p, `SELECT path, old_path, status, blob_oid, old_blob_oid, lines_added,
			lines_deleted, file_kind FROM commit_files WHERE commit_id = ? AND path > ? ORDER BY path LIMIT ?`,
		[]any{id, after}, func(rows *sql.Rows) (store.CommitFile, []string, error) {
			var f store.CommitFile
			var path, status, kind string
			var old, blob, oldBlob sql.NullString
			var added, deleted sql.NullInt64
			if err := rows.Scan(&path, &old, &status, &blob, &oldBlob, &added, &deleted, &kind); err != nil {
				return f, nil, err
			}
			var err error
			if f.Path, err = core.ParseRepoPath(path); err != nil {
				return f, nil, err
			}
			if old.Valid {
				if f.OldPath, err = core.ParseRepoPath(old.String); err != nil {
					return f, nil, err
				}
			}
			if blob.Valid {
				if f.Blob, err = core.ParseContentOID(blob.String); err != nil {
					return f, nil, err
				}
			}
			if oldBlob.Valid {
				if f.OldBlob, err = core.ParseContentOID(oldBlob.String); err != nil {
					return f, nil, err
				}
			}
			f.Status, f.Kind = repo.ChangeStatus(status[0]), store.FileKind(kind)
			f.LinesAdded, f.LinesDeleted = intPtr(added), intPtr(deleted)
			return f, []string{path}, nil
		})
}

func intPtr(n sql.NullInt64) *int {
	if !n.Valid {
		return nil
	}
	v := int(n.Int64)
	return &v
}

// snapshotKeyExpr is the SQL that names a snapshot s by what it follows (see store.SnapshotKey).
const snapshotKeyExpr = `CASE s.kind WHEN 'branch' THEN COALESCE(s.ref_name, '')
	WHEN 'worktree' THEN COALESCE((SELECT path FROM worktrees WHERE id = s.worktree_id), '')
	WHEN 'commit' THEN COALESCE((SELECT oid FROM commits WHERE id = s.tip_commit_id), '') ELSE '' END`

// Snapshots implements store.IndexReader.
func (x *Index) Snapshots(ctx context.Context, p store.Page) ([]store.Snapshot, store.Cursor, error) {
	key, err := decodeCursor(p.Cursor, listSnapshots, 2)
	if err != nil {
		return nil, "", err
	}
	kind, name := "", ""
	if key != nil {
		kind, name = key[0], key[1]
	}
	return page(ctx, x, listSnapshots, p, `WITH s2 AS (SELECT s.*, `+snapshotKeyExpr+` AS skey FROM snapshots s
			WHERE s.repo_id = ?)
		SELECT s.kind, s.skey, tip.oid, base.kind, base.skey, mb.oid, s.includes_uncommitted, s.is_default,
			s.is_merged_into_default, s.ahead, s.behind, s.state, s.generation, s.last_used_at, s.indexed_at
		FROM s2 s LEFT JOIN commits tip ON tip.id = s.tip_commit_id LEFT JOIN s2 base ON base.id = s.base_snapshot_id
			LEFT JOIN commits mb ON mb.id = s.merge_base_commit_id
		WHERE (s.kind, s.skey) > (?, ?) ORDER BY s.kind, s.skey LIMIT ?`, []any{x.repo, kind, name},
		func(rows *sql.Rows) (store.Snapshot, []string, error) {
			var s store.Snapshot
			var kind, name, state string
			var tip, baseKind, baseName, mb sql.NullString
			var unc, def, merged int
			var ahead, behind, lastUsed, indexed sql.NullInt64
			if err := rows.Scan(&kind, &name, &tip, &baseKind, &baseName, &mb, &unc, &def, &merged, &ahead, &behind,
				&state, &s.Generation, &lastUsed, &indexed); err != nil {
				return s, nil, err
			}
			s.Key = store.SnapshotKey{Kind: store.SnapshotKind(kind), Name: name}
			var err error
			if tip.Valid {
				if s.Tip, err = core.ParseObjectID(tip.String); err != nil {
					return s, nil, err
				}
			}
			if mb.Valid {
				if s.MergeBase, err = core.ParseObjectID(mb.String); err != nil {
					return s, nil, err
				}
			}
			if baseKind.Valid {
				s.Base = &store.SnapshotKey{Kind: store.SnapshotKind(baseKind.String), Name: baseName.String}
			}
			s.IncludesUncommitted, s.Default, s.MergedIntoDefault = unc == 1, def == 1, merged == 1
			s.Ahead, s.Behind, s.State = intPtr(ahead), intPtr(behind), store.SnapshotState(state)
			if lastUsed.Valid {
				s.LastUsedAt = time.UnixMilli(lastUsed.Int64).UTC()
			}
			if indexed.Valid {
				s.IndexedAt = time.UnixMilli(indexed.Int64).UTC()
			}
			return s, []string{kind, name}, nil
		})
}

// SnapshotFiles implements store.IndexReader.
func (x *Index) SnapshotFiles(ctx context.Context, key store.SnapshotKey, p store.Page) ([]store.SnapshotFile, store.Cursor, error) {
	cur, err := decodeCursor(p.Cursor, listSnapshotFiles, 1)
	if err != nil {
		return nil, "", err
	}
	s, ok, err := lookupSnapshot(x.row(ctx), x.repo, key)
	if err != nil {
		return nil, "", err
	}
	if !ok {
		return nil, "", notFound("snapshot " + string(key.Kind) + ":" + key.Name)
	}
	after := ""
	if cur != nil {
		after = cur[0]
	}
	return page(ctx, x, listSnapshotFiles, p, `SELECT `+snapshotFileColumns+` FROM snapshot_files
		WHERE snapshot_id = ? AND path > ? ORDER BY path LIMIT ?`, []any{s.id, after},
		func(rows *sql.Rows) (store.SnapshotFile, []string, error) {
			f, err := scanSnapshotFile(rows)
			return f, []string{f.Path.String()}, err
		})
}

const snapshotFileColumns = `path, content_oid, status, file_kind, language, adapter_id, byte_size, is_ignored_untracked,
	availability`

func scanSnapshotFile(rows *sql.Rows, extra ...any) (store.SnapshotFile, error) {
	var f store.SnapshotFile
	var path, status, kind, avail string
	var oid, lang, adapter sql.NullString
	var size sql.NullInt64
	var ignored int
	if err := rows.Scan(append([]any{&path, &oid, &status, &kind, &lang, &adapter, &size, &ignored, &avail}, extra...)...); err != nil {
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

// HomeFiles implements store.IndexReader.
func (x *Index) HomeFiles(ctx context.Context, oids []core.ContentOID) (map[core.ContentOID]store.SnapshotFile, error) {
	out := make(map[core.ContentOID]store.SnapshotFile, len(oids))
	for chunk := range slices.Chunk(uniqOIDs(oids), store.MaxLimit) {
		list := make([]string, len(chunk))
		for i, o := range chunk {
			list[i] = o.String()
		}
		b, err := json.Marshal(list)
		if err != nil {
			return nil, err
		}
		// The same blob at the same path classifies the same way in every snapshot, so path order alone decides.
		rows, err := x.db.Readers().QueryContext(ctx, `SELECT `+prefixed("f.", snapshotFileColumns)+`, s.is_default
			FROM snapshot_files f JOIN snapshots s ON s.id = f.snapshot_id
			WHERE s.repo_id = ? AND f.content_oid IN (SELECT value FROM json_each(?))
			ORDER BY f.content_oid, s.is_default DESC, f.path`, x.repo, string(b))
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var def int
			f, err := scanSnapshotFile(rows, &def)
			if err != nil {
				_ = rows.Close()
				return nil, err
			}
			if _, seen := out[f.Content]; !seen {
				out[f.Content] = f
			}
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func uniqOIDs(oids []core.ContentOID) []core.ContentOID {
	out := slices.Clone(oids)
	slices.SortFunc(out, core.ContentOID.Compare)
	return slices.CompactFunc(out, func(a, b core.ContentOID) bool { return a == b })
}

// prefixed qualifies every column of a comma-separated list with p.
func prefixed(p, cols string) string {
	parts := strings.Split(cols, ",")
	for i := range parts {
		parts[i] = p + strings.TrimSpace(parts[i])
	}
	return strings.Join(parts, ", ")
}

// Checkpoint implements store.IndexReader.
func (x *Index) Checkpoint(ctx context.Context) (change.Checkpoint, bool, error) {
	var id sql.NullInt64
	var vols sql.NullString
	err := x.db.Readers().QueryRowContext(ctx, `SELECT fsevents_last_id, fsevents_device_uuid FROM repositories
		WHERE id = ?`, x.repo).Scan(&id, &vols)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return change.Checkpoint{}, false, notFound("repository")
	case err != nil:
		return change.Checkpoint{}, false, err
	case !id.Valid:
		return change.Checkpoint{}, false, nil
	}
	cp := change.Checkpoint{EventID: uint64(id.Int64)} //nolint:gosec // written from a uint64 checked to fit int64
	if vols.Valid {
		if err := json.Unmarshal([]byte(vols.String), &cp.Volumes); err != nil {
			return cp, false, fmt.Errorf("index: checkpoint volumes: %w", err)
		}
		if len(cp.Volumes) == 0 {
			cp.Volumes = nil
		}
	}
	return cp, true, nil
}

// Counts implements store.IndexReader.
func (x *Index) Counts(ctx context.Context) (store.IndexCounts, error) {
	var c store.IndexCounts
	err := x.db.Readers().QueryRowContext(ctx, `SELECT
		(SELECT count(*) FROM worktrees WHERE repo_id = ?1),
		(SELECT count(*) FROM refs WHERE repo_id = ?1),
		(SELECT count(*) FROM commits WHERE repo_id = ?1),
		(SELECT count(*) FROM commit_files WHERE commit_id IN (SELECT id FROM commits WHERE repo_id = ?1)),
		(SELECT count(*) FROM snapshots WHERE repo_id = ?1),
		(SELECT count(*) FROM snapshot_files WHERE snapshot_id IN (SELECT id FROM snapshots WHERE repo_id = ?1))`,
		x.repo).Scan(&c.Worktrees, &c.Refs, &c.Commits, &c.CommitFiles, &c.Snapshots, &c.SnapshotFiles)
	return c, err
}
