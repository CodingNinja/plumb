package index

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/store"
)

const (
	listClaims           = "claims"
	listVocab            = "claim_vocab"
	listClaimEvidence    = "claim_evidence"
	listClaimStates      = "claim_states"
	listClaimRefutations = "claim_refutations"
)

var _ store.ClaimReader = (*Claims)(nil)

func (c *Claims) snapshotID(ctx context.Context, key store.SnapshotKey) (int64, error) {
	s, ok, err := lookupSnapshot(c.x.row(ctx), c.repo, key)
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, notFound("snapshot " + string(key.Kind) + ":" + key.Name)
	}
	return s.id, nil
}

const claimColumns = `c.doc_id, ct.content_oid, ` + ordinalSQL + `, c.section_ordinal, c.claim_key, c.value_signature,
	c.text, c.checkable_tokens, c.assertion, c.hedge_cues, c.start_byte, c.end_byte, c.quote_prefix, c.quote_suffix,
	c.assertion_source, c.epistemic_label, c.subject_norm, c.predicate_norm, c.object_norm, c.pattern_key, c.extractor,
	c.basis`

func scanClaim(rows *sql.Rows) (store.ClaimRecord, error) {
	var (
		rec                                    store.ClaimRecord
		doc, content, assertion, source, basis string
		tokens                                 string
		section                                sql.NullInt64
		cues, prefix, suffix, label            sql.NullString
		subject, predicate, object, patternKey sql.NullString
	)
	if err := rows.Scan(&doc, &content, &rec.Ordinal, &section, &rec.ClaimKey, &rec.ValueSignature, &rec.Text, &tokens,
		&assertion, &cues, &rec.StartByte, &rec.EndByte, &prefix, &suffix, &source, &label, &subject, &predicate, &object,
		&patternKey, &rec.Extractor, &basis); err != nil {
		return rec, err
	}
	var err error
	if rec.Doc, err = core.ParseDocUID(doc); err != nil {
		return rec, err
	}
	if rec.Content, err = core.ParseContentOID(content); err != nil {
		return rec, err
	}
	if err := json.Unmarshal([]byte(tokens), &rec.Tokens); err != nil {
		return rec, fmt.Errorf("index: claim %s has bad checkable tokens: %w", rec.ClaimKey, err)
	}
	if len(rec.Tokens) == 0 {
		rec.Tokens = nil
	}
	if cues.Valid {
		if err := json.Unmarshal([]byte(cues.String), &rec.HedgeCues); err != nil {
			return rec, fmt.Errorf("index: claim %s has bad hedge cues: %w", rec.ClaimKey, err)
		}
	}
	rec.SectionOrdinal = store.NoParent
	if section.Valid {
		rec.SectionOrdinal = int(section.Int64)
	}
	rec.Assertion, rec.Source, rec.Basis = store.Assertion(assertion), store.AssertionSource(source), engine.Basis(basis)
	rec.QuotePrefix, rec.QuoteSuffix, rec.EpistemicLabel = prefix.String, suffix.String, label.String
	rec.Subject, rec.Predicate, rec.Object, rec.PatternKey = subject.String, predicate.String, object.String, patternKey.String
	return rec, nil
}

func claimCursorKey(c *store.ClaimRecord) []string {
	return []string{c.Doc.String(), c.Content.String(), strconv.Itoa(c.StartByte), c.ClaimKey}
}

// claimList pages the claims that match where (a condition over claims c and contents ct, with its arguments), by
// doc, content, start byte, then claim key.
func (c *Claims) claimList(ctx context.Context, p store.Page, where string, args []any) ([]store.ClaimRecord, store.Cursor, error) {
	after, err := decodeCursor(p.Cursor, listClaims, 4)
	if err != nil {
		return nil, "", err
	}
	q := `SELECT ` + claimColumns + ` FROM claims c JOIN contents ct ON ct.id = c.content_id WHERE ` + where
	if after != nil {
		start, err := strconv.Atoi(after[2])
		if err != nil {
			return nil, "", fmt.Errorf("%w: %q", store.ErrInvalidCursor, string(p.Cursor))
		}
		q += ` AND (c.doc_id, ct.content_oid, c.start_byte, c.claim_key) > (?, ?, ?, ?)`
		args = append(args, after[0], after[1], start, after[3])
	}
	q += ` ORDER BY c.doc_id, ct.content_oid, c.start_byte, c.claim_key LIMIT ?`
	return page(ctx, c.x, listClaims, p, q, args, func(rows *sql.Rows) (store.ClaimRecord, []string, error) {
		rec, err := scanClaim(rows)
		return rec, claimCursorKey(&rec), err
	})
}

// ClaimsOfDoc implements store.ClaimReader.
func (c *Claims) ClaimsOfDoc(ctx context.Context, content core.ContentOID, doc core.DocUID, p store.Page) ([]store.ClaimRecord, store.Cursor, error) {
	return c.claimList(ctx, p, `c.doc_id = ? AND ct.content_oid = ?`, []any{doc.String(), content.String()})
}

// ClaimsByKey implements store.ClaimReader.
func (c *Claims) ClaimsByKey(ctx context.Context, claimKey string, p store.Page) ([]store.ClaimRecord, store.Cursor, error) {
	return c.claimList(ctx, p, `c.claim_key = ?`, []any{claimKey})
}

// ClaimsByPattern implements store.ClaimReader.
func (c *Claims) ClaimsByPattern(ctx context.Context, patternKey string, p store.Page) ([]store.ClaimRecord, store.Cursor, error) {
	return c.claimList(ctx, p, `c.pattern_key = ?`, []any{patternKey})
}

// ClaimsBySubject implements store.ClaimReader.
func (c *Claims) ClaimsBySubject(ctx context.Context, subject string, p store.Page) ([]store.ClaimRecord, store.Cursor, error) {
	return c.claimList(ctx, p, `c.subject_norm = ?`, []any{subject})
}

// ClaimsLabelledBySubjectWord lists every claim whose epistemic label is label (any case) and whose normalised
// subject holds word as a whole word, ordered like ClaimsByKey. Like ClaimsBySubject it is a scan: it serves the
// refusal's owner-stated lookup ("overlapping subject tokens", §10.18 refusal.premise@1), not a hot path. It is a
// method of the index store only, not of store.ClaimReader (fp-27c).
func (c *Claims) ClaimsLabelledBySubjectWord(ctx context.Context, label, word string, p store.Page) ([]store.ClaimRecord, store.Cursor, error) {
	pattern := "% " + likeEscaper.Replace(word) + " %"
	return c.claimList(ctx, p, `c.epistemic_label = ? COLLATE NOCASE AND (' ' || c.subject_norm || ' ') LIKE ? ESCAPE '\'`,
		[]any{label, pattern})
}

// likeEscaper escapes the LIKE wildcards of a literal for ESCAPE '\'.
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// Vocab implements store.ClaimReader.
func (c *Claims) Vocab(ctx context.Context, repoID repo.RepoID, p store.Page) ([]store.VocabRecord, store.Cursor, error) {
	after, err := decodeCursor(p.Cursor, listVocab, 1)
	if err != nil {
		return nil, "", err
	}
	q := `SELECT label, maps_to, occurrences, doc_count, adopted, examples FROM epistemic_vocab WHERE repo_id = ?`
	args := []any{repoID.String()}
	if after != nil {
		q += ` AND label > ?`
		args = append(args, after[0])
	}
	q += ` ORDER BY label LIMIT ?`
	return page(ctx, c.x, listVocab, p, q, args, func(rows *sql.Rows) (store.VocabRecord, []string, error) {
		var (
			v        store.VocabRecord
			maps     string
			adopted  int
			examples string
		)
		if err := rows.Scan(&v.Label, &maps, &v.Occurrences, &v.DocCount, &adopted, &examples); err != nil {
			return v, nil, err
		}
		v.MapsTo, v.Adopted = store.VocabMapping(maps), adopted != 0
		if err := json.Unmarshal([]byte(examples), &v.Examples); err != nil {
			return v, nil, fmt.Errorf("index: label %q has bad examples: %w", v.Label, err)
		}
		if len(v.Examples) == 0 {
			v.Examples = nil
		}
		return v, []string{v.Label}, nil
	})
}

// Evidence implements store.ClaimReader. The cursor is the number of rows already read: a claim has at most
// 2*MaxClaimEvidence rows and they have no natural sort key (two pieces of evidence may be equal), so a position is
// the stable key.
func (c *Claims) Evidence(ctx context.Context, key store.SnapshotKey, claim store.ClaimRef, p store.Page) ([]store.ClaimEvidenceRecord, store.Cursor, error) {
	after, err := intKey(p.Cursor, listClaimEvidence)
	if err != nil {
		return nil, "", err
	}
	after = max(after, 0)
	snapID, err := c.snapshotID(ctx, key)
	if err != nil {
		return nil, "", err
	}
	var claimID int64
	err = c.db.Readers().QueryRowContext(ctx, claimIDSQL, snapID, claim.Doc.String(), claim.ClaimKey, claim.Ordinal).Scan(&claimID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", notFound(fmt.Sprintf("claim %s %s #%d in the snapshot", claim.Doc, claim.ClaimKey, claim.Ordinal))
	}
	if err != nil {
		return nil, "", err
	}
	p = p.Normalize()
	rows, err := c.db.Readers().QueryContext(ctx, `SELECT e.layer, e.kind, e.path, e.content_oid, e.commit_oid, e.symbol_key,
			e.start_line, e.end_line, e.excerpt, e.detail, ce.stance, ce.tier, ce.confidence
		FROM `+effectiveClaimEvidence+` ce JOIN evidence e ON e.id = ce.evidence_id
		ORDER BY e.layer, e.id LIMIT ?3 OFFSET ?4`, claimID, snapID, p.Limit+1, after)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = rows.Close() }()
	var out []store.ClaimEvidenceRecord
	for rows.Next() {
		var (
			rec                                         store.ClaimEvidenceRecord
			layer, kind, tier                           string
			path, content, commit, symbol, excerpt, det sql.NullString
			start, end                                  sql.NullInt64
		)
		if err := rows.Scan(&layer, &kind, &path, &content, &commit, &symbol, &start, &end, &excerpt, &det, &rec.Stance,
			&tier, &rec.Confidence); err != nil {
			return nil, "", err
		}
		if len(out) == p.Limit {
			return out, encodeCursor(listClaimEvidence, strconv.Itoa(after+p.Limit)), rows.Close()
		}
		if rec.Tier, err = engine.ParseTier(tier); err != nil {
			return nil, "", err
		}
		rec.Layer = engine.Layer(layer)
		rec.Evidence = engine.Evidence{
			Kind: engine.EvidenceKind(kind), Path: path.String, ContentOID: content.String, CommitOID: commit.String,
			SymbolKey: symbol.String, StartLine: int(start.Int64), EndLine: int(end.Int64), Excerpt: excerpt.String,
		}
		if det.Valid {
			rec.Evidence.Detail = []byte(det.String)
		}
		out = append(out, rec)
	}
	return out, "", rows.Err()
}

// claimRefCols are the columns that name a claim of a snapshot row (alias c), and scanRef reads them.
const claimRefCols = `c.doc_id, c.claim_key, ` + ordinalSQL + `, c.start_byte`

func scanRef(rows *sql.Rows, extra ...any) (store.ClaimRef, int, error) {
	var (
		ref   store.ClaimRef
		doc   string
		start int
	)
	if err := rows.Scan(append([]any{&doc, &ref.ClaimKey, &ref.Ordinal, &start}, extra...)...); err != nil {
		return ref, 0, err
	}
	var err error
	ref.Doc, err = core.ParseDocUID(doc)
	return ref, start, err
}

// States implements store.ClaimReader.
func (c *Claims) States(ctx context.Context, key store.SnapshotKey, f store.ClaimStateFilter, p store.Page) ([]store.ClaimStateRecord, store.Cursor, error) {
	after, err := decodeCursor(p.Cursor, listClaimStates, 3)
	if err != nil {
		return nil, "", err
	}
	snapID, err := c.snapshotID(ctx, key)
	if err != nil {
		return nil, "", err
	}
	q := `SELECT ` + claimRefCols + `, s.state, s.basis, s.judgement_cache_key
		FROM claim_states s JOIN claims c ON c.id = s.claim_id WHERE s.snapshot_id = ?`
	args := []any{snapID}
	if len(f.States) > 0 {
		q += ` AND s.state IN (` + placeholders(len(f.States)) + `)`
		for _, s := range f.States {
			if !s.Valid() {
				return nil, "", fmt.Errorf("index: unknown claim state %q", s)
			}
			args = append(args, string(s))
		}
	}
	if !f.Doc.IsZero() {
		q += ` AND c.doc_id = ?`
		args = append(args, f.Doc.String())
	}
	if after != nil {
		start, err := strconv.Atoi(after[2])
		if err != nil {
			return nil, "", fmt.Errorf("%w: %q", store.ErrInvalidCursor, string(p.Cursor))
		}
		q += ` AND (c.doc_id, c.claim_key, c.start_byte) > (?, ?, ?)`
		args = append(args, after[0], after[1], start)
	}
	q += ` ORDER BY c.doc_id, c.claim_key, c.start_byte LIMIT ?`
	return page(ctx, c.x, listClaimStates, p, q, args, func(rows *sql.Rows) (store.ClaimStateRecord, []string, error) {
		var s store.ClaimStateRecord
		var state, basis string
		var cacheKey sql.NullString
		ref, start, err := scanRef(rows, &state, &basis, &cacheKey)
		if err != nil {
			return s, nil, err
		}
		s = store.ClaimStateRecord{Claim: ref, State: store.ClaimState(state), Basis: engine.Basis(basis), JudgementCacheKey: cacheKey.String}
		return s, []string{ref.Doc.String(), ref.ClaimKey, strconv.Itoa(start)}, nil
	})
}

// Refutations implements store.ClaimReader.
func (c *Claims) Refutations(ctx context.Context, key store.SnapshotKey, p store.Page) ([]store.ClaimRefutation, store.Cursor, error) {
	after, err := decodeCursor(p.Cursor, listClaimRefutations, 4)
	if err != nil {
		return nil, "", err
	}
	snapID, err := c.snapshotID(ctx, key)
	if err != nil {
		return nil, "", err
	}
	q := `SELECT ` + claimRefCols + `, f.refutation_id, f.match
		FROM claim_refutations f JOIN claims c ON c.id = f.claim_id WHERE f.snapshot_id = ?`
	args := []any{snapID}
	if after != nil {
		start, err := strconv.Atoi(after[2])
		if err != nil {
			return nil, "", fmt.Errorf("%w: %q", store.ErrInvalidCursor, string(p.Cursor))
		}
		q += ` AND (c.doc_id, c.claim_key, c.start_byte, f.refutation_id) > (?, ?, ?, ?)`
		args = append(args, after[0], after[1], start, after[3])
	}
	q += ` ORDER BY c.doc_id, c.claim_key, c.start_byte, f.refutation_id LIMIT ?`
	return page(ctx, c.x, listClaimRefutations, p, q, args, func(rows *sql.Rows) (store.ClaimRefutation, []string, error) {
		var r store.ClaimRefutation
		var match string
		ref, start, err := scanRef(rows, &r.RefutationID, &match)
		if err != nil {
			return r, nil, err
		}
		r.Claim, r.Match = ref, store.RefutationMatch(match)
		return r, []string{ref.Doc.String(), ref.ClaimKey, strconv.Itoa(start), r.RefutationID}, nil
	})
}
