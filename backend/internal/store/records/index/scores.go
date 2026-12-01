package index

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"iter"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
)

// EntityScores is the feed entity kind of the score store (S4): one row per column group per unit, with the entity id
// the group's name ("classification", "freshness", ...), and "l2" for BeginL2.
const EntityScores = "scores"

// The feed entity ids of the score store that are not the plain name of a setter.
const (
	scoreTopicClusters = "topic_clusters"
	scoreComponents    = "components"
	scoreL2            = "l2"
)

// Scores is the SQLite implementation of store.ScoreStore for one repository's index (snapshot_documents'
// classification columns, doc_scores, topic_clusters and members, graph_components, islands and the meta rows of
// the L2 run).
type Scores struct {
	db   *infra.DB
	repo string
	// x runs the units: its batcher packs steps into lane units, and its page helper serves the reads.
	x *Index
}

var _ store.ScoreStore = (*Scores)(nil)

// NewScores returns the score store of repository repoID on db, which must be an opened index database with a
// writer lane; a read-only DB serves only the reader side. repoID is the repository the feed rows carry.
func NewScores(db *infra.DB, repoID string) (*Scores, error) {
	if db == nil || db.Kind() != infra.KindIndex {
		return nil, errors.New("index: need an open index database")
	}
	if repoID == "" {
		return nil, errors.New("index: need a repository id")
	}
	return &Scores{db: db, repo: repoID, x: &Index{db: db, repo: repoID}}, nil
}

// scoreRecorder is the store.ScoreTx handed to the caller's function: it checks what it can at call time and records
// the writes, which Update applies in units after the function returns.
type scoreRecorder struct {
	s   *Scores
	ops []func(*batcher) error
	err error
}

var _ store.ScoreTx = (*scoreRecorder)(nil)

func (r *scoreRecorder) fail(err error) error {
	if r.err == nil {
		r.err = err
	}
	return err
}

func (r *scoreRecorder) queue(op func(*batcher) error) { r.ops = append(r.ops, op) }

var _ store.AtomicScoreWriter = (*Scores)(nil)

// Update implements store.ScoreWriter.
func (s *Scores) Update(ctx context.Context, fn func(store.ScoreTx) error) error {
	return s.update(ctx, fn, false)
}

// UpdateAtomic implements store.AtomicScoreWriter: every write of fn is applied in one transaction.
func (s *Scores) UpdateAtomic(ctx context.Context, fn func(store.ScoreTx) error) error {
	return s.update(ctx, fn, true)
}

func (s *Scores) update(ctx context.Context, fn func(store.ScoreTx) error, atomic bool) error {
	rec := &scoreRecorder{s: s}
	if err := fn(rec); err != nil {
		return err
	}
	if rec.err != nil {
		return rec.err
	}
	b := &batcher{ctx: ctx, x: s.x, atomic: atomic}
	for _, op := range rec.ops {
		if err := op(b); err != nil {
			return err
		}
	}
	return b.flush()
}

func checkScoreKey(key store.SnapshotKey) error {
	if !key.Kind.Valid() {
		return fmt.Errorf("index: unknown snapshot kind %q", key.Kind)
	}
	return nil
}

func checkScoreDoc(d core.DocUID) error {
	if d.IsZero() {
		return errors.New("index: a score row needs a document")
	}
	return nil
}

func checkJSON(what, s string) error {
	if s != "" && !jsontext.Value(s).IsValid() {
		return fmt.Errorf("index: %s is not valid JSON", what)
	}
	return nil
}

func checkUnit(what string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 1 {
		return fmt.Errorf("index: %s %v is outside [0, 1]", what, v)
	}
	return nil
}

func checkPercent(what string, v int) error {
	if v < 0 || v > 100 {
		return fmt.Errorf("index: %s %d is outside [0, 100]", what, v)
	}
	return nil
}

func inSet(v string, set ...string) bool {
	return slices.Contains(set, v)
}

var (
	intentBases  = []string{"frontmatter", "path", "structure", "ai_hypothesis", "user"}
	stances      = []string{"current", "future", "past", "mixed"}
	lifecycleSet = []string{"active", "completed", "superseded", "archived", "historical"}
)

// setGroup queues one column-group setter: docs are read in chunks of at most ScoreUnitRows, each chunk one unit that
// applies every item and emits one feed row. apply returns a line that stands for the row it wrote in the unit's
// content hash. A document or snapshot the store does not have fails the unit with ErrNotFound.
func setGroup[T any](r *scoreRecorder, key store.SnapshotKey, group string, docs iter.Seq[T], apply func(*unit, int64, *T) (string, error)) error {
	if err := checkScoreKey(key); err != nil {
		return r.fail(err)
	}
	r.queue(func(b *batcher) error {
		return chunks(docs, store.ScoreUnitRows, func(c []T) error {
			return b.add(len(c), func(u *unit) error {
				snap, err := u.snapshot(key)
				if err != nil {
					return err
				}
				h := sha256.New()
				for i := range c {
					line, err := apply(u, snap.id, &c[i])
					if err != nil {
						return err
					}
					_, _ = fmt.Fprintln(h, line)
				}
				return u.emit(EntityScores, group, feedView(key, snap.primary), store.OpUpsert, hex.EncodeToString(h.Sum(nil)))
			})
		})
	})
	return nil
}

// execOne runs an update that must match exactly one row.
func (u *unit) execOne(what, q string, args ...any) error {
	res, err := u.tx.Exec(q, args...)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return notFound(what)
	}
	return nil
}

// updateScore updates the doc_scores row of doc. cols is the SET list ("col = ?, ..." for args). A non-empty
// explanation is merged into the row's explanation JSON under mergeKey.
func updateScore(u *unit, snapID int64, doc core.DocUID, cols string, args []any, mergeKey, explanation string) error {
	if explanation != "" {
		cols += `, explanation = json_set(explanation, '$.` + mergeKey + `', json(?))`
		args = append(args, explanation)
	}
	args = append(args, snapID, doc.String())
	return u.execOne("doc_scores row of "+doc.String(), `UPDATE doc_scores SET `+cols+` WHERE snapshot_id = ? AND doc_id = ?`, args...)
}

// SetL1Classification implements store.ScoreTx.
func (r *scoreRecorder) SetL1Classification(key store.SnapshotKey, docs iter.Seq[store.DocClassification]) error {
	return setGroup(r, key, "classification", docs, func(u *unit, snap int64, c *store.DocClassification) (string, error) {
		switch {
		case checkScoreDoc(c.Doc) != nil:
			return "", checkScoreDoc(c.Doc)
		case c.Intent == "":
			return "", fmt.Errorf("index: classification of %s has no intent", c.Doc)
		case checkUnit("intent confidence", c.IntentConfidence) != nil:
			return "", checkUnit("intent confidence", c.IntentConfidence)
		case !inSet(c.IntentBasis, intentBases...):
			return "", fmt.Errorf("index: classification of %s has intent basis %q", c.Doc, c.IntentBasis)
		case !inSet(c.Stance, stances...):
			return "", fmt.Errorf("index: classification of %s has stance %q", c.Doc, c.Stance)
		case !inSet(c.LifecycleBase, lifecycleSet...):
			return "", fmt.Errorf("index: classification of %s has lifecycle %q", c.Doc, c.LifecycleBase)
		case c.LifecycleBaseBasis == "":
			return "", fmt.Errorf("index: classification of %s has no lifecycle basis", c.Doc)
		}
		err := u.execOne("snapshot document "+c.Doc.String(), `UPDATE snapshot_documents SET intent = ?, intent_confidence = ?,
				intent_basis = ?, stance = ?, lifecycle_base = ?, lifecycle_base_basis = ? WHERE snapshot_id = ? AND doc_id = ?`,
			c.Intent, c.IntentConfidence, c.IntentBasis, c.Stance, c.LifecycleBase, c.LifecycleBaseBasis, snap, c.Doc.String())
		return fmt.Sprint(c.Doc, c.Intent, c.IntentConfidence, c.IntentBasis, c.Stance, c.LifecycleBase, c.LifecycleBaseBasis), err
	})
}

// SetFreshness implements store.ScoreTx.
func (r *scoreRecorder) SetFreshness(key store.SnapshotKey, docs iter.Seq[store.FreshnessScore]) error {
	return setGroup(r, key, "freshness", docs, func(u *unit, snap int64, f *store.FreshnessScore) (string, error) {
		switch {
		case checkScoreDoc(f.Doc) != nil:
			return "", checkScoreDoc(f.Doc)
		case math.IsNaN(f.AgeDays) || math.IsInf(f.AgeDays, 0) || f.AgeDays < 0:
			return "", fmt.Errorf("index: freshness of %s has age %v", f.Doc, f.AgeDays)
		case !f.BaselineKind.Valid():
			return "", fmt.Errorf("index: freshness of %s has baseline kind %q", f.Doc, f.BaselineKind)
		case !f.Band.Valid():
			return "", fmt.Errorf("index: freshness of %s has band %q", f.Doc, f.Band)
		case f.Freshness != nil && checkPercent("freshness", *f.Freshness) != nil:
			return "", checkPercent("freshness", *f.Freshness)
		case checkJSON("freshness explanation", f.Explanation) != nil:
			return "", checkJSON("freshness explanation", f.Explanation)
		}
		err := updateScore(u, snap, f.Doc, `age_days = ?, baseline_kind = ?, baseline_commit_oid = ?, freshness = ?, freshness_band = ?`,
			[]any{f.AgeDays, string(f.BaselineKind), nullOID(f.BaselineCommit), nullInt(f.Freshness), string(f.Band)},
			"freshness", f.Explanation)
		return fmt.Sprint(f.Doc, f.AgeDays, f.BaselineKind, f.BaselineCommit, nullInt(f.Freshness), f.Band, f.Explanation), wrapNeeded(err)
	})
}

// SetValidity implements store.ScoreTx.
func (r *scoreRecorder) SetValidity(key store.SnapshotKey, docs iter.Seq[store.ValidityScore]) error {
	return setGroup(r, key, "validity", docs, func(u *unit, snap int64, v *store.ValidityScore) (string, error) {
		switch {
		case checkScoreDoc(v.Doc) != nil:
			return "", checkScoreDoc(v.Doc)
		case !v.Validity.Valid():
			return "", fmt.Errorf("index: validity of %s is %q", v.Doc, v.Validity)
		case checkJSON("validity explanation", v.Explanation) != nil:
			return "", checkJSON("validity explanation", v.Explanation)
		}
		err := updateScore(u, snap, v.Doc, `validity = ?`, []any{string(v.Validity)}, "validity", v.Explanation)
		return fmt.Sprint(v.Doc, v.Validity, v.Explanation), wrapNeeded(err)
	})
}

// SetAuthority implements store.ScoreTx.
func (r *scoreRecorder) SetAuthority(key store.SnapshotKey, docs iter.Seq[store.AuthorityScore]) error {
	return setGroup(r, key, "authority", docs, func(u *unit, snap int64, a *store.AuthorityScore) (string, error) {
		switch {
		case checkScoreDoc(a.Doc) != nil:
			return "", checkScoreDoc(a.Doc)
		case checkPercent("authority", a.Authority) != nil:
			return "", checkPercent("authority", a.Authority)
		case checkJSON("authority explanation", a.Explanation) != nil:
			return "", checkJSON("authority explanation", a.Explanation)
		}
		err := updateScore(u, snap, a.Doc, `authority = ?`, []any{a.Authority}, "authority", a.Explanation)
		return fmt.Sprint(a.Doc, a.Authority, a.Explanation), wrapNeeded(err)
	})
}

// SetRanks implements store.ScoreTx.
func (r *scoreRecorder) SetRanks(key store.SnapshotKey, docs iter.Seq[store.DocRank]) error {
	return setGroup(r, key, "ranks", docs, func(u *unit, snap int64, d *store.DocRank) (string, error) {
		if err := checkScoreDoc(d.Doc); err != nil {
			return "", err
		}
		if d.AuthorityRank != nil && *d.AuthorityRank < 1 {
			return "", fmt.Errorf("index: authority rank %d of %s is below 1", *d.AuthorityRank, d.Doc)
		}
		var cluster any
		if d.TopicCluster != "" {
			if err := checkClusterKey(d.TopicCluster); err != nil {
				return "", err
			}
			var id int64
			err := u.tx.QueryRow(`SELECT id FROM topic_clusters WHERE snapshot_id = ? AND cluster_key = ?`, snap, d.TopicCluster).Scan(&id)
			if errors.Is(err, sql.ErrNoRows) {
				return "", notFound("topic cluster " + d.TopicCluster)
			} else if err != nil {
				return "", err
			}
			cluster = id
		}
		err := updateScore(u, snap, d.Doc, `authority_rank = ?, topic_cluster_id = ?`, []any{nullInt(d.AuthorityRank), cluster}, "", "")
		return fmt.Sprint(d.Doc, nullInt(d.AuthorityRank), d.TopicCluster), wrapNeeded(err)
	})
}

func nullFloat(p *float64) any {
	if p == nil {
		return nil
	}
	return *p
}

// SetDecay implements store.ScoreTx.
func (r *scoreRecorder) SetDecay(key store.SnapshotKey, docs iter.Seq[store.DecayScore]) error {
	return setGroup(r, key, "decay", docs, func(u *unit, snap int64, d *store.DecayScore) (string, error) {
		if err := checkScoreDoc(d.Doc); err != nil {
			return "", err
		}
		for _, v := range []*float64{d.DecaySensitivity, d.DecayRisk} {
			if v != nil {
				if err := checkUnit("decay value", *v); err != nil {
					return "", err
				}
			}
		}
		err := updateScore(u, snap, d.Doc, `decay_sensitivity = ?, decay_risk = ?`, []any{nullFloat(d.DecaySensitivity), nullFloat(d.DecayRisk)}, "", "")
		return fmt.Sprint(d.Doc, nullFloat(d.DecaySensitivity), nullFloat(d.DecayRisk)), wrapNeeded(err)
	})
}

// SetCompletion implements store.ScoreTx.
func (r *scoreRecorder) SetCompletion(key store.SnapshotKey, docs iter.Seq[store.CompletionScore]) error {
	return setGroup(r, key, "completion", docs, func(u *unit, snap int64, c *store.CompletionScore) (string, error) {
		if err := checkScoreDoc(c.Doc); err != nil {
			return "", err
		}
		if c.Completion != nil {
			if err := checkUnit("completion", *c.Completion); err != nil {
				return "", err
			}
		}
		err := upsertCompletion(u, snap, c.Doc, c.Completion)
		return fmt.Sprint(c.Doc, nullFloat(c.Completion)), err
	})
}

// upsertCompletion sets doc_scores.completion. Completion is L1, so it is set before BeginL2 has written the
// document's row: a missing row is created with the defaults (as_of 0, which BeginL2 replaces) and BeginL2 keeps
// the completion. The document must be in the snapshot.
func upsertCompletion(u *unit, snapID int64, doc core.DocUID, completion *float64) error {
	d := &store.DocScoreDefaults
	res, err := u.tx.Exec(`INSERT INTO doc_scores(snapshot_id, doc_id, age_days, baseline_kind, baseline_commit_oid, freshness,
			freshness_band, validity, authority, authority_rank, topic_cluster_id, decay_sensitivity, decay_risk, completion, explanation, as_of)
		SELECT snapshot_id, doc_id, ?, ?, NULL, NULL, ?, ?, ?, NULL, NULL, NULL, NULL, ?, ?, 0
		FROM snapshot_documents WHERE snapshot_id = ? AND doc_id = ?
		ON CONFLICT(snapshot_id, doc_id) DO UPDATE SET completion = excluded.completion`,
		d.AgeDays, string(d.BaselineKind), string(d.Band), string(d.Validity), d.Authority, nullFloat(completion), d.Explanation,
		snapID, doc.String())
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return notFound("snapshot document " + doc.String())
	}
	return nil
}

// SetLifecycleL2 implements store.ScoreTx.
func (r *scoreRecorder) SetLifecycleL2(key store.SnapshotKey, docs iter.Seq[store.LifecycleL2]) error {
	return setGroup(r, key, "lifecycle", docs, func(u *unit, snap int64, l *store.LifecycleL2) (string, error) {
		switch {
		case checkScoreDoc(l.Doc) != nil:
			return "", checkScoreDoc(l.Doc)
		case !inSet(l.Judged, lifecycleSet...):
			return "", fmt.Errorf("index: judged lifecycle %q of %s", l.Judged, l.Doc)
		case !l.Final.Valid():
			return "", fmt.Errorf("index: final lifecycle %q of %s", l.Final, l.Doc)
		}
		err := u.execOne("snapshot document "+l.Doc.String(), `UPDATE snapshot_documents SET lifecycle_judged = ?, lifecycle_final = ?,
				lifecycle_final_basis = ?, is_session_artifact = ? WHERE snapshot_id = ? AND doc_id = ?`,
			l.Judged, string(l.Final), nullStr(l.FinalBasis), boolInt(l.IsSessionArtifact), snap, l.Doc.String())
		return fmt.Sprint(l.Doc, l.Judged, l.Final, l.FinalBasis, l.IsSessionArtifact), err
	})
}

// SetAuthorityLabels implements store.ScoreTx.
func (r *scoreRecorder) SetAuthorityLabels(key store.SnapshotKey, docs iter.Seq[store.AuthorityLabel]) error {
	return setGroup(r, key, "labels", docs, func(u *unit, snap int64, l *store.AuthorityLabel) (string, error) {
		switch {
		case checkScoreDoc(l.Doc) != nil:
			return "", checkScoreDoc(l.Doc)
		case !l.Label.Valid():
			return "", fmt.Errorf("index: authority label %q of %s", l.Label, l.Doc)
		}
		err := u.execOne("snapshot document "+l.Doc.String(), `UPDATE snapshot_documents SET authority_label = ?, authority_contested = ?
				WHERE snapshot_id = ? AND doc_id = ?`, string(l.Label), boolInt(l.Contested), snap, l.Doc.String())
		return fmt.Sprint(l.Doc, l.Label, l.Contested), err
	})
}

// wrapNeeded adds the BeginL2 hint to a missing doc_scores row.
func wrapNeeded(err error) error {
	if errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("%w (BeginL2 has not run for the snapshot?)", err)
	}
	return err
}

func checkClusterKey(k string) error {
	if len(k) != store.ClusterKeyHexLen || strings.ToLower(k) != k {
		return fmt.Errorf("index: topic cluster key %q is not %d lower-case hex characters", k, store.ClusterKeyHexLen)
	}
	if _, err := hex.DecodeString(k); err != nil {
		return fmt.Errorf("index: topic cluster key %q is not hex", k)
	}
	return nil
}

func checkCluster(c *store.TopicCluster) error {
	switch {
	case checkClusterKey(c.Key) != nil:
		return checkClusterKey(c.Key)
	case !c.Kind.Valid():
		return fmt.Errorf("index: cluster %s has kind %q", c.Key, c.Kind)
	case len(c.Members) == 0:
		return fmt.Errorf("index: cluster %s has no members", c.Key)
	case len(c.Members) > store.MaxClusterMembers:
		return fmt.Errorf("index: cluster %s has %d members, more than %d", c.Key, len(c.Members), store.MaxClusterMembers)
	case checkJSON("cluster explanation", c.Explanation) != nil:
		return checkJSON("cluster explanation", c.Explanation)
	}
	seen := make(map[string]bool, len(c.Members))
	for i := range c.Members {
		m := &c.Members[i]
		switch {
		case checkScoreDoc(m.Doc) != nil:
			return checkScoreDoc(m.Doc)
		case seen[m.Doc.String()]:
			return fmt.Errorf("index: cluster %s has %s twice", c.Key, m.Doc)
		case !m.Role.Valid():
			return fmt.Errorf("index: cluster %s member %s has role %q", c.Key, m.Doc, m.Role)
		case m.Similarity != nil && checkUnit("similarity", *m.Similarity) != nil:
			return checkUnit("similarity", *m.Similarity)
		}
		seen[m.Doc.String()] = true
	}
	return nil
}

// ReplaceTopicClusters implements store.ScoreTx. It is one unit, however many rows: a step is never split.
func (r *scoreRecorder) ReplaceTopicClusters(key store.SnapshotKey, clusters []store.TopicCluster) error {
	if err := checkScoreKey(key); err != nil {
		return r.fail(err)
	}
	keys := make(map[string]bool, len(clusters))
	rows := 0
	for i := range clusters {
		if err := checkCluster(&clusters[i]); err != nil {
			return r.fail(err)
		}
		if keys[clusters[i].Key] {
			return r.fail(fmt.Errorf("index: two clusters with key %s", clusters[i].Key))
		}
		keys[clusters[i].Key] = true
		rows += 1 + len(clusters[i].Members)
	}
	r.queue(func(b *batcher) error {
		return b.add(rows, func(u *unit) error { return replaceClusters(u, key, clusters) })
	})
	return nil
}

func replaceClusters(u *unit, key store.SnapshotKey, clusters []store.TopicCluster) error {
	snap, err := u.snapshot(key)
	if err != nil {
		return err
	}
	for _, q := range []string{
		`DELETE FROM topic_cluster_members WHERE cluster_id IN (SELECT id FROM topic_clusters WHERE snapshot_id = ?)`,
		`DELETE FROM topic_clusters WHERE snapshot_id = ?`,
		// The cluster ids of the old clusters are gone: no rank may point at one.
		`UPDATE doc_scores SET topic_cluster_id = NULL WHERE snapshot_id = ? AND topic_cluster_id IS NOT NULL`,
	} {
		if err := u.exec(q, snap.id); err != nil {
			return err
		}
	}
	h := sha256.New()
	for i := range clusters {
		c := &clusters[i]
		explanation := c.Explanation
		if explanation == "" {
			explanation = "{}"
		}
		var canonical any
		if !c.Canonical.IsZero() {
			canonical = c.Canonical.String()
		}
		res, err := u.tx.Exec(`INSERT INTO topic_clusters(snapshot_id, cluster_key, kind, label, canonical_doc_id, authority_gap,
				is_contested, explanation) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			snap.id, c.Key, string(c.Kind), c.Label, canonical, nullInt(c.AuthorityGap), boolInt(c.IsContested), explanation)
		if err != nil {
			return err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintln(h, c.Key, c.Kind, c.Label, c.Canonical, nullInt(c.AuthorityGap), c.IsContested, explanation)
		for j := range c.Members {
			m := &c.Members[j]
			var n int
			if err := u.tx.QueryRow(`SELECT count(*) FROM snapshot_documents WHERE snapshot_id = ? AND doc_id = ?`, snap.id, m.Doc.String()).Scan(&n); err != nil {
				return err
			}
			if n == 0 {
				return notFound("snapshot document " + m.Doc.String())
			}
			if err := u.exec(`INSERT INTO topic_cluster_members(cluster_id, doc_id, similarity, role) VALUES (?, ?, ?, ?)`,
				id, m.Doc.String(), nullFloat(m.Similarity), string(m.Role)); err != nil {
				return err
			}
			_, _ = fmt.Fprintln(h, m.Doc, nullFloat(m.Similarity), m.Role)
		}
	}
	return u.emit(EntityScores, scoreTopicClusters, feedView(key, snap.primary), store.OpUpsert, hex.EncodeToString(h.Sum(nil)))
}

// ReplaceComponents implements store.ScoreTx. It is one unit, however many rows: a step is never split.
func (r *scoreRecorder) ReplaceComponents(key store.SnapshotKey, components []store.Component, islands []store.Island) error {
	if err := checkScoreKey(key); err != nil {
		return r.fail(err)
	}
	ids := make(map[int]bool, len(components))
	nodes := map[engine.Node]int{}
	rows := len(islands)
	for i := range components {
		c := &components[i]
		if ids[c.ID] {
			return r.fail(fmt.Errorf("index: two components with id %d", c.ID))
		}
		ids[c.ID] = true
		for _, n := range c.Nodes {
			if err := checkNode("component", n); err != nil {
				return r.fail(err)
			}
			if prev, ok := nodes[n]; ok {
				return r.fail(fmt.Errorf("index: node %s %s is in components %d and %d", n.Kind, n.ID, prev, c.ID))
			}
			nodes[n] = c.ID
		}
		rows += len(c.Nodes)
	}
	seen := map[int]bool{}
	for i := range islands {
		is := &islands[i]
		switch {
		case !ids[is.Component]:
			return r.fail(fmt.Errorf("index: island of component %d, which has no component", is.Component))
		case seen[is.Component]:
			return r.fail(fmt.Errorf("index: two islands of component %d", is.Component))
		case is.DocCount < 0 || is.FileCount < 0:
			return r.fail(fmt.Errorf("index: island of component %d has a negative count", is.Component))
		case checkJSON("island explanation", is.Explanation) != nil:
			return r.fail(checkJSON("island explanation", is.Explanation))
		}
		seen[is.Component] = true
	}
	r.queue(func(b *batcher) error {
		return b.add(max(rows, 1), func(u *unit) error { return replaceComponents(u, key, components, islands) })
	})
	return nil
}

func replaceComponents(u *unit, key store.SnapshotKey, components []store.Component, islands []store.Island) error {
	snap, err := u.snapshot(key)
	if err != nil {
		return err
	}
	for _, t := range []string{"graph_components", "islands"} {
		if err := u.exec(`DELETE FROM `+t+` WHERE snapshot_id = ?`, snap.id); err != nil {
			return err
		}
	}
	h := sha256.New()
	for i := range components {
		c := &components[i]
		for _, n := range c.Nodes {
			if err := u.exec(`INSERT INTO graph_components(snapshot_id, component_id, node_kind, node_id) VALUES (?, ?, ?, ?)`,
				snap.id, c.ID, string(n.Kind), n.ID); err != nil {
				return err
			}
			_, _ = fmt.Fprintln(h, c.ID, n.Kind, n.ID)
		}
	}
	for i := range islands {
		is := &islands[i]
		explanation := is.Explanation
		if explanation == "" {
			explanation = "{}"
		}
		if err := u.exec(`INSERT INTO islands(snapshot_id, component_id, doc_count, file_count, newest_change_time,
				oldest_change_time, label, explanation) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			snap.id, is.Component, is.DocCount, is.FileCount, unixMilliOrNil(is.Newest), unixMilliOrNil(is.Oldest),
			nullStr(is.Label), explanation); err != nil {
			return err
		}
		_, _ = fmt.Fprintln(h, is.Component, is.DocCount, is.FileCount, is.Newest.UnixMilli(), is.Oldest.UnixMilli(), is.Label, explanation)
	}
	return u.emit(EntityScores, scoreComponents, feedView(key, snap.primary), store.OpUpsert, hex.EncodeToString(h.Sum(nil)))
}

// BeginL2 implements store.ScoreTx. The first unit drops the scores of documents the snapshot lost; then each
// unit of at most ScoreUnitRows documents resets that range's L2 columns and writes its doc_scores rows; the last
// step writes the meta rows and the feed row.
func (r *scoreRecorder) BeginL2(key store.SnapshotKey, asOf time.Time, ledgerHash string) error {
	return r.beginL2(key, asOf, ledgerHash, true)
}

// PrepareL2 implements store.ScoreTx: BeginL2 without the reset, so every column keeps the previous pass's value
// until its engine's ResetL2Columns.
func (r *scoreRecorder) PrepareL2(key store.SnapshotKey, asOf time.Time, ledgerHash string) error {
	return r.beginL2(key, asOf, ledgerHash, false)
}

func (r *scoreRecorder) beginL2(key store.SnapshotKey, asOf time.Time, ledgerHash string, reset bool) error {
	if err := checkScoreKey(key); err != nil {
		return r.fail(err)
	}
	if asOf.IsZero() {
		return r.fail(errors.New("index: BeginL2 needs the as_of time"))
	}
	asOfMs := asOf.UTC().UnixMilli()
	r.queue(func(b *batcher) error {
		ctx := b.ctx
		snapID, err := r.s.readSnapshotID(ctx, key)
		if err != nil {
			return err
		}
		if err := b.add(store.ScoreUnitRows, func(u *unit) error { return clearL2(u, snapID) }); err != nil {
			return err
		}
		var last string
		for {
			ids, err := r.s.docIDsAfter(ctx, snapID, last, store.ScoreUnitRows)
			if err != nil {
				return err
			}
			if len(ids) == 0 {
				break
			}
			lo, hi := ids[0], ids[len(ids)-1]
			last = hi
			if err := b.add(len(ids), func(u *unit) error { return beginL2Range(u, snapID, lo, hi, asOfMs, reset) }); err != nil {
				return err
			}
			if len(ids) < store.ScoreUnitRows {
				break
			}
		}
		return b.add(1, func(u *unit) error {
			snap, err := u.snapshot(key)
			if err != nil {
				return err
			}
			for _, kv := range [][2]string{{"as_of", strconv.FormatInt(asOfMs, 10)}, {"ledger_hash", ledgerHash}} {
				if err := u.exec(`INSERT INTO meta(key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, kv[0], kv[1]); err != nil {
					return err
				}
			}
			return u.emit(EntityScores, scoreL2, feedView(key, snap.primary), store.OpUpsert, ledgerHash)
		})
	})
	return nil
}

// clearL2 deletes the doc_scores rows of documents the snapshot no longer has. Everything else an L2 pass publishes
// (findings, evidence, matches, aliases, attention items, clusters, components, islands) stays until the pass
// replaces it: the findings family in one transaction at the end of the snapshot's checks (derive's staged swap,
// decisions/b2-46-settled.md), the others by their engine's own atomic replace. An engine that fails leaves the
// previous rows.
func clearL2(u *unit, snapID int64) error {
	return u.exec(`DELETE FROM doc_scores WHERE snapshot_id = ?1 AND doc_id NOT IN (SELECT doc_id FROM snapshot_documents WHERE snapshot_id = ?1)`, snapID)
}

// beginL2Range resets the L2 columns of the snapshot documents lo..hi and writes their doc_scores rows with the
// defaults. completion (L1) is not touched on an existing row. Without reset it only adds the missing rows (with the
// defaults) and moves as_of.
func beginL2Range(u *unit, snapID int64, lo, hi string, asOfMs int64, reset bool) error {
	d := &store.DocScoreDefaults
	if !reset {
		return u.exec(`INSERT INTO doc_scores(snapshot_id, doc_id, age_days, baseline_kind, baseline_commit_oid, freshness,
				freshness_band, validity, authority, authority_rank, topic_cluster_id, decay_sensitivity, decay_risk, explanation, as_of)
			SELECT snapshot_id, doc_id, ?, ?, NULL, NULL, ?, ?, ?, NULL, NULL, NULL, NULL, ?, ?
			FROM snapshot_documents WHERE snapshot_id = ? AND doc_id BETWEEN ? AND ?
			ON CONFLICT(snapshot_id, doc_id) DO UPDATE SET as_of = excluded.as_of`,
			d.AgeDays, string(d.BaselineKind), string(d.Band), string(d.Validity), d.Authority, d.Explanation, asOfMs,
			snapID, lo, hi)
	}
	if err := u.exec(`UPDATE snapshot_documents SET lifecycle_judged = NULL, lifecycle_final = NULL, lifecycle_final_basis = NULL,
			authority_label = NULL, authority_contested = 0, is_session_artifact = 0
		WHERE snapshot_id = ? AND doc_id BETWEEN ? AND ?`, snapID, lo, hi); err != nil {
		return err
	}
	return u.exec(`INSERT INTO doc_scores(snapshot_id, doc_id, age_days, baseline_kind, baseline_commit_oid, freshness,
			freshness_band, validity, authority, authority_rank, topic_cluster_id, decay_sensitivity, decay_risk, explanation, as_of)
		SELECT snapshot_id, doc_id, ?, ?, NULL, NULL, ?, ?, ?, NULL, NULL, NULL, NULL, ?, ?
		FROM snapshot_documents WHERE snapshot_id = ? AND doc_id BETWEEN ? AND ?
		ON CONFLICT(snapshot_id, doc_id) DO UPDATE SET age_days = excluded.age_days, baseline_kind = excluded.baseline_kind,
			baseline_commit_oid = NULL, freshness = NULL, freshness_band = excluded.freshness_band,
			validity = excluded.validity, authority = excluded.authority, authority_rank = NULL, topic_cluster_id = NULL,
			decay_sensitivity = NULL, decay_risk = NULL, explanation = excluded.explanation, as_of = excluded.as_of`,
		d.AgeDays, string(d.BaselineKind), string(d.Band), string(d.Validity), d.Authority, d.Explanation, asOfMs,
		snapID, lo, hi)
}

// l2Reset is how ResetL2Columns returns one L2 column to what BeginL2 gives it.
type l2Reset struct {
	table, col string
	def        any
	// group is the column group (the setter's feed entity id); explain the key of its part of the explanation.
	group, explain string
}

var l2Resets = func() map[engine.Column]l2Reset {
	d := &store.DocScoreDefaults
	m := map[engine.Column]l2Reset{}
	add := func(table, group, explain string, cols ...any) {
		for i := 0; i < len(cols); i += 2 {
			col := cols[i].(string)
			m[engine.Column(table+"."+col)] = l2Reset{table: table, col: col, def: cols[i+1], group: group, explain: explain}
		}
	}
	add("doc_scores", "freshness", "freshness", "age_days", d.AgeDays, "baseline_kind", string(d.BaselineKind),
		"baseline_commit_oid", nil, "freshness", nil, "freshness_band", string(d.Band))
	add("doc_scores", "validity", "validity", "validity", string(d.Validity))
	add("doc_scores", "authority", "authority", "authority", d.Authority)
	add("doc_scores", "ranks", "", "authority_rank", nil, "topic_cluster_id", nil)
	add("doc_scores", "decay", "", "decay_sensitivity", nil, "decay_risk", nil)
	add("snapshot_documents", "lifecycle", "", "lifecycle_judged", nil, "lifecycle_final", nil,
		"lifecycle_final_basis", nil, "is_session_artifact", 0)
	add("snapshot_documents", "labels", "", "authority_label", nil, "authority_contested", 0)
	return m
}()

// ResetL2Columns implements store.ScoreTx: one step that updates the snapshot's rows in place (no copy) and emits one
// feed row per column group it reset.
func (r *scoreRecorder) ResetL2Columns(key store.SnapshotKey, cols []engine.Column) error {
	if err := checkScoreKey(key); err != nil {
		return r.fail(err)
	}
	sets := map[string][]string{}
	args := map[string][]any{}
	var explain, groups []string
	for _, c := range slices.Compact(slices.Sorted(slices.Values(cols))) {
		rs, ok := l2Resets[c]
		if !ok {
			return r.fail(fmt.Errorf("index: %s is not an L2 score column", c))
		}
		sets[rs.table] = append(sets[rs.table], rs.col+" = ?")
		args[rs.table] = append(args[rs.table], rs.def)
		if rs.explain != "" && !slices.Contains(explain, rs.explain) {
			explain = append(explain, rs.explain)
		}
		if !slices.Contains(groups, rs.group) {
			groups = append(groups, rs.group)
		}
	}
	if len(groups) == 0 {
		return nil
	}
	if len(explain) > 0 {
		paths := make([]string, len(explain))
		for i, e := range explain {
			paths[i] = "'$." + e + "'"
		}
		sets["doc_scores"] = append(sets["doc_scores"], "explanation = json_remove(explanation, "+strings.Join(paths, ", ")+")")
	}
	slices.Sort(groups)
	r.queue(func(b *batcher) error {
		return b.add(store.ScoreUnitRows, func(u *unit) error {
			snap, err := u.snapshot(key)
			if err != nil {
				return err
			}
			for _, table := range []string{"doc_scores", "snapshot_documents"} {
				if len(sets[table]) == 0 {
					continue
				}
				if err := u.exec(`UPDATE `+table+` SET `+strings.Join(sets[table], ", ")+` WHERE snapshot_id = ?`,
					append(slices.Clone(args[table]), snap.id)...); err != nil {
					return err
				}
			}
			for _, g := range groups {
				if err := u.emit(EntityScores, g, feedView(key, snap.primary), store.OpUpsert, "reset"); err != nil {
					return err
				}
			}
			return nil
		})
	})
	return nil
}
