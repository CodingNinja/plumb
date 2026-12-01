package index

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"iter"
	"math"
	"strings"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/change"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
)

// recorder is the store.IndexTx handed to the caller's function: it checks its input and records the writes, which
// Update applies after the function returns (so a function that fails writes nothing).
type recorder struct {
	x   *Index
	ops []func(*batcher) error
	err error
}

var _ store.IndexTx = (*recorder)(nil)

// unit is the write handle of one lane unit.
type unit struct {
	tx        *infra.Tx
	repo      string
	snapshots map[store.SnapshotKey]snapshotRow // lookups cached for this unit only
}

type snapshotRow struct {
	id      int64
	primary bool
}

func (r *recorder) fail(err error) error {
	if r.err == nil {
		r.err = err
	}
	return err
}

func (r *recorder) queue(op func(*batcher) error) { r.ops = append(r.ops, op) }

// step queues a single step of the given row weight.
func (r *recorder) step(rows int, step func(*unit) error) {
	r.queue(func(b *batcher) error { return b.add(rows, step) })
}

func (u *unit) exec(q string, args ...any) error {
	_, err := u.tx.Exec(q, args...)
	return err
}

func (u *unit) emit(kind, id, view string, op store.ChangeOp, hash string) error {
	return u.tx.Emit(store.Change{RepoID: u.repo, ViewID: view, EntityKind: kind, EntityID: id, Op: op, ContentHash: hash})
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nullOID(o core.ObjectID) any { return nullStr(o.String()) }

func nullInt(p *int) any {
	if p == nil {
		return nil
	}
	return *p
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// requireRepository fails with ErrNotFound if the repository row is missing, so callers see a store error rather
// than a foreign-key failure.
func (u *unit) requireRepository() error {
	var n int
	if err := u.tx.QueryRow(`SELECT count(*) FROM repositories WHERE id = ?`, u.repo).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return notFound("repository")
	}
	return nil
}

// ---- repository -------------------------------------------------------------------------------------------------

//nolint:gocritic // hugeParam: the signature is store.IndexTx's, which takes the facts by value.
func (r *recorder) UpsertRepository(facts repo.Facts, volume repo.VolumeKind, watch repo.WatchMode) error {
	switch {
	case facts.WorktreeRoot == "":
		return r.fail(errors.New("index: repository needs a root path"))
	case facts.ObjectFormat != "" && !facts.ObjectFormat.Valid():
		return r.fail(fmt.Errorf("index: unknown object format %q", facts.ObjectFormat))
	case !volume.Valid():
		return r.fail(fmt.Errorf("index: unknown volume kind %q", volume))
	case !watch.Valid():
		return r.fail(fmt.Errorf("index: unknown watch mode %q", watch))
	}
	var promisors any
	if len(facts.PromisorRemotes) > 0 {
		b, err := json.Marshal(facts.PromisorRemotes)
		if err != nil {
			return r.fail(err)
		}
		promisors = string(b)
	}
	r.step(1, func(u *unit) error {
		// was_shallow records that the repository was once shallow and no longer is (§10.2).
		if err := u.exec(`INSERT INTO repositories(id, root_path, git_common_dir, object_format, default_ref,
				root_commit_oid, is_shallow, is_partial_clone, promisor_remotes, is_sparse, volume_kind, watch_mode)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET root_path = excluded.root_path, git_common_dir = excluded.git_common_dir,
				object_format = excluded.object_format, default_ref = excluded.default_ref,
				root_commit_oid = excluded.root_commit_oid,
				was_shallow = CASE WHEN repositories.is_shallow = 1 AND excluded.is_shallow = 0 THEN 1
					ELSE repositories.was_shallow END,
				is_shallow = excluded.is_shallow, is_partial_clone = excluded.is_partial_clone,
				promisor_remotes = excluded.promisor_remotes, is_sparse = excluded.is_sparse,
				volume_kind = excluded.volume_kind, watch_mode = excluded.watch_mode`,
			u.repo, facts.WorktreeRoot, nullStr(facts.CommonDir), nullStr(string(facts.ObjectFormat)),
			nullStr(facts.DefaultRef), nullOID(facts.RootCommit), boolInt(facts.Shallow), boolInt(facts.PartialClone),
			promisors, boolInt(facts.Sparse), string(volume), string(watch)); err != nil {
			return err
		}
		return u.emit(EntityRepository, u.repo, ViewPrimary, store.OpUpsert, "")
	})
	return nil
}

func (r *recorder) RecordCheckpoint(cp change.Checkpoint) error {
	if cp.EventID > math.MaxInt64 {
		return r.fail(errors.New("index: checkpoint event id out of range"))
	}
	volumes := cp.Volumes
	if volumes == nil {
		volumes = []string{}
	}
	b, err := json.Marshal(volumes)
	if err != nil {
		return r.fail(err)
	}
	r.step(1, func(u *unit) error {
		res, err := u.tx.Exec(`UPDATE repositories SET fsevents_last_id = ?, fsevents_device_uuid = ? WHERE id = ?`,
			int64(cp.EventID), string(b), u.repo) //nolint:gosec // range checked above
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return notFound("repository")
		}
		return u.emit(EntityRepository, u.repo, ViewPrimary, store.OpUpsert, "")
	})
	return nil
}

func (r *recorder) UpdateRootPath(newRoot string) error {
	if newRoot == "" {
		return r.fail(errors.New("index: root path is empty"))
	}
	r.step(2, func(u *unit) error {
		res, err := u.tx.Exec(`UPDATE repositories SET root_path = ? WHERE id = ?`, newRoot, u.repo)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return notFound("repository")
		}
		if err := u.emit(EntityRepository, u.repo, ViewPrimary, store.OpUpsert, ""); err != nil {
			return err
		}
		res, err = u.tx.Exec(`UPDATE worktrees SET path = ? WHERE repo_id = ? AND is_main = 1`, newRoot, u.repo)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			return u.emit(EntityWorktree, newRoot, ViewPrimary, store.OpUpsert, "")
		}
		return nil
	})
	return nil
}

func (r *recorder) BumpGeneration() error {
	r.step(1, func(u *unit) error {
		res, err := u.tx.Exec(`UPDATE repositories SET generation = generation + 1 WHERE id = ?`, u.repo)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return notFound("repository")
		}
		return u.emit(EntityRepository, u.repo, ViewPrimary, store.OpUpsert, "")
	})
	return nil
}

// ---- worktrees --------------------------------------------------------------------------------------------------

func (r *recorder) ReplaceWorktrees(ws []repo.Worktree) error {
	seen := make(map[string]bool, len(ws))
	for i := range ws {
		switch p := ws[i].Path; {
		case p == "":
			return r.fail(errors.New("index: worktree needs a path"))
		case seen[p]:
			return r.fail(fmt.Errorf("index: worktree %q listed twice", p))
		default:
			seen[p] = true
		}
	}
	r.step(len(ws)+1, func(u *unit) error {
		if err := u.requireRepository(); err != nil {
			return err
		}
		old, err := u.stringColumn(`SELECT path FROM worktrees WHERE repo_id = ?`, u.repo)
		if err != nil {
			return err
		}
		for _, p := range old {
			if seen[p] {
				continue
			}
			// The schema cascades a worktree's snapshots away with it, so their removal is announced first (S4).
			var dropped int
			if err := u.tx.QueryRow(`SELECT COUNT(*) FROM snapshots s JOIN worktrees w ON w.id = s.worktree_id
				WHERE w.repo_id = ? AND w.path = ?`, u.repo, p).Scan(&dropped); err != nil {
				return err
			}
			if dropped > 0 {
				key := store.SnapshotKey{Kind: store.SnapshotWorktree, Name: p}
				if err := u.emit(EntitySnapshot, entityID(key), feedView(key, false), store.OpDelete, ""); err != nil {
					return err
				}
			}
			if err := u.exec(`DELETE FROM worktrees WHERE repo_id = ? AND path = ?`, u.repo, p); err != nil {
				return err
			}
			if err := u.emit(EntityWorktree, p, ViewPrimary, store.OpDelete, ""); err != nil {
				return err
			}
		}
		for i := range ws {
			w := &ws[i]
			if err := u.exec(`INSERT INTO worktrees(repo_id, path, is_main, head_ref, head_oid, is_locked, is_prunable)
				VALUES (?, ?, ?, ?, ?, ?, ?)
				ON CONFLICT(repo_id, path) DO UPDATE SET is_main = excluded.is_main, head_ref = excluded.head_ref,
					head_oid = excluded.head_oid, is_locked = excluded.is_locked, is_prunable = excluded.is_prunable`,
				u.repo, w.Path, boolInt(w.Main), nullStr(w.Branch), nullOID(w.Head), boolInt(w.Locked),
				boolInt(w.Prunable)); err != nil {
				return err
			}
			if err := u.emit(EntityWorktree, w.Path, ViewPrimary, store.OpUpsert, ""); err != nil {
				return err
			}
		}
		return nil
	})
	return nil
}

// stringColumn runs a query that returns one text column and collects it.
func (u *unit) stringColumn(q string, args ...any) ([]string, error) {
	rows, err := u.tx.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// ---- refs -------------------------------------------------------------------------------------------------------

func (r *recorder) UpsertRefs(refs []repo.Ref) error {
	for i := range refs {
		ref := &refs[i]
		switch {
		case ref.Name == "":
			return r.fail(errors.New("index: ref needs a name"))
		case ref.OID.IsZero():
			return r.fail(fmt.Errorf("index: ref %q has no target", ref.Name))
		case ref.Kind != repo.RefBranch && ref.Kind != repo.RefRemote && ref.Kind != repo.RefTag:
			return r.fail(fmt.Errorf("index: ref %q has unknown kind %q", ref.Name, ref.Kind))
		}
	}
	for i := range refs {
		ref := refs[i]
		r.step(1, func(u *unit) error {
			if err := u.exec(`INSERT INTO refs(repo_id, name, oid, kind, upstream) VALUES (?, ?, ?, ?, ?)
				ON CONFLICT(repo_id, name) DO UPDATE SET oid = excluded.oid, kind = excluded.kind,
					upstream = excluded.upstream`,
				u.repo, ref.Name, ref.OID.String(), string(ref.Kind), nullStr(ref.Upstream)); err != nil {
				return mapFK(err, "repository")
			}
			return u.emit(EntityRef, ref.Name, ViewPrimary, store.OpUpsert, "")
		})
	}
	return nil
}

func (r *recorder) DeleteRefs(names []string) error {
	for _, name := range names {
		r.step(1, func(u *unit) error {
			res, err := u.tx.Exec(`DELETE FROM refs WHERE repo_id = ? AND name = ?`, u.repo, name)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return nil
			}
			return u.emit(EntityRef, name, ViewPrimary, store.OpDelete, "")
		})
	}
	return nil
}

// mapFK turns a foreign-key failure (a parent row missing) into ErrNotFound.
func mapFK(err error, parent string) error {
	if err != nil && strings.Contains(err.Error(), "FOREIGN KEY") {
		return fmt.Errorf("%w: %s: %w", store.ErrNotFound, parent, err)
	}
	return err
}

// ---- commits ----------------------------------------------------------------------------------------------------

func validCommit(rec *store.CommitRecord) error {
	c := &rec.Commit
	switch {
	case c.OID.IsZero() || c.Tree.IsZero():
		return errors.New("index: commit needs an oid and a tree")
	case c.CommittedAt.IsZero():
		return fmt.Errorf("index: commit %s has no committer time", c.OID)
	}
	for _, p := range c.Parents {
		if p.IsZero() {
			return fmt.Errorf("index: commit %s has an empty parent", c.OID)
		}
	}
	for i := range rec.Files {
		f := &rec.Files[i]
		if !f.Status.Valid() || !f.Kind.Valid() || f.Path.IsZero() {
			return fmt.Errorf("index: commit %s: file change %d needs a path, a status and a kind", c.OID, i)
		}
	}
	return nil
}

func (r *recorder) PutCommits(commits iter.Seq[store.CommitRecord]) error {
	r.queue(func(b *batcher) error {
		for rec := range commits {
			if err := validCommit(&rec); err != nil {
				return err
			}
			if err := b.add(1+len(rec.Files), func(u *unit) error { return u.putCommit(&rec) }); err != nil {
				return err
			}
		}
		return nil
	})
	return nil
}

func unixOrNil(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t.UTC().Unix()
}

func (u *unit) putCommit(rec *store.CommitRecord) error {
	c := &rec.Commit
	parents := make([]string, len(c.Parents))
	for i, p := range c.Parents {
		parents[i] = p.String()
	}
	var trailers any
	if len(c.Trailers) > 0 {
		b, err := json.Marshal(c.Trailers, json.Deterministic(true))
		if err != nil {
			return err
		}
		trailers = string(b)
	}
	knowledge := false
	for i := range rec.Files {
		knowledge = knowledge || rec.Files[i].Kind == store.FileKnowledge
	}
	var id int64
	if err := u.tx.QueryRow(`INSERT INTO commits(repo_id, oid, parent_oids, tree_oid, author_name, author_email,
			author_time, committer_time, subject, body, trailers, agent_kind, agent_rule, touches_knowledge,
			is_reachable)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1)
		ON CONFLICT(repo_id, oid) DO UPDATE SET parent_oids = excluded.parent_oids, tree_oid = excluded.tree_oid,
			author_name = excluded.author_name, author_email = excluded.author_email,
			author_time = excluded.author_time, committer_time = excluded.committer_time,
			subject = excluded.subject, body = excluded.body, trailers = excluded.trailers,
			agent_kind = excluded.agent_kind, agent_rule = excluded.agent_rule,
			touches_knowledge = excluded.touches_knowledge, is_reachable = 1
		RETURNING id`,
		u.repo, c.OID.String(), strings.Join(parents, " "), c.Tree.String(), nullStr(c.AuthorName),
		nullStr(c.AuthorEmail), unixOrNil(c.AuthoredAt), c.CommittedAt.UTC().Unix(), c.Subject, nullStr(c.Body),
		trailers, nullStr(c.AgentKind), nullStr(c.AgentRule), boolInt(knowledge)).Scan(&id); err != nil {
		return mapFK(err, "repository")
	}
	if err := u.exec(`DELETE FROM commit_files WHERE commit_id = ?`, id); err != nil {
		return err
	}
	for i := range rec.Files {
		f := &rec.Files[i]
		if err := u.exec(`INSERT OR REPLACE INTO commit_files(commit_id, path, old_path, status, blob_oid,
				old_blob_oid, lines_added, lines_deleted, file_kind) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, f.Path.String(), nullStr(f.OldPath.String()), f.Status.String(), nullStr(f.Blob.String()),
			nullStr(f.OldBlob.String()), nullInt(f.LinesAdded), nullInt(f.LinesDeleted), string(f.Kind)); err != nil {
			return err
		}
	}
	return u.emit(EntityCommit, c.OID.String(), ViewPrimary, store.OpUpsert, c.OID.String())
}

func (r *recorder) MarkUnreachable(oids iter.Seq[core.ObjectID]) error {
	r.queue(func(b *batcher) error {
		for oid := range oids {
			if err := b.add(1, func(u *unit) error {
				res, err := u.tx.Exec(`UPDATE commits SET is_reachable = 0 WHERE repo_id = ? AND oid = ?
					AND is_reachable = 1`, u.repo, oid.String())
				if err != nil {
					return err
				}
				if n, _ := res.RowsAffected(); n == 0 {
					return nil
				}
				return u.emit(EntityCommit, oid.String(), ViewPrimary, store.OpUpsert, oid.String())
			}); err != nil {
				return err
			}
		}
		return nil
	})
	return nil
}
