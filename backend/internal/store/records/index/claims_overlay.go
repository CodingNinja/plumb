package index

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"io"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/store"
)

// Claim evidence of overlays (decisions/b2-15-claim-evidence-cold.md). Most of an overlay's documents are the
// default's, and so is their L1 claim evidence; storing it again per snapshot made a cold index of a repository with
// many worktrees spend most of its time writing copies. When ReplaceEvidence gives an overlay the same non-empty L1
// rows its base has for the claim, the overlay stores no evidence rows, only a claim_evidence_inherited row, and
// shows the base's rows. When the base's rows of such a claim change, the base first copies its current rows into
// every overlay inheriting them (copy on write), so a snapshot always shows exactly what was last written for it,
// whichever snapshot is written first. L2 rows (verification) are always the snapshot's own. Overlay depth is 1.

// effectiveClaimEvidence is the claim_evidence rows of claim ?1 that snapshot ?2 shows, for use as
// `FROM ` + effectiveClaimEvidence + ` ce`: its own rows of both layers, then the base's L1 rows it inherits.
const effectiveClaimEvidence = `(SELECT o.claim_id, o.snapshot_id, o.evidence_id, o.stance, o.tier, o.confidence
		FROM claim_evidence o WHERE o.claim_id = ?1 AND o.snapshot_id = ?2
	UNION ALL
	SELECT b.claim_id, b.snapshot_id, b.evidence_id, b.stance, b.tier, b.confidence
		FROM claim_evidence_inherited m JOIN snapshots s ON s.id = m.snapshot_id
		JOIN claim_evidence b ON b.snapshot_id = s.base_snapshot_id AND b.claim_id = m.claim_id
		JOIN evidence be ON be.id = b.evidence_id AND be.layer = 'L1'
		WHERE m.snapshot_id = ?2 AND m.claim_id = ?1)`

// ownClaimEvidence and baseClaimEvidence are claim ?1's rows stored under snapshot ?2 and under its base.
const (
	ownClaimEvidence  = `(SELECT * FROM claim_evidence WHERE claim_id = ?1 AND snapshot_id = ?2) ce`
	baseClaimEvidence = `(SELECT b.* FROM snapshots s JOIN claim_evidence b ON b.snapshot_id = s.base_snapshot_id
		WHERE s.id = ?2 AND b.claim_id = ?1) ce`
)

// claimEvidenceColumns is the stored form of one claim_evidence row with its evidence, except the snapshot ids, in
// claimEvidenceValues order.
const claimEvidenceColumns = `e.kind, e.path, e.content_oid, e.commit_oid, e.symbol_key, e.start_line, e.end_line,
	e.excerpt, e.detail, e.layer, e.rule_id, ce.stance, ce.tier, ce.confidence`

// claimEvidenceValues is what insertClaimEvidence binds for c, in claimEvidenceColumns order.
func claimEvidenceValues(c *store.ClaimEvidenceRecord, layer engine.Layer, rule string) []any {
	ev := &c.Evidence
	var detail any
	if ev.Detail != nil {
		detail = string(ev.Detail)
	}
	return []any{
		string(ev.Kind), nullStr(ev.Path), nullStr(ev.ContentOID), nullStr(ev.CommitOID), nullStr(ev.SymbolKey),
		nullLine(ev.StartLine), nullLine(ev.EndLine), nullStr(ev.Excerpt), detail, string(layer), rule,
		c.Stance, c.Tier.String(), c.Confidence,
	}
}

// evidenceDigest is the digest of a claim's evidence rows in order. canon writes a value it does not know with its
// type, so such a value only compares unequal: a false "differs" stores rows again, never wrong ones.
func evidenceDigest(rows [][]any) string {
	h := sha256.New()
	for _, r := range rows {
		_, _ = io.WriteString(h, "|")
		for _, v := range r {
			canon(h, v)
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

func recordsDigest(rows []store.ClaimEvidenceRecord, layer engine.Layer, rule string) string {
	vals := make([][]any, len(rows))
	for i := range rows {
		vals[i] = claimEvidenceValues(&rows[i], layer, rule)
	}
	return evidenceDigest(vals)
}

// storedDigest is the digest and count of the layer's rows in from (a claim_evidence source over claim ?1 and
// snapshot ?2, aliased ce), in evidence order: the order they were written in.
func storedDigest(u *unit, from string, claimID, snapID int64, layer engine.Layer) (string, int, error) {
	rows, err := u.tx.Query(`SELECT `+claimEvidenceColumns+` FROM `+from+` JOIN evidence e ON e.id = ce.evidence_id
		WHERE e.layer = ?3 ORDER BY e.id`, claimID, snapID, string(layer))
	if err != nil {
		return "", 0, err
	}
	defer func() { _ = rows.Close() }()
	var out [][]any
	for rows.Next() {
		vals := make([]any, 14)
		ptrs := make([]any, len(vals))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return "", 0, err
		}
		out = append(out, vals)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return "", 0, err
	}
	return evidenceDigest(out), len(out), nil
}

// replaceClaimEvidence makes the claim's evidence of the layer that the snapshot shows exactly rows and reports
// whether that changed. It writes nothing when the snapshot already shows rows. An overlay (L1, unless full) given
// its base's non-empty rows inherits them instead of storing a copy.
func replaceClaimEvidence(u *unit, snapID, claimID int64, layer engine.Layer, rule string, rows []store.ClaimEvidenceRecord,
	full bool,
) (bool, error) {
	want := recordsDigest(rows, layer, rule)
	own, ownN, err := storedDigest(u, ownClaimEvidence, claimID, snapID, layer)
	if err != nil {
		return false, err
	}
	var base sql.NullInt64
	if layer == engine.L1 {
		if err := u.tx.QueryRow(`SELECT base_snapshot_id FROM snapshots WHERE id = ?`, snapID).Scan(&base); err != nil {
			return false, err
		}
	}
	if !base.Valid { // a full snapshot, or L2: the snapshot shows its own rows
		if own == want {
			return false, nil
		}
		if layer == engine.L1 {
			if err := copyToInheritors(u, snapID, claimID); err != nil {
				return false, err
			}
		}
		return true, writeClaimEvidence(u, snapID, claimID, layer, rule, rows, ownN > 0)
	}
	var inherits bool
	if err := u.tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM claim_evidence_inherited WHERE snapshot_id = ? AND claim_id = ?)`,
		snapID, claimID).Scan(&inherits); err != nil {
		return false, err
	}
	inherited, _, err := storedDigest(u, baseClaimEvidence, claimID, snapID, layer)
	if err != nil {
		return false, err
	}
	before := own
	if inherits {
		before = inherited
	}
	if !full && len(rows) > 0 && want == inherited {
		if inherits && ownN == 0 {
			return false, nil
		}
		if ownN > 0 {
			if err := deleteClaimEvidence(u, snapID, claimID, layer); err != nil {
				return false, err
			}
		}
		return before != want, u.exec(`INSERT OR IGNORE INTO claim_evidence_inherited(snapshot_id, claim_id) VALUES (?, ?)`,
			snapID, claimID)
	}
	if inherits {
		if err := u.exec(`DELETE FROM claim_evidence_inherited WHERE snapshot_id = ? AND claim_id = ?`, snapID, claimID); err != nil {
			return false, err
		}
	} else if own == want {
		return false, nil
	}
	return before != want, writeClaimEvidence(u, snapID, claimID, layer, rule, rows, ownN > 0)
}

// copyToInheritors gives every overlay that inherits the L1 evidence of claimID from base its own copy of the
// base's current rows, before the base changes them (copy on write).
func copyToInheritors(u *unit, base, claimID int64) error {
	heirs, err := queryAll(u, func(s *sql.Rows) (int64, error) {
		var id int64
		return id, s.Scan(&id)
	}, `SELECT m.snapshot_id FROM claim_evidence_inherited m JOIN snapshots s ON s.id = m.snapshot_id
		WHERE m.claim_id = ? AND s.base_snapshot_id = ? ORDER BY m.snapshot_id`, claimID, base)
	if err != nil || len(heirs) == 0 {
		return err
	}
	type source struct {
		evidence     int64
		stance, tier string
		confidence   float64
	}
	srcs, err := queryAll(u, func(s *sql.Rows) (source, error) {
		var r source
		return r, s.Scan(&r.evidence, &r.stance, &r.tier, &r.confidence)
	}, `SELECT ce.evidence_id, ce.stance, ce.tier, ce.confidence FROM claim_evidence ce
		JOIN evidence e ON e.id = ce.evidence_id AND e.layer = 'L1' WHERE ce.claim_id = ? AND ce.snapshot_id = ? ORDER BY e.id`,
		claimID, base)
	if err != nil {
		return err
	}
	for _, heir := range heirs {
		for _, s := range srcs {
			res, err := u.tx.Exec(`INSERT INTO evidence(kind, snapshot_id, path, content_oid, commit_oid, symbol_key,
					start_line, end_line, excerpt, detail, layer, rule_id)
				SELECT kind, ?, path, content_oid, commit_oid, symbol_key, start_line, end_line, excerpt, detail, layer, rule_id
				FROM evidence WHERE id = ?`, heir, s.evidence)
			if err != nil {
				return err
			}
			id, err := res.LastInsertId()
			if err != nil {
				return err
			}
			if err := u.exec(`INSERT INTO claim_evidence(claim_id, snapshot_id, evidence_id, stance, tier, confidence)
				VALUES (?, ?, ?, ?, ?, ?)`, claimID, heir, id, s.stance, s.tier, s.confidence); err != nil {
				return err
			}
		}
		if err := u.exec(`DELETE FROM claim_evidence_inherited WHERE snapshot_id = ? AND claim_id = ?`, heir, claimID); err != nil {
			return err
		}
	}
	return nil
}

// writeClaimEvidence replaces the snapshot's own rows of the claim and layer with rows; had says it has some.
func writeClaimEvidence(u *unit, snapID, claimID int64, layer engine.Layer, rule string, rows []store.ClaimEvidenceRecord,
	had bool,
) error {
	if had {
		if err := deleteClaimEvidence(u, snapID, claimID, layer); err != nil {
			return err
		}
	}
	for i := range rows {
		if err := insertClaimEvidence(u, snapID, claimID, layer, rule, &rows[i]); err != nil {
			return err
		}
	}
	return nil
}
