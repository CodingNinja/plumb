package index

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/agentkind"
	"plumb.app/backend/internal/store"
)

// The lists of the document store that issue cursors. Each key is the sort key of the last row (S8).
const (
	listDocuments         = "documents"
	listSnapshotDocuments = "snapshot_documents"
	listRevisions         = "revisions"
	listRevisionsContent  = "revisions_content"
	listBursts            = "bursts"
	listLineageEdges      = "lineage_edges"
)

// cursorInt reads a numeric part of a cursor this package issued; anything else is an invalid cursor.
func cursorInt(part string, c store.Cursor) (int64, error) {
	n, err := strconv.ParseInt(part, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: %q", store.ErrInvalidCursor, string(c))
	}
	return n, nil
}

func secondsTime(s int64) time.Time { return time.Unix(s, 0).UTC() }

func (d *Documents) requireDocument(ctx context.Context, uid core.DocUID) error {
	var n int
	if err := d.db.Readers().QueryRowContext(ctx, `SELECT count(*) FROM documents WHERE id = ? AND repo_id = ?`,
		uid.String(), d.repo).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return notFound("document " + uid.String())
	}
	return nil
}

func parseOID(s sql.NullString) (core.ObjectID, error) {
	if !s.Valid {
		return core.ObjectID{}, nil
	}
	return core.ParseObjectID(s.String)
}

func parseContent(s sql.NullString) (core.ContentOID, error) {
	if !s.Valid {
		return core.ContentOID{}, nil
	}
	return core.ParseContentOID(s.String)
}

func parsePath(s sql.NullString) (core.RepoPath, error) {
	if !s.Valid {
		return core.RepoPath{}, nil
	}
	return core.ParseRepoPath(s.String)
}

// ---- documents --------------------------------------------------------------------------------------------------

const documentColumns = `SELECT d.id, oc.oid, d.origin_path, d.adapter_id, d.lineage_basis, d.created_time,
		d.created_by_agent FROM documents d LEFT JOIN commits oc ON oc.id = d.origin_commit_id`

func scanDocument(rows interface{ Scan(...any) error }) (store.DocumentRecord, error) {
	var d store.DocumentRecord
	var uid, originPath, basis string
	var origin, agent sql.NullString
	var created sql.NullInt64
	if err := rows.Scan(&uid, &origin, &originPath, &d.AdapterID, &basis, &created, &agent); err != nil {
		return d, err
	}
	var err error
	if d.UID, err = core.ParseDocUID(uid); err != nil {
		return d, err
	}
	if d.Origin, err = parseOID(origin); err != nil {
		return d, err
	}
	if d.OriginPath, err = core.ParseRepoPath(originPath); err != nil {
		return d, err
	}
	d.Basis = store.LineageBasis(basis)
	if created.Valid {
		d.Created = secondsTime(created.Int64)
	}
	d.CreatedByAgent = agentkind.Kind(agent.String)
	return d, nil
}

// loadPaths fills the paths of the given documents.
func (d *Documents) loadPaths(ctx context.Context, docs []store.DocumentRecord) error {
	if len(docs) == 0 {
		return nil
	}
	at := map[string]int{}
	args := make([]any, len(docs))
	for i := range docs {
		at[docs[i].UID.String()] = i
		args[i] = docs[i].UID.String()
	}
	rows, err := d.db.Readers().QueryContext(ctx, `SELECT dp.doc_id, dp.path, fc.oid, tc.oid, dp.via, dp.similarity
		FROM document_paths dp LEFT JOIN commits fc ON fc.id = dp.from_commit_id
		LEFT JOIN commits tc ON tc.id = dp.to_commit_id WHERE dp.doc_id IN (?`+strings.Repeat(", ?", len(args)-1)+`)
		ORDER BY dp.doc_id, COALESCE(fc.committer_time, -1), dp.path, COALESCE(fc.oid, '')`, args...)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var uid, path, via string
		var from, to sql.NullString
		var sim sql.NullFloat64
		if err := rows.Scan(&uid, &path, &from, &to, &via, &sim); err != nil {
			return err
		}
		p := store.DocumentPath{Via: store.PathVia(via)}
		if p.Path, err = core.ParseRepoPath(path); err != nil {
			return err
		}
		if p.From, err = parseOID(from); err != nil {
			return err
		}
		if p.To, err = parseOID(to); err != nil {
			return err
		}
		if sim.Valid {
			v := sim.Float64
			p.Similarity = &v
		}
		docs[at[uid]].Paths = append(docs[at[uid]].Paths, p)
	}
	return rows.Err()
}

// Documents implements store.DocumentReader.
func (d *Documents) Documents(ctx context.Context, p store.Page) ([]store.DocumentRecord, store.Cursor, error) {
	key, err := decodeCursor(p.Cursor, listDocuments, 1)
	if err != nil {
		return nil, "", err
	}
	after := ""
	if key != nil {
		after = key[0]
	}
	docs, next, err := pageOn(ctx, d.db.Readers(), p, documentColumns+` WHERE d.repo_id = ? AND d.id > ?
		ORDER BY d.id LIMIT ?`, []any{d.repo, after},
		func(rows *sql.Rows) (store.DocumentRecord, []string, error) {
			rec, err := scanDocument(rows)
			return rec, []string{rec.UID.String()}, err
		}, func(last []string) store.Cursor { return encodeCursor(listDocuments, last...) })
	if err != nil {
		return nil, "", err
	}
	return docs, next, d.loadPaths(ctx, docs)
}

// Document implements store.DocumentReader.
func (d *Documents) Document(ctx context.Context, uid core.DocUID) (store.DocumentRecord, error) {
	rec, err := scanDocument(d.db.Readers().QueryRowContext(ctx, documentColumns+` WHERE d.id = ? AND d.repo_id = ?`,
		uid.String(), d.repo))
	if errors.Is(err, sql.ErrNoRows) {
		return rec, notFound("document " + uid.String())
	}
	if err != nil {
		return rec, err
	}
	docs := []store.DocumentRecord{rec}
	err = d.loadPaths(ctx, docs)
	return docs[0], err
}

// MovedProvisional returns the path a provisional document (p_) stood at before the documents pass replaced it with
// a real one: the way to find the real document for a uid a client kept from the first scan. ok is false for any
// other uid. (Not part of store.DocumentReader: readers reach it through an optional interface.)
func (d *Documents) MovedProvisional(ctx context.Context, uid core.DocUID) (path core.RepoPath, ok bool, err error) {
	var p string
	err = d.db.Readers().QueryRowContext(ctx, `SELECT value FROM meta WHERE key = ?`, movedPrefix+uid.String()).Scan(&p)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return core.RepoPath{}, false, nil
	case err != nil:
		return core.RepoPath{}, false, err
	}
	path, err = core.ParseRepoPath(p)
	return path, err == nil, err
}

// Paths implements store.DocumentReader.
func (d *Documents) Paths(ctx context.Context, uid core.DocUID) ([]store.DocumentPath, error) {
	rec, err := d.Document(ctx, uid)
	return rec.Paths, err
}

// ---- snapshot documents -----------------------------------------------------------------------------------------

const snapshotDocumentColumns = `SELECT sd.doc_id, sd.path, ct.content_oid, sd.status, lc.oid, sd.intent,
		sd.intent_confidence, sd.intent_basis, sd.stance, sd.lifecycle_base, sd.lifecycle_base_basis,
		sd.diverges_from_default FROM snapshot_documents sd JOIN contents ct ON ct.id = sd.content_id
		LEFT JOIN commits lc ON lc.id = sd.last_changed_commit_id`

func scanSnapshotDocument(rows interface{ Scan(...any) error }) (store.SnapshotDocumentRecord, error) {
	var s store.SnapshotDocumentRecord
	var uid, path, content, status string
	var last, div sql.NullString
	if err := rows.Scan(&uid, &path, &content, &status, &last, &s.Intent, &s.IntentConfidence, &s.IntentBasis,
		&s.Stance, &s.LifecycleBase, &s.LifecycleBaseBasis, &div); err != nil {
		return s, err
	}
	var err error
	if s.Doc, err = core.ParseDocUID(uid); err != nil {
		return s, err
	}
	if s.Path, err = core.ParseRepoPath(path); err != nil {
		return s, err
	}
	if s.Content, err = core.ParseContentOID(content); err != nil {
		return s, err
	}
	if s.LastChanged, err = parseOID(last); err != nil {
		return s, err
	}
	s.Status = store.FileStatus(status)
	s.Diverges = store.Divergence(div.String)
	return s, nil
}

// snapshotID resolves key on the read pool, or fails with ErrNotFound.
func (d *Documents) snapshotID(ctx context.Context, key store.SnapshotKey) (int64, error) {
	s, ok, err := lookupSnapshot(func(q string, a ...any) scanner { return d.db.Readers().QueryRowContext(ctx, q, a...) },
		d.repo, key)
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, notFound("snapshot " + entityID(key))
	}
	return s.id, nil
}

// DocumentAt implements store.DocumentReader.
func (d *Documents) DocumentAt(ctx context.Context, key store.SnapshotKey, path core.RepoPath) (store.SnapshotDocumentRecord, error) {
	id, err := d.snapshotID(ctx, key)
	if err != nil {
		return store.SnapshotDocumentRecord{}, err
	}
	rec, err := scanSnapshotDocument(d.db.Readers().QueryRowContext(ctx, snapshotDocumentColumns+
		` WHERE sd.snapshot_id = ? AND sd.path = ?`, id, path.String()))
	if errors.Is(err, sql.ErrNoRows) {
		return rec, notFound("document at " + path.String())
	}
	return rec, err
}

// SnapshotDocuments implements store.DocumentReader.
func (d *Documents) SnapshotDocuments(ctx context.Context, key store.SnapshotKey, p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
	id, err := d.snapshotID(ctx, key)
	if err != nil {
		return nil, "", err
	}
	cur, err := decodeCursor(p.Cursor, listSnapshotDocuments, 1)
	if err != nil {
		return nil, "", err
	}
	after := ""
	if cur != nil {
		after = cur[0]
	}
	return pageOn(ctx, d.db.Readers(), p, snapshotDocumentColumns+` WHERE sd.snapshot_id = ? AND sd.path > ?
		ORDER BY sd.path LIMIT ?`, []any{id, after},
		func(rows *sql.Rows) (store.SnapshotDocumentRecord, []string, error) {
			rec, err := scanSnapshotDocument(rows)
			return rec, []string{rec.Path.String()}, err
		}, func(last []string) store.Cursor { return encodeCursor(listSnapshotDocuments, last...) })
}

// ---- revisions --------------------------------------------------------------------------------------------------

const revisionColumns = `WITH ` + burstKeys + ` SELECT r.doc_id, c.oid, c.committer_time, r.path, r.old_path, r.change,
		r.content_oid, r.prev_content_oid, r.lines_added, r.lines_deleted, r.sections_added, r.sections_modified,
		r.sections_removed, r.claims_changed, r.tasks_completed, bk.bkey
	FROM revisions r JOIN commits c ON c.id = r.commit_id LEFT JOIN bk ON bk.bid = r.burst_id`

func scanRevision(rows *sql.Rows) (store.RevisionRecord, []string, error) {
	var v store.RevisionRecord
	var uid, oid, path, change string
	var old, content, prev, burst sql.NullString
	var at int64
	var n [7]sql.NullInt64
	if err := rows.Scan(&uid, &oid, &at, &path, &old, &change, &content, &prev, &n[0], &n[1], &n[2], &n[3], &n[4],
		&n[5], &n[6], &burst); err != nil {
		return v, nil, err
	}
	var err error
	if v.Doc, err = core.ParseDocUID(uid); err != nil {
		return v, nil, err
	}
	if v.Commit, err = core.ParseObjectID(oid); err != nil {
		return v, nil, err
	}
	if v.Path, err = core.ParseRepoPath(path); err != nil {
		return v, nil, err
	}
	if v.OldPath, err = parsePath(old); err != nil {
		return v, nil, err
	}
	if v.Content, err = parseContent(content); err != nil {
		return v, nil, err
	}
	if v.PrevContent, err = parseContent(prev); err != nil {
		return v, nil, err
	}
	v.CommitTime = secondsTime(at)
	v.Change = store.RevisionChange(change)
	for i, dst := range []**int{
		&v.LinesAdded, &v.LinesDeleted, &v.SectionsAdded, &v.SectionsModified,
		&v.SectionsRemoved, &v.ClaimsChanged, &v.TasksCompleted,
	} {
		if n[i].Valid {
			x := int(n[i].Int64)
			*dst = &x
		}
	}
	v.Burst = store.BurstID(burst.String)
	return v, []string{strconv.FormatInt(at, 10), oid, uid}, nil
}

// Revisions implements store.DocumentReader.
func (d *Documents) Revisions(ctx context.Context, uid core.DocUID, p store.Page) ([]store.RevisionRecord, store.Cursor, error) {
	cur, err := decodeCursor(p.Cursor, listRevisions, 2)
	if err != nil {
		return nil, "", err
	}
	if err := d.requireDocument(ctx, uid); err != nil {
		return nil, "", err
	}
	q, args := revisionColumns+` WHERE r.doc_id = ?`, []any{uid.String()}
	if cur != nil {
		at, err := cursorInt(cur[0], p.Cursor)
		if err != nil {
			return nil, "", err
		}
		q, args = q+` AND (c.committer_time, c.oid) < (?, ?)`, append(args, at, cur[1])
	}
	return pageOn(ctx, d.db.Readers(), p, q+` ORDER BY c.committer_time DESC, c.oid DESC LIMIT ?`, args,
		scanRevision, func(last []string) store.Cursor { return encodeCursor(listRevisions, last[0], last[1]) })
}

// RevisionsWithContent implements store.DocumentReader.
func (d *Documents) RevisionsWithContent(ctx context.Context, oid core.ContentOID, p store.Page) ([]store.RevisionRecord, store.Cursor, error) {
	cur, err := decodeCursor(p.Cursor, listRevisionsContent, 3)
	if err != nil {
		return nil, "", err
	}
	q, args := revisionColumns+` WHERE r.content_oid = ? AND c.repo_id = ?`, []any{oid.String(), d.repo}
	if cur != nil {
		at, err := cursorInt(cur[0], p.Cursor)
		if err != nil {
			return nil, "", err
		}
		q, args = q+` AND (c.committer_time, c.oid, r.doc_id) < (?, ?, ?)`, append(args, at, cur[1], cur[2])
	}
	return pageOn(ctx, d.db.Readers(), p, q+` ORDER BY c.committer_time DESC, c.oid DESC, r.doc_id DESC LIMIT ?`, args,
		scanRevision, func(last []string) store.Cursor { return encodeCursor(listRevisionsContent, last...) })
}

// RenameSuccessor implements store.DocumentReader.
func (d *Documents) RenameSuccessor(ctx context.Context, path core.RepoPath) (core.RepoPath, bool, error) {
	var to string
	err := d.db.Readers().QueryRowContext(ctx, `SELECT cur.path FROM document_paths old
		JOIN document_paths cur ON cur.doc_id = old.doc_id AND cur.to_commit_id IS NULL AND cur.path <> old.path
		JOIN documents d ON d.id = old.doc_id AND d.repo_id = ?1
		LEFT JOIN commits oc ON oc.id = old.to_commit_id
		WHERE old.path = ?2 AND old.to_commit_id IS NOT NULL
			AND NOT EXISTS (SELECT 1 FROM document_paths live WHERE live.path = ?2 AND live.to_commit_id IS NULL)
		ORDER BY oc.committer_time DESC, old.doc_id, cur.path LIMIT 1`, d.repo, path.String()).Scan(&to)
	if errors.Is(err, sql.ErrNoRows) {
		return core.RepoPath{}, false, nil
	}
	if err != nil {
		return core.RepoPath{}, false, err
	}
	succ, err := core.ParseRepoPath(to)
	return succ, err == nil, err
}

// ---- bursts -----------------------------------------------------------------------------------------------------

// Bursts implements store.DocumentReader.
func (d *Documents) Bursts(ctx context.Context, p store.Page) ([]store.BurstRecord, store.Cursor, error) {
	cur, err := decodeCursor(p.Cursor, listBursts, 3)
	if err != nil {
		return nil, "", err
	}
	q := `WITH ` + burstKeys + ` SELECT b.id, bk.bkey, COALESCE(b.started_time, 0), COALESCE(b.ended_time, 0),
			b.agent_kind, b.branch FROM doc_bursts b JOIN bk ON bk.bid = b.id WHERE b.repo_id = ?`
	args := []any{d.repo}
	if cur != nil {
		started, err := cursorInt(cur[0], p.Cursor)
		if err != nil {
			return nil, "", err
		}
		ended, err := cursorInt(cur[1], p.Cursor)
		if err != nil {
			return nil, "", err
		}
		q, args = q+` AND (COALESCE(b.started_time, 0), COALESCE(b.ended_time, 0), bk.bkey) < (?, ?, ?)`,
			append(args, started, ended, cur[2])
	}
	var ids []int64
	bursts, next, err := pageOn(ctx, d.db.Readers(), p, q+` ORDER BY COALESCE(b.started_time, 0) DESC,
		COALESCE(b.ended_time, 0) DESC, bk.bkey DESC LIMIT ?`, args,
		func(rows *sql.Rows) (store.BurstRecord, []string, error) {
			var b store.BurstRecord
			var id, started, ended int64
			var key string
			var agent, branch sql.NullString
			if err := rows.Scan(&id, &key, &started, &ended, &agent, &branch); err != nil {
				return b, nil, err
			}
			ids = append(ids, id)
			b.ID, b.AgentKind, b.Branch = store.BurstID(key), agentkind.Kind(agent.String), branch.String
			if started != 0 {
				b.Started = secondsTime(started)
			}
			if ended != 0 {
				b.Ended = secondsTime(ended)
			}
			return b, []string{strconv.FormatInt(started, 10), strconv.FormatInt(ended, 10), key}, nil
		}, func(last []string) store.Cursor { return encodeCursor(listBursts, last...) })
	if err != nil {
		return nil, "", err
	}
	return bursts, next, d.loadMembers(ctx, bursts, ids[:len(bursts)]) // the scan also saw the lookahead row
}

func (d *Documents) loadMembers(ctx context.Context, bursts []store.BurstRecord, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	at := map[int64]int{}
	args := make([]any, len(ids))
	for i, id := range ids {
		at[id], args[i] = i, id
	}
	rows, err := d.db.Readers().QueryContext(ctx, `SELECT r.burst_id, r.doc_id, c.oid FROM revisions r
		JOIN commits c ON c.id = r.commit_id WHERE r.burst_id IN (?`+strings.Repeat(", ?", len(args)-1)+`)
		ORDER BY r.burst_id, r.doc_id, c.oid`, args...)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id int64
		var uid, oid string
		if err := rows.Scan(&id, &uid, &oid); err != nil {
			return err
		}
		var m store.BurstMember
		if m.Doc, err = core.ParseDocUID(uid); err != nil {
			return err
		}
		if m.Commit, err = core.ParseObjectID(oid); err != nil {
			return err
		}
		bursts[at[id]].Members = append(bursts[at[id]].Members, m)
	}
	return rows.Err()
}

// ---- divergence, lineage, first seen ----------------------------------------------------------------------------

// DivergenceCounts implements store.DocumentReader.
func (d *Documents) DivergenceCounts(ctx context.Context) ([]store.SnapshotDivergence, error) {
	rows, err := d.db.Readers().QueryContext(ctx, `SELECT s.kind, `+snapshotKeyExpr+` AS skey,
			SUM(sd.diverges_from_default = 'added'), SUM(sd.diverges_from_default = 'modified'),
			SUM(sd.diverges_from_default = 'missing')
		FROM snapshots s JOIN snapshot_documents sd ON sd.snapshot_id = s.id
		WHERE s.repo_id = ? AND s.is_default = 0 AND s.state <> 'evicted'
		GROUP BY s.id HAVING SUM(sd.diverges_from_default IN ('added', 'modified', 'missing')) > 0
		ORDER BY s.kind, skey`, d.repo)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []store.SnapshotDivergence
	for rows.Next() {
		var kind, name string
		var v store.SnapshotDivergence
		if err := rows.Scan(&kind, &name, &v.Added, &v.Modified, &v.Missing); err != nil {
			return nil, err
		}
		v.Key = store.SnapshotKey{Kind: store.SnapshotKind(kind), Name: name}
		out = append(out, v)
	}
	return out, rows.Err()
}

// LineageEdges implements store.DocumentReader.
func (d *Documents) LineageEdges(ctx context.Context, p store.Page) ([]store.LineageEdge, store.Cursor, error) {
	cur, err := decodeCursor(p.Cursor, listLineageEdges, 3)
	if err != nil {
		return nil, "", err
	}
	q, args := `SELECT r.type, r.src_id, r.dst_id, r.tier, r.confidence FROM relationships r
		JOIN snapshots s ON s.id = r.snapshot_id WHERE s.repo_id = ? AND s.is_default = 1 AND r.rule_id = ?
			AND r.type IN ('DERIVED_FROM', 'RENAMED_FROM')`, []any{d.repo, store.LineageRuleID}
	if cur != nil {
		q, args = q+` AND (r.type, r.src_id, r.dst_id) > (?, ?, ?)`, append(args, cur[0], cur[1], cur[2])
	}
	return pageOn(ctx, d.db.Readers(), p, q+` ORDER BY r.type, r.src_id, r.dst_id LIMIT ?`, args,
		func(rows *sql.Rows) (store.LineageEdge, []string, error) {
			var e store.LineageEdge
			var typ, src, dst, tier string
			if err := rows.Scan(&typ, &src, &dst, &tier, &e.Confidence); err != nil {
				return e, nil, err
			}
			var err error
			if e.Src, err = core.ParseDocUID(src); err != nil {
				return e, nil, err
			}
			if e.Dst, err = core.ParseDocUID(dst); err != nil {
				return e, nil, err
			}
			e.Type, e.Tier = store.LineageEdgeType(typ), store.EdgeTier(tier)
			return e, []string{typ, src, dst}, nil
		}, func(last []string) store.Cursor { return encodeCursor(listLineageEdges, last...) })
}

// FirstSeen implements store.DocumentReader.
func (d *Documents) FirstSeen(ctx context.Context, path core.RepoPath) (time.Time, bool, error) {
	var ms sql.NullInt64
	if err := d.db.Readers().QueryRowContext(ctx, `SELECT MIN(observed_at) FROM fs_observations
		WHERE repo_id = ? AND path = ? AND change = 'created'`, d.repo, path.String()).Scan(&ms); err != nil {
		return time.Time{}, false, err
	}
	if !ms.Valid {
		return time.Time{}, false, nil
	}
	return millis(ms.Int64), true, nil
}
