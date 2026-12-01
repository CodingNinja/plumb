package index

import (
	"cmp"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"iter"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
)

// The feed entity kind of the claims store (S4); the ids are documented on store.ClaimTx.
const EntityClaims = "claims"

// Claims is the SQLite implementation of store.ClaimStore for one repository's index (tables claims,
// epistemic_vocab, claim_evidence, claim_states and claim_refutations, §9.2).
type Claims struct {
	db   *infra.DB
	repo string
	// x runs the units: it is the repository's index handle, whose batcher packs steps into lane units.
	x *Index
	// fullOverlays stores an overlay's L1 claim evidence in full instead of only what differs from its base (a
	// test reference; WithFullOverlayEvidence).
	fullOverlays bool
}

// ClaimsOption configures a Claims store.
type ClaimsOption func(*Claims)

// WithFullOverlayEvidence makes ReplaceEvidence store an overlay's L1 evidence for every claim, as for a full
// snapshot, instead of only the claims whose evidence differs from the base's. Readers show the same either way;
// tests compare the two.
func WithFullOverlayEvidence(on bool) ClaimsOption { return func(c *Claims) { c.fullOverlays = on } }

var _ store.ClaimStore = (*Claims)(nil)

// NewClaims returns the claims store of repository repoID on db, which must be an opened index database with a
// writer lane; a read-only DB serves only the reader side.
func NewClaims(db *infra.DB, repoID string, opts ...ClaimsOption) (*Claims, error) {
	if db == nil || db.Kind() != infra.KindIndex {
		return nil, errors.New("index: need an open index database")
	}
	if repoID == "" {
		return nil, errors.New("index: need a repository id")
	}
	c := &Claims{db: db, repo: repoID, x: &Index{db: db, repo: repoID}}
	for _, o := range opts {
		o(c)
	}
	return c, nil
}

// claimRecorder is the store.ClaimTx handed to the caller's function: it records the writes, which Update applies
// after the function returns.
type claimRecorder struct {
	c   *Claims
	ops []func(*batcher) error
	err error
}

var _ store.ClaimTx = (*claimRecorder)(nil)

func (r *claimRecorder) fail(err error) error {
	if r.err == nil {
		r.err = err
	}
	return err
}

// Update implements store.ClaimWriter.
func (c *Claims) Update(ctx context.Context, fn func(store.ClaimTx) error) error {
	rec := &claimRecorder{c: c}
	if err := fn(rec); err != nil {
		return err
	}
	if rec.err != nil {
		return rec.err
	}
	b := &batcher{ctx: ctx, x: c.x}
	for _, op := range rec.ops {
		if err := op(b); err != nil {
			return err
		}
	}
	return b.flush()
}

// emitRows writes the one feed row of a Replace call: the hash of the rows q returns, an upsert when there are rows
// and a delete when there are none.
func emitRows(u *unit, view, id, q string, args ...any) error {
	rows, err := u.tx.Query(q, args...)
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
	return u.emit(EntityClaims, id, view, op, hex.EncodeToString(h.Sum(nil)))
}

var tokenKinds = []string{"identifier", "path", "number_unit", "hex", "endpoint", "config_key", "version", "flag", "command"}

// validClaim reports why rec cannot be stored under (content, doc).
func validClaim(rec *store.ClaimRecord, content core.ContentOID, doc core.DocUID) error {
	label := "claim " + rec.ClaimKey
	switch {
	case !rec.Doc.IsZero() && rec.Doc != doc:
		return fmt.Errorf("index: %s names doc %s, not %s", label, rec.Doc, doc)
	case !rec.Content.IsZero() && rec.Content != content:
		return fmt.Errorf("index: %s names content %s, not %s", label, rec.Content, content)
	case rec.ClaimKey == "" || rec.ValueSignature == "":
		return errors.New("index: a claim needs a claim key and a value signature")
	case rec.Text == "":
		return fmt.Errorf("index: %s has no text", label)
	case !rec.Assertion.Valid():
		return fmt.Errorf("index: %s has unknown assertion %q", label, rec.Assertion)
	case !rec.Source.Valid():
		return fmt.Errorf("index: %s has unknown assertion source %q", label, rec.Source)
	case rec.Basis != engine.Observed && rec.Basis != engine.Hypothesis:
		return fmt.Errorf("index: %s has basis %q, a claim is observed or a hypothesis", label, rec.Basis)
	case rec.Extractor == "":
		return fmt.Errorf("index: %s has no extractor", label)
	case rec.StartByte < 0 || rec.EndByte < rec.StartByte:
		return fmt.Errorf("index: %s has the byte range %d-%d", label, rec.StartByte, rec.EndByte)
	case rec.SectionOrdinal < store.NoParent:
		return fmt.Errorf("index: %s has section ordinal %d", label, rec.SectionOrdinal)
	case rec.PatternKey != "" && (rec.Subject == "" || rec.Predicate == "" || rec.Object == ""):
		return fmt.Errorf("index: %s has a pattern key without a full subject, predicate and object", label)
	}
	for _, t := range rec.Tokens {
		if !slices.Contains(tokenKinds, t.Kind) || t.Value == "" {
			return fmt.Errorf("index: %s has a checkable token %q %q", label, t.Kind, t.Value)
		}
	}
	return nil
}

// ReplaceDocClaims implements store.ClaimTx. Every record is checked before anything is written. The first unit
// compares the pair's stored claims with the new ones: equal claims write nothing, so the claim_evidence, state and
// refutation rows other snapshots hold for them stay (a replace of the same content from a second snapshot used to
// drop them all, and only the snapshot derived last kept its evidence). Otherwise it deletes the pair's claims and
// the evidence rows they owned, and later units insert the new ones; a later unit's failure leaves the earlier units
// applied, which a re-run completes.
func (r *claimRecorder) ReplaceDocClaims(content core.ContentOID, doc core.DocUID, claims iter.Seq[store.ClaimRecord]) error {
	if content.IsZero() || doc.IsZero() {
		return r.fail(errors.New("index: replacing claims needs a content and a doc"))
	}
	r.ops = append(r.ops, func(b *batcher) error {
		all, err := checkedClaims(content, doc, claims)
		if err != nil {
			return err
		}
		same := false
		if err := b.add(1, func(u *unit) error {
			contentID, err := contentIDOf(u, content)
			if err != nil {
				return err
			}
			if same, err = storedClaimsEqual(u, contentID, doc, all); err != nil || same {
				return err
			}
			return deleteDocClaims(u, contentID, doc)
		}); err != nil {
			return err
		}
		for group := range chunksOf(all, store.ClaimUnitRows) {
			if err := b.add(len(group), func(u *unit) error {
				if same {
					return nil
				}
				contentID, err := contentIDOf(u, content)
				if err != nil {
					return err
				}
				for i := range group {
					if err := insertClaim(u, contentID, doc, &group[i]); err != nil {
						return err
					}
				}
				return nil
			}); err != nil {
				return err
			}
		}
		return b.add(1, func(u *unit) error {
			if same {
				return nil
			}
			contentID, err := contentIDOf(u, content)
			if err != nil {
				return err
			}
			return emitRows(u, ViewPrimary, content.String()+"/"+doc.String(), claimHashQuery, contentID, doc.String())
		})
	})
	return nil
}

// checkedClaims reads claims, checking each record, that no claim key and start byte repeat, and the count bound.
func checkedClaims(content core.ContentOID, doc core.DocUID, claims iter.Seq[store.ClaimRecord]) ([]store.ClaimRecord, error) {
	type key struct {
		claimKey string
		start    int
	}
	seen := map[key]bool{}
	var all []store.ClaimRecord
	for c := range claims {
		if err := validClaim(&c, content, doc); err != nil {
			return nil, err
		}
		k := key{c.ClaimKey, c.StartByte}
		if seen[k] {
			return nil, fmt.Errorf("%w: %s at byte %d appears twice in %s", store.ErrDuplicateClaim, c.ClaimKey, c.StartByte, doc)
		}
		seen[k] = true
		if all = append(all, c); len(all) > store.MaxDocClaims {
			return nil, fmt.Errorf("index: %s of %s has more than %d claims", doc, content, store.MaxDocClaims)
		}
	}
	return all, nil
}

func contentIDOf(u *unit, content core.ContentOID) (int64, error) {
	var id int64
	err := u.tx.QueryRow(`SELECT id FROM contents WHERE content_oid = ?`, content.String()).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, notFound("content " + content.String())
	}
	return id, err
}

// storedClaimColumns are the stored columns of a claim besides its content and doc, in claimValues order.
const storedClaimColumns = `section_ordinal, claim_key, value_signature, text, checkable_tokens, assertion, hedge_cues,
	start_byte, end_byte, quote_prefix, quote_suffix, assertion_source, epistemic_label, subject_norm, predicate_norm,
	object_norm, pattern_key, extractor, basis`

// claimValues is the stored form of c, in storedClaimColumns order.
func claimValues(c *store.ClaimRecord) ([]any, error) {
	tokens := c.Tokens
	if tokens == nil {
		tokens = []store.CheckableToken{}
	}
	tokenJSON, err := json.Marshal(tokens)
	if err != nil {
		return nil, err
	}
	var cues any
	if len(c.HedgeCues) > 0 {
		b, err := json.Marshal(c.HedgeCues)
		if err != nil {
			return nil, err
		}
		cues = string(b)
	}
	section := any(nil)
	if c.SectionOrdinal != store.NoParent {
		section = c.SectionOrdinal
	}
	return []any{
		section, c.ClaimKey, c.ValueSignature, c.Text, string(tokenJSON), string(c.Assertion), cues,
		c.StartByte, c.EndByte, nullStr(c.QuotePrefix), nullStr(c.QuoteSuffix), string(c.Source), nullStr(c.EpistemicLabel),
		nullStr(c.Subject), nullStr(c.Predicate), nullStr(c.Object), nullStr(c.PatternKey), c.Extractor, string(c.Basis),
	}, nil
}

// storedClaimsEqual reports whether the pair's stored claims are exactly claims (compared in claim key, start byte
// order, which ReplaceDocClaims makes unique).
func storedClaimsEqual(u *unit, contentID int64, doc core.DocUID, claims []store.ClaimRecord) (bool, error) {
	sorted := slices.Clone(claims)
	slices.SortFunc(sorted, func(a, b store.ClaimRecord) int {
		return cmp.Or(strings.Compare(a.ClaimKey, b.ClaimKey), cmp.Compare(a.StartByte, b.StartByte))
	})
	want := make([][]any, len(sorted))
	for i := range sorted {
		v, err := claimValues(&sorted[i])
		if err != nil {
			return false, err
		}
		want[i] = v
	}
	rows, err := u.tx.Query(`SELECT `+storedClaimColumns+` FROM claims WHERE content_id = ? AND doc_id = ?
		ORDER BY claim_key, start_byte`, contentID, doc.String())
	if err != nil {
		return false, err
	}
	defer func() { _ = rows.Close() }()
	var have [][]any
	for rows.Next() {
		vals := make([]any, claimWidth)
		ptrs := make([]any, len(vals))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return false, err
		}
		have = append(have, vals)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return false, err
	}
	return len(have) == len(want) && evidenceDigest(have) == evidenceDigest(want), nil
}

// claimWidth is the number of storedClaimColumns.
const claimWidth = 19

const claimHashQuery = `SELECT claim_key, start_byte, end_byte, section_ordinal, value_signature, text, checkable_tokens,
	assertion, hedge_cues, quote_prefix, quote_suffix, assertion_source, epistemic_label, subject_norm, predicate_norm,
	object_norm, pattern_key, extractor, basis FROM claims WHERE content_id = ? AND doc_id = ? ORDER BY claim_key, start_byte`

// unreferencedEvidence is the condition of an evidence row that nothing but a claim cites: the graph store and the
// findings store own the rows their rows cite.
const unreferencedEvidence = `AND NOT EXISTS (SELECT 1 FROM relationships r WHERE r.evidence_id = evidence.id)
	AND NOT EXISTS (SELECT 1 FROM finding_evidence fe WHERE fe.evidence_id = evidence.id)`

// deleteDocClaims removes the claims of (content, doc) and the evidence rows their claim_evidence rows cite; the
// claim_evidence, claim_states and claim_refutations rows go with them by cascade.
func deleteDocClaims(u *unit, contentID int64, doc core.DocUID) error {
	if err := u.exec(`DELETE FROM evidence WHERE id IN (
			SELECT ce.evidence_id FROM claim_evidence ce JOIN claims c ON c.id = ce.claim_id
			WHERE c.content_id = ? AND c.doc_id = ?) `+unreferencedEvidence, contentID, doc.String()); err != nil {
		return err
	}
	return u.exec(`DELETE FROM claims WHERE content_id = ? AND doc_id = ?`, contentID, doc.String())
}

// heldClaim is the condition that the snapshot ?1 shows claim c: it holds c's content under c's doc.
const heldClaim = `EXISTS (SELECT 1 FROM snapshot_documents sd
	WHERE sd.snapshot_id = ?1 AND sd.doc_id = c.doc_id AND sd.content_id = c.content_id)`

// PruneEvidence implements store.ClaimTx.
func (r *claimRecorder) PruneEvidence(key store.SnapshotKey) error {
	if err := checkSnapshotKind(key); err != nil {
		return r.fail(err)
	}
	r.ops = append(r.ops, func(b *batcher) error {
		return b.add(1, func(u *unit) error {
			snap, err := u.snapshot(key)
			if err != nil {
				return err
			}
			type gone struct {
				id       int64
				doc, key string
				ordinal  int
			}
			stale, err := queryAll(u, func(s *sql.Rows) (gone, error) {
				var g gone
				return g, s.Scan(&g.id, &g.doc, &g.key, &g.ordinal)
			}, `SELECT c.id, c.doc_id, c.claim_key, `+ordinalSQL+` FROM claims c WHERE c.id IN (
					SELECT ce.claim_id FROM claim_evidence ce JOIN evidence e ON e.id = ce.evidence_id AND e.layer = 'L1'
					WHERE ce.snapshot_id = ?1)
				AND NOT `+heldClaim+` ORDER BY c.id`, snap.id)
			if err != nil {
				return err
			}
			view := feedView(key, snap.primary)
			for _, g := range stale {
				// An overlay that inherits these rows keeps showing them until its own run prunes them.
				if err := copyToInheritors(u, snap.id, g.id); err != nil {
					return err
				}
				if err := deleteClaimEvidence(u, snap.id, g.id, engine.L1); err != nil {
					return err
				}
				id := fmt.Sprintf("evidence/%s/%s/%d/%s", g.doc, g.key, g.ordinal, engine.L1)
				if err := u.emit(EntityClaims, id, view, store.OpDelete, ""); err != nil {
					return err
				}
			}
			if err := u.exec(`DELETE FROM claim_evidence_inherited WHERE snapshot_id = ?1 AND claim_id IN (
					SELECT c.id FROM claims c JOIN claim_evidence_inherited m ON m.claim_id = c.id AND m.snapshot_id = ?1
					WHERE NOT `+heldClaim+`)`, snap.id); err != nil {
				return err
			}
			// Rows a finding cited when their claim evidence went (deleteClaimEvidence keeps those) and that nothing
			// cites any more.
			return u.exec(`DELETE FROM evidence WHERE snapshot_id = ? AND rule_id = ? AND layer = 'L1'
				AND NOT EXISTS (SELECT 1 FROM claim_evidence ce WHERE ce.evidence_id = evidence.id) `+unreferencedEvidence,
				snap.id, store.ClaimEvidenceRule)
		})
	})
	return nil
}

// DropUnheld implements store.ClaimTx.
func (r *claimRecorder) DropUnheld() error {
	r.ops = append(r.ops, func(b *batcher) error {
		return b.add(1, func(u *unit) error {
			type pair struct {
				content int64
				oid     string
				doc     string
			}
			pairs, err := queryAll(u, func(s *sql.Rows) (pair, error) {
				var p pair
				return p, s.Scan(&p.content, &p.oid, &p.doc)
			}, `SELECT DISTINCT c.content_id, ct.content_oid, c.doc_id FROM claims c JOIN contents ct ON ct.id = c.content_id
				WHERE NOT EXISTS (SELECT 1 FROM snapshot_documents sd WHERE sd.content_id = c.content_id AND sd.doc_id = c.doc_id)
				ORDER BY c.content_id, c.doc_id`)
			if err != nil {
				return err
			}
			for _, p := range pairs {
				doc, err := core.ParseDocUID(p.doc)
				if err != nil {
					return err
				}
				if err := deleteDocClaims(u, p.content, doc); err != nil {
					return err
				}
				if err := u.emit(EntityClaims, p.oid+"/"+p.doc, ViewPrimary, store.OpDelete, ""); err != nil {
					return err
				}
			}
			return nil
		})
	})
	return nil
}

func insertClaim(u *unit, contentID int64, doc core.DocUID, c *store.ClaimRecord) error {
	vals, err := claimValues(c)
	if err != nil {
		return err
	}
	return u.exec(`INSERT INTO claims(content_id, doc_id, `+storedClaimColumns+`)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, append([]any{contentID, doc.String()}, vals...)...)
}

// ReplaceVocab implements store.ClaimTx.
func (r *claimRecorder) ReplaceVocab(repoID repo.RepoID, labels []store.VocabRecord) error {
	if repoID.String() != r.c.repo {
		return r.fail(fmt.Errorf("index: vocabulary of repository %s written to the index of %s", repoID, r.c.repo))
	}
	if len(labels) > store.MaxVocab {
		return r.fail(fmt.Errorf("index: %d vocabulary labels, at most %d", len(labels), store.MaxVocab))
	}
	seen := map[string]bool{}
	rows := slices.Clone(labels)
	for i := range rows {
		v := &rows[i]
		switch {
		case v.Label == "":
			return r.fail(errors.New("index: a vocabulary label needs text"))
		case seen[v.Label]:
			return r.fail(fmt.Errorf("index: vocabulary label %q appears twice", v.Label))
		case !v.MapsTo.Valid():
			return r.fail(fmt.Errorf("index: label %q maps to %q", v.Label, v.MapsTo))
		case v.Occurrences < 0 || v.DocCount < 0:
			return r.fail(fmt.Errorf("index: label %q has a negative count", v.Label))
		case len(v.Examples) > store.MaxVocabExamples:
			return r.fail(fmt.Errorf("index: label %q has %d examples, at most %d", v.Label, len(v.Examples), store.MaxVocabExamples))
		}
		seen[v.Label] = true
	}
	view := ViewPrimary
	r.ops = append(r.ops, func(b *batcher) error {
		return b.add(len(rows)+1, func(u *unit) error {
			if err := u.exec(`DELETE FROM epistemic_vocab WHERE repo_id = ?`, repoID.String()); err != nil {
				return err
			}
			for i := range rows {
				v := &rows[i]
				ex := v.Examples
				if ex == nil {
					ex = []store.VocabExample{}
				}
				exJSON, err := json.Marshal(ex)
				if err != nil {
					return err
				}
				if err := u.exec(`INSERT INTO epistemic_vocab(repo_id, label, maps_to, occurrences, doc_count, adopted, examples)
					VALUES (?, ?, ?, ?, ?, ?, ?)`, repoID.String(), v.Label, string(v.MapsTo), v.Occurrences, v.DocCount,
					boolInt(v.Adopted), string(exJSON)); err != nil {
					return err
				}
			}
			return emitRows(u, view, "vocab", `SELECT label, maps_to, occurrences, doc_count, adopted, examples
				FROM epistemic_vocab WHERE repo_id = ? ORDER BY label`, repoID.String())
		})
	})
	return nil
}

// claimIDSQL finds the claim ref names among the claims the snapshot holds: the claim's content must be the one the
// snapshot has under the doc, and the ordinal is the claim's rank by start byte among the pair's claims with the
// same claim key. Arguments: snapshot id, doc, claim key, ordinal.
const claimIDSQL = `SELECT c.id FROM claims c
	JOIN snapshot_documents sd ON sd.snapshot_id = ? AND sd.doc_id = c.doc_id AND sd.content_id = c.content_id
	WHERE c.doc_id = ? AND c.claim_key = ? AND ` + ordinalSQL + ` = ?`

// ordinalSQL is the ordinal of claim c, a column list of claims c.
const ordinalSQL = `(SELECT count(*) FROM claims o WHERE o.content_id = c.content_id AND o.doc_id = c.doc_id
	AND o.claim_key = c.claim_key AND o.start_byte < c.start_byte)`

func (u *unit) claimID(snapID int64, ref *store.ClaimRef) (int64, error) {
	var id int64
	err := u.tx.QueryRow(claimIDSQL, snapID, ref.Doc.String(), ref.ClaimKey, ref.Ordinal).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, notFound(fmt.Sprintf("claim %s %s #%d in the snapshot", ref.Doc, ref.ClaimKey, ref.Ordinal))
	}
	return id, err
}

func validRef(ref *store.ClaimRef) error {
	if ref.Doc.IsZero() || ref.ClaimKey == "" || ref.Ordinal < 0 {
		return errors.New("index: a claim reference needs a doc, a claim key and an ordinal")
	}
	return nil
}

var claimStances = []string{"supports", "contradicts", "mentions"}

// ReplaceEvidence implements store.ClaimTx.
func (r *claimRecorder) ReplaceEvidence(key store.SnapshotKey, claim store.ClaimRef, layer engine.Layer, evidence []store.ClaimEvidenceRecord) error {
	if err := checkSnapshotKind(key); err != nil {
		return r.fail(err)
	}
	if err := validRef(&claim); err != nil {
		return r.fail(err)
	}
	rule := store.ClaimEvidenceRule
	switch layer {
	case engine.L1:
	case engine.L2:
		rule = store.ClaimVerificationRule
	default:
		return r.fail(fmt.Errorf("index: unknown evidence layer %q", layer))
	}
	if len(evidence) > store.MaxClaimEvidence {
		return r.fail(fmt.Errorf("index: %d evidence rows for one claim, at most %d", len(evidence), store.MaxClaimEvidence))
	}
	rows := slices.Clone(evidence)
	for i := range rows {
		e := &rows[i]
		switch {
		case e.Layer != "" && e.Layer != layer:
			return r.fail(fmt.Errorf("index: evidence %d is layer %s in a replace of %s", i, e.Layer, layer))
		case !e.Evidence.Kind.Valid():
			return r.fail(fmt.Errorf("index: evidence %d has unknown kind %q", i, e.Evidence.Kind))
		case utf8.RuneCountInString(e.Evidence.Excerpt) > engine.MaxExcerpt:
			return r.fail(fmt.Errorf("index: evidence %d has an excerpt over %d characters", i, engine.MaxExcerpt))
		case e.Evidence.StartLine < 0 || e.Evidence.EndLine < 0:
			return r.fail(fmt.Errorf("index: evidence %d has a negative line", i))
		case !slices.Contains(claimStances, e.Stance):
			return r.fail(fmt.Errorf("index: evidence %d has stance %q", i, e.Stance))
		case !e.Tier.Valid():
			return r.fail(fmt.Errorf("index: evidence %d has an invalid tier", i))
		case math.IsNaN(e.Confidence) || e.Confidence < 0 || e.Confidence > 1:
			return r.fail(fmt.Errorf("index: evidence %d has confidence %v", i, e.Confidence))
		}
	}
	full := r.c.fullOverlays
	r.ops = append(r.ops, func(b *batcher) error {
		return b.add(1+len(rows), func(u *unit) error {
			snap, err := u.snapshot(key)
			if err != nil {
				return err
			}
			claimID, err := u.claimID(snap.id, &claim)
			if err != nil {
				return err
			}
			changed, err := replaceClaimEvidence(u, snap.id, claimID, layer, rule, rows, full)
			if err != nil || !changed {
				return err
			}
			id := fmt.Sprintf("evidence/%s/%s/%d/%s", claim.Doc, claim.ClaimKey, claim.Ordinal, layer)
			return emitRows(u, feedView(key, snap.primary), id, `SELECT e.kind, e.path, e.content_oid, e.commit_oid, e.symbol_key,
					e.start_line, e.end_line, e.excerpt, e.detail, e.layer, e.rule_id, ce.stance, ce.tier, ce.confidence
				FROM `+effectiveClaimEvidence+` ce JOIN evidence e ON e.id = ce.evidence_id
				WHERE e.layer = ?3 ORDER BY e.id`, claimID, snap.id, string(layer))
		})
	})
	return nil
}

// deleteClaimEvidence removes the claim's evidence of the layer in the snapshot: the evidence rows nothing else
// cites, and the claim_evidence rows of the ones something else does. The layer test is a lookup of each row's
// evidence by its key: an IN over every evidence row of the layer would read the whole evidence table per claim.
func deleteClaimEvidence(u *unit, snapID, claimID int64, layer engine.Layer) error {
	if err := u.exec(`DELETE FROM evidence WHERE layer = ? AND id IN (
			SELECT ce.evidence_id FROM claim_evidence ce WHERE ce.claim_id = ? AND ce.snapshot_id = ?) `+unreferencedEvidence,
		string(layer), claimID, snapID); err != nil {
		return err
	}
	return u.exec(`DELETE FROM claim_evidence WHERE claim_id = ? AND snapshot_id = ?
		AND EXISTS (SELECT 1 FROM evidence e WHERE e.id = claim_evidence.evidence_id AND e.layer = ?)`, claimID, snapID, string(layer))
}

func insertClaimEvidence(u *unit, snapID, claimID int64, layer engine.Layer, rule string, c *store.ClaimEvidenceRecord) error {
	ev := &c.Evidence
	var detail any
	if ev.Detail != nil {
		detail = string(ev.Detail)
	}
	res, err := u.tx.Exec(`INSERT INTO evidence(kind, snapshot_id, path, content_oid, commit_oid, symbol_key,
			start_line, end_line, excerpt, detail, layer, rule_id)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		string(ev.Kind), snapID, nullStr(ev.Path), nullStr(ev.ContentOID), nullStr(ev.CommitOID), nullStr(ev.SymbolKey),
		nullLine(ev.StartLine), nullLine(ev.EndLine), nullStr(ev.Excerpt), detail, string(layer), rule)
	if err != nil {
		return err
	}
	evidenceID, err := res.LastInsertId()
	if err != nil {
		return err
	}
	return u.exec(`INSERT INTO claim_evidence(claim_id, snapshot_id, evidence_id, stance, tier, confidence)
		VALUES (?, ?, ?, ?, ?, ?)`, claimID, snapID, evidenceID, c.Stance, c.Tier.String(), c.Confidence)
}

// replaceClaimRows queues the replace of a table of claim rows of one snapshot: it deletes the snapshot's rows in
// the first unit, inserts the rows in groups of ClaimUnitRows, rejects a duplicate natural key, and ends with one
// feed row. The inserts resolve each row's claim in the snapshot and fail with ErrNotFound for one it does not hold.
func replaceClaimRows[T any](r *claimRecorder, key store.SnapshotKey, rows iter.Seq[T], table, id, hashQuery string,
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
		err := chunks(rows, store.ClaimUnitRows, func(group []T) error {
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
		return b.add(1, func(u *unit) error {
			snap, err := u.snapshot(key)
			if err != nil {
				return err
			}
			return emitRows(u, feedView(key, snap.primary), id, hashQuery, snap.id)
		})
	})
	return nil
}

func refKey(ref *store.ClaimRef) (string, error) {
	if err := validRef(ref); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s\x00%s\x00%d", ref.Doc, ref.ClaimKey, ref.Ordinal), nil
}

// ReplaceStates implements store.ClaimTx.
func (r *claimRecorder) ReplaceStates(key store.SnapshotKey, states iter.Seq[store.ClaimStateRecord]) error {
	return replaceClaimRows(r, key, states, "claim_states", "states", `SELECT c.doc_id, c.claim_key, c.start_byte, s.state,
			s.basis, s.judgement_cache_key FROM claim_states s JOIN claims c ON c.id = s.claim_id
			WHERE s.snapshot_id = ? ORDER BY c.doc_id, c.claim_key, c.start_byte`,
		func(s *store.ClaimStateRecord) (string, error) {
			switch {
			case !s.State.Valid():
				return "", fmt.Errorf("index: claim state %q is unknown", s.State)
			case !s.Basis.Valid() || s.Basis == engine.Attested:
				return "", fmt.Errorf("index: claim state basis %q is unknown", s.Basis)
			}
			return refKey(&s.Claim)
		},
		func(u *unit, snapID int64, s *store.ClaimStateRecord) error {
			claimID, err := u.claimID(snapID, &s.Claim)
			if err != nil {
				return err
			}
			return u.exec(`INSERT INTO claim_states(claim_id, snapshot_id, state, basis, judgement_cache_key)
				VALUES (?, ?, ?, ?, ?)`, claimID, snapID, string(s.State), string(s.Basis), nullStr(s.JudgementCacheKey))
		})
}

// ReplaceRefutations implements store.ClaimTx.
func (r *claimRecorder) ReplaceRefutations(key store.SnapshotKey, refutations iter.Seq[store.ClaimRefutation]) error {
	return replaceClaimRows(r, key, refutations, "claim_refutations", "refutations", `SELECT c.doc_id, c.claim_key,
			c.start_byte, f.refutation_id, f.match FROM claim_refutations f JOIN claims c ON c.id = f.claim_id
			WHERE f.snapshot_id = ? ORDER BY c.doc_id, c.claim_key, c.start_byte, f.refutation_id`,
		func(f *store.ClaimRefutation) (string, error) {
			switch {
			case f.RefutationID == "":
				return "", errors.New("index: a claim refutation needs a refutation id")
			case !f.Match.Valid():
				return "", fmt.Errorf("index: claim refutation match %q is unknown", f.Match)
			}
			k, err := refKey(&f.Claim)
			return k + "\x00" + f.RefutationID, err
		},
		func(u *unit, snapID int64, f *store.ClaimRefutation) error {
			claimID, err := u.claimID(snapID, &f.Claim)
			if err != nil {
				return err
			}
			return u.exec(`INSERT INTO claim_refutations(snapshot_id, claim_id, refutation_id, match) VALUES (?, ?, ?, ?)`,
				snapID, claimID, f.RefutationID, string(f.Match))
		})
}
