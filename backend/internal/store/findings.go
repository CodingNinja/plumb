package store

import (
	"context"
	"errors"
	"iter"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/engine"
)

// ErrNoEvidence rejects a finding that has no evidence (never-break rule 4, §9.2: no finding without evidence).
var ErrNoEvidence = errors.New("store: finding has no evidence")

// FindingUnitRows is the most rows a backend writes in one unit of a findings write (AM1 §12 S10, S31): the same
// bound as IndexUnitRows. A finding counts as one row plus one per evidence row, and a step is never split.
const FindingUnitRows = IndexUnitRows

// MaxFindingEvidence is the most evidence rows one finding may have: a finding's evidence comes back whole from
// Findings, so it is bounded when written (S10).
const MaxFindingEvidence = 50

// FindingStore is the store of the L2 findings tables: findings, finding_evidence, suppression_matches,
// fingerprint_aliases and attention_items.
type FindingStore interface {
	FindingWriter
	FindingReader
}

// AtomicFindingWriter is a FindingWriter that can also apply one Update as a single transaction (the staged L2
// publish, decisions/b2-46-settled.md): all its Replace calls become visible together, or none does.
type AtomicFindingWriter interface {
	UpdateAtomic(ctx context.Context, fn func(FindingTx) error) error
}

// FindingWriter writes those tables. It follows the unit-of-work contract of this package: writes are applied in
// order in units of at most FindingUnitRows rows, each atomic with its change-feed rows (S4) and applied on the
// repository's writer lane (S31). Every write is idempotent, so a re-run completes an interrupted one. The tables
// are all L2: the findings engine, the suppression engine, the alias step and the attention engine each own one
// Replace call. Neither BeginL2 nor PrepareL2 (ScoreTx) clears them: an L2 pass stages them and swaps them in
// one Update (AtomicFindingWriter) when the snapshot's checks have finished, so an engine that fails leaves its
// previous rows (decisions/b2-46-settled.md, decisions/fp-31b-staged-l2-scores.md).
type FindingWriter interface {
	// Update runs fn, which records writes on the FindingTx, and then applies them. If fn returns an error, or a
	// call on the FindingTx rejects its input, nothing is written.
	Update(ctx context.Context, fn func(FindingTx) error) error
}

// FindingTx is the write handle of one FindingWriter.Update. It is valid only until fn returns, and nothing is read
// inside it. Iterators passed to it are read while Update runs, after fn returns, and must stay valid until it
// returns. An unknown snapshot fails with ErrNotFound when applied. Feed entities (S4): "findings" (entity id
// "findings", "suppression_matches" or "fingerprint_aliases") and "attention" (entity id "items"), each with the
// snapshot's feed view; one feed row per call per unit (decisions/m4-02-store-contracts.md).
type FindingTx interface {
	// ReplaceFindings makes the snapshot's findings exactly findings. Each finding's Evidence is written as layer
	// L2 evidence rows owned by the finding's rule, linked through finding_evidence. A finding with no Evidence
	// fails with ErrNoEvidence and nothing is written; so does one with more than MaxFindingEvidence, a duplicate
	// fingerprint or an invalid enum. Owner: the findings engine.
	ReplaceFindings(key SnapshotKey, findings iter.Seq[FindingRecord]) error
	// ReplaceSuppressionMatches makes the snapshot's suppression matches exactly matches. Owner: the suppression
	// engine.
	ReplaceSuppressionMatches(key SnapshotKey, matches iter.Seq[SuppressionMatch]) error
	// ReplaceFingerprintAliases makes the snapshot's fingerprint aliases exactly aliases (§9.1.2: fingerprints
	// follow doc_aliases). Owner: the alias step of the suppression engine.
	ReplaceFingerprintAliases(key SnapshotKey, aliases iter.Seq[FingerprintAlias]) error
	// ReplaceAttentionItems makes the snapshot's attention items exactly items (§10.12). Owner: the attention
	// engine.
	ReplaceAttentionItems(key SnapshotKey, items iter.Seq[AttentionItem]) error
}

// FindingReader reads what FindingWriter wrote. Lists take a Page (S9, S10) and return the cursor of the next page,
// empty after the last. No method returns a row id (S8). An unknown snapshot fails with ErrNotFound.
type FindingReader interface {
	// Findings lists the snapshot's findings that match f, ordered by severity (critical first), then fingerprint,
	// each with its Evidence.
	Findings(ctx context.Context, key SnapshotKey, f FindingFilter, page Page) ([]FindingRecord, Cursor, error)
	// Finding returns the finding with the fingerprint, or ErrNotFound.
	Finding(ctx context.Context, key SnapshotKey, fingerprint string) (FindingRecord, error)
	// Previous returns the fingerprints of the snapshot's stored findings with their rule id, severity and subject
	// path, ordered by fingerprint. The findings engine reads it BEFORE ReplaceFindings, for the findings diff
	// (§10.12: missing fingerprints are Resolved).
	Previous(ctx context.Context, key SnapshotKey, page Page) ([]PreviousFinding, Cursor, error)
	// SuppressionMatches lists the snapshot's suppression matches by fingerprint, then suppression id.
	SuppressionMatches(ctx context.Context, key SnapshotKey, page Page) ([]SuppressionMatch, Cursor, error)
	// Aliases lists the snapshot's fingerprint aliases by fingerprint.
	Aliases(ctx context.Context, key SnapshotKey, page Page) ([]FingerprintAlias, Cursor, error)
	// AttentionItems lists the snapshot's attention items by priority (highest first), then item key.
	AttentionItems(ctx context.Context, key SnapshotKey, page Page) ([]AttentionItem, Cursor, error)
	// WithoutEvidence returns how many findings of the snapshot have no finding_evidence row (§9.2). It must be 0
	// after every engine run; invariant #8 checks it in tests.
	WithoutEvidence(ctx context.Context, key SnapshotKey) (int, error)
}

// FindingBatchReader is an optional extra of a FindingReader: many findings, each with its Evidence, in a few queries
// instead of one per finding. A fingerprint with no finding is left out of the map.
type FindingBatchReader interface {
	FindingsByFingerprint(ctx context.Context, key SnapshotKey, fingerprints []string) (map[string]FindingRecord, error)
}

// FindingFilter selects findings. An empty list matches everything; the fields are combined with AND, and the
// values of one list with OR.
type FindingFilter struct {
	Rules      []string // rule ids as stored (RuleID.String), not names
	Categories []engine.Category
	Severities []engine.Severity
	Bases      []engine.Basis
	// SubjectKind and SubjectID select one subject when SubjectKind is not "".
	SubjectKind engine.NodeKind
	SubjectID   string
}

// FindingRecord is one findings row with its evidence. Its natural key is Fingerprint (§9.1.1): sha256(rule_id +
// subject_key + evidence_key). DetectedAt equals RunMeta.AsOf (every L2 timestamp is as_of).
type FindingRecord struct {
	Fingerprint string
	Rule        engine.RuleID
	// DefaultState is "confirmed" for observed findings and "suspected" otherwise.
	DefaultState string
	Category     engine.Category
	Severity     engine.Severity
	Subject      engine.Subject
	Title        string
	// Explanation is the JSON {summary, signals[], suggestion, fix_prompt_template}.
	Explanation string
	// EvidenceHash changes when the evidence does, which reopens a closed finding's state.
	EvidenceHash    string
	Basis           engine.Basis
	AICacheKey      string
	FirstSeenCommit core.ObjectID // zero if unknown
	DetectedAt      time.Time
	// Evidence is at least one row on write; on read it is every row linked through finding_evidence.
	Evidence []engine.Evidence
}

// PreviousFinding is what the findings diff needs of a stored finding.
type PreviousFinding struct {
	Fingerprint string
	Rule        engine.RuleID
	Severity    engine.Severity
	SubjectPath string
	// EvidenceHash lets the diff tell a changed finding from an unchanged one.
	EvidenceHash string
}

// SuppressionMatch is one suppression_matches row: the ledger suppression that covers a finding.
type SuppressionMatch struct {
	Fingerprint   string
	SuppressionID string
}

// FingerprintAlias is one fingerprint_aliases row: a live finding fingerprint and the fingerprint under which the
// ledger stored its state (§9.1.2).
type FingerprintAlias struct {
	Fingerprint       string
	LedgerFingerprint string
}

// AttentionItem is one attention_items row (the Today queue's candidates, §10.12). ItemKey is the natural key:
// "finding:<fp>", "newdoc:<doc>@<oid>", "change:<doc>@<oid>", "session:<id>", "proposal:<id>", "conflict:<cluster>",
// "dejavu:<id>" or "flag:<id>". CreatedAt equals RunMeta.AsOf.
type AttentionItem struct {
	ItemKey    string
	Kind       string
	Priority   float64
	Severity   engine.Severity // zero for none
	IsCritical bool
	SessionID  string
	CreatedAt  time.Time
	// Payload is JSON for rendering.
	Payload string
}
