package ledger

import (
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"

	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
)

// Snapshots is the SQLite store.LedgerSnapshotReader over the ledger database.
type Snapshots struct {
	db *infra.DB
	// max is the row limit of one kind; tests lower it.
	max int
}

var _ store.LedgerSnapshotReader = (*Snapshots)(nil)

// NewSnapshots returns the snapshot reader on db, which must be an opened ledger database.
func NewSnapshots(db *infra.DB) (*Snapshots, error) {
	if db == nil || db.Kind() != infra.KindLedger {
		return nil, errors.New("ledger: snapshots need an open ledger database")
	}
	return &Snapshots{db: db, max: store.MaxSnapshotRowsPerKind}, nil
}

// Snapshot implements store.LedgerSnapshotReader: every kind in one read transaction. The whole ledger of the
// repository is returned; there is no time filter (the day-boundary as_of is applied by the caller's view).
func (s *Snapshots) Snapshot(ctx context.Context, repoID repo.RepoID) (*ledgerview.Snapshot, error) {
	tx, err := s.db.Readers().BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	rows, err := s.read(ctx, tx, repoID.String())
	if err != nil {
		return nil, err
	}
	return ledgerview.New(repoID.String(), &rows)
}

// kindRows reads one kind: the columns must come in the order of the scan func.
func kindRows[T any](ctx context.Context, tx *sql.Tx, limit int, kind, repoID, query string,
	scan func(*sql.Rows) (T, error),
) ([]T, error) {
	rs, err := tx.QueryContext(ctx, query+` LIMIT ?`, repoID, limit+1)
	if err != nil {
		return nil, fmt.Errorf("ledger snapshot: %s: %w", kind, err)
	}
	defer func() { _ = rs.Close() }()
	var out []T
	for rs.Next() {
		if len(out) == limit {
			return nil, fmt.Errorf("%w: %s has more than %d rows", store.ErrSnapshotTooLarge, kind, limit)
		}
		v, err := scan(rs)
		if err != nil {
			return nil, fmt.Errorf("ledger snapshot: %s: %w", kind, err)
		}
		out = append(out, v)
	}
	if err := rs.Err(); err != nil {
		return nil, fmt.Errorf("ledger snapshot: %s: %w", kind, err)
	}
	return out, nil
}

func nonZero(v int64) bool { return v != 0 }

func (s *Snapshots) read(ctx context.Context, tx *sql.Tx, id string) (ledgerview.Rows, error) {
	var r ledgerview.Rows
	var err error
	m := s.max
	// The first error stops the rest: later reads are skipped.
	step := func(f func() error) {
		if err == nil {
			err = f()
		}
	}
	step(func() (e error) {
		r.Verifications, e = kindRows(ctx, tx, m, "verifications", id, `SELECT id, doc_id, COALESCE(claim_key,''),
			COALESCE(section_anchor,''), verified_commit_oid, doc_content_oid, worktree_dirty, method, basis, actor_kind,
			actor_id, COALESCE(note,''), at, COALESCE(superseded_by,''), COALESCE(promoted_from,'')
			FROM verifications WHERE repo_id = ? ORDER BY id`, func(rs *sql.Rows) (v ledgerview.Verification, e error) {
			var dirty int64
			var ak string
			e = rs.Scan(&v.ID, &v.DocID, &v.ClaimKey, &v.SectionAnchor, &v.VerifiedCommitOID, &v.DocContentOID, &dirty,
				&v.Method, &v.Basis, &ak, &v.ActorID, &v.Note, &v.At, &v.SupersededBy, &v.PromotedFrom)
			v.WorktreeDirty, v.ActorKind = nonZero(dirty), ledgerview.ActorKind(ak)
			return v, e
		})
		return e
	})
	step(func() (e error) {
		r.VerificationDependencies, e = kindRows(ctx, tx, m, "verification_dependencies", id, `SELECT d.verification_id,
			d.ordinal, d.dep_kind, COALESCE(d.path,''), COALESCE(d.symbol_key,''), COALESCE(d.literal,''),
			COALESCE(d.fact_key,''), COALESCE(d.content_oid,''), COALESCE(d.symbol_signature_hash,''),
			COALESCE(d.symbol_body_hash,''), COALESCE(d.fact_value,''), d.tier
			FROM verification_dependencies d JOIN verifications v ON v.id = d.verification_id
			WHERE v.repo_id = ? ORDER BY d.verification_id, d.ordinal`, func(rs *sql.Rows) (v ledgerview.VerificationDependency, e error) {
			e = rs.Scan(&v.VerificationID, &v.Ordinal, &v.DepKind, &v.Path, &v.SymbolKey, &v.Literal, &v.FactKey,
				&v.ContentOID, &v.SymbolSignatureHash, &v.SymbolBodyHash, &v.FactValue, &v.Tier)
			return v, e
		})
		return e
	})
	step(func() (e error) {
		r.FindingStates, e = kindRows(ctx, tx, m, "finding_states", id, `SELECT fingerprint, actor_kind, actor_id, state,
			COALESCE(reason,''), evidence_hash, reopen_on_change, attested, at
			FROM finding_states WHERE repo_id = ? ORDER BY fingerprint, actor_kind`, func(rs *sql.Rows) (v ledgerview.FindingState, e error) {
			var ak string
			var reopen, att int64
			e = rs.Scan(&v.Fingerprint, &ak, &v.ActorID, &v.State, &v.Reason, &v.EvidenceHash, &reopen, &att, &v.At)
			v.ActorKind, v.ReopenOnChange, v.Attested = ledgerview.ActorKind(ak), nonZero(reopen), nonZero(att)
			return v, e
		})
		return e
	})
	step(func() (e error) {
		r.DocOverrides, e = kindRows(ctx, tx, m, "doc_overrides", id, `SELECT doc_id, COALESCE(intent,''),
			COALESCE(lifecycle,''), COALESCE(authority_pin,''), COALESCE(supersedes_doc_id,''),
			COALESCE(superseded_by_doc_id,''), COALESCE(note,''), actor_kind, actor_id, at
			FROM doc_overrides WHERE repo_id = ? ORDER BY doc_id`, func(rs *sql.Rows) (v ledgerview.DocOverride, e error) {
			var ak string
			e = rs.Scan(&v.DocID, &v.Intent, &v.Lifecycle, &v.AuthorityPin, &v.SupersedesDocID, &v.SupersededByDocID,
				&v.Note, &ak, &v.ActorID, &v.At)
			v.ActorKind = ledgerview.ActorKind(ak)
			return v, e
		})
		return e
	})
	step(func() (e error) {
		r.SubsystemOverrides, e = kindRows(ctx, tx, m, "subsystem_overrides", id, `SELECT id, op, subsystem_key,
			COALESCE(value,''), actor_kind, actor_id, at FROM subsystem_overrides WHERE repo_id = ? ORDER BY id`,
			func(rs *sql.Rows) (v ledgerview.SubsystemOverride, e error) {
				var ak string
				e = rs.Scan(&v.ID, &v.Op, &v.SubsystemKey, &v.Value, &ak, &v.ActorID, &v.At)
				v.ActorKind = ledgerview.ActorKind(ak)
				return v, e
			})
		return e
	})
	step(func() (e error) {
		r.Suppressions, e = kindRows(ctx, tx, m, "suppressions", id, `SELECT id, COALESCE(rule_id,''),
			COALESCE(category,''), COALESCE(doc_id,''), COALESCE(path_glob,''), COALESCE(intent,''), reason, actor_kind,
			actor_id, at, COALESCE(expires_at,0) FROM suppressions WHERE repo_id = ? ORDER BY id`,
			func(rs *sql.Rows) (v ledgerview.Suppression, e error) {
				var ak string
				e = rs.Scan(&v.ID, &v.RuleID, &v.Category, &v.DocID, &v.PathGlob, &v.Intent, &v.Reason, &ak, &v.ActorID,
					&v.At, &v.ExpiresAt)
				v.ActorKind = ledgerview.ActorKind(ak)
				return v, e
			})
		return e
	})
	step(func() (e error) {
		r.Refutations, e = kindRows(ctx, tx, m, "refutations", id, `SELECT id, subject_text, predicate_text, object_text,
			pattern_key, subject_key, reason, COALESCE(correct_statement,''), COALESCE(source_claim_key,''),
			COALESCE(source_doc_id,''), origin, actor_kind, actor_id, at, COALESCE(revoked_at,0)
			FROM refutations WHERE repo_id = ? ORDER BY id`, func(rs *sql.Rows) (v ledgerview.Refutation, e error) {
			var ak string
			e = rs.Scan(&v.ID, &v.SubjectText, &v.PredicateText, &v.ObjectText, &v.PatternKey, &v.SubjectKey, &v.Reason,
				&v.CorrectStatement, &v.SourceClaimKey, &v.SourceDocID, &v.Origin, &ak, &v.ActorID, &v.At, &v.RevokedAt)
			v.ActorKind = ledgerview.ActorKind(ak)
			return v, e
		})
		return e
	})
	step(func() (e error) {
		r.AcceptedRegistrations, e = kindRows(ctx, tx, m, "accepted_registrations", id, `SELECT key, proposal_id,
			accepted_status, actor_id, at FROM accepted_registrations WHERE repo_id = ? ORDER BY key`,
			func(rs *sql.Rows) (v ledgerview.AcceptedRegistration, e error) {
				e = rs.Scan(&v.Key, &v.ProposalID, &v.AcceptedStatus, &v.ActorID, &v.At)
				return v, e
			})
		return e
	})
	step(func() (e error) {
		r.AgentSessions, e = kindRows(ctx, tx, m, "agent_sessions", id, `SELECT id, COALESCE(worktree_path,''),
			COALESCE(branch,''), agent, detection, confidence, COALESCE(detection_rule,''),
			COALESCE(parent_session_id,''), started_at, COALESCE(ended_at,0), COALESCE(head_before_oid,''),
			COALESCE(head_after_oid,'') FROM agent_sessions WHERE repo_id = ? ORDER BY id`,
			func(rs *sql.Rows) (v ledgerview.AgentSession, e error) {
				e = rs.Scan(&v.ID, &v.WorktreePath, &v.Branch, &v.Agent, &v.Detection, &v.Confidence, &v.DetectionRule,
					&v.ParentSessionID, &v.StartedAt, &v.EndedAt, &v.HeadBeforeOID, &v.HeadAfterOID)
				return v, e
			})
		return e
	})
	step(func() (e error) {
		r.AttentionMarks, e = kindRows(ctx, tx, m, "attention_marks", id, `SELECT actor_id, item_key, mark,
			COALESCE(until,0), COALESCE(note,''), COALESCE(seen_content_oid,''), actor_kind, at
			FROM attention_marks WHERE repo_id = ? ORDER BY actor_id, item_key, mark`,
			func(rs *sql.Rows) (v ledgerview.AttentionMark, e error) {
				var ak string
				e = rs.Scan(&v.ActorID, &v.ItemKey, &v.Mark, &v.Until, &v.Note, &v.SeenContentOID, &ak, &v.At)
				v.ActorKind = ledgerview.ActorKind(ak)
				return v, e
			})
		return e
	})
	step(func() (e error) {
		r.AlignmentMarks, e = kindRows(ctx, tx, m, "alignment_marks", id, `SELECT item_key, reason, evidence_hash,
			actor_kind, actor_id, at, COALESCE(revoked_at,0) FROM alignment_marks WHERE repo_id = ? ORDER BY item_key`,
			func(rs *sql.Rows) (v ledgerview.AlignmentMark, e error) {
				var ak string
				e = rs.Scan(&v.ItemKey, &v.Reason, &v.EvidenceHash, &ak, &v.ActorID, &v.At, &v.RevokedAt)
				v.ActorKind = ledgerview.ActorKind(ak)
				return v, e
			})
		return e
	})
	step(func() (e error) {
		// The latest anchor per doc: the primary key (repo, doc, captured_at) makes the pair unique.
		r.DocAnchors, e = kindRows(ctx, tx, m, "doc_anchors", id, `SELECT a.doc_id, a.path, a.content_oid,
			a.normalized_sha256, a.minhash_sig, a.captured_at FROM doc_anchors a
			WHERE a.repo_id = ?1 AND a.captured_at = (SELECT max(b.captured_at) FROM doc_anchors b
			WHERE b.repo_id = a.repo_id AND b.doc_id = a.doc_id) ORDER BY a.doc_id`,
			func(rs *sql.Rows) (v ledgerview.DocAnchor, e error) {
				var sig []byte
				if err := rs.Scan(&v.DocID, &v.Path, &v.ContentOID, &v.NormalizedSHA256, &sig, &v.CapturedAt); err != nil {
					return v, err
				}
				if len(sig) != 4*len(v.MinHash) {
					return v, fmt.Errorf("anchor of %s has a %d-byte signature, want %d", v.DocID, len(sig), 4*len(v.MinHash))
				}
				for i := range v.MinHash {
					v.MinHash[i] = binary.LittleEndian.Uint32(sig[4*i:])
				}
				return v, nil
			})
		return e
	})
	step(func() (e error) {
		r.DocAliases, e = kindRows(ctx, tx, m, "doc_aliases", id, `SELECT alias_doc_id, canonical_doc_id, reason, method,
			at, COALESCE(actor_id,'') FROM doc_aliases WHERE repo_id = ? ORDER BY alias_doc_id`,
			func(rs *sql.Rows) (v ledgerview.DocAlias, e error) {
				e = rs.Scan(&v.AliasDocID, &v.CanonicalDocID, &v.Reason, &v.Method, &v.At, &v.ActorID)
				return v, e
			})
		return e
	})
	step(func() (e error) {
		r.InboxMarks, e = kindRows(ctx, tx, m, "inbox_marks", id, `SELECT actor_id, doc_id, seen_content_oid, at
			FROM inbox_marks WHERE repo_id = ? ORDER BY actor_id, doc_id`, func(rs *sql.Rows) (v ledgerview.InboxMark, e error) {
			e = rs.Scan(&v.ActorID, &v.DocID, &v.SeenContentOID, &v.At)
			return v, e
		})
		return e
	})
	step(func() (e error) {
		r.DecisionTripwires, e = kindRows(ctx, tx, m, "decision_tripwires", id, `SELECT id, decision_key, kind, pattern,
			enabled, actor_id, at FROM decision_tripwires WHERE repo_id = ? ORDER BY id`,
			func(rs *sql.Rows) (v ledgerview.DecisionTripwire, e error) {
				var en int64
				e = rs.Scan(&v.ID, &v.DecisionKey, &v.Kind, &v.Pattern, &en, &v.ActorID, &v.At)
				v.Enabled = nonZero(en)
				return v, e
			})
		return e
	})
	step(func() (e error) {
		r.DirectiveConfirmations, e = kindRows(ctx, tx, m, "directive_confirmations", id, `SELECT directive_key,
			confirmed_at, COALESCE(note,''), actor_id FROM directive_confirmations WHERE repo_id = ? ORDER BY directive_key`,
			func(rs *sql.Rows) (v ledgerview.DirectiveConfirmation, e error) {
				e = rs.Scan(&v.DirectiveKey, &v.ConfirmedAt, &v.Note, &v.ActorID)
				return v, e
			})
		return e
	})
	return r, err
}
