package index

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/store"
)

const (
	listDecisions = "decisions"
	listIdeas     = "ideas"
	listEffective = "decision_effective"
)

var _ store.DecisionReader = (*Decisions)(nil)

func (d *Decisions) snapshotID(ctx context.Context, key store.SnapshotKey) (int64, error) {
	s, ok, err := lookupSnapshot(func(q string, a ...any) scanner { return d.db.Readers().QueryRowContext(ctx, q, a...) }, d.repo, key)
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, notFound("snapshot " + string(key.Kind) + ":" + key.Name)
	}
	return s.id, nil
}

// decisionColumns is the select list of every decision read, over decisions_visible v and its contents row c.
const decisionColumns = `v.id, v.key, v.title, v.question, v.status, v.decided_time, v.decided_commit_oid, v.source_kind, c.content_oid,
	v.source_doc_id, v.source_anchor, v.source_path, v.source_line, v.context, v.decision_text, v.consequences,
	v.rationale_quote, v.assumptions, v.superseded_by_key, v.subsystem_key, v.basis, v.ai_cache_key`

const ideaColumns = `v.id, v.key, v.title, v.summary, v.status, c.content_oid, v.source_doc_id, v.source_anchor, v.source_line,
	v.source_commit_oid, v.reasoning, v.why_not, v.revisit_condition, v.related_decision_key, v.subsystem_key,
	v.related_paths, v.extractor, v.basis, v.ai_cache_key`

func millisTime(n sql.NullInt64) time.Time {
	if !n.Valid {
		return time.Time{}
	}
	return time.UnixMilli(n.Int64).UTC()
}

func parseOptionalOID(s sql.NullString) (core.ObjectID, error) {
	if !s.Valid {
		return core.ObjectID{}, nil
	}
	return core.ParseObjectID(s.String)
}

func parseOptionalContent(s sql.NullString) (core.ContentOID, error) {
	if !s.Valid {
		return core.ContentOID{}, nil
	}
	return core.ParseContentOID(s.String)
}

// scanDecision reads one row of decisionColumns and returns the decision with its row id (used only to load options).
func scanDecision(rows *sql.Rows) (store.DecisionRecord, int64, error) {
	var (
		d                                                                     store.DecisionRecord
		id                                                                    int64
		status, kind, basis                                                   string
		question, commit, content, docID, anchor, path, ctx, dec, cons, quote sql.NullString
		assumptions, supersededBy, subsystem, aiKey                           sql.NullString
		decided, line                                                         sql.NullInt64
	)
	if err := rows.Scan(&id, &d.Key, &d.Title, &question, &status, &decided, &commit, &kind, &content, &docID, &anchor, &path,
		&line, &ctx, &dec, &cons, &quote, &assumptions, &supersededBy, &subsystem, &basis, &aiKey); err != nil {
		return d, 0, err
	}
	var err error
	if d.DecidedCommit, err = parseOptionalOID(commit); err != nil {
		return d, 0, err
	}
	if d.SourceContent, err = parseOptionalContent(content); err != nil {
		return d, 0, err
	}
	d.Question, d.Status, d.DecidedAt, d.SourceKind = question.String, store.DecisionStatus(status), millisTime(decided), store.DecisionSourceKind(kind)
	d.SourceDocID, d.SourceAnchor, d.SourcePath, d.SourceLine = docID.String, anchor.String, path.String, int(line.Int64)
	d.Context, d.Decision, d.Consequences, d.Rationale = ctx.String, dec.String, cons.String, quote.String
	d.Assumptions, d.SupersededBy, d.Subsystem = assumptions.String, supersededBy.String, subsystem.String
	d.Basis, d.AICacheKey = engine.Basis(basis), aiKey.String
	return d, id, nil
}

func scanIdea(rows *sql.Rows) (store.IdeaRecord, error) {
	var (
		i                                                                   store.IdeaRecord
		id                                                                  int64
		status, basis                                                       string
		summary, content, docID, anchor, commit, reasoning, whyNot, revisit sql.NullString
		related, subsystem, paths, aiKey                                    sql.NullString
		line                                                                sql.NullInt64
	)
	if err := rows.Scan(&id, &i.Key, &i.Title, &summary, &status, &content, &docID, &anchor, &line, &commit, &reasoning, &whyNot,
		&revisit, &related, &subsystem, &paths, &i.Extractor, &basis, &aiKey); err != nil {
		return i, err
	}
	var err error
	if i.SourceCommit, err = parseOptionalOID(commit); err != nil {
		return i, err
	}
	if i.SourceContent, err = parseOptionalContent(content); err != nil {
		return i, err
	}
	i.Summary, i.Status, i.SourceDocID, i.SourceAnchor, i.SourceLine = summary.String, store.IdeaStatus(status), docID.String, anchor.String, int(line.Int64)
	i.Reasoning, i.WhyNot, i.RevisitWhen = reasoning.String, whyNot.String, revisit.String
	i.RelatedDecision, i.Subsystem, i.RelatedPaths = related.String, subsystem.String, paths.String
	i.Basis, i.AICacheKey = engine.Basis(basis), aiKey.String
	return i, nil
}

// visibleQuery builds the select over view (decisions_visible or ideas_visible) of snapshot snapID: conds are AND-ed
// after the snapshot condition, and the sort is (key, content oid), after the key parts in after.
func (d *Decisions) visibleQuery(view, columns string, snapID int64, conds []string, args []any, after []string, limit int) (string, []any) {
	q := `SELECT DISTINCT ` + columns + ` FROM ` + view + ` v LEFT JOIN contents c ON c.id = v.source_content_id
		WHERE v.snapshot_id = ? AND v.repo_id = ?`
	args = append([]any{snapID, d.repo}, args...)
	if len(conds) > 0 {
		q += ` AND ` + strings.Join(conds, ` AND `)
	}
	if after != nil {
		q += ` AND (v.key, coalesce(c.content_oid, '')) > (?, ?)`
		args = append(args, after[0], after[1])
	}
	q += ` ORDER BY v.key, coalesce(c.content_oid, '')`
	if limit > 0 {
		q += ` LIMIT ?`
		args = append(args, limit)
	}
	return q, args
}

func decisionConds(f *store.DecisionFilter) ([]string, []any, error) {
	var conds []string
	var args []any
	if len(f.Statuses) > 0 {
		for _, s := range f.Statuses {
			if !s.Valid() {
				return nil, nil, fmt.Errorf("index: unknown decision status %q", s)
			}
		}
		in, a := inList(f.Statuses)
		conds, args = append(conds, `v.status IN `+in), append(args, a...)
	}
	if len(f.Kinds) > 0 {
		for _, k := range f.Kinds {
			if !k.Valid() {
				return nil, nil, fmt.Errorf("index: unknown decision source kind %q", k)
			}
		}
		in, a := inList(f.Kinds)
		conds, args = append(conds, `v.source_kind IN `+in), append(args, a...)
	}
	if f.Subsystem != "" {
		conds, args = append(conds, `v.subsystem_key = ?`), append(args, f.Subsystem)
	}
	return conds, args, nil
}

func ideaConds(f *store.IdeaFilter) ([]string, []any, error) {
	var conds []string
	var args []any
	if len(f.Statuses) > 0 {
		for _, s := range f.Statuses {
			if !s.Valid() {
				return nil, nil, fmt.Errorf("index: unknown idea status %q", s)
			}
		}
		in, a := inList(f.Statuses)
		conds, args = append(conds, `v.status IN `+in), append(args, a...)
	}
	if f.Subsystem != "" {
		conds, args = append(conds, `v.subsystem_key = ?`), append(args, f.Subsystem)
	}
	return conds, args, nil
}

func contentKey(c core.ContentOID) string {
	if c.IsZero() {
		return ""
	}
	return c.String()
}

// queryDecisions runs a decision read; options are loaded for the rows when withOptions is set.
func (d *Decisions) queryDecisions(ctx context.Context, q string, args []any, withOptions bool) ([]store.DecisionRecord, error) {
	rows, err := d.db.Readers().QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []store.DecisionRecord
	var ids []int64
	for rows.Next() {
		rec, id, err := scanDecision(rows)
		if err != nil {
			return nil, err
		}
		out, ids = append(out, rec), append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if !withOptions || len(out) == 0 {
		return out, nil
	}
	opts, err := d.loadOptions(ctx, ids)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Options = opts[ids[i]]
	}
	return out, nil
}

func (d *Decisions) loadOptions(ctx context.Context, ids []int64) (map[int64][]store.DecisionOption, error) {
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	rows, err := d.db.Readers().QueryContext(ctx, `SELECT decision_id, title, outcome, pros, cons, reason, subject_tokens
		FROM decision_options WHERE decision_id IN (`+strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")+`)
		ORDER BY decision_id, ordinal`, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[int64][]store.DecisionOption{}
	for rows.Next() {
		var id int64
		var o store.DecisionOption
		var outcome string
		var pros, cons, reason, tokens sql.NullString
		if err := rows.Scan(&id, &o.Title, &outcome, &pros, &cons, &reason, &tokens); err != nil {
			return nil, err
		}
		o.Outcome, o.Pros, o.Cons, o.Reason, o.SubjectTokens = store.OptionOutcome(outcome), pros.String, cons.String, reason.String, tokens.String
		out[id] = append(out[id], o)
	}
	return out, rows.Err()
}

// Visible implements store.DecisionReader.
//
func (d *Decisions) Visible(ctx context.Context, key store.SnapshotKey, f store.DecisionFilter, p store.Page) ([]store.DecisionRecord, store.Cursor, error) {
	return d.visible(ctx, key, f, p, false)
}

// VisibleWithOptions is Visible with each decision's options, loaded for the whole page in one query (not part of
// store.DecisionReader: the index-time engines that read every decision's options use it through the concrete type).
func (d *Decisions) VisibleWithOptions(ctx context.Context, key store.SnapshotKey, f store.DecisionFilter, p store.Page) ([]store.DecisionRecord, store.Cursor, error) {
	return d.visible(ctx, key, f, p, true)
}

func (d *Decisions) visible(ctx context.Context, key store.SnapshotKey, f store.DecisionFilter, p store.Page, withOptions bool) ([]store.DecisionRecord, store.Cursor, error) {
	after, err := decodeCursor(p.Cursor, listDecisions, 2)
	if err != nil {
		return nil, "", err
	}
	conds, args, err := decisionConds(&f)
	if err != nil {
		return nil, "", err
	}
	snap, err := d.snapshotID(ctx, key)
	if err != nil {
		return nil, "", err
	}
	p = p.Normalize()
	q, qargs := d.visibleQuery("decisions_visible", decisionColumns, snap, conds, args, after, p.Limit+1)
	got, err := d.queryDecisions(ctx, q, qargs, withOptions)
	if err != nil {
		return nil, "", err
	}
	if len(got) <= p.Limit {
		return got, "", nil
	}
	got = got[:p.Limit]
	last := &got[p.Limit-1]
	return got, encodeCursor(listDecisions, last.Key, contentKey(last.SourceContent)), nil
}

// Decision implements store.DecisionReader.
func (d *Decisions) Decision(ctx context.Context, key store.SnapshotKey, decisionKey string) (store.DecisionRecord, error) {
	snap, err := d.snapshotID(ctx, key)
	if err != nil {
		return store.DecisionRecord{}, err
	}
	q, args := d.visibleQuery("decisions_visible", decisionColumns, snap, []string{`v.key = ?`}, []any{decisionKey}, nil, 1)
	got, err := d.queryDecisions(ctx, q, args, true)
	if err != nil {
		return store.DecisionRecord{}, err
	}
	if len(got) == 0 {
		return store.DecisionRecord{}, notFound("decision " + decisionKey)
	}
	return got[0], nil
}

// Options implements store.DecisionReader.
func (d *Decisions) Options(ctx context.Context, key store.SnapshotKey, decisionKey string) ([]store.DecisionOption, error) {
	rec, err := d.Decision(ctx, key, decisionKey)
	if err != nil {
		return nil, err
	}
	return rec.Options, nil
}

func (d *Decisions) queryIdeas(ctx context.Context, q string, args []any) ([]store.IdeaRecord, error) {
	rows, err := d.db.Readers().QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []store.IdeaRecord
	for rows.Next() {
		rec, err := scanIdea(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// Ideas implements store.DecisionReader.
//
func (d *Decisions) Ideas(ctx context.Context, key store.SnapshotKey, f store.IdeaFilter, p store.Page) ([]store.IdeaRecord, store.Cursor, error) {
	after, err := decodeCursor(p.Cursor, listIdeas, 2)
	if err != nil {
		return nil, "", err
	}
	conds, args, err := ideaConds(&f)
	if err != nil {
		return nil, "", err
	}
	snap, err := d.snapshotID(ctx, key)
	if err != nil {
		return nil, "", err
	}
	p = p.Normalize()
	q, qargs := d.visibleQuery("ideas_visible", ideaColumns, snap, conds, args, after, p.Limit+1)
	got, err := d.queryIdeas(ctx, q, qargs)
	if err != nil {
		return nil, "", err
	}
	if len(got) <= p.Limit {
		return got, "", nil
	}
	got = got[:p.Limit]
	last := &got[p.Limit-1]
	return got, encodeCursor(listIdeas, last.Key, contentKey(last.SourceContent)), nil
}

// Effective implements store.DecisionReader.
func (d *Decisions) Effective(ctx context.Context, p store.Page) ([]store.EffectiveDecision, store.Cursor, error) {
	after, err := decodeCursor(p.Cursor, listEffective, 1)
	if err != nil {
		return nil, "", err
	}
	q := `SELECT key, effective_basis, effective_status, accepted_at FROM decision_effective WHERE repo_id = ?`
	args := []any{d.repo}
	if after != nil {
		q += ` AND key > ?`
		args = append(args, after[0])
	}
	q += ` ORDER BY key LIMIT ?`
	return page(ctx, &Index{db: d.db, repo: d.repo}, listEffective, p, q, args,
		func(rows *sql.Rows) (store.EffectiveDecision, []string, error) {
			var e store.EffectiveDecision
			var basis, status string
			var at sql.NullInt64
			if err := rows.Scan(&e.Key, &basis, &status, &at); err != nil {
				return e, nil, err
			}
			e.EffectiveBasis, e.Status, e.AcceptedAt = engine.Basis(basis), store.DecisionStatus(status), millisTime(at)
			return e, []string{e.Key}, nil
		})
}

// PriorCorpus implements store.DecisionReader.
func (d *Decisions) PriorCorpus(ctx context.Context, key store.SnapshotKey) (store.PriorCorpus, error) {
	snap, err := d.snapshotID(ctx, key)
	if err != nil {
		return store.PriorCorpus{}, err
	}
	var out store.PriorCorpus
	prior := []store.DecisionStatus{store.DecisionRejected, store.DecisionDeferred, store.DecisionSuperseded, store.DecisionReverted}
	df := store.DecisionFilter{Statuses: prior}
	conds, args, err := decisionConds(&df)
	if err != nil {
		return out, err
	}
	q, qargs := d.visibleQuery("decisions_visible", decisionColumns, snap, conds, args, nil, store.MaxPriorCorpus+1)
	if out.Decisions, err = d.queryDecisions(ctx, q, qargs, true); err != nil {
		return out, err
	}
	// Every other decision that turned an option down or put one off: its options are prior decisions too.
	in, inArgs := inList(prior)
	outcomes, outcomeArgs := inList([]store.OptionOutcome{store.OptionRejected, store.OptionDeferred})
	conds = []string{`v.status NOT IN ` + in,
		`EXISTS (SELECT 1 FROM decision_options o WHERE o.decision_id = v.id AND o.outcome IN ` + outcomes + `)`}
	q, qargs = d.visibleQuery("decisions_visible", decisionColumns, snap, conds, append(inArgs, outcomeArgs...), nil, store.MaxPriorCorpus+1)
	if out.Weighed, err = d.queryDecisions(ctx, q, qargs, true); err != nil {
		return out, err
	}
	imf := store.IdeaFilter{Statuses: []store.IdeaStatus{store.IdeaRejected, store.IdeaAbandoned, store.IdeaDeferred}}
	conds, args, err = ideaConds(&imf)
	if err != nil {
		return out, err
	}
	q, qargs = d.visibleQuery("ideas_visible", ideaColumns, snap, conds, args, nil, store.MaxPriorCorpus+1)
	if out.Ideas, err = d.queryIdeas(ctx, q, qargs); err != nil {
		return out, err
	}
	if len(out.Decisions) > store.MaxPriorCorpus {
		out.Decisions, out.Truncated = out.Decisions[:store.MaxPriorCorpus], true
	}
	if len(out.Weighed) > store.MaxPriorCorpus {
		out.Weighed, out.Truncated = out.Weighed[:store.MaxPriorCorpus], true
	}
	if len(out.Ideas) > store.MaxPriorCorpus {
		out.Ideas, out.Truncated = out.Ideas[:store.MaxPriorCorpus], true
	}
	return out, nil
}
