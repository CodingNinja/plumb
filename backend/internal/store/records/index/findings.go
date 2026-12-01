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
	"testing"
	"unicode/utf8"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
)

// The feed entity kinds and ids of the findings store (S4). Each Replace call writes one feed row, in the snapshot's
// feed view.
const (
	EntityFindings       = "findings"
	EntityAttention      = "attention"
	idFindings           = "findings"
	idSuppressionMatches = "suppression_matches"
	idFingerprintAliases = "fingerprint_aliases"
	idAttentionItems     = "items"
)

// Findings is the SQLite implementation of store.FindingStore for one repository's index (tables findings,
// finding_evidence, suppression_matches, fingerprint_aliases and attention_items, §9.2).
type Findings struct {
	db   *infra.DB
	repo string
	// x runs the units: it is the repository's index handle, whose batcher packs steps into lane units.
	x             *Index
	checkEvidence bool
	// fullOverlays stores an overlay's findings in full instead of only what differs from its base (a test
	// reference; WithFullOverlays).
	fullOverlays bool
}

var _ store.FindingStore = (*Findings)(nil)

// FindingsOption configures NewFindings.
type FindingsOption func(*Findings)

// WithCheckEvidence turns the §9.2 check on or off: before a unit of findings commits, the store looks for a finding
// of the snapshot with no evidence row and fails the unit if there is one (defence in depth against a writer bug).
// The default is on in test binaries and off otherwise.
func WithCheckEvidence(on bool) FindingsOption { return func(f *Findings) { f.checkEvidence = on } }

// WithFullOverlays makes ReplaceFindings store an overlay's whole set, as for a full snapshot, instead of only the
// subjects whose findings differ from its base's. Readers show the same findings either way; tests use it as the
// reference the inheritance is compared against.
func WithFullOverlays(on bool) FindingsOption { return func(f *Findings) { f.fullOverlays = on } }

// NewFindings returns the findings store of repository repoID on db, which must be an opened index database with a
// writer lane; a read-only DB serves only the reader side.
func NewFindings(db *infra.DB, repoID string, opts ...FindingsOption) (*Findings, error) {
	if db == nil || db.Kind() != infra.KindIndex {
		return nil, errors.New("index: need an open index database")
	}
	if repoID == "" {
		return nil, errors.New("index: need a repository id")
	}
	f := &Findings{db: db, repo: repoID, x: &Index{db: db, repo: repoID}, checkEvidence: testing.Testing()}
	for _, o := range opts {
		o(f)
	}
	return f, nil
}

// CheckFindingEvidence is the check of §9.2: it fails with store.ErrNoEvidence if any finding has no
// finding_evidence row. Run in a unit, it fails the unit, which rolls back.
func CheckFindingEvidence(tx *infra.Tx) error { return checkEvidence(tx, 0) }

// checkEvidence runs the check over one snapshot, or over every snapshot when snapID is 0.
func checkEvidence(tx *infra.Tx, snapID int64) error {
	var fp string
	err := tx.QueryRow(`SELECT f.fingerprint FROM findings f WHERE (? = 0 OR f.snapshot_id = ?)
		AND NOT EXISTS (SELECT 1 FROM finding_evidence e WHERE e.finding_id = f.id) LIMIT 1`, snapID, snapID).Scan(&fp)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil
	case err != nil:
		return err
	}
	return fmt.Errorf("%w: finding %s has no evidence row", store.ErrNoEvidence, fp)
}

// findingRecorder is the store.FindingTx handed to the caller's function: it records the writes, which Update
// applies after the function returns.
type findingRecorder struct {
	f   *Findings
	ops []func(*batcher) error
	err error
}

var _ store.FindingTx = (*findingRecorder)(nil)

func (r *findingRecorder) fail(err error) error {
	if r.err == nil {
		r.err = err
	}
	return err
}

// Update implements store.FindingWriter.
func (f *Findings) Update(ctx context.Context, fn func(store.FindingTx) error) error {
	return f.update(ctx, fn, false)
}

// UpdateAtomic implements store.AtomicFindingWriter: every write of fn is applied in one transaction, so a reader
// sees the findings, matches, aliases and attention items it replaced all before or all after the call.
func (f *Findings) UpdateAtomic(ctx context.Context, fn func(store.FindingTx) error) error {
	return f.update(ctx, fn, true)
}

func (f *Findings) update(ctx context.Context, fn func(store.FindingTx) error, atomic bool) error {
	rec := &findingRecorder{f: f}
	if err := fn(rec); err != nil {
		return err
	}
	if rec.err != nil {
		return rec.err
	}
	b := &batcher{ctx: ctx, x: f.x, atomic: atomic}
	for _, op := range rec.ops {
		if err := op(b); err != nil {
			return err
		}
	}
	return b.flush()
}

func checkSnapshotKind(key store.SnapshotKey) error {
	if !key.Kind.Valid() {
		return fmt.Errorf("index: unknown snapshot kind %q", key.Kind)
	}
	return nil
}

// validFinding reports why rec cannot be stored, ErrNoEvidence first of all.
func validFinding(rec *store.FindingRecord) error {
	label := "finding " + rec.Fingerprint
	switch {
	case rec.Fingerprint == "":
		return errors.New("index: a finding needs a fingerprint")
	case len(rec.Evidence) == 0:
		return fmt.Errorf("%w: %s", store.ErrNoEvidence, label)
	case len(rec.Evidence) > store.MaxFindingEvidence:
		return fmt.Errorf("index: %s has %d evidence rows, at most %d", label, len(rec.Evidence), store.MaxFindingEvidence)
	case rec.Rule.IsZero():
		return fmt.Errorf("index: %s has no rule", label)
	case rec.DefaultState != "confirmed" && rec.DefaultState != "suspected":
		return fmt.Errorf("index: %s has default state %q", label, rec.DefaultState)
	case !rec.Category.Valid():
		return fmt.Errorf("index: %s has unknown category %q", label, rec.Category)
	case !rec.Severity.Valid():
		return fmt.Errorf("index: %s has unknown severity %q", label, rec.Severity)
	case rec.Basis != engine.Observed && rec.Basis != engine.Inferred && rec.Basis != engine.Hypothesis:
		return fmt.Errorf("index: %s has basis %q, a finding is observed, inferred or a hypothesis", label, rec.Basis)
	case !rec.Subject.Kind.Valid() || rec.Subject.ID == "":
		return fmt.Errorf("index: %s has subject %q %q", label, rec.Subject.Kind, rec.Subject.ID)
	case rec.Subject.Line < 0:
		return fmt.Errorf("index: %s has a negative subject line", label)
	case rec.Title == "" || rec.EvidenceHash == "":
		return fmt.Errorf("index: %s needs a title and an evidence hash", label)
	case !jsontext.Value(rec.Explanation).IsValid():
		return fmt.Errorf("index: %s has an explanation that is not JSON", label)
	case rec.DetectedAt.IsZero():
		return fmt.Errorf("index: %s has no detection time", label)
	}
	for i := range rec.Evidence {
		ev := &rec.Evidence[i]
		switch {
		case !ev.Kind.Valid():
			return fmt.Errorf("index: %s evidence %d has unknown kind %q", label, i, ev.Kind)
		case utf8.RuneCountInString(ev.Excerpt) > engine.MaxExcerpt:
			return fmt.Errorf("index: %s evidence %d has an excerpt over %d characters", label, i, engine.MaxExcerpt)
		case ev.StartLine < 0 || ev.EndLine < 0:
			return fmt.Errorf("index: %s evidence %d has a negative line", label, i)
		}
	}
	return nil
}

// ReplaceFindings implements store.FindingTx. The first unit deletes the snapshot's findings and the evidence rows
// they owned; a record that fails validation (ErrNoEvidence included) is found before anything is written as long
// as it is in the first group of FindingUnitRows findings, and a later group's failure leaves the earlier units
// applied, which a re-run completes.
func (r *findingRecorder) ReplaceFindings(key store.SnapshotKey, findings iter.Seq[store.FindingRecord]) error {
	if err := checkSnapshotKind(key); err != nil {
		return r.fail(err)
	}
	r.ops = append(r.ops, func(b *batcher) error {
		base, err := r.f.baseOf(b.ctx, key)
		if err != nil {
			return err
		}
		if base != 0 && !r.f.fullOverlays {
			return r.replaceOverlay(b, key, base, findings)
		}
		seen := map[string]bool{}
		deleted := false
		step := func(group []store.FindingRecord) func(*unit) error {
			first := !deleted
			deleted = true
			return func(u *unit) error {
				snap, err := u.snapshot(key)
				if err != nil {
					return err
				}
				if first {
					if err := deleteFindings(u, snap.id); err != nil {
						return err
					}
				}
				for i := range group {
					if err := insertFinding(u, snap.id, &group[i]); err != nil {
						return err
					}
				}
				return r.f.verify(u, snap.id)
			}
		}
		err = chunks(findings, store.FindingUnitRows, func(group []store.FindingRecord) error {
			rows := 0
			for i := range group {
				g := &group[i]
				if err := validFinding(g); err != nil {
					return err
				}
				if seen[g.Fingerprint] {
					return fmt.Errorf("index: finding %s appears twice", g.Fingerprint)
				}
				seen[g.Fingerprint] = true
				rows += 1 + len(g.Evidence)
			}
			return b.add(rows, step(group))
		})
		if err != nil {
			return err
		}
		if !deleted {
			if err := b.add(1, step(nil)); err != nil {
				return err
			}
		}
		return b.add(1, func(u *unit) error {
			return emitReplace(u, key, idFindings, EntityFindings, findingsHashQuery)
		})
	})
	return nil
}

// verify runs the §9.2 check at the end of a unit that wrote findings, when it is on.
func (f *Findings) verify(u *unit, snapID int64) error {
	if !f.checkEvidence {
		return nil
	}
	return checkEvidence(u.tx, snapID)
}

// deleteFindings removes the snapshot's findings and the L2 evidence rows they cited, unless a relationship cites
// the row too (the graph store owns those).
func deleteFindings(u *unit, snapID int64) error {
	if err := u.exec(`DELETE FROM evidence WHERE layer = 'L2' AND id IN (
			SELECT fe.evidence_id FROM finding_evidence fe JOIN findings f ON f.id = fe.finding_id WHERE f.snapshot_id = ?)
		AND NOT EXISTS (SELECT 1 FROM relationships r WHERE r.evidence_id = evidence.id)`, snapID); err != nil {
		return err
	}
	if err := u.exec(`DELETE FROM overlay_recomputed WHERE snapshot_id = ?`, snapID); err != nil {
		return err
	}
	return u.exec(`DELETE FROM findings WHERE snapshot_id = ?`, snapID)
}

func insertFinding(u *unit, snapID int64, rec *store.FindingRecord) error {
	rule := rec.Rule.String()
	// The values are findingValues and evidenceValues, the stored form an overlay compares with its base's.
	res, err := u.tx.Exec(`INSERT INTO findings(snapshot_id, fingerprint, subject_kind, subject_id, rule_id, rule_version,
			category, severity, default_state, subject_path, subject_line, title, explanation, evidence_hash, basis,
			ai_cache_key, first_seen_commit_oid, detected_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		append([]any{snapID, rec.Fingerprint, string(rec.Subject.Kind), rec.Subject.ID}, findingValues(rec)...)...)
	if err != nil {
		return err
	}
	findingID, err := res.LastInsertId()
	if err != nil {
		return err
	}
	for i := range rec.Evidence {
		res, err := u.tx.Exec(`INSERT INTO evidence(snapshot_id, kind, path, content_oid, commit_oid, symbol_key,
				start_line, end_line, excerpt, detail, layer, rule_id)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, append([]any{snapID}, evidenceValues(&rec.Evidence[i], rule)...)...)
		if err != nil {
			return err
		}
		evidenceID, err := res.LastInsertId()
		if err != nil {
			return err
		}
		if err := u.exec(`INSERT INTO finding_evidence(finding_id, evidence_id) VALUES (?, ?)`, findingID, evidenceID); err != nil {
			return err
		}
	}
	return nil
}

// The queries whose rows are hashed for a feed row: every column that is part of the stored fact, in a canonical
// order. The evidence hash stands for a finding's evidence.
const (
	matchesHashQuery   = `SELECT fingerprint, suppression_id FROM suppression_matches WHERE snapshot_id = ? ORDER BY fingerprint, suppression_id`
	aliasesHashQuery   = `SELECT fingerprint, ledger_fingerprint FROM fingerprint_aliases WHERE snapshot_id = ? ORDER BY fingerprint`
	attentionHashQuery = `SELECT item_key, kind, priority, severity, is_critical, session_id, created_at, payload
		FROM attention_items WHERE snapshot_id = ? ORDER BY item_key`
)

// The findings hash is of what the snapshot shows (an overlay's inherited findings included).
var findingsHashQuery = `SELECT f.fingerprint, f.rule_id, f.category, f.severity, f.default_state, f.subject_kind,
		f.subject_id, f.subject_path, f.subject_line, f.title, f.explanation, f.evidence_hash, f.basis, f.ai_cache_key,
		f.first_seen_commit_oid, f.detected_at FROM ` + effectiveFindings + ` f ORDER BY f.fingerprint`

// emitReplace writes the one feed row of a Replace call: the hash of the snapshot's rows from hashQuery, an upsert
// when there are rows and a delete when there are none.
func emitReplace(u *unit, key store.SnapshotKey, id, kind, hashQuery string) error {
	snap, err := u.snapshot(key)
	if err != nil {
		return err
	}
	rows, err := u.tx.Query(hashQuery, snap.id)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	cols, err := rows.Columns()
	if err != nil {
		return err
	}
	h := sha256.New()
	hasRows := false
	vals := make([]sql.NullString, len(cols))
	ptrs := make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	for rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			return err
		}
		hasRows = true
		for _, v := range vals {
			_, _ = fmt.Fprintf(h, "%t %q\x00", v.Valid, v.String)
		}
		_, _ = h.Write([]byte{'\n'})
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	op := store.OpUpsert
	if !hasRows {
		op = store.OpDelete
	}
	return u.emit(kind, id, feedView(key, snap.primary), op, hex.EncodeToString(h.Sum(nil)))
}

// replaceSimple queues the replace of a table that holds only plain rows of one snapshot: it deletes the snapshot's
// rows in the first unit, inserts the rows in groups of FindingUnitRows, rejects a duplicate natural key, and ends
// with one feed row.
func replaceSimple[T any](r *findingRecorder, key store.SnapshotKey, rows iter.Seq[T], table, entityKind, entityID, hashQuery string,
	natural func(*T) (string, error), insert func(*unit, int64, *T) error,
) error {
	if err := checkSnapshotKind(key); err != nil {
		return r.fail(err)
	}
	r.ops = append(r.ops, func(b *batcher) error {
		seen := map[string]bool{}
		deleted := false
		step := func(group []T) func(*unit) error {
			first := !deleted
			deleted = true
			return func(u *unit) error {
				snap, err := u.snapshot(key)
				if err != nil {
					return err
				}
				if first {
					if err := u.exec(`DELETE FROM `+table+` WHERE snapshot_id = ?`, snap.id); err != nil {
						return err
					}
				}
				for i := range group {
					if err := insert(u, snap.id, &group[i]); err != nil {
						return err
					}
				}
				return nil
			}
		}
		err := chunks(rows, store.FindingUnitRows, func(group []T) error {
			for i := range group {
				k, err := natural(&group[i])
				if err != nil {
					return err
				}
				if seen[k] {
					return fmt.Errorf("index: %s row %q appears twice", table, k)
				}
				seen[k] = true
			}
			return b.add(len(group), step(group))
		})
		if err != nil {
			return err
		}
		if !deleted {
			if err := b.add(1, step(nil)); err != nil {
				return err
			}
		}
		return b.add(1, func(u *unit) error { return emitReplace(u, key, entityID, entityKind, hashQuery) })
	})
	return nil
}

// ReplaceSuppressionMatches implements store.FindingTx.
func (r *findingRecorder) ReplaceSuppressionMatches(key store.SnapshotKey, matches iter.Seq[store.SuppressionMatch]) error {
	return replaceSimple(r, key, matches, "suppression_matches", EntityFindings, idSuppressionMatches, matchesHashQuery,
		func(m *store.SuppressionMatch) (string, error) {
			if m.Fingerprint == "" || m.SuppressionID == "" {
				return "", errors.New("index: a suppression match needs a fingerprint and a suppression id")
			}
			return m.Fingerprint + "\x00" + m.SuppressionID, nil
		},
		func(u *unit, snapID int64, m *store.SuppressionMatch) error {
			return u.exec(`INSERT INTO suppression_matches(snapshot_id, fingerprint, suppression_id) VALUES (?, ?, ?)`,
				snapID, m.Fingerprint, m.SuppressionID)
		})
}

// ReplaceFingerprintAliases implements store.FindingTx.
func (r *findingRecorder) ReplaceFingerprintAliases(key store.SnapshotKey, aliases iter.Seq[store.FingerprintAlias]) error {
	return replaceSimple(r, key, aliases, "fingerprint_aliases", EntityFindings, idFingerprintAliases, aliasesHashQuery,
		func(a *store.FingerprintAlias) (string, error) {
			if a.Fingerprint == "" || a.LedgerFingerprint == "" {
				return "", errors.New("index: a fingerprint alias needs both fingerprints")
			}
			return a.Fingerprint, nil
		},
		func(u *unit, snapID int64, a *store.FingerprintAlias) error {
			return u.exec(`INSERT INTO fingerprint_aliases(snapshot_id, fingerprint, ledger_fingerprint) VALUES (?, ?, ?)`,
				snapID, a.Fingerprint, a.LedgerFingerprint)
		})
}

// ReplaceAttentionItems implements store.FindingTx.
func (r *findingRecorder) ReplaceAttentionItems(key store.SnapshotKey, items iter.Seq[store.AttentionItem]) error {
	return replaceSimple(r, key, items, "attention_items", EntityAttention, idAttentionItems, attentionHashQuery,
		func(it *store.AttentionItem) (string, error) {
			switch {
			case it.ItemKey == "" || it.Kind == "":
				return "", errors.New("index: an attention item needs a key and a kind")
			case math.IsNaN(it.Priority) || math.IsInf(it.Priority, 0):
				return "", fmt.Errorf("index: attention item %s has priority %v", it.ItemKey, it.Priority)
			case it.Severity != "" && !it.Severity.Valid():
				return "", fmt.Errorf("index: attention item %s has unknown severity %q", it.ItemKey, it.Severity)
			case it.CreatedAt.IsZero():
				return "", fmt.Errorf("index: attention item %s has no creation time", it.ItemKey)
			case !jsontext.Value(it.Payload).IsValid():
				return "", fmt.Errorf("index: attention item %s has a payload that is not JSON", it.ItemKey)
			}
			return it.ItemKey, nil
		},
		func(u *unit, snapID int64, it *store.AttentionItem) error {
			return u.exec(`INSERT INTO attention_items(snapshot_id, item_key, kind, priority, severity, is_critical,
					session_id, created_at, payload) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				snapID, it.ItemKey, it.Kind, it.Priority, nullStr(string(it.Severity)), boolInt(it.IsCritical),
				nullStr(it.SessionID), it.CreatedAt.UnixMilli(), it.Payload)
		})
}
