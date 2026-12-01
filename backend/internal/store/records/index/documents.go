package index

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"iter"
	"maps"
	"slices"
	"strings"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
)

// Feed entity kinds the document store emits (S4); decisions/m3b-05-feed.md has the rules.
const (
	EntityDocument         = "document"
	EntitySnapshotDocument = "snapshot_document"
	EntityBurst            = "burst"
)

// Documents is the SQLite implementation of store.DocumentWriter and store.DocumentReader for one repository's
// index. Stored units: document, burst and commit times are Unix seconds (git's precision, the *_time columns);
// first-seen times are Unix milliseconds.
type Documents struct {
	db   *infra.DB
	repo string
	// x runs the units: it is the repository's index handle, whose batcher packs steps into lane units.
	x *Index
}

var (
	_ store.DocumentWriter = (*Documents)(nil)
	_ store.DocumentReader = (*Documents)(nil)
)

// NewDocuments returns the document store of repository repoID on db, which must be an opened index database with
// a writer lane; a read-only DB serves only the reader side.
func NewDocuments(db *infra.DB, repoID string) (*Documents, error) {
	if db == nil || db.Kind() != infra.KindIndex {
		return nil, errors.New("index: need an open index database")
	}
	if repoID == "" {
		return nil, errors.New("index: need a repository id")
	}
	return &Documents{db: db, repo: repoID, x: &Index{db: db, repo: repoID}}, nil
}

// documentRecorder is the store.DocumentTx handed to the caller's function: it checks and records the writes,
// which Update applies after the function returns.
type documentRecorder struct {
	ops []func(*batcher) error
	err error
}

var _ store.DocumentTx = (*documentRecorder)(nil)

func (r *documentRecorder) fail(err error) error {
	if r.err == nil {
		r.err = err
	}
	return err
}

func (r *documentRecorder) queue(op func(*batcher) error) { r.ops = append(r.ops, op) }

// Update implements store.DocumentWriter.
func (d *Documents) Update(ctx context.Context, fn func(store.DocumentTx) error) error {
	rec := &documentRecorder{}
	if err := fn(rec); err != nil {
		return err
	}
	if rec.err != nil {
		return rec.err
	}
	b := &batcher{ctx: ctx, x: d.x}
	for _, op := range rec.ops {
		if err := op(b); err != nil {
			return err
		}
	}
	return b.flush()
}

// chunks reads seq in groups of at most n items.
func chunks[T any](seq iter.Seq[T], n int, f func([]T) error) error {
	var group []T
	for v := range seq {
		group = append(group, v)
		if len(group) == n {
			if err := f(group); err != nil {
				return err
			}
			group = nil
		}
	}
	if len(group) > 0 {
		return f(group)
	}
	return nil
}

// queryAll runs q in the unit and scans every row.
func queryAll[T any](u *unit, scan func(*sql.Rows) (T, error), q string, args ...any) ([]T, error) {
	rows, err := u.tx.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []T
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func scanString(rows *sql.Rows) (string, error) {
	var s string
	err := rows.Scan(&s)
	return s, err
}

func seconds(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t.Unix()
}

func nullInt64(p *int) any {
	if p == nil {
		return nil
	}
	return *p
}

func sum(parts ...any) string {
	h := sha256.New()
	for _, p := range parts {
		_, _ = fmt.Fprintf(h, "%v\x00", p)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// ---- documents --------------------------------------------------------------------------------------------------

func validDocument(d *store.DocumentRecord) error {
	switch {
	case d.UID.IsZero():
		return errors.New("index: a document needs a uid")
	case d.OriginPath.IsZero():
		return fmt.Errorf("index: document %s needs an origin path", d.UID)
	case d.AdapterID == "":
		return fmt.Errorf("index: document %s needs an adapter id", d.UID)
	case d.Basis != "" && !d.Basis.Valid():
		return fmt.Errorf("index: document %s has unknown lineage basis %q", d.UID, d.Basis)
	case len(d.Paths) > store.MaxDocumentPaths:
		return fmt.Errorf("index: document %s has %d paths, at most %d", d.UID, len(d.Paths), store.MaxDocumentPaths)
	}
	seen := map[[2]string]bool{}
	for i := range d.Paths {
		p := &d.Paths[i]
		k := [2]string{p.Path.String(), p.From.String()}
		switch {
		case p.Path.IsZero():
			return fmt.Errorf("index: document %s has a path with no name", d.UID)
		case p.From.IsZero():
			return fmt.Errorf("index: document %s path %s needs the commit that gave it the path", d.UID, p.Path)
		case !p.Via.Valid():
			return fmt.Errorf("index: document %s path %s has unknown via %q", d.UID, p.Path, p.Via)
		case seen[k]:
			return fmt.Errorf("index: document %s has path %s twice from the same commit", d.UID, p.Path)
		}
		seen[k] = true
	}
	return nil
}

// ReplaceDocuments implements store.DocumentTx.
func (r *documentRecorder) ReplaceDocuments(docs iter.Seq[store.DocumentRecord]) error {
	r.queue(func(b *batcher) error {
		keep := map[string]bool{}
		err := chunks(docs, store.DocumentUnitRows, func(group []store.DocumentRecord) error {
			rows := 0
			for i := range group {
				d := &group[i]
				if err := validDocument(d); err != nil {
					return err
				}
				if keep[d.UID.String()] {
					return fmt.Errorf("index: document %s appears twice", d.UID)
				}
				keep[d.UID.String()] = true
				rows += 1 + len(d.Paths)
			}
			return b.add(rows, func(u *unit) error {
				if err := u.requireRepository(); err != nil {
					return err
				}
				for i := range group {
					if err := u.putDocument(&group[i]); err != nil {
						return err
					}
				}
				return nil
			})
		})
		if err != nil {
			return err
		}
		return b.add(1, func(u *unit) error {
			stale, err := queryAll(u, scanString, `SELECT id FROM documents WHERE repo_id = ? ORDER BY id`, u.repo)
			if err != nil {
				return err
			}
			for _, uid := range stale {
				if !keep[uid] {
					if err := u.deleteDocument(uid); err != nil {
						return err
					}
				}
			}
			return nil
		})
	})
	return nil
}

func (u *unit) putDocument(d *store.DocumentRecord) error {
	origin, err := u.commitID(d.Origin, "origin")
	if err != nil {
		return err
	}
	basis := d.Basis
	if basis == "" {
		basis = store.LineageGit
	}
	uid := d.UID.String()
	if err := u.exec(`INSERT INTO documents(id, repo_id, origin_commit_id, origin_path, adapter_id, lineage_basis,
			created_time, created_by_agent) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET origin_commit_id = excluded.origin_commit_id, origin_path = excluded.origin_path,
			adapter_id = excluded.adapter_id, lineage_basis = excluded.lineage_basis,
			created_time = excluded.created_time, created_by_agent = excluded.created_by_agent`,
		uid, u.repo, origin, d.OriginPath.String(), d.AdapterID, string(basis), seconds(d.Created),
		nullStr(string(d.CreatedByAgent))); err != nil {
		return err
	}
	if err := u.exec(`DELETE FROM document_paths WHERE doc_id = ?`, uid); err != nil {
		return err
	}
	for i := range d.Paths {
		p := &d.Paths[i]
		from, err := u.commitID(p.From, "path from")
		if err != nil {
			return err
		}
		to, err := u.commitID(p.To, "path to")
		if err != nil {
			return err
		}
		var sim any
		if p.Similarity != nil {
			sim = *p.Similarity
		}
		if err := u.exec(`INSERT INTO document_paths(doc_id, path, from_commit_id, to_commit_id, via, similarity)
			VALUES (?, ?, ?, ?, ?, ?)`, uid, p.Path.String(), from, to, string(p.Via), sim); err != nil {
			return err
		}
	}
	return u.emitDocument(uid)
}

// emitDocument appends a document upsert whose hash covers its row, paths and revisions.
func (u *unit) emitDocument(uid string) error {
	h := sha256.New()
	write := func(parts ...any) {
		for _, p := range parts {
			_, _ = fmt.Fprintf(h, "%v\x00", p)
		}
	}
	var origin, agent sql.NullString
	var path, adapter, basis string
	var created sql.NullInt64
	if err := u.tx.QueryRow(`SELECT oc.oid, d.origin_path, d.adapter_id, d.lineage_basis, d.created_time,
			d.created_by_agent FROM documents d LEFT JOIN commits oc ON oc.id = d.origin_commit_id WHERE d.id = ?`,
		uid).Scan(&origin, &path, &adapter, &basis, &created, &agent); err != nil {
		return err
	}
	write(origin.String, path, adapter, basis, created.Int64, agent.String)
	type row []any
	paths, err := queryAll(u, func(rows *sql.Rows) (row, error) {
		var p, via string
		var from, to sql.NullString
		var sim sql.NullFloat64
		if err := rows.Scan(&p, &from, &to, &via, &sim); err != nil {
			return nil, err
		}
		return row{p, from.String, to.String, via, sim.Float64}, nil
	}, `SELECT dp.path, fc.oid, tc.oid, dp.via, dp.similarity FROM document_paths dp
		LEFT JOIN commits fc ON fc.id = dp.from_commit_id LEFT JOIN commits tc ON tc.id = dp.to_commit_id
		WHERE dp.doc_id = ? ORDER BY dp.path, COALESCE(fc.oid, '')`, uid)
	if err != nil {
		return err
	}
	for _, p := range paths {
		write(p...)
	}
	revs, err := queryAll(u, func(rows *sql.Rows) (row, error) {
		var oid, p, change string
		var old, content, prev sql.NullString
		var n [7]sql.NullInt64
		if err := rows.Scan(&oid, &p, &old, &change, &content, &prev, &n[0], &n[1], &n[2], &n[3], &n[4], &n[5],
			&n[6]); err != nil {
			return nil, err
		}
		out := row{oid, p, old.String, change, content.String, prev.String}
		for _, v := range n {
			out = append(out, v.Int64, v.Valid)
		}
		return out, nil
	}, `SELECT c.oid, r.path, r.old_path, r.change, r.content_oid, r.prev_content_oid, r.lines_added,
			r.lines_deleted, r.sections_added, r.sections_modified, r.sections_removed, r.claims_changed,
			r.tasks_completed FROM revisions r JOIN commits c ON c.id = r.commit_id WHERE r.doc_id = ? ORDER BY c.oid`, uid)
	if err != nil {
		return err
	}
	for _, p := range revs {
		write(p...)
	}
	return u.emit(EntityDocument, uid, ViewPrimary, store.OpUpsert, hex.EncodeToString(h.Sum(nil)))
}

// deleteDocument removes a document with everything that hangs off it and emits what changed: the document, its
// snapshot memberships, and the bursts that lose a member.
func (u *unit) deleteDocument(uid string) error {
	if err := u.keepProvisionalMove(uid); err != nil {
		return err
	}
	views, err := queryAll(u, scanString, `SELECT CASE WHEN s.is_default = 1 OR s.kind = 'folder' THEN 'primary' ELSE s.kind || ':' || `+
		snapshotKeyExpr+` END FROM snapshot_documents sd JOIN snapshots s ON s.id = sd.snapshot_id
		WHERE sd.doc_id = ? ORDER BY 1`, uid)
	if err != nil {
		return err
	}
	bursts, err := u.burstsOf(uid)
	if err != nil {
		return err
	}
	// DERIVED_FROM / RENAMED_FROM rows are plain text ids without a foreign key, so they go with the document.
	if err := u.exec(`DELETE FROM relationships WHERE rule_id = ? AND type IN ('DERIVED_FROM', 'RENAMED_FROM')
		AND (src_id = ? OR dst_id = ?)`, store.LineageRuleID, uid, uid); err != nil {
		return err
	}
	if err := u.exec(`DELETE FROM documents WHERE id = ?`, uid); err != nil {
		return err
	}
	for _, v := range views {
		if err := u.emit(EntitySnapshotDocument, uid, v, store.OpDelete, ""); err != nil {
			return err
		}
	}
	if err := u.emit(EntityDocument, uid, ViewPrimary, store.OpDelete, ""); err != nil {
		return err
	}
	return u.reconcileBursts(bursts)
}

// ---- bursts -----------------------------------------------------------------------------------------------------

// burstKeys is the SQL table of every burst's id: the smallest "<doc uid>@<commit oid>" of its members.
const burstKeys = `bk AS (SELECT r.burst_id AS bid, MIN(r.doc_id || '@' || c.oid) AS bkey
	FROM revisions r JOIN commits c ON c.id = r.commit_id WHERE r.burst_id IS NOT NULL GROUP BY r.burst_id)`

func memberKey(m store.BurstMember) string { return m.Doc.String() + "@" + m.Commit.String() }

func burstKey(members []store.BurstMember) string {
	best := ""
	for i, m := range members {
		if k := memberKey(m); i == 0 || k < best {
			best = k
		}
	}
	return best
}

type burstRef struct {
	id  int64
	key string
}

// burstsOf returns the bursts that have a revision of the document.
func (u *unit) burstsOf(uid string) ([]burstRef, error) {
	return queryAll(u, func(rows *sql.Rows) (burstRef, error) {
		var b burstRef
		return b, rows.Scan(&b.id, &b.key)
	}, `WITH `+burstKeys+` SELECT bk.bid, bk.bkey FROM bk WHERE bk.bid IN
		(SELECT burst_id FROM revisions WHERE doc_id = ? AND burst_id IS NOT NULL) ORDER BY bk.bid`, uid)
}

// reconcileBursts brings the given bursts in line with the members they still have: an empty one is deleted, the
// others get their document count and, if the smallest member went, their new id.
func (u *unit) reconcileBursts(bursts []burstRef) error {
	for _, b := range bursts {
		var n int
		var key sql.NullString
		if err := u.tx.QueryRow(`SELECT COUNT(DISTINCT r.doc_id), MIN(r.doc_id || '@' || c.oid) FROM revisions r
			JOIN commits c ON c.id = r.commit_id WHERE r.burst_id = ?`, b.id).Scan(&n, &key); err != nil {
			return err
		}
		if n == 0 {
			if err := u.exec(`DELETE FROM doc_bursts WHERE id = ?`, b.id); err != nil {
				return err
			}
			if err := u.emit(EntityBurst, b.key, ViewPrimary, store.OpDelete, ""); err != nil {
				return err
			}
			continue
		}
		if err := u.exec(`UPDATE doc_bursts SET doc_count = ? WHERE id = ?`, n, b.id); err != nil {
			return err
		}
		if key.String != b.key {
			if err := u.emit(EntityBurst, b.key, ViewPrimary, store.OpDelete, ""); err != nil {
				return err
			}
		}
		if err := u.emitBurst(b.id, key.String); err != nil {
			return err
		}
	}
	return nil
}

func (u *unit) emitBurst(id int64, key string) error {
	var started, ended sql.NullInt64
	var agent, branch sql.NullString
	var count int
	if err := u.tx.QueryRow(`SELECT started_time, ended_time, agent_kind, branch, doc_count FROM doc_bursts
		WHERE id = ?`, id).Scan(&started, &ended, &agent, &branch, &count); err != nil {
		return err
	}
	members, err := queryAll(u, scanString, `SELECT r.doc_id || '@' || c.oid FROM revisions r
		JOIN commits c ON c.id = r.commit_id WHERE r.burst_id = ? ORDER BY 1`, id)
	if err != nil {
		return err
	}
	return u.emit(EntityBurst, key, ViewPrimary, store.OpUpsert,
		sum(started.Int64, ended.Int64, agent.String, branch.String, count, strings.Join(members, ",")))
}

// ReplaceBursts implements store.DocumentTx.
func (r *documentRecorder) ReplaceBursts(bursts []store.BurstRecord) error {
	bursts = slices.Clone(bursts)
	keys := map[string]bool{}
	claimed := map[string]bool{}
	for i := range bursts {
		bu := &bursts[i]
		bu.Members = slices.Clone(bu.Members)
		if len(bu.Members) == 0 {
			return r.fail(errors.New("index: a burst needs at least one member"))
		}
		for _, m := range bu.Members {
			if m.Doc.IsZero() || m.Commit.IsZero() {
				return r.fail(errors.New("index: a burst member needs a document and a commit"))
			}
			if claimed[memberKey(m)] {
				return r.fail(fmt.Errorf("index: revision %s is in two bursts", memberKey(m)))
			}
			claimed[memberKey(m)] = true
		}
		bu.ID = store.BurstID(burstKey(bu.Members))
		keys[string(bu.ID)] = true
	}
	r.queue(func(b *batcher) error {
		err := b.add(1, func(u *unit) error {
			old, err := queryAll(u, scanString, `WITH `+burstKeys+` SELECT bk.bkey FROM bk
				JOIN doc_bursts b ON b.id = bk.bid WHERE b.repo_id = ? ORDER BY bk.bkey`, u.repo)
			if err != nil {
				return err
			}
			if err := u.exec(`UPDATE revisions SET burst_id = NULL WHERE burst_id IN
				(SELECT id FROM doc_bursts WHERE repo_id = ?)`, u.repo); err != nil {
				return err
			}
			if err := u.exec(`DELETE FROM doc_bursts WHERE repo_id = ?`, u.repo); err != nil {
				return err
			}
			for _, k := range old {
				if !keys[k] {
					if err := u.emit(EntityBurst, k, ViewPrimary, store.OpDelete, ""); err != nil {
						return err
					}
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		for i := range bursts {
			bu := &bursts[i]
			if err := b.add(len(bu.Members), func(u *unit) error { return u.putBurst(bu) }); err != nil {
				return err
			}
		}
		return nil
	})
	return nil
}

func (u *unit) putBurst(bu *store.BurstRecord) error {
	docs := map[core.DocUID]bool{}
	for _, m := range bu.Members {
		docs[m.Doc] = true
	}
	res, err := u.tx.Exec(`INSERT INTO doc_bursts(repo_id, started_time, ended_time, agent_kind, branch, doc_count)
		VALUES (?, ?, ?, ?, ?, ?)`, u.repo, seconds(bu.Started), seconds(bu.Ended), nullStr(string(bu.AgentKind)),
		nullStr(bu.Branch), len(docs))
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	for _, m := range bu.Members {
		res, err := u.tx.Exec(`UPDATE revisions SET burst_id = ? WHERE doc_id = ?
			AND commit_id = (SELECT id FROM commits WHERE repo_id = ? AND oid = ?)`,
			id, m.Doc.String(), u.repo, m.Commit.String())
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n == 0 {
			return notFound("revision " + memberKey(m))
		}
	}
	return u.emitBurst(id, string(bu.ID))
}

// ---- revisions --------------------------------------------------------------------------------------------------

func validRevision(v *store.RevisionRecord) error {
	switch {
	case v.Doc.IsZero() || v.Commit.IsZero():
		return errors.New("index: a revision needs a document and a commit")
	case v.Path.IsZero():
		return fmt.Errorf("index: revision %s@%s needs a path", v.Doc, v.Commit)
	case !v.Change.Valid():
		return fmt.Errorf("index: revision %s@%s has unknown change %q", v.Doc, v.Commit, v.Change)
	}
	return nil
}

// PutRevisions implements store.DocumentTx.
func (r *documentRecorder) PutRevisions(revs iter.Seq[store.RevisionRecord]) error {
	r.queue(func(b *batcher) error {
		return chunks(revs, store.DocumentUnitRows, func(group []store.RevisionRecord) error {
			for i := range group {
				if err := validRevision(&group[i]); err != nil {
					return err
				}
			}
			return b.add(len(group), func(u *unit) error {
				touched := map[string]bool{}
				for i := range group {
					if err := u.putRevision(&group[i]); err != nil {
						return err
					}
					touched[group[i].Doc.String()] = true
				}
				for _, uid := range slices.Sorted(maps.Keys(touched)) {
					if err := u.emitDocument(uid); err != nil {
						return err
					}
				}
				return nil
			})
		})
	})
	return nil
}

func (u *unit) putRevision(v *store.RevisionRecord) error {
	res, err := u.tx.Exec(`INSERT INTO revisions(doc_id, commit_id, path, old_path, change, content_oid,
			prev_content_oid, lines_added, lines_deleted, sections_added, sections_modified, sections_removed,
			claims_changed, tasks_completed)
		SELECT d.id, c.id, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ? FROM documents d, commits c
		WHERE d.id = ? AND c.repo_id = ? AND c.oid = ?
		ON CONFLICT(doc_id, commit_id) DO UPDATE SET path = excluded.path, old_path = excluded.old_path,
			change = excluded.change, content_oid = excluded.content_oid, prev_content_oid = excluded.prev_content_oid,
			lines_added = excluded.lines_added, lines_deleted = excluded.lines_deleted,
			sections_added = excluded.sections_added, sections_modified = excluded.sections_modified,
			sections_removed = excluded.sections_removed, claims_changed = excluded.claims_changed,
			tasks_completed = excluded.tasks_completed`,
		v.Path.String(), nullStr(v.OldPath.String()), string(v.Change), nullStr(v.Content.String()),
		nullStr(v.PrevContent.String()), nullInt64(v.LinesAdded), nullInt64(v.LinesDeleted),
		nullInt64(v.SectionsAdded), nullInt64(v.SectionsModified), nullInt64(v.SectionsRemoved),
		nullInt64(v.ClaimsChanged), nullInt64(v.TasksCompleted), v.Doc.String(), u.repo, v.Commit.String())
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return notFound("document " + v.Doc.String() + " or commit " + v.Commit.String())
	}
	return nil
}

// ---- snapshot documents -----------------------------------------------------------------------------------------

func validSnapshotDocument(s *store.SnapshotDocumentRecord) error {
	switch {
	case s.Doc.IsZero() || s.Path.IsZero() || s.Content.IsZero():
		return errors.New("index: a snapshot document needs a document, a path and a content")
	case s.Status != store.FileClean && s.Status != store.FileModified && s.Status != store.FileUntracked:
		return fmt.Errorf("index: snapshot document %s has status %q", s.Doc, s.Status)
	case !s.Diverges.Valid():
		return fmt.Errorf("index: snapshot document %s has unknown divergence %q", s.Doc, s.Diverges)
	case s.Stance != "" && !slices.Contains([]string{"current", "future", "past", "mixed"}, s.Stance):
		return fmt.Errorf("index: snapshot document %s has unknown stance %q", s.Doc, s.Stance)
	case s.IntentConfidence < 0 || s.IntentConfidence > 1:
		return fmt.Errorf("index: snapshot document %s has intent confidence %v", s.Doc, s.IntentConfidence)
	}
	return nil
}

// ReplaceSnapshotDocuments implements store.DocumentTx.
func (r *documentRecorder) ReplaceSnapshotDocuments(key store.SnapshotKey, docs iter.Seq[store.SnapshotDocumentRecord]) error {
	if !key.Kind.Valid() {
		return r.fail(fmt.Errorf("index: unknown snapshot kind %q", key.Kind))
	}
	if _, _, err := snapshotLookup("", key); err != nil {
		return r.fail(err)
	}
	r.queue(func(b *batcher) error {
		keep := map[string]bool{}
		err := chunks(docs, store.DocumentUnitRows, func(group []store.SnapshotDocumentRecord) error {
			for i := range group {
				if err := validSnapshotDocument(&group[i]); err != nil {
					return err
				}
				if keep[group[i].Doc.String()] {
					return fmt.Errorf("index: snapshot document %s appears twice", group[i].Doc)
				}
				keep[group[i].Doc.String()] = true
			}
			return b.add(len(group), func(u *unit) error {
				snap, err := u.snapshot(key)
				if err != nil {
					return err
				}
				for i := range group {
					if err := u.putSnapshotDocument(key, snap, &group[i]); err != nil {
						return err
					}
				}
				return nil
			})
		})
		if err != nil {
			return err
		}
		return b.add(1, func(u *unit) error {
			snap, err := u.snapshot(key)
			if err != nil {
				return err
			}
			stale, err := queryAll(u, scanString, `SELECT doc_id FROM snapshot_documents WHERE snapshot_id = ?
				ORDER BY doc_id`, snap.id)
			if err != nil {
				return err
			}
			for _, uid := range stale {
				if keep[uid] {
					continue
				}
				if err := u.exec(`DELETE FROM snapshot_documents WHERE snapshot_id = ? AND doc_id = ?`, snap.id, uid); err != nil {
					return err
				}
				if err := u.emit(EntitySnapshotDocument, uid, feedView(key, snap.primary), store.OpDelete, ""); err != nil {
					return err
				}
			}
			return nil
		})
	})
	return nil
}

func (u *unit) putSnapshotDocument(key store.SnapshotKey, snap snapshotRow, s *store.SnapshotDocumentRecord) error {
	last, err := u.commitID(s.LastChanged, "last changed")
	if err != nil {
		return err
	}
	// The intent and lifecycle columns are NOT NULL and the L1 intent engine owns them (ScoreStore.SetL1Classification).
	// Contract: a row this pass inserts is unclassified (the Default* values, confidence 0) until the L1 derive step
	// of the same pipeline run classifies it, and the L1 generation is bumped only after derive, so no reader sees
	// them as a result. A record that leaves a group empty keeps the stored values on an existing row.
	intent, confidence, basis := nullStr(s.Intent), any(nil), nullStr(s.IntentBasis)
	if s.Intent != "" {
		confidence = s.IntentConfidence
	}
	if err := u.displaceSnapshotDocument(key, snap, s); err != nil {
		return err
	}
	res, err := u.tx.Exec(`INSERT INTO snapshot_documents(snapshot_id, doc_id, path, content_id, status,
			last_changed_commit_id, intent, intent_confidence, intent_basis, stance, lifecycle_base,
			lifecycle_base_basis, diverges_from_default)
		SELECT ?1, d.id, ?3, ct.id, ?5, ?6, COALESCE(?7, '`+store.DefaultIntent+`'), COALESCE(?8, 0),
			COALESCE(?9, '`+store.DefaultIntentBasis+`'), COALESCE(?10, '`+store.DefaultStance+`'),
			COALESCE(?11, '`+store.DefaultLifecycleBase+`'), COALESCE(?12, '`+store.DefaultLifecycleBasis+`'), ?13
		FROM documents d, contents ct WHERE d.id = ?2 AND ct.content_oid = ?4
		ON CONFLICT(snapshot_id, doc_id) DO UPDATE SET path = excluded.path, content_id = excluded.content_id,
			status = excluded.status, last_changed_commit_id = excluded.last_changed_commit_id,
			intent = COALESCE(?7, snapshot_documents.intent),
			intent_confidence = COALESCE(?8, snapshot_documents.intent_confidence),
			intent_basis = COALESCE(?9, snapshot_documents.intent_basis),
			stance = COALESCE(?10, snapshot_documents.stance),
			lifecycle_base = COALESCE(?11, snapshot_documents.lifecycle_base),
			lifecycle_base_basis = COALESCE(?12, snapshot_documents.lifecycle_base_basis),
			diverges_from_default = excluded.diverges_from_default`,
		snap.id, s.Doc.String(), s.Path.String(), s.Content.String(), string(s.Status), last, intent, confidence,
		basis, nullStr(s.Stance), nullStr(s.LifecycleBase), nullStr(s.LifecycleBaseBasis), nullStr(string(s.Diverges)))
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return notFound("document " + s.Doc.String() + " or content " + s.Content.String())
	}
	return u.emitSnapshotDocument(key, snap, s.Doc.String())
}

// displaceSnapshotDocument deletes the row of another document that still holds s's path in the snapshot: the path
// now belongs to s's document (a file deleted and added again, or a rename onto a path another document left).
// Paths are unique per snapshot, and the stale sweep of a replacement runs after the upserts, so without this the
// upsert fails. A displaced document that the replacement keeps is inserted again at its new path.
func (u *unit) displaceSnapshotDocument(key store.SnapshotKey, snap snapshotRow, s *store.SnapshotDocumentRecord) error {
	others, err := queryAll(u, scanString, `SELECT doc_id FROM snapshot_documents
		WHERE snapshot_id = ? AND path = ? AND doc_id <> ? ORDER BY doc_id`, snap.id, s.Path.String(), s.Doc.String())
	if err != nil {
		return err
	}
	for _, uid := range others {
		if err := u.exec(`DELETE FROM snapshot_documents WHERE snapshot_id = ? AND doc_id = ?`, snap.id, uid); err != nil {
			return err
		}
		if err := u.emit(EntitySnapshotDocument, uid, feedView(key, snap.primary), store.OpDelete, ""); err != nil {
			return err
		}
	}
	return nil
}

func (u *unit) emitSnapshotDocument(key store.SnapshotKey, snap snapshotRow, uid string) error {
	var path, content, status, intent, basis, stance, life, lifeBasis string
	var conf float64
	var last, div sql.NullString
	if err := u.tx.QueryRow(`SELECT sd.path, ct.content_oid, sd.status, lc.oid, sd.intent, sd.intent_confidence,
			sd.intent_basis, sd.stance, sd.lifecycle_base, sd.lifecycle_base_basis, sd.diverges_from_default
		FROM snapshot_documents sd JOIN contents ct ON ct.id = sd.content_id
		LEFT JOIN commits lc ON lc.id = sd.last_changed_commit_id WHERE sd.snapshot_id = ? AND sd.doc_id = ?`,
		snap.id, uid).Scan(&path, &content, &status, &last, &intent, &conf, &basis, &stance, &life, &lifeBasis,
		&div); err != nil {
		return err
	}
	return u.emit(EntitySnapshotDocument, uid, feedView(key, snap.primary), store.OpUpsert,
		sum(path, content, status, last.String, intent, conf, basis, stance, life, lifeBasis, div.String))
}

// ---- lineage edges ----------------------------------------------------------------------------------------------

func validEdge(e *store.LineageEdge) error {
	switch {
	case e.Type != store.EdgeDerivedFrom && e.Type != store.EdgeRenamedFrom:
		return fmt.Errorf("index: unknown lineage edge type %q", e.Type)
	case e.Src.IsZero() || e.Dst.IsZero() || e.Src == e.Dst:
		return errors.New("index: a lineage edge needs two different documents")
	case e.Tier != store.TierDirect && e.Tier != store.TierStructural:
		return fmt.Errorf("index: unknown lineage tier %q", e.Tier)
	case e.Confidence < 0 || e.Confidence > 1:
		return fmt.Errorf("index: lineage confidence %v is not between 0 and 1", e.Confidence)
	}
	return nil
}

func edgeKey(e *store.LineageEdge) string {
	return string(e.Type) + "\x00" + e.Src.String() + "\x00" + e.Dst.String()
}

// ReplaceLineageEdges implements store.DocumentTx.
func (r *documentRecorder) ReplaceLineageEdges(edges iter.Seq[store.LineageEdge]) error {
	r.queue(func(b *batcher) error {
		keep := map[string]bool{}
		err := chunks(edges, store.DocumentUnitRows, func(group []store.LineageEdge) error {
			for i := range group {
				if err := validEdge(&group[i]); err != nil {
					return err
				}
				keep[edgeKey(&group[i])] = true
			}
			return b.add(len(group), func(u *unit) error {
				id, err := u.defaultSnapshotID()
				if err != nil {
					return err
				}
				for i := range group {
					e := &group[i]
					if err := u.exec(`INSERT INTO relationships(snapshot_id, src_kind, src_id, type, dst_kind, dst_id,
							tier, confidence, rule_id) VALUES (?, 'doc', ?, ?, 'doc', ?, ?, ?, ?)
						ON CONFLICT(snapshot_id, src_kind, src_id, type, dst_kind, dst_id, rule_id)
						DO UPDATE SET tier = excluded.tier, confidence = excluded.confidence`,
						id, e.Src.String(), string(e.Type), e.Dst.String(), string(e.Tier), e.Confidence,
						store.LineageRuleID); err != nil {
						return err
					}
				}
				return nil
			})
		})
		if err != nil {
			return err
		}
		return b.add(1, func(u *unit) error {
			id, err := u.defaultSnapshotID()
			if err != nil {
				return err
			}
			stale, err := queryAll(u, scanString, `SELECT type || char(0) || src_id || char(0) || dst_id FROM relationships
				WHERE snapshot_id = ? AND rule_id = ? AND type IN ('DERIVED_FROM', 'RENAMED_FROM')`, id, store.LineageRuleID)
			if err != nil {
				return err
			}
			for _, k := range stale {
				if keep[k] {
					continue
				}
				parts := strings.Split(k, "\x00")
				if err := u.exec(`DELETE FROM relationships WHERE snapshot_id = ? AND rule_id = ? AND type = ?
					AND src_id = ? AND dst_id = ?`, id, store.LineageRuleID, parts[0], parts[1], parts[2]); err != nil {
					return err
				}
			}
			return nil
		})
	})
	return nil
}

func (u *unit) defaultSnapshotID() (int64, error) {
	var id int64
	switch err := u.tx.QueryRow(`SELECT id FROM snapshots WHERE repo_id = ? AND is_default = 1`, u.repo).Scan(&id); {
	case errors.Is(err, sql.ErrNoRows):
		return 0, notFound("default snapshot")
	case err != nil:
		return 0, err
	}
	return id, nil
}

// ---- first seen -------------------------------------------------------------------------------------------------

// RecordFirstSeen implements store.DocumentTx. The moment is kept in fs_observations as a row with change 'created'
// (decisions/m3b-05-first-seen.md).
func (r *documentRecorder) RecordFirstSeen(path core.RepoPath, at time.Time) error {
	if path.IsZero() || at.IsZero() {
		return r.fail(errors.New("index: first seen needs a path and a time"))
	}
	ms := at.UTC().UnixMilli()
	r.queue(func(b *batcher) error {
		return b.add(1, func(u *unit) error {
			return u.exec(`INSERT INTO fs_observations(repo_id, path, observed_at, change)
				SELECT ?1, ?2, ?3, 'created' WHERE NOT EXISTS
					(SELECT 1 FROM fs_observations WHERE repo_id = ?1 AND path = ?2 AND change = 'created')`,
				u.repo, path.String(), ms)
		})
	})
	return nil
}

// ForgetFirstSeen implements store.DocumentTx.
func (r *documentRecorder) ForgetFirstSeen(path core.RepoPath) error {
	if path.IsZero() {
		return r.fail(errors.New("index: forgetting a first seen needs a path"))
	}
	r.queue(func(b *batcher) error {
		return b.add(1, func(u *unit) error {
			return u.exec(`DELETE FROM fs_observations WHERE repo_id = ? AND path = ? AND change = 'created'`,
				u.repo, path.String())
		})
	})
	return nil
}

// movedPrefix is the meta key prefix of a provisional document that was replaced by a real one.
const movedPrefix = "prov_moved:"

// keepProvisionalMove remembers where a provisional document (p_) stood before it is deleted, so a client that still
// holds its uid finds the document that replaced it (the documents pass swaps a first scan's p_ documents for real
// ones in place: lead-86). The meta table is not derived data, so this adds no feed row and is no part of the dump.
func (u *unit) keepProvisionalMove(uid string) error {
	id, err := core.ParseDocUID(uid)
	if err != nil || id.Kind() != core.DocProvisional {
		return nil
	}
	return u.exec(`INSERT INTO meta(key, value) SELECT ?, d.origin_path FROM documents d WHERE d.id = ?
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, movedPrefix+uid, uid)
}
