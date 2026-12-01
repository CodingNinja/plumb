package store

import (
	"context"
	"errors"
	"iter"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/engine"
)

// ClaimUnitRows is the most rows a backend writes in one unit of a claims write (AM1 §12 S10, S31): the same bound
// as IndexUnitRows. A claim counts as one row, an evidence write as one row plus one per evidence row.
const ClaimUnitRows = IndexUnitRows

// The bounds of the claims store (S10). Lists take a Page, so their maxima are DefaultLimit and MaxLimit.
const (
	// MaxDocClaims is the most claims one (content, doc) pair may have: a claim set is replaced whole, so it is
	// bounded when written.
	MaxDocClaims = 5000
	// MaxClaimEvidence is the most evidence rows one claim may have in one layer in one snapshot.
	MaxClaimEvidence = 50
	// MaxVocab is the most labels one repository's epistemic vocabulary may hold.
	MaxVocab = 1000
	// MaxVocabExamples is the most examples one vocabulary label keeps (§10.9).
	MaxVocabExamples = 3
)

// The rules that own the evidence rows of a claim (§8.6 EngineSpec ownership): claims.evidence@1 writes layer L1,
// the verification step writes layer L2.
const (
	ClaimEvidenceRule     = "claims.evidence@1"
	ClaimVerificationRule = "claims.verification@1"
)

// ClaimStore is the store of the claims tables: claims, epistemic_vocab, claim_evidence, claim_states and
// claim_refutations (§9.2).
type ClaimStore interface {
	ClaimWriter
	ClaimReader
}

// ClaimWriter writes those tables. It follows the unit-of-work contract of this package: writes are applied in
// order in units of at most ClaimUnitRows rows, each atomic with its change-feed rows (S4) and applied on the
// repository's writer lane (S31). Every write is idempotent, so a re-run completes an interrupted one.
type ClaimWriter interface {
	// Update runs fn, which records writes on the ClaimTx, and then applies them. If fn returns an error, or a
	// call on the ClaimTx rejects its input, nothing is written.
	Update(ctx context.Context, fn func(ClaimTx) error) error
}

// ClaimTx is the write handle of one ClaimWriter.Update. It is valid only until fn returns, and nothing is read
// inside it. Iterators passed to it are read while Update runs, after fn returns, and must stay valid until it
// returns. Feed entity (S4): "claims", one feed row per call per unit (decisions/m4-02-store-contracts.md): the
// entity id is "<content>/<doc>" for ReplaceDocClaims and "vocab" for ReplaceVocab, both in the primary view; for
// the snapshot tables it is "evidence/<doc>/<claim key>/<ordinal>/<layer>", "states" or "refutations", in the
// snapshot's feed view.
type ClaimTx interface {
	// ReplaceDocClaims makes the claims of the content as seen under the doc exactly claims. Claims are
	// content-addressed rows per (content, doc), so every snapshot that holds the content under the doc sees them.
	// A claim's natural key is (doc uid, claim key, ordinal); the ordinal is the claim's rank by start byte among
	// the claims of the pair with the same claim key, which is why two claims may not share a claim key and a start
	// byte. A replace with exactly the stored claims writes nothing, so the evidence, state and refutation rows
	// every snapshot holds for them stay. Otherwise replacing drops those rows of the claims it replaces, in every
	// snapshot: their engines run after the claims engine and write them again. An unknown content fails with
	// ErrNotFound when applied. Owner: the claims engine.
	ReplaceDocClaims(content core.ContentOID, doc core.DocUID, claims iter.Seq[ClaimRecord]) error
	// DropUnheld drops the claims of every (content, doc) pair no snapshot shows any more, with the evidence rows
	// they owned: a cold index of the same state never extracted them (§15.3 #7). Owner: the pipeline, once the
	// snapshots and their documents are current.
	DropUnheld() error
	// ReplaceVocab makes the repository's epistemic vocabulary exactly labels (§10.9). Owner: the claims engine.
	ReplaceVocab(repoID repo.RepoID, labels []VocabRecord) error
	// ReplaceEvidence makes the evidence of the claim in the snapshot, in the given layer, exactly evidence. The
	// rows are written as evidence rows of that layer owned by ClaimEvidenceRule (L1) or ClaimVerificationRule
	// (L2); the other layer's rows are untouched. Owners: the claim evidence engine (L1) and verification (L2).
	// More than MaxClaimEvidence rows, or a claim the snapshot does not hold, is refused. A replace that leaves
	// what the snapshot shows unchanged writes nothing (no feed row); an overlay may share its base's equal L1 rows
	// instead of storing a copy, and still shows exactly what was last written for it.
	ReplaceEvidence(key SnapshotKey, claim ClaimRef, layer engine.Layer, evidence []ClaimEvidenceRecord) error
	// PruneEvidence drops the snapshot's L1 claim evidence of every claim it no longer shows (its document left the
	// snapshot or now holds another content), and the snapshot's ClaimEvidenceRule evidence rows nothing cites any
	// more, so an incremental index holds what a cold one does (§15.3 #7). An overlay inheriting dropped rows gets
	// its own copy first. Owner: the claim evidence engine, on every run.
	PruneEvidence(key SnapshotKey) error
	// ReplaceStates makes the snapshot's claim states exactly states. Owner (L2): the verification step.
	ReplaceStates(key SnapshotKey, states iter.Seq[ClaimStateRecord]) error
	// ReplaceRefutations makes the snapshot's claim refutations exactly refutations. Owner (L2): the refutation
	// engine.
	ReplaceRefutations(key SnapshotKey, refutations iter.Seq[ClaimRefutation]) error
}

// ClaimReader reads what ClaimWriter wrote. Lists take a Page (S9, S10) and return the cursor of the next page,
// empty after the last. No method returns a row id (S8). The claim lists read every content, whichever snapshots
// hold it; the others take a snapshot and fail with ErrNotFound for an unknown one.
type ClaimReader interface {
	// ClaimsOfDoc lists the claims of the content under the doc by start byte, then claim key.
	ClaimsOfDoc(ctx context.Context, content core.ContentOID, doc core.DocUID, page Page) ([]ClaimRecord, Cursor, error)
	// ClaimsByKey lists every claim with the claim key, in any doc, content or snapshot (value conflicts compare
	// their value signatures), by doc, content, start byte.
	ClaimsByKey(ctx context.Context, claimKey string, page Page) ([]ClaimRecord, Cursor, error)
	// ClaimsByPattern lists every claim with the pattern key (§9.1.1), ordered like ClaimsByKey.
	ClaimsByPattern(ctx context.Context, patternKey string, page Page) ([]ClaimRecord, Cursor, error)
	// ClaimsBySubject lists every claim whose normalised subject is subject, ordered like ClaimsByKey. The schema
	// has no index on subject_norm, so this is a scan: it serves refutation and refusal matching, not a hot path.
	ClaimsBySubject(ctx context.Context, subject string, page Page) ([]ClaimRecord, Cursor, error)
	// Vocab lists the repository's epistemic vocabulary by label.
	Vocab(ctx context.Context, repoID repo.RepoID, page Page) ([]VocabRecord, Cursor, error)
	// Evidence lists the evidence of the claim in the snapshot, layer L1 first, in the order it was written. A
	// claim has at most 2*MaxClaimEvidence rows, so the cursor counts rows already read. An unknown claim fails
	// with ErrNotFound.
	Evidence(ctx context.Context, key SnapshotKey, claim ClaimRef, page Page) ([]ClaimEvidenceRecord, Cursor, error)
	// States lists the snapshot's claim states that match f by doc, claim key and start byte.
	States(ctx context.Context, key SnapshotKey, f ClaimStateFilter, page Page) ([]ClaimStateRecord, Cursor, error)
	// Refutations lists the snapshot's claim refutations by doc, claim key, start byte, then refutation id.
	Refutations(ctx context.Context, key SnapshotKey, page Page) ([]ClaimRefutation, Cursor, error)
}

// ErrDuplicateClaim reports two claims of one (content, doc) with the same claim key and start byte.
var ErrDuplicateClaim = errors.New("store: duplicate claim")

// Assertion is the claim's assertion strength (§10.8).
type Assertion string

// The assertion strengths.
const (
	AssertionAsserted    Assertion = "asserted"
	AssertionHedged      Assertion = "hedged"
	AssertionSpeculative Assertion = "speculative"
)

// Valid reports whether a is one of the constants above.
func (a Assertion) Valid() bool {
	return a == AssertionAsserted || a == AssertionHedged || a == AssertionSpeculative
}

// AssertionSource says what decided a claim's assertion strength.
type AssertionSource string

// The assertion sources.
const (
	SourceLexicon        AssertionSource = "lexicon"
	SourceRepoVocabulary AssertionSource = "repo_vocabulary"
	SourceSection        AssertionSource = "section"
)

// Valid reports whether s is one of the constants above.
func (s AssertionSource) Valid() bool {
	return s == SourceLexicon || s == SourceRepoVocabulary || s == SourceSection
}

// CheckableToken is one machine-checkable token of a claim (identifier, path, number_unit, hex, endpoint,
// config_key, version, flag or command).
type CheckableToken struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

// ClaimRecord is one claims row. Its natural key is (Doc, ClaimKey, Ordinal). Doc and Content are filled on read;
// on write they must be zero or equal the arguments of ReplaceDocClaims. Ordinal is set on read and ignored on
// write. SectionOrdinal is NoParent for a claim outside any section. Basis is engine.Observed for everything the
// deterministic engines write (a hypothesis claim comes from AI, M9).
type ClaimRecord struct {
	Doc            core.DocUID
	Content        core.ContentOID
	Ordinal        int
	SectionOrdinal int
	ClaimKey       string
	ValueSignature string
	Text           string
	Tokens         []CheckableToken
	Assertion      Assertion
	HedgeCues      []string
	StartByte      int
	EndByte        int
	QuotePrefix    string
	QuoteSuffix    string
	Source         AssertionSource
	// EpistemicLabel is the repository's own label when present ("READ", "INFERRED", ...).
	EpistemicLabel string
	// Subject, Predicate and Object are the normalised copula split (§10.19), empty if none.
	Subject, Predicate, Object string
	// PatternKey is set when all three of the split exist (§9.1.1).
	PatternKey string
	// Extractor is "rule:checkable-sentence@1" or "ai:claims.extract@N".
	Extractor string
	Basis     engine.Basis
}

// ClaimRef names a claim: its natural key.
type ClaimRef struct {
	Doc      core.DocUID
	ClaimKey string
	Ordinal  int
}

// VocabMapping is what an epistemic label maps to.
type VocabMapping string

// The mappings.
const (
	MapsAsserted     VocabMapping = "asserted"
	MapsHedged       VocabMapping = "hedged"
	MapsSpeculative  VocabMapping = "speculative"
	MapsOpenQuestion VocabMapping = "open_question"
)

// Valid reports whether m is one of the constants above.
func (m VocabMapping) Valid() bool {
	return m == MapsAsserted || m == MapsHedged || m == MapsSpeculative || m == MapsOpenQuestion
}

// VocabExample is where a label was seen.
type VocabExample struct {
	Path string `json:"path"`
	Line int    `json:"line"`
}

// VocabRecord is one epistemic_vocab row, keyed by Label within the repository. Adopted is true when the label
// occurs at least 5 times in at least 2 docs (§10.9).
type VocabRecord struct {
	Label       string
	MapsTo      VocabMapping
	Occurrences int
	DocCount    int
	Adopted     bool
	Examples    []VocabExample
}

// ClaimEvidenceRecord is one claim_evidence row with its evidence. Layer is set on read; on write it must be zero
// or equal the layer of ReplaceEvidence.
type ClaimEvidenceRecord struct {
	Layer      engine.Layer
	Evidence   engine.Evidence
	Stance     string // "supports", "contradicts" or "mentions"
	Tier       engine.Tier
	Confidence float64
}

// ClaimState is a claim's verification state in a snapshot.
type ClaimState string

// The claim states.
const (
	StateUnevidenced  ClaimState = "unevidenced"
	StateSupported    ClaimState = "supported"
	StateDrifted      ClaimState = "drifted"
	StateContradicted ClaimState = "contradicted"
	StateVerified     ClaimState = "verified"
)

// Valid reports whether s is one of the constants above.
func (s ClaimState) Valid() bool {
	switch s {
	case StateUnevidenced, StateSupported, StateDrifted, StateContradicted, StateVerified:
		return true
	}
	return false
}

// ClaimStateRecord is one claim_states row: the state of Claim in the snapshot. Basis is observed, inferred,
// hypothesis or judged.
type ClaimStateRecord struct {
	Claim             ClaimRef
	State             ClaimState
	Basis             engine.Basis
	JudgementCacheKey string
}

// ClaimStateFilter selects claim states. An empty list matches everything; the fields are combined with AND, and
// the values of one list with OR.
type ClaimStateFilter struct {
	States []ClaimState
	// Doc selects one document when it is not zero.
	Doc core.DocUID
}

// RefutationMatch says how a claim matched a ledger refutation (§10.19).
type RefutationMatch string

// The match kinds.
const (
	MatchPatternKey    RefutationMatch = "pattern_key"
	MatchSubjectObject RefutationMatch = "subject_object"
	MatchParaphrase    RefutationMatch = "paraphrase"
)

// Valid reports whether m is one of the constants above.
func (m RefutationMatch) Valid() bool {
	return m == MatchPatternKey || m == MatchSubjectObject || m == MatchParaphrase
}

// ClaimRefutation is one claim_refutations row: the ledger refutation RefutationID matches Claim in the snapshot.
type ClaimRefutation struct {
	Claim        ClaimRef
	RefutationID string
	Match        RefutationMatch
}
