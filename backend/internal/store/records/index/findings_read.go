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
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/store"
)

const (
	listFindings         = "findings"
	listPreviousFindings = "findings_previous"
	listSuppressions     = "suppression_matches"
	listAliases          = "fingerprint_aliases"
	listAttention        = "attention_items"
)

var _ store.FindingReader = (*Findings)(nil)

func (f *Findings) snapshotID(ctx context.Context, key store.SnapshotKey) (int64, error) {
	s, ok, err := lookupSnapshot(f.x.row(ctx), f.repo, key)
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, notFound("snapshot " + string(key.Kind) + ":" + key.Name)
	}
	return s.id, nil
}

// sevRank orders severities critical first.
const sevRank = `CASE f.severity WHEN 'critical' THEN 0 WHEN 'high' THEN 1 WHEN 'medium' THEN 2 WHEN 'low' THEN 3 ELSE 4 END`

const findingColumns = `f.id, f.fingerprint, f.rule_id, f.default_state, f.category, f.severity, f.subject_kind, f.subject_id,
	f.subject_path, f.subject_line, f.title, f.explanation, f.evidence_hash, f.basis, f.ai_cache_key,
	f.first_seen_commit_oid, f.detected_at, ` + sevRank

// scanFinding reads one row of findingColumns and returns the finding without its evidence, its row id (used only
// to load the evidence) and its severity rank.
func scanFinding(rows *sql.Rows) (rec store.FindingRecord, id int64, rank int, err error) {
	var (
		rule, category, severity, subjectKind, basis string
		path, aiKey, firstSeen                       sql.NullString
		line                                         sql.NullInt64
		detected                                     int64
	)
	if err := rows.Scan(&id, &rec.Fingerprint, &rule, &rec.DefaultState, &category, &severity, &subjectKind, &rec.Subject.ID,
		&path, &line, &rec.Title, &rec.Explanation, &rec.EvidenceHash, &basis, &aiKey, &firstSeen, &detected, &rank); err != nil {
		return rec, 0, 0, err
	}
	if rec.Rule, err = engine.ParseRuleID(rule); err != nil {
		return rec, 0, 0, err
	}
	if firstSeen.Valid {
		if rec.FirstSeenCommit, err = core.ParseObjectID(firstSeen.String); err != nil {
			return rec, 0, 0, err
		}
	}
	rec.Category, rec.Severity, rec.Basis = engine.Category(category), engine.Severity(severity), engine.Basis(basis)
	rec.Subject.Kind, rec.Subject.Path, rec.Subject.Line = engine.NodeKind(subjectKind), path.String, int(line.Int64)
	rec.AICacheKey, rec.DetectedAt = aiKey.String, time.UnixMilli(detected).UTC()
	return rec, id, rank, nil
}

// loadEvidence fills the Evidence of the findings, whose row ids are ids, in the order they were written.
func (f *Findings) loadEvidence(ctx context.Context, recs []store.FindingRecord, ids []int64) error {
	if len(recs) == 0 {
		return nil
	}
	at := make(map[int64]int, len(ids))
	args := make([]any, len(ids))
	for i, id := range ids {
		at[id], args[i] = i, id
	}
	q := `SELECT fe.finding_id, e.kind, e.path, e.content_oid, e.commit_oid, e.symbol_key, e.start_line, e.end_line,
			e.excerpt, e.detail
		FROM finding_evidence fe JOIN evidence e ON e.id = fe.evidence_id
		WHERE fe.finding_id IN (` + strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",") + `) ORDER BY fe.finding_id, e.id`
	rows, err := f.db.Readers().QueryContext(ctx, q, args...)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var (
			id                                      int64
			kind                                    string
			path, content, commit, symbol, exc, det sql.NullString
			start, end                              sql.NullInt64
		)
		if err := rows.Scan(&id, &kind, &path, &content, &commit, &symbol, &start, &end, &exc, &det); err != nil {
			return err
		}
		ev := engine.Evidence{
			Kind: engine.EvidenceKind(kind), Path: path.String, ContentOID: content.String, CommitOID: commit.String,
			SymbolKey: symbol.String, StartLine: int(start.Int64), EndLine: int(end.Int64), Excerpt: exc.String,
		}
		if det.Valid {
			ev.Detail = []byte(det.String)
		}
		i := at[id]
		recs[i].Evidence = append(recs[i].Evidence, ev)
	}
	return rows.Err()
}

// findingWhere returns the conditions (each starting with " AND ") and arguments of flt over findings f.
//
//nolint:gocritic // hugeParam: the filter is passed by value as in store.FindingReader.
func findingWhere(flt store.FindingFilter) (string, []any, error) {
	var sb strings.Builder
	var args []any
	in := func(col string, vals []string) {
		if len(vals) == 0 {
			return
		}
		fmt.Fprintf(&sb, " AND f.%s IN (%s)", col, strings.TrimSuffix(strings.Repeat("?,", len(vals)), ","))
		for _, v := range vals {
			args = append(args, v)
		}
	}
	var cats, sevs, bases []string
	for _, c := range flt.Categories {
		if !c.Valid() {
			return "", nil, fmt.Errorf("index: unknown category %q", c)
		}
		cats = append(cats, string(c))
	}
	for _, s := range flt.Severities {
		if !s.Valid() {
			return "", nil, fmt.Errorf("index: unknown severity %q", s)
		}
		sevs = append(sevs, string(s))
	}
	for _, b := range flt.Bases {
		if !b.Valid() {
			return "", nil, fmt.Errorf("index: unknown basis %q", b)
		}
		bases = append(bases, string(b))
	}
	in("rule_id", flt.Rules)
	in("category", cats)
	in("severity", sevs)
	in("basis", bases)
	if flt.SubjectKind != "" {
		if !flt.SubjectKind.Valid() || flt.SubjectID == "" {
			return "", nil, fmt.Errorf("index: subject %q %q is not a valid node", flt.SubjectKind, flt.SubjectID)
		}
		sb.WriteString(" AND f.subject_kind = ? AND f.subject_id = ?")
		args = append(args, string(flt.SubjectKind), flt.SubjectID)
	}
	return sb.String(), args, nil
}

// Findings implements store.FindingReader.
//
//nolint:gocritic // hugeParam: the signature is store.FindingReader's.
func (f *Findings) Findings(ctx context.Context, key store.SnapshotKey, flt store.FindingFilter, p store.Page) ([]store.FindingRecord, store.Cursor, error) {
	after, err := decodeCursor(p.Cursor, listFindings, 2)
	if err != nil {
		return nil, "", err
	}
	cond, args, err := findingWhere(flt)
	if err != nil {
		return nil, "", err
	}
	snapID, err := f.snapshotID(ctx, key)
	if err != nil {
		return nil, "", err
	}
	p = p.Normalize()
	args = append([]any{snapID}, args...)
	q := `SELECT ` + findingColumns + ` FROM ` + effectiveFindings + ` f WHERE 1 = 1` + cond
	if after != nil {
		rank, err := strconv.Atoi(after[0])
		if err != nil {
			return nil, "", fmt.Errorf("%w: %q", store.ErrInvalidCursor, string(p.Cursor))
		}
		q += ` AND (` + sevRank + `, f.fingerprint) > (?, ?)`
		args = append(args, rank, after[1])
	}
	q += ` ORDER BY ` + sevRank + `, f.fingerprint LIMIT ?`
	rows, err := f.db.Readers().QueryContext(ctx, q, append(args, p.Limit+1)...)
	if err != nil {
		return nil, "", err
	}
	var (
		recs  []store.FindingRecord
		ids   []int64
		ranks []int
	)
	for rows.Next() {
		rec, id, rank, err := scanFinding(rows)
		if err != nil {
			return nil, "", errors.Join(err, rows.Close())
		}
		recs, ids, ranks = append(recs, rec), append(ids, id), append(ranks, rank)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, "", err
	}
	var next store.Cursor
	if len(recs) > p.Limit {
		recs, ids, ranks = recs[:p.Limit], ids[:p.Limit], ranks[:p.Limit]
		next = encodeCursor(listFindings, strconv.Itoa(ranks[p.Limit-1]), recs[p.Limit-1].Fingerprint)
	}
	if err := f.loadEvidence(ctx, recs, ids); err != nil {
		return nil, "", err
	}
	return recs, next, nil
}

// Finding implements store.FindingReader.
func (f *Findings) Finding(ctx context.Context, key store.SnapshotKey, fingerprint string) (store.FindingRecord, error) {
	snapID, err := f.snapshotID(ctx, key)
	if err != nil {
		return store.FindingRecord{}, err
	}
	rows, err := f.db.Readers().QueryContext(ctx,
		`SELECT `+findingColumns+` FROM `+effectiveFindings+` f WHERE f.fingerprint = ?`, snapID, fingerprint)
	if err != nil {
		return store.FindingRecord{}, err
	}
	if !rows.Next() {
		return store.FindingRecord{}, errors.Join(notFound("finding "+fingerprint), rows.Err(), rows.Close())
	}
	rec, id, _, err := scanFinding(rows)
	if err := errors.Join(err, rows.Close()); err != nil {
		return store.FindingRecord{}, err
	}
	recs := []store.FindingRecord{rec}
	if err := f.loadEvidence(ctx, recs, []int64{id}); err != nil {
		return store.FindingRecord{}, err
	}
	return recs[0], nil
}

// FindingsByFingerprint implements store.FindingBatchReader: the findings with these fingerprints in one query per
// 400 fingerprints (plus one for their evidence), the same records Finding returns.
func (f *Findings) FindingsByFingerprint(ctx context.Context, key store.SnapshotKey, fingerprints []string) (map[string]store.FindingRecord, error) {
	out := make(map[string]store.FindingRecord, len(fingerprints))
	if len(fingerprints) == 0 {
		return out, nil
	}
	snapID, err := f.snapshotID(ctx, key)
	if err != nil {
		return nil, err
	}
	const chunk = 400
	for start := 0; start < len(fingerprints); start += chunk {
		part := fingerprints[start:min(start+chunk, len(fingerprints))]
		args := make([]any, 0, len(part)+1)
		args = append(args, snapID)
		for _, fp := range part {
			args = append(args, fp)
		}
		rows, err := f.db.Readers().QueryContext(ctx,
			`SELECT `+findingColumns+` FROM `+effectiveFindings+` f WHERE f.fingerprint IN (`+strings.TrimSuffix(strings.Repeat("?,", len(part)), ",")+`)`, args...)
		if err != nil {
			return nil, err
		}
		var (
			recs []store.FindingRecord
			ids  []int64
		)
		for rows.Next() {
			rec, id, _, err := scanFinding(rows)
			if err != nil {
				return nil, errors.Join(err, rows.Close())
			}
			recs, ids = append(recs, rec), append(ids, id)
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			return nil, err
		}
		if err := f.loadEvidence(ctx, recs, ids); err != nil {
			return nil, err
		}
		for i := range recs {
			out[recs[i].Fingerprint] = recs[i]
		}
	}
	return out, nil
}

// keyed runs a keyset-paged read of table rows of one snapshot ordered by the columns of order (all ascending), whose
// cursor holds those columns as text.
func keyed[T any](ctx context.Context, f *Findings, key store.SnapshotKey, list string, p store.Page, cols, table string, order []string,
	scan func(*sql.Rows) (T, error), sortKey func(*T) []string,
) ([]T, store.Cursor, error) {
	after, err := decodeCursor(p.Cursor, list, len(order))
	if err != nil {
		return nil, "", err
	}
	snapID, err := f.snapshotID(ctx, key)
	if err != nil {
		return nil, "", err
	}
	args := []any{snapID}
	q := `SELECT ` + cols + ` FROM ` + table + ` WHERE snapshot_id = ?`
	if after != nil {
		q += ` AND (` + strings.Join(order, ", ") + `) > (` + strings.TrimSuffix(strings.Repeat("?, ", len(order)), ", ") + `)`
		for _, a := range after {
			args = append(args, a)
		}
	}
	q += ` ORDER BY ` + strings.Join(order, ", ") + ` LIMIT ?`
	return page(ctx, f.x, list, p, q, args, func(rows *sql.Rows) (T, []string, error) {
		v, err := scan(rows)
		if err != nil {
			return v, nil, err
		}
		k := sortKey(&v)
		return v, k, nil
	})
}

// Previous implements store.FindingReader: the findings the snapshot shows (an overlay's inherited ones included).
func (f *Findings) Previous(ctx context.Context, key store.SnapshotKey, p store.Page) ([]store.PreviousFinding, store.Cursor, error) {
	after, err := decodeCursor(p.Cursor, listPreviousFindings, 1)
	if err != nil {
		return nil, "", err
	}
	snapID, err := f.snapshotID(ctx, key)
	if err != nil {
		return nil, "", err
	}
	args := []any{snapID}
	q := `SELECT f.fingerprint, f.rule_id, f.severity, f.subject_path, f.evidence_hash FROM ` + effectiveFindings + ` f`
	if after != nil {
		q += ` WHERE f.fingerprint > ?`
		args = append(args, after[0])
	}
	q += ` ORDER BY f.fingerprint LIMIT ?`
	return page(ctx, f.x, listPreviousFindings, p, q, args, func(rows *sql.Rows) (store.PreviousFinding, []string, error) {
		var (
			pf        store.PreviousFinding
			rule, sev string
			path      sql.NullString
		)
		if err := rows.Scan(&pf.Fingerprint, &rule, &sev, &path, &pf.EvidenceHash); err != nil {
			return pf, nil, err
		}
		var err error
		pf.Rule, err = engine.ParseRuleID(rule)
		pf.Severity, pf.SubjectPath = engine.Severity(sev), path.String
		return pf, []string{pf.Fingerprint}, err
	})
}

// SuppressionMatches implements store.FindingReader.
func (f *Findings) SuppressionMatches(ctx context.Context, key store.SnapshotKey, p store.Page) ([]store.SuppressionMatch, store.Cursor, error) {
	return keyed(ctx, f, key, listSuppressions, p, `fingerprint, suppression_id`, `suppression_matches`,
		[]string{"fingerprint", "suppression_id"},
		func(rows *sql.Rows) (m store.SuppressionMatch, err error) {
			return m, rows.Scan(&m.Fingerprint, &m.SuppressionID)
		},
		func(m *store.SuppressionMatch) []string { return []string{m.Fingerprint, m.SuppressionID} })
}

// Aliases implements store.FindingReader.
func (f *Findings) Aliases(ctx context.Context, key store.SnapshotKey, p store.Page) ([]store.FingerprintAlias, store.Cursor, error) {
	return keyed(ctx, f, key, listAliases, p, `fingerprint, ledger_fingerprint`, `fingerprint_aliases`, []string{"fingerprint"},
		func(rows *sql.Rows) (a store.FingerprintAlias, err error) {
			return a, rows.Scan(&a.Fingerprint, &a.LedgerFingerprint)
		},
		func(a *store.FingerprintAlias) []string { return []string{a.Fingerprint} })
}

// AttentionItems implements store.FindingReader. Its order is priority descending, which a row-value comparison
// cannot express over ascending columns, so the cursor test is written out.
func (f *Findings) AttentionItems(ctx context.Context, key store.SnapshotKey, p store.Page) ([]store.AttentionItem, store.Cursor, error) {
	after, err := decodeCursor(p.Cursor, listAttention, 2)
	if err != nil {
		return nil, "", err
	}
	snapID, err := f.snapshotID(ctx, key)
	if err != nil {
		return nil, "", err
	}
	args := []any{snapID}
	q := `SELECT item_key, kind, priority, severity, is_critical, session_id, created_at, payload
		FROM attention_items WHERE snapshot_id = ?`
	if after != nil {
		prio, err := strconv.ParseFloat(after[0], 64)
		if err != nil {
			return nil, "", fmt.Errorf("%w: %q", store.ErrInvalidCursor, string(p.Cursor))
		}
		q += ` AND (priority < ? OR (priority = ? AND item_key > ?))`
		args = append(args, prio, prio, after[1])
	}
	q += ` ORDER BY priority DESC, item_key LIMIT ?`
	return page(ctx, f.x, listAttention, p, q, args, func(rows *sql.Rows) (store.AttentionItem, []string, error) {
		var (
			it                store.AttentionItem
			sev, session      sql.NullString
			critical, created int64
		)
		if err := rows.Scan(&it.ItemKey, &it.Kind, &it.Priority, &sev, &critical, &session, &created, &it.Payload); err != nil {
			return it, nil, err
		}
		it.Severity, it.IsCritical, it.SessionID = engine.Severity(sev.String), critical != 0, session.String
		it.CreatedAt = time.UnixMilli(created).UTC()
		return it, []string{strconv.FormatFloat(it.Priority, 'g', -1, 64), it.ItemKey}, nil
	})
}

// WithoutEvidence implements store.FindingReader.
func (f *Findings) WithoutEvidence(ctx context.Context, key store.SnapshotKey) (int, error) {
	snapID, err := f.snapshotID(ctx, key)
	if err != nil {
		return 0, err
	}
	var n int
	err = f.db.Readers().QueryRowContext(ctx, `SELECT count(*) FROM `+effectiveFindings+` f WHERE 1 = 1
		AND NOT EXISTS (SELECT 1 FROM finding_evidence e WHERE e.finding_id = f.id)`, snapID).Scan(&n)
	return n, err
}
