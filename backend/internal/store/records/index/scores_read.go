package index

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/store"
)

// The lists of the score store that issue cursors.
const (
	listClassifications = "score_classifications"
	listDocScores       = "score_docs"
	listTopicClusters   = "score_clusters"
	listComponentNodes  = "score_component_nodes"
	listIslands         = "score_islands"
)

var _ store.ScoreReader = (*Scores)(nil)

// readSnapshotID resolves key on the read pool, or fails with ErrNotFound.
func (s *Scores) readSnapshotID(ctx context.Context, key store.SnapshotKey) (int64, error) {
	snap, ok, err := lookupSnapshot(s.x.row(ctx), s.repo, key)
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, notFound("snapshot " + entityID(key))
	}
	return snap.id, nil
}

// docIDsAfter returns the ids of the snapshot's documents after id, in order, at most limit of them.
func (s *Scores) docIDsAfter(ctx context.Context, snapID int64, after string, limit int) ([]string, error) {
	rows, err := s.db.Readers().QueryContext(ctx, `SELECT doc_id FROM snapshot_documents WHERE snapshot_id = ? AND doc_id > ?
		ORDER BY doc_id LIMIT ?`, snapID, after, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// scoreList runs a keyset-paged list over the snapshot: base is "SELECT ... FROM ... WHERE snapshot_id = ?" plus
// any fixed conditions (its arguments in args after the snapshot id); keyCols is the sort key as a column list, and
// scan reads one row and returns its key parts.
func scoreList[T any](ctx context.Context, s *Scores, key store.SnapshotKey, list string, p store.Page, base, keyCols string,
	args []any, scan func(*sql.Rows) (T, []string, error),
) ([]T, store.Cursor, error) {
	n := strings.Count(keyCols, ",") + 1
	after, err := decodeCursor(p.Cursor, list, n)
	if err != nil {
		return nil, "", err
	}
	id, err := s.readSnapshotID(ctx, key)
	if err != nil {
		return nil, "", err
	}
	q := base
	all := append([]any{id}, args...)
	if after != nil {
		q += ` AND (` + keyCols + `) > (?` + strings.Repeat(", ?", n-1) + `)`
		for _, a := range after {
			all = append(all, a)
		}
	}
	q += ` ORDER BY ` + keyCols + ` LIMIT ?`
	return page(ctx, s.x, list, p, q, all, scan)
}

// Classifications implements store.ScoreReader.
func (s *Scores) Classifications(ctx context.Context, key store.SnapshotKey, p store.Page) ([]store.DocClassification, store.Cursor, error) {
	return scoreList(ctx, s, key, listClassifications, p,
		`SELECT doc_id, intent, intent_confidence, intent_basis, stance, lifecycle_base, lifecycle_base_basis
		FROM snapshot_documents WHERE snapshot_id = ?`, "doc_id", nil,
		func(rows *sql.Rows) (store.DocClassification, []string, error) {
			var c store.DocClassification
			var uid string
			if err := rows.Scan(&uid, &c.Intent, &c.IntentConfidence, &c.IntentBasis, &c.Stance, &c.LifecycleBase, &c.LifecycleBaseBasis); err != nil {
				return c, nil, err
			}
			var err error
			c.Doc, err = core.ParseDocUID(uid)
			return c, []string{uid}, err
		})
}

// DocScores implements store.ScoreReader.
func (s *Scores) DocScores(ctx context.Context, key store.SnapshotKey, p store.Page) ([]store.DocScoreRecord, store.Cursor, error) {
	return scoreList(ctx, s, key, listDocScores, p,
		`SELECT s.doc_id, s.age_days, s.baseline_kind, s.baseline_commit_oid, s.freshness, s.freshness_band, s.validity, s.authority,
			s.authority_rank, c.cluster_key, s.decay_sensitivity, s.decay_risk, s.completion, s.explanation, s.as_of
		FROM doc_scores s LEFT JOIN topic_clusters c ON c.id = s.topic_cluster_id WHERE s.snapshot_id = ?`, "s.doc_id", nil,
		func(rows *sql.Rows) (store.DocScoreRecord, []string, error) {
			var (
				r                         store.DocScoreRecord
				uid, kind, band, validity string
				commit, cluster           sql.NullString
				fresh, rank               sql.NullInt64
				sens, risk, completion    sql.NullFloat64
				asOf                      int64
			)
			if err := rows.Scan(&uid, &r.AgeDays, &kind, &commit, &fresh, &band, &validity, &r.Authority, &rank, &cluster,
				&sens, &risk, &completion, &r.Explanation, &asOf); err != nil {
				return r, nil, err
			}
			var err error
			if r.Doc, err = core.ParseDocUID(uid); err != nil {
				return r, nil, err
			}
			if r.BaselineCommit, err = parseOID(commit); err != nil {
				return r, nil, err
			}
			r.BaselineKind, r.Band, r.Validity = store.BaselineKind(kind), store.FreshnessBand(band), store.Validity(validity)
			r.Freshness, r.AuthorityRank, r.TopicCluster = intPtr(fresh), intPtr(rank), cluster.String
			r.DecaySensitivity, r.DecayRisk, r.Completion = floatPtr(sens), floatPtr(risk), floatPtr(completion)
			r.AsOf = millis(asOf)
			return r, []string{uid}, nil
		})
}

func floatPtr(n sql.NullFloat64) *float64 {
	if !n.Valid {
		return nil
	}
	return &n.Float64
}

// TopicClusters implements store.ScoreReader.
func (s *Scores) TopicClusters(ctx context.Context, key store.SnapshotKey, p store.Page) ([]store.TopicCluster, store.Cursor, error) {
	type row struct {
		id int64
		c  store.TopicCluster
	}
	got, next, err := scoreList(ctx, s, key, listTopicClusters, p,
		`SELECT id, cluster_key, kind, label, canonical_doc_id, authority_gap, is_contested, explanation
		FROM topic_clusters WHERE snapshot_id = ?`, "cluster_key", nil,
		func(rows *sql.Rows) (row, []string, error) {
			var r row
			var kind string
			var canonical sql.NullString
			var gap sql.NullInt64
			var contested int
			if err := rows.Scan(&r.id, &r.c.Key, &kind, &r.c.Label, &canonical, &gap, &contested, &r.c.Explanation); err != nil {
				return r, nil, err
			}
			r.c.Kind, r.c.AuthorityGap, r.c.IsContested = store.ClusterKind(kind), intPtr(gap), contested != 0
			if canonical.Valid {
				var err error
				if r.c.Canonical, err = core.ParseDocUID(canonical.String); err != nil {
					return r, nil, err
				}
			}
			return r, []string{r.c.Key}, nil
		})
	if err != nil {
		return nil, "", err
	}
	out := make([]store.TopicCluster, len(got))
	byID := make(map[int64]int, len(got))
	args := make([]any, len(got))
	for i := range got {
		out[i] = got[i].c
		byID[got[i].id] = i
		args[i] = got[i].id
	}
	if len(got) == 0 {
		return out, next, nil
	}
	rows, err := s.db.Readers().QueryContext(ctx, `SELECT cluster_id, doc_id, similarity, role FROM topic_cluster_members
		WHERE cluster_id IN (?`+strings.Repeat(", ?", len(got)-1)+`) ORDER BY cluster_id, doc_id`, args...)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id int64
		var uid, role string
		var sim sql.NullFloat64
		if err := rows.Scan(&id, &uid, &sim, &role); err != nil {
			return nil, "", err
		}
		m := store.ClusterMember{Similarity: floatPtr(sim), Role: store.ClusterRole(role)}
		if m.Doc, err = core.ParseDocUID(uid); err != nil {
			return nil, "", err
		}
		i := byID[id]
		out[i].Members = append(out[i].Members, m)
	}
	return out, next, rows.Err()
}

// Components implements store.ScoreReader.
func (s *Scores) Components(ctx context.Context, key store.SnapshotKey, component int, p store.Page) ([]engine.Node, store.Cursor, error) {
	return scoreList(ctx, s, key, listComponentNodes, p,
		`SELECT node_kind, node_id FROM graph_components WHERE snapshot_id = ? AND component_id = ?`, "node_kind, node_id",
		[]any{component},
		func(rows *sql.Rows) (engine.Node, []string, error) {
			var kind, id string
			err := rows.Scan(&kind, &id)
			return engine.Node{Kind: engine.NodeKind(kind), ID: id}, []string{kind, id}, err
		})
}

// Islands implements store.ScoreReader.
func (s *Scores) Islands(ctx context.Context, key store.SnapshotKey, p store.Page) ([]store.Island, store.Cursor, error) {
	return scoreList(ctx, s, key, listIslands, p,
		`SELECT component_id, doc_count, file_count, newest_change_time, oldest_change_time, label, explanation
		FROM islands WHERE snapshot_id = ?`, "component_id", nil,
		func(rows *sql.Rows) (store.Island, []string, error) {
			var is store.Island
			var newest, oldest sql.NullInt64
			var label sql.NullString
			if err := rows.Scan(&is.Component, &is.DocCount, &is.FileCount, &newest, &oldest, &label, &is.Explanation); err != nil {
				return is, nil, err
			}
			is.Label = label.String
			if newest.Valid {
				is.Newest = millis(newest.Int64)
			}
			if oldest.Valid {
				is.Oldest = millis(oldest.Int64)
			}
			return is, []string{strconv.Itoa(is.Component)}, nil
		})
}

// RunMeta implements store.ScoreReader. meta is one key/value table per repository index, so the as_of and ledger
// hash are those of the repository's last L2 pass.
func (s *Scores) RunMeta(ctx context.Context, key store.SnapshotKey) (store.RunMeta, error) {
	if _, err := s.readSnapshotID(ctx, key); err != nil {
		return store.RunMeta{}, err
	}
	var a, h sql.NullString
	if err := s.db.Readers().QueryRowContext(ctx, `SELECT
		(SELECT value FROM meta WHERE key = 'as_of'), (SELECT value FROM meta WHERE key = 'ledger_hash')`).Scan(&a, &h); err != nil {
		return store.RunMeta{}, err
	}
	if !a.Valid {
		return store.RunMeta{}, notFound("L2 run meta of snapshot " + entityID(key))
	}
	ms, err := strconv.ParseInt(a.String, 10, 64)
	if err != nil {
		return store.RunMeta{}, errors.New("index: meta.as_of is not a number")
	}
	return store.RunMeta{AsOf: time.UnixMilli(ms).UTC(), LedgerHash: h.String}, nil
}

// LifecycleL2 returns the L2 lifecycle columns of one snapshot document (lifecycle_judged, lifecycle_final,
// lifecycle_final_basis, is_session_artifact). ok is false when the document is not in the snapshot or no engine has
// written lifecycle_final since BeginL2 (the column is NULL). It is not part of store.ScoreReader: callers reach it
// through an optional interface, as the topics engine does.
func (s *Scores) LifecycleL2(ctx context.Context, key store.SnapshotKey, doc core.DocUID) (store.LifecycleL2, bool, error) {
	id, err := s.readSnapshotID(ctx, key)
	if err != nil {
		return store.LifecycleL2{}, false, err
	}
	var judged, final, basis sql.NullString
	var session int
	err = s.db.Readers().QueryRowContext(ctx, `SELECT lifecycle_judged, lifecycle_final, lifecycle_final_basis, is_session_artifact
		FROM snapshot_documents WHERE snapshot_id = ? AND doc_id = ?`, id, doc.String()).Scan(&judged, &final, &basis, &session)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return store.LifecycleL2{}, false, nil
	case err != nil:
		return store.LifecycleL2{}, false, err
	case !final.Valid:
		return store.LifecycleL2{}, false, nil
	}
	return store.LifecycleL2{
		Doc: doc, Judged: judged.String, Final: store.LifecycleFinal(final.String), FinalBasis: basis.String,
		IsSessionArtifact: session != 0,
	}, true, nil
}

// AuthorityLabelOf returns the authority label and contested flag of one snapshot document. ok is false when the
// document is not in the snapshot or the topics engine has not labelled it since BeginL2 (the column is NULL).
func (s *Scores) AuthorityLabelOf(ctx context.Context, key store.SnapshotKey, doc core.DocUID) (store.AuthorityLabel, bool, error) {
	id, err := s.readSnapshotID(ctx, key)
	if err != nil {
		return store.AuthorityLabel{}, false, err
	}
	var label sql.NullString
	var contested int
	err = s.db.Readers().QueryRowContext(ctx, `SELECT authority_label, authority_contested FROM snapshot_documents
		WHERE snapshot_id = ? AND doc_id = ?`, id, doc.String()).Scan(&label, &contested)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return store.AuthorityLabel{}, false, nil
	case err != nil:
		return store.AuthorityLabel{}, false, err
	case !label.Valid:
		return store.AuthorityLabel{}, false, nil
	}
	return store.AuthorityLabel{Doc: doc, Label: store.AuthorityLabelKind(label.String), Contested: contested != 0}, true, nil
}
