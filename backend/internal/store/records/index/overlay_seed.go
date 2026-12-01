package index

import (
	"context"
	"database/sql"
	"errors"
	"maps"
	"slices"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
)

// Incremental overlay derive (fp-40b, decisions/fp-40b-incremental-overlay-derive.md). Most of an overlay's documents
// are its base's, and so is most of what the per-document L1 engines derive from them. SeedOverlayL1 makes the
// overlay's L1 rows start as the base's, as if the overlay had been the base and then changed into what it is now;
// the caller then derives the overlay in Dirty mode over its difference from the base, so only the changed documents
// and their neighbours are derived again. The engines that always derive the whole snapshot replace their rows
// anyway. Tables the seed covers, the per-snapshot outputs of the per-document L1 engines:
//
//   - relationships (L1, every rule but the documents pass's lineage edges, which it writes itself) and the
//     evidence rows they cite, copied with the overlay as their snapshot;
//   - claim evidence: a claim_evidence_inherited row for every claim of the overlay's contents with L1 rows in the
//     base (claims_overlay.go: the overlay shows the base's rows until it is given its own);
//   - the L1 classification of snapshot_documents (intent, stance, lifecycle_base and their bases) of every document
//     at the same path with the same content in both.
//
// What content-keyed tables hold (claims, directives, decisions, ideas) is shared by every snapshot already.

// seedChunk is how many base relationships one read of the seed takes.
const seedChunk = 2000

// SeedOverlayL1 seeds overlay's L1 rows from base's in one transaction, replacing the overlay's own rows of the
// tables it covers. It reports false and writes nothing when overlay does not overlay base.
//
//nolint:gocritic // hugeParam: snapshot keys are passed by value everywhere in the store.
func SeedOverlayL1(ctx context.Context, db *infra.DB, repoID string, overlay, base store.SnapshotKey) (bool, error) {
	if db == nil || db.Kind() != infra.KindIndex {
		return false, errors.New("index: need an open index database")
	}
	seeded := false
	err := db.Update(ctx, func(tx *infra.Tx) error {
		u := &unit{tx: tx, repo: repoID, snapshots: map[store.SnapshotKey]snapshotRow{}}
		o, err := u.snapshot(overlay)
		if err != nil {
			return err
		}
		b, err := u.snapshot(base)
		if err != nil {
			return err
		}
		var parent sql.NullInt64
		if err := tx.QueryRow(`SELECT base_snapshot_id FROM snapshots WHERE id = ?`, o.id).Scan(&parent); err != nil {
			return err
		}
		if !parent.Valid || parent.Int64 != b.id {
			return nil
		}
		rules, err := clearOverlayL1(u, o.id)
		if err != nil {
			return err
		}
		copied, err := copyBaseEdges(u, o.id, b.id)
		if err != nil {
			return err
		}
		for r := range copied {
			rules[r] = true
		}
		for _, r := range slices.Sorted(maps.Keys(rules)) {
			hash, has, err := ruleHash(u, o.id, r, engine.L1)
			if err != nil {
				return err
			}
			op := store.OpUpsert
			if !has {
				op = store.OpDelete
			}
			if err := u.emit(EntityGraph, r+"/"+string(engine.L1), feedView(overlay, o.primary), op, hash); err != nil {
				return err
			}
		}
		if err := u.exec(`INSERT OR IGNORE INTO claim_evidence_inherited(snapshot_id, claim_id)
			SELECT DISTINCT ?1, ce.claim_id FROM claim_evidence ce
				JOIN evidence e ON e.id = ce.evidence_id AND e.layer = 'L1'
				JOIN claims c ON c.id = ce.claim_id
			WHERE ce.snapshot_id = ?2 AND c.content_id IN (SELECT content_id FROM snapshot_documents WHERE snapshot_id = ?1)`,
			o.id, b.id); err != nil {
			return err
		}
		if err := u.exec(`UPDATE snapshot_documents AS d SET intent = s.intent, intent_confidence = s.intent_confidence,
				intent_basis = s.intent_basis, stance = s.stance, lifecycle_base = s.lifecycle_base,
				lifecycle_base_basis = s.lifecycle_base_basis
			FROM snapshot_documents AS s
			WHERE d.snapshot_id = ? AND s.snapshot_id = ? AND s.doc_id = d.doc_id AND s.path = d.path AND s.content_id = d.content_id`,
			o.id, b.id); err != nil {
			return err
		}
		seeded = true
		return nil
	})
	return seeded && err == nil, err
}

// clearOverlayL1 deletes the overlay's own rows of the tables the seed covers (a full re-derive of an overlay derived
// before) and the evidence only they cited. It returns the relationship rules it deleted rows of.
func clearOverlayL1(u *unit, snap int64) (map[string]bool, error) {
	rules := map[string]bool{}
	var evidence []int64
	collect := func(q string) error {
		rows, err := u.tx.Query(q, snap, store.LineageRuleID)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id sql.NullInt64
			var rule string
			if err := rows.Scan(&id, &rule); err != nil {
				_ = rows.Close()
				return err
			}
			if rule != "" {
				rules[rule] = true
			}
			if id.Valid {
				evidence = append(evidence, id.Int64)
			}
		}
		return errors.Join(rows.Err(), rows.Close())
	}
	if err := collect(`SELECT evidence_id, rule_id FROM relationships WHERE snapshot_id = ? AND layer = 'L1' AND rule_id <> ?`); err != nil {
		return nil, err
	}
	if err := collect(`SELECT ce.evidence_id, '' FROM claim_evidence ce JOIN evidence e ON e.id = ce.evidence_id
		AND e.layer = 'L1' WHERE ce.snapshot_id = ? AND ? <> ''`); err != nil {
		return nil, err
	}
	if err := u.exec(`DELETE FROM relationships WHERE snapshot_id = ? AND layer = 'L1' AND rule_id <> ?`, snap, store.LineageRuleID); err != nil {
		return nil, err
	}
	if err := u.exec(`DELETE FROM claim_evidence WHERE snapshot_id = ? AND evidence_id IN (SELECT id FROM evidence WHERE layer = 'L1')`, snap); err != nil {
		return nil, err
	}
	if err := u.exec(`DELETE FROM claim_evidence_inherited WHERE snapshot_id = ?`, snap); err != nil {
		return nil, err
	}
	for _, id := range evidence {
		if err := u.exec(`DELETE FROM evidence WHERE id = ? AND layer = 'L1'
			AND NOT EXISTS (SELECT 1 FROM finding_evidence f WHERE f.evidence_id = evidence.id)
			AND NOT EXISTS (SELECT 1 FROM relationships r WHERE r.evidence_id = evidence.id)
			AND NOT EXISTS (SELECT 1 FROM claim_evidence c WHERE c.evidence_id = evidence.id)`, id); err != nil {
			return nil, err
		}
	}
	return rules, nil
}

// seedEdge is one base relationship with the evidence it cites.
type seedEdge struct {
	id                                   int64
	srcKind, srcID, typ, dstKind, dstID  string
	tier                                 string
	confidence                           float64
	rule                                 string
	aiKey                                sql.NullString
	evID                                 sql.NullInt64
	evKind                               sql.NullString
	evSnap                               sql.NullInt64
	evPath, evContent, evCommit, evSym   sql.NullString
	evStart, evEnd                       sql.NullInt64
	evExcerpt, evDetail, evLayer, evRule sql.NullString
}

// copyBaseEdges copies the base's L1 relationships (but lineage) and their evidence into the overlay, a chunk at a
// time (a statement cannot run while a query of the same transaction is open). It returns the rules it copied.
func copyBaseEdges(u *unit, overlay, base int64) (map[string]bool, error) {
	rules := map[string]bool{}
	after := int64(0)
	for {
		rows, err := u.tx.Query(`SELECT r.id, r.src_kind, r.src_id, r.type, r.dst_kind, r.dst_id, r.tier, r.confidence,
				r.rule_id, r.ai_cache_key, e.id, e.kind, e.snapshot_id, e.path, e.content_oid, e.commit_oid, e.symbol_key,
				e.start_line, e.end_line, e.excerpt, e.detail, e.layer, e.rule_id
			FROM relationships r LEFT JOIN evidence e ON e.id = r.evidence_id
			WHERE r.snapshot_id = ? AND r.layer = 'L1' AND r.rule_id <> ? AND r.id > ? ORDER BY r.id LIMIT ?`,
			base, store.LineageRuleID, after, seedChunk)
		if err != nil {
			return nil, err
		}
		var chunk []seedEdge
		for rows.Next() {
			var s seedEdge
			if err := rows.Scan(&s.id, &s.srcKind, &s.srcID, &s.typ, &s.dstKind, &s.dstID, &s.tier, &s.confidence, &s.rule,
				&s.aiKey, &s.evID, &s.evKind, &s.evSnap, &s.evPath, &s.evContent, &s.evCommit, &s.evSym, &s.evStart, &s.evEnd,
				&s.evExcerpt, &s.evDetail, &s.evLayer, &s.evRule); err != nil {
				_ = rows.Close()
				return nil, err
			}
			chunk = append(chunk, s)
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			return nil, err
		}
		for i := range chunk {
			s := &chunk[i]
			rules[s.rule] = true
			var evidenceID any
			if s.evID.Valid {
				evSnap := any(nil)
				if s.evSnap.Valid {
					evSnap = s.evSnap.Int64
					if s.evSnap.Int64 == base {
						evSnap = overlay
					}
				}
				res, err := u.tx.Exec(`INSERT INTO evidence(kind, snapshot_id, path, content_oid, commit_oid, symbol_key,
						start_line, end_line, excerpt, detail, layer, rule_id)
					VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
					s.evKind, evSnap, s.evPath, s.evContent, s.evCommit, s.evSym, s.evStart, s.evEnd, s.evExcerpt, s.evDetail,
					s.evLayer, s.evRule)
				if err != nil {
					return nil, err
				}
				if evidenceID, err = res.LastInsertId(); err != nil {
					return nil, err
				}
			}
			if err := u.exec(`INSERT INTO relationships(snapshot_id, src_kind, src_id, type, dst_kind, dst_id, tier, confidence,
					rule_id, evidence_id, ai_cache_key, layer)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'L1')`,
				overlay, s.srcKind, s.srcID, s.typ, s.dstKind, s.dstID, s.tier, s.confidence, s.rule, evidenceID, s.aiKey); err != nil {
				return nil, err
			}
		}
		if len(chunk) < seedChunk {
			return rules, nil
		}
		after = chunk[len(chunk)-1].id
	}
}
