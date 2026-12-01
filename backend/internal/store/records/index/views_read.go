package index

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"

	"plumb.app/backend/internal/store"
)

const (
	listCochange      = "cochange"
	listCapsules      = "capsules"
	listHealthReports = "health_reports"
)

var _ store.ViewReader = (*Views)(nil)

func (v *Views) snapshotID(ctx context.Context, key store.SnapshotKey) (int64, error) {
	s, ok, err := lookupSnapshot(func(q string, a ...any) scanner { return v.db.Readers().QueryRowContext(ctx, q, a...) }, v.repo, key)
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, notFound("snapshot " + string(key.Kind) + ":" + key.Name)
	}
	return s.id, nil
}

func atMs(n int64) time.Time { return time.UnixMilli(n).UTC() }

// ChangeReport implements store.ViewReader.
func (v *Views) ChangeReport(ctx context.Context, oldOID, newOID string, ruleVersion int) (store.ChangeReportRecord, error) {
	c := store.ChangeReportRecord{OldContentOID: oldOID, NewContentOID: newOID}
	var report string
	err := v.db.Readers().QueryRowContext(ctx, `SELECT rule_version, report, rewrite_ratio FROM change_reports
		WHERE old_content_oid = ? AND new_content_oid = ? AND rule_version = ?`, oldOID, newOID, ruleVersion).
		Scan(&c.RuleVersion, &report, &c.RewriteRatio)
	if errors.Is(err, sql.ErrNoRows) {
		return c, notFound("change report " + oldOID + " " + newOID)
	}
	c.Report = []byte(report)
	return c, err
}

// Cochange implements store.ViewReader.
func (v *Views) Cochange(ctx context.Context, docID string, p store.Page) ([]store.CochangeRecord, store.Cursor, error) {
	after, err := decodeCursor(p.Cursor, listCochange, 2)
	if err != nil {
		return nil, "", err
	}
	q, args := `SELECT scope_kind, scope_id, scope_changes, co_updates, missed_since_doc_change, p_update, lift, through_commit_oid
		FROM cochange_stats WHERE repo_id = ? AND doc_id = ?`, []any{v.repo, docID}
	if after != nil {
		q += ` AND (scope_kind, scope_id) > (?, ?)`
		args = append(args, after[0], after[1])
	}
	return page(ctx, v.x, listCochange, p, q+` ORDER BY scope_kind, scope_id LIMIT ?`, args,
		func(r *sql.Rows) (store.CochangeRecord, []string, error) {
			c := store.CochangeRecord{DocID: docID}
			var kind string
			err := r.Scan(&kind, &c.ScopeID, &c.ScopeChanges, &c.CoUpdates, &c.MissedSinceDocChange, &c.PUpdate, &c.Lift, &c.ThroughCommitOID)
			c.ScopeKind = store.CochangeScope(kind)
			return c, []string{kind, c.ScopeID}, err
		})
}

const capsuleColumns = `subsystem_key, budget_tokens, capsule_hash, token_estimate, markdown, json, built_at`

func scanCapsule(r interface{ Scan(...any) error }) (store.CapsuleRecord, error) {
	var c store.CapsuleRecord
	var js string
	var at int64
	err := r.Scan(&c.Subsystem, &c.BudgetTokens, &c.CapsuleHash, &c.TokenEstimate, &c.Markdown, &js, &at)
	c.JSON, c.BuiltAt = []byte(js), atMs(at)
	return c, err
}

// Capsule implements store.ViewReader.
func (v *Views) Capsule(ctx context.Context, key store.SnapshotKey, subsystem string, budgetTokens int) (store.CapsuleRecord, error) {
	id, err := v.snapshotID(ctx, key)
	if err != nil {
		return store.CapsuleRecord{}, err
	}
	c, err := scanCapsule(v.db.Readers().QueryRowContext(ctx, `SELECT `+capsuleColumns+` FROM capsules
		WHERE snapshot_id = ? AND subsystem_key = ? AND budget_tokens = ?`, id, subsystem, budgetTokens))
	if errors.Is(err, sql.ErrNoRows) {
		return c, notFound("capsule " + subsystem + " " + strconv.Itoa(budgetTokens))
	}
	return c, err
}

// Capsules implements store.ViewReader.
func (v *Views) Capsules(ctx context.Context, key store.SnapshotKey, p store.Page) ([]store.CapsuleRecord, store.Cursor, error) {
	after, err := decodeCursor(p.Cursor, listCapsules, 2)
	if err != nil {
		return nil, "", err
	}
	id, err := v.snapshotID(ctx, key)
	if err != nil {
		return nil, "", err
	}
	q, args := `SELECT `+capsuleColumns+` FROM capsules WHERE snapshot_id = ?`, []any{id}
	if after != nil {
		n, err := strconv.Atoi(after[1])
		if err != nil {
			return nil, "", store.ErrInvalidCursor
		}
		q += ` AND (subsystem_key, budget_tokens) > (?, ?)`
		args = append(args, after[0], n)
	}
	return page(ctx, v.x, listCapsules, p, q+` ORDER BY subsystem_key, budget_tokens LIMIT ?`, args,
		func(r *sql.Rows) (store.CapsuleRecord, []string, error) {
			c, err := scanCapsule(r)
			return c, []string{c.Subsystem, strconv.Itoa(c.BudgetTokens)}, err
		})
}

// Briefing implements store.ViewReader.
func (v *Views) Briefing(ctx context.Context, key store.SnapshotKey, stage store.BriefingStage) (store.BriefingRecord, error) {
	id, err := v.snapshotID(ctx, key)
	if err != nil {
		return store.BriefingRecord{}, err
	}
	b := store.BriefingRecord{Stage: stage}
	var js string
	var at int64
	err = v.db.Readers().QueryRowContext(ctx, `SELECT json, built_at FROM briefings WHERE snapshot_id = ? AND stage = ?`, id, string(stage)).Scan(&js, &at)
	if errors.Is(err, sql.ErrNoRows) {
		return b, notFound("briefing " + string(stage))
	}
	b.JSON, b.BuiltAt = []byte(js), atMs(at)
	return b, err
}

// HealthReports implements store.ViewReader.
func (v *Views) HealthReports(ctx context.Context, key store.SnapshotKey, p store.Page) ([]store.HealthReportRecord, store.Cursor, error) {
	after, err := decodeCursor(p.Cursor, listHealthReports, 1)
	if err != nil {
		return nil, "", err
	}
	id, err := v.snapshotID(ctx, key)
	if err != nil {
		return nil, "", err
	}
	q, args := `SELECT computed_at, metrics, counts, headline FROM health_reports WHERE snapshot_id = ?`, []any{id}
	if after != nil {
		n, err := strconv.ParseInt(after[0], 10, 64)
		if err != nil {
			return nil, "", store.ErrInvalidCursor
		}
		q += ` AND computed_at < ?`
		args = append(args, n)
	}
	return page(ctx, v.x, listHealthReports, p, q+` ORDER BY computed_at DESC LIMIT ?`, args,
		func(r *sql.Rows) (store.HealthReportRecord, []string, error) {
			var c store.HealthReportRecord
			var at int64
			var m, k string
			err := r.Scan(&at, &m, &k, &c.Headline)
			c.ComputedAt, c.Metrics, c.Counts = atMs(at), []byte(m), []byte(k)
			return c, []string{strconv.FormatInt(at, 10)}, err
		})
}

// SystemGraph implements store.ViewReader.
func (v *Views) SystemGraph(ctx context.Context, key store.SnapshotKey) (store.SystemGraphRecord, error) {
	id, err := v.snapshotID(ctx, key)
	if err != nil {
		return store.SystemGraphRecord{}, err
	}
	var g, c string
	var at int64
	err = v.db.Readers().QueryRowContext(ctx, `SELECT graph, decision_counts, built_at FROM system_graphs WHERE snapshot_id = ?`, id).Scan(&g, &c, &at)
	if errors.Is(err, sql.ErrNoRows) {
		return store.SystemGraphRecord{}, notFound("system graph")
	}
	return store.SystemGraphRecord{Graph: []byte(g), DecisionCounts: []byte(c), BuiltAt: atMs(at)}, err
}

// SystemDecisionCounts implements store.ViewReader.
func (v *Views) SystemDecisionCounts(ctx context.Context, key store.SnapshotKey) ([]byte, error) {
	id, err := v.snapshotID(ctx, key)
	if err != nil {
		return nil, err
	}
	var c string
	err = v.db.Readers().QueryRowContext(ctx, `SELECT decision_counts FROM system_graphs WHERE snapshot_id = ?`, id).Scan(&c)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, notFound("system graph")
	}
	return []byte(c), err
}

const listDecisionWatches = "decision_watches"

const decisionWatchColumns = `decision_key, watch_id, ordinal, kind, pattern, text`

func scanDecisionWatch(r *sql.Rows) (store.DecisionWatchRecord, error) {
	var w store.DecisionWatchRecord
	err := r.Scan(&w.DecisionKey, &w.ID, &w.Ordinal, &w.Kind, &w.Pattern, &w.Text)
	return w, err
}

// DecisionWatches implements store.ViewReader.
func (v *Views) DecisionWatches(ctx context.Context, key store.SnapshotKey, decisionKeys []string) ([]store.DecisionWatchRecord, error) {
	if len(decisionKeys) > store.MaxDecisionWatchKeys {
		return nil, errors.New("index: too many decisions in one decision watches read")
	}
	id, err := v.snapshotID(ctx, key)
	if err != nil {
		return nil, err
	}
	if len(decisionKeys) == 0 {
		return nil, nil
	}
	args := []any{id}
	for _, k := range decisionKeys {
		args = append(args, k)
	}
	rows, err := v.db.Readers().QueryContext(ctx, `SELECT `+decisionWatchColumns+` FROM decision_watches WHERE snapshot_id = ? AND decision_key IN (`+
		strings.TrimSuffix(strings.Repeat("?,", len(decisionKeys)), ",")+`) ORDER BY decision_key, ordinal, watch_id`, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []store.DecisionWatchRecord
	for rows.Next() {
		w, err := scanDecisionWatch(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// AllDecisionWatches implements store.ViewReader.
func (v *Views) AllDecisionWatches(ctx context.Context, key store.SnapshotKey, p store.Page) ([]store.DecisionWatchRecord, store.Cursor, error) {
	after, err := decodeCursor(p.Cursor, listDecisionWatches, 2)
	if err != nil {
		return nil, "", err
	}
	id, err := v.snapshotID(ctx, key)
	if err != nil {
		return nil, "", err
	}
	q, args := `SELECT `+decisionWatchColumns+` FROM decision_watches WHERE snapshot_id = ?`, []any{id}
	if after != nil {
		q += ` AND (decision_key, watch_id) > (?, ?)`
		args = append(args, after[0], after[1])
	}
	return page(ctx, v.x, listDecisionWatches, p, q+` ORDER BY decision_key, watch_id LIMIT ?`, args,
		func(r *sql.Rows) (store.DecisionWatchRecord, []string, error) {
			w, err := scanDecisionWatch(r)
			return w, []string{w.DecisionKey, w.ID}, err
		})
}
