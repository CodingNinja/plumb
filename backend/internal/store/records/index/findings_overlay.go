package index

import (
	"cmp"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"iter"
	"maps"
	"slices"
	"strconv"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/store"
)

// An overlay snapshot stores only the findings that differ from its base's (§10.2: inherited by fingerprint;
// decisions/lead-77-overlay-derive-reuse.md). overlay_recomputed names the subjects whose findings the overlay holds
// itself: readers show the overlay's own findings, then the base's findings about every other subject, once
// ReplaceFindings has written the overlay's set. That write also stores the row (inheritMarker, inheritMarker): an
// overlay without it (never written) shows only its own rows, exactly like a full snapshot.
// No findings subject kind is "+" (they are node kinds), so the marker never hides a finding.
const inheritMarker = "+"

// inheritedFinding is the condition under which base finding row b shows in overlay snap (SQL expressions).
func inheritedFinding(snap, b string) string {
	return `EXISTS (SELECT 1 FROM overlay_recomputed m WHERE m.snapshot_id = ` + snap + ` AND m.subject_kind = '` +
		inheritMarker + `' AND m.subject_id = '` + inheritMarker + `')
		AND NOT EXISTS (SELECT 1 FROM overlay_recomputed r WHERE r.snapshot_id = ` + snap + `
			AND r.subject_kind = ` + b + `.subject_kind AND r.subject_id = ` + b + `.subject_id)
		AND NOT EXISTS (SELECT 1 FROM findings o WHERE o.snapshot_id = ` + snap + ` AND o.fingerprint = ` + b + `.fingerprint)`
}

// effectiveFindings is the findings rows snapshot ?1 shows, for use as `FROM ` + effectiveFindings + ` f`: its own
// rows, then (for an overlay; a full snapshot's base is NULL and matches nothing) the base's rows it inherits.
// Overlay depth is 1, so the base has no base.
var effectiveFindings = `(SELECT * FROM findings WHERE snapshot_id = ?1
	UNION ALL
	SELECT b.* FROM findings b WHERE b.snapshot_id = (SELECT base_snapshot_id FROM snapshots WHERE id = ?1)
		AND ` + inheritedFinding("?1", "b") + `)`

// findingValues are the findings columns insertFinding binds after snapshot_id and fingerprint, in digestColumns
// order (subject kind and id excluded: they key the comparison).
func findingValues(rec *store.FindingRecord) []any {
	return []any{
		rec.Rule.String(), rec.Rule.Version(), string(rec.Category), string(rec.Severity), rec.DefaultState,
		nullStr(rec.Subject.Path), nullLine(rec.Subject.Line), rec.Title, rec.Explanation, rec.EvidenceHash,
		string(rec.Basis), nullStr(rec.AICacheKey), nullOID(rec.FirstSeenCommit), rec.DetectedAt.UnixMilli(),
	}
}

const digestColumns = `f.rule_id, f.rule_version, f.category, f.severity, f.default_state, f.subject_path,
	f.subject_line, f.title, f.explanation, f.evidence_hash, f.basis, f.ai_cache_key, f.first_seen_commit_oid,
	f.detected_at`

// evidenceValues are the evidence columns insertFinding binds, except snapshot_id, in evidenceDigestColumns order.
func evidenceValues(ev *engine.Evidence, rule string) []any {
	var detail any
	if ev.Detail != nil {
		detail = string(ev.Detail)
	}
	return []any{
		string(ev.Kind), nullStr(ev.Path), nullStr(ev.ContentOID), nullStr(ev.CommitOID), nullStr(ev.SymbolKey),
		nullLine(ev.StartLine), nullLine(ev.EndLine), nullStr(ev.Excerpt), detail, string(engine.L2), rule,
	}
}

const evidenceDigestColumns = `e.kind, e.path, e.content_oid, e.commit_oid, e.symbol_key, e.start_line, e.end_line,
	e.excerpt, e.detail, e.layer, e.rule_id`

// canon writes v (a bound or scanned SQLite value) unambiguously. A value the switch does not know is written with
// its type, so it can only compare unequal: a false "differs" stores one row too many, never a wrong one.
func canon(w io.Writer, v any) {
	switch x := v.(type) {
	case nil:
		_, _ = io.WriteString(w, "N;")
	case int:
		_, _ = io.WriteString(w, "i"+strconv.Itoa(x)+";")
	case int64:
		_, _ = io.WriteString(w, "i"+strconv.FormatInt(x, 10)+";")
	case string:
		_, _ = io.WriteString(w, "s"+strconv.Itoa(len(x))+":"+x+";")
	case []byte:
		_, _ = io.WriteString(w, "s"+strconv.Itoa(len(x))+":"+string(x)+";")
	default:
		_, _ = fmt.Fprintf(w, "?%T:%v;", v, v)
	}
}

// digest is the stored form of one finding with its evidence rows in order.
func digest(fingerprint string, cols []any, evidence [][]any) string {
	h := sha256.New()
	canon(h, fingerprint)
	for _, v := range cols {
		canon(h, v)
	}
	for _, ev := range evidence {
		_, _ = io.WriteString(h, "|")
		for _, v := range ev {
			canon(h, v)
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

func recordDigest(rec *store.FindingRecord) string {
	rule := rec.Rule.String()
	ev := make([][]any, len(rec.Evidence))
	for i := range rec.Evidence {
		ev[i] = evidenceValues(&rec.Evidence[i], rule)
	}
	return digest(rec.Fingerprint, findingValues(rec), ev)
}

type subjectKey struct{ kind, id string }

func subjectOf(rec *store.FindingRecord) subjectKey {
	return subjectKey{string(rec.Subject.Kind), rec.Subject.ID}
}

// baseOf returns the base snapshot id of key, 0 for a full snapshot or an unknown one (whose write then fails when
// applied, as before).
func (f *Findings) baseOf(ctx context.Context, key store.SnapshotKey) (int64, error) {
	id, err := f.snapshotID(ctx, key)
	if errors.Is(err, store.ErrNotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	var base sql.NullInt64
	if err := f.db.Readers().QueryRowContext(ctx, `SELECT base_snapshot_id FROM snapshots WHERE id = ?`, id).Scan(&base); err != nil {
		return 0, err
	}
	return base.Int64, nil
}

// baseDigests returns the digests of the base snapshot's findings by subject, sorted.
func (f *Findings) baseDigests(ctx context.Context, base int64) (map[subjectKey][]string, error) {
	evidence := map[int64][][]any{}
	erows, err := f.db.Readers().QueryContext(ctx, `SELECT fe.finding_id, `+evidenceDigestColumns+`
		FROM findings f JOIN finding_evidence fe ON fe.finding_id = f.id JOIN evidence e ON e.id = fe.evidence_id
		WHERE f.snapshot_id = ? ORDER BY fe.finding_id, e.id`, base)
	if err != nil {
		return nil, err
	}
	for erows.Next() {
		var id int64
		vals := make([]any, 11)
		ptrs := []any{&id}
		for i := range vals {
			ptrs = append(ptrs, &vals[i])
		}
		if err := erows.Scan(ptrs...); err != nil {
			return nil, errors.Join(err, erows.Close())
		}
		evidence[id] = append(evidence[id], vals)
	}
	if err := errors.Join(erows.Err(), erows.Close()); err != nil {
		return nil, err
	}
	rows, err := f.db.Readers().QueryContext(ctx, `SELECT f.id, f.fingerprint, f.subject_kind, f.subject_id, `+
		digestColumns+` FROM findings f WHERE f.snapshot_id = ?`, base)
	if err != nil {
		return nil, err
	}
	out := map[subjectKey][]string{}
	for rows.Next() {
		var (
			id     int64
			fp     string
			subj   subjectKey
			values = make([]any, 14)
		)
		ptrs := []any{&id, &fp, &subj.kind, &subj.id}
		for i := range values {
			ptrs = append(ptrs, &values[i])
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, errors.Join(err, rows.Close())
		}
		out[subj] = append(out[subj], digest(fp, values, evidence[id]))
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	for _, v := range out {
		slices.Sort(v)
	}
	return out, nil
}

// replaceOverlay is ReplaceFindings on an overlay whose base is base: it stores the findings of the subjects whose
// findings differ from the base's (or that the base has and the overlay does not), names those subjects in
// overlay_recomputed, and leaves every other subject to the base.
func (r *findingRecorder) replaceOverlay(b *batcher, key store.SnapshotKey, base int64, findings iter.Seq[store.FindingRecord]) error {
	var all []store.FindingRecord
	seen := map[string]bool{}
	for g := range findings {
		if err := validFinding(&g); err != nil {
			return err
		}
		if seen[g.Fingerprint] {
			return fmt.Errorf("index: finding %s appears twice", g.Fingerprint)
		}
		seen[g.Fingerprint] = true
		all = append(all, g)
	}
	inherited, err := r.f.baseDigests(b.ctx, base)
	if err != nil {
		return fmt.Errorf("index: base findings: %w", err)
	}
	mine := map[subjectKey][]string{}
	for i := range all {
		s := subjectOf(&all[i])
		mine[s] = append(mine[s], recordDigest(&all[i]))
	}
	recomputed := map[subjectKey]bool{}
	for s, v := range mine {
		slices.Sort(v)
		if !slices.Equal(v, inherited[s]) {
			recomputed[s] = true
		}
	}
	for s := range inherited {
		if _, ok := mine[s]; !ok {
			recomputed[s] = true
		}
	}
	subjects := slices.SortedFunc(maps.Keys(recomputed), func(a, b subjectKey) int {
		return cmp.Or(cmp.Compare(a.kind, b.kind), cmp.Compare(a.id, b.id))
	})
	var own []store.FindingRecord
	for i := range all {
		if recomputed[subjectOf(&all[i])] {
			own = append(own, all[i])
		}
	}
	if err := b.add(1, func(u *unit) error {
		snap, err := u.snapshot(key)
		if err != nil {
			return err
		}
		if err := deleteFindings(u, snap.id); err != nil {
			return err
		}
		return u.exec(`INSERT INTO overlay_recomputed(snapshot_id, subject_kind, subject_id) VALUES (?, ?, ?)`,
			snap.id, inheritMarker, inheritMarker)
	}); err != nil {
		return err
	}
	for chunk := range chunksOf(subjects, store.FindingUnitRows) {
		if err := b.add(len(chunk), func(u *unit) error {
			snap, err := u.snapshot(key)
			if err != nil {
				return err
			}
			for _, s := range chunk {
				if err := u.exec(`INSERT INTO overlay_recomputed(snapshot_id, subject_kind, subject_id) VALUES (?, ?, ?)`,
					snap.id, s.kind, s.id); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return err
		}
	}
	for start := 0; start < len(own); {
		end, rows := start, 0
		for end < len(own) && (end == start || rows+1+len(own[end].Evidence) <= store.FindingUnitRows) {
			rows += 1 + len(own[end].Evidence)
			end++
		}
		group := own[start:end]
		start = end
		if err := b.add(rows, func(u *unit) error {
			snap, err := u.snapshot(key)
			if err != nil {
				return err
			}
			for i := range group {
				if err := insertFinding(u, snap.id, &group[i]); err != nil {
					return err
				}
			}
			return r.f.verify(u, snap.id)
		}); err != nil {
			return err
		}
	}
	return b.add(1, func(u *unit) error {
		return emitReplace(u, key, idFindings, EntityFindings, findingsHashQuery)
	})
}
