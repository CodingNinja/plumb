package store

import (
	"context"
	"errors"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/core/repo"
)

// Errors of the judgment store; test them with errors.Is.
var (
	// ErrConflict reports an Undo whose rows a later judgment has changed since (or a judgment already undone).
	ErrConflict = errors.New("store: judgment rows changed since")
	// ErrActorNotAllowed reports a write the actor's kind may not make: only a human judges (rule 10), and a
	// device or an agent can write only what the ledger's CHECKs allow it.
	ErrActorNotAllowed = errors.New("store: actor not allowed to write this judgment")
	// ErrInvalidJudgment reports a judgment write with a missing or unknown value.
	ErrInvalidJudgment = errors.New("store: invalid judgment")
)

// JudgmentID identifies one judgment: one JudgmentTx mutation (UUIDv7, S8).
type JudgmentID = ids.ID

// Basis says how much weight a judgment carries (never-break rule 10): a human judges, a companion device records
// a device decision, and an agent only attests.
type Basis string

// The bases. They follow the actor's kind and are never chosen by the caller.
const (
	BasisJudged   Basis = "judged"
	BasisDevice   Basis = "device"
	BasisAttested Basis = "attested"
)

// JudgmentKind names what a judgment changed.
type JudgmentKind string

// The judgment kinds.
const (
	JudgmentFindingStates JudgmentKind = "finding_states"
	JudgmentAttention     JudgmentKind = "attention"
	JudgmentDocOverride   JudgmentKind = "doc_override"
	JudgmentVerification  JudgmentKind = "verification"
	JudgmentRefutation    JudgmentKind = "refutation"
	JudgmentDecisionWatch JudgmentKind = "decision_watch"
)

// Change-feed entity kinds of the judgment rows. The feed row's repo is the repository; the entity id is the key
// named here.
const (
	EntityJudgment     = "judgment"      // the judgment id
	EntityFindingState = "finding_state" // the fingerprint
	EntityAttention    = "attention_mark"
	EntityDocOverride  = "doc_override" // the document id
	EntityVerification = "verification" // the verification id (equals its judgment id)
	EntityRefutation   = "refutation"   // the refutation id (equals its judgment id)
	// EntityDecisionTripwire is a decision watch override (ledger decision_tripwires); the entity id is the watch id.
	EntityDecisionTripwire = "decision_tripwire"
)

// FindingState is the state a person or device gives a finding (ledger finding_states.state).
type FindingState string

// The finding states.
const (
	FindingConfirmed       FindingState = "confirmed"
	FindingSuspected       FindingState = "suspected"
	FindingHistorical      FindingState = "historical"
	FindingIntentional     FindingState = "intentional_exception"
	FindingDismissed       FindingState = "dismissed"
	FindingVerifiedCorrect FindingState = "verified_correct"
)

// Valid reports whether s is a known state.
func (s FindingState) Valid() bool {
	switch s {
	case FindingConfirmed, FindingSuspected, FindingHistorical, FindingIntentional, FindingDismissed, FindingVerifiedCorrect:
		return true
	}
	return false
}

// Extent says how long a finding state holds.
type Extent string

// The extents. The zero value means ExtentUntilChanged.
const (
	// ExtentUntilChanged reopens the finding when its evidence changes (reopen_on_change = 1).
	ExtentUntilChanged Extent = "until_changed"
	// ExtentAlways keeps the state whatever the evidence does (reopen_on_change = 0).
	ExtentAlways Extent = "always"
)

// FindingStateWrite is one finding's new state.
type FindingStateWrite struct {
	Fingerprint  string
	State        FindingState
	Reason       string // required for a companion's dismissed or intentional_exception
	Extent       Extent
	EvidenceHash string
}

// FindingStateRecord is one finding_states row: the state one kind of writer gave a finding.
type FindingStateRecord struct {
	Fingerprint  string
	State        FindingState
	Reason       string
	Extent       Extent
	EvidenceHash string
	Actor        actor.Actor
	// Attested is true for an agent's row ("Agent says"); it is never effective until a human promotes it.
	Attested bool
	At       time.Time
}

// AttentionMark is how a person marked a Today item.
type AttentionMark string

// The attention marks.
const (
	MarkAcknowledged    AttentionMark = "acknowledged"
	MarkSnoozed         AttentionMark = "snoozed"
	MarkFlaggedForMac   AttentionMark = "flagged_for_mac"
	MarkSessionReviewed AttentionMark = "session_reviewed"
	MarkKept            AttentionMark = "kept"
	MarkDone            AttentionMark = "done"
)

// Valid reports whether m is a known mark.
func (m AttentionMark) Valid() bool {
	switch m {
	case MarkAcknowledged, MarkSnoozed, MarkFlaggedForMac, MarkSessionReviewed, MarkKept, MarkDone:
		return true
	}
	return false
}

// AuthorityPin is a person's pin of a document's authority.
type AuthorityPin string

// The authority pins.
const (
	PinSourceOfTruth    AuthorityPin = "source_of_truth"
	PinNotAuthoritative AuthorityPin = "not_authoritative"
	PinWorkingNotes     AuthorityPin = "working_notes"
	PinHistorical       AuthorityPin = "historical"
	PinNone             AuthorityPin = ""
)

// Valid reports whether p is a known pin or none.
func (p AuthorityPin) Valid() bool {
	switch p {
	case PinSourceOfTruth, PinNotAuthoritative, PinWorkingNotes, PinHistorical, PinNone:
		return true
	}
	return false
}

// DocOverride is a person's judgment on a document; an OverrideDoc replaces the previous one as a whole. Empty
// fields are unset.
type DocOverride struct {
	Intent       string
	Lifecycle    string
	AuthorityPin AuthorityPin
	Supersedes   core.DocUID
	SupersededBy core.DocUID
	Note         string
}

// DependencyKinds are the dep_kind values of a lockfile entry.
var DependencyKinds = []string{"file", "symbol", "doc", "literal", "config_key", "api_op", "dependency", "fact"}

// VerificationDependency is one entry of a verification's lockfile: what the document was verified against.
type VerificationDependency struct {
	Kind                string
	Path                string
	SymbolKey           string
	Literal             string
	FactKey             string
	ContentOID          string
	SymbolSignatureHash string
	SymbolBodyHash      string
	FactValue           string
	Tier                string
}

// VerificationWrite records that a document was checked against the code at a commit.
type VerificationWrite struct {
	Doc           core.DocUID
	CommitOID     string
	DocContentOID string
	WorktreeDirty bool
	ClaimKey      string // empty: the whole document
	SectionAnchor string
	Deps          []VerificationDependency
	Note          string
}

// Verification is a stored verification with its lockfile. Its id equals the id of the judgment that wrote it.
type Verification struct {
	ID            JudgmentID
	Doc           core.DocUID
	CommitOID     string
	DocContentOID string
	WorktreeDirty bool
	ClaimKey      string
	SectionAnchor string
	Basis         Basis // BasisJudged for a human, BasisAttested for an agent
	Actor         actor.Actor
	Note          string
	At            time.Time
	Deps          []VerificationDependency
}

// RefutationWrite records that an inferred statement is wrong, so it is not derived again.
type RefutationWrite struct {
	Subject          string
	Predicate        string
	Object           string
	Reason           string
	CorrectStatement string
	// ClaimID is the claim the refutation was made from; empty for a manual one.
	ClaimID string
}

// DecisionWatchWrite is a person's switch for one watch of a decision: the ledger row (decision_tripwires) that
// overrides a suggested watch (same ID) or is a watch the person added. ID is the stable watch id.
type DecisionWatchWrite struct {
	ID          string
	DecisionKey string
	Kind        string // package | import | keyword | path_glob
	Pattern     string
	Enabled     bool
}

// Refutation is a stored refutation. Its id equals the id of the judgment that wrote it.
type Refutation struct {
	ID               JudgmentID
	Subject          string
	Predicate        string
	Object           string
	PatternKey       string
	Reason           string
	CorrectStatement string
	ClaimID          string
	Actor            actor.Actor
	At               time.Time
}

// Judgment is the record of one mutation: who made it, when, and whether it was undone.
type Judgment struct {
	ID    JudgmentID
	Repo  repo.RepoID
	Kind  JudgmentKind
	Basis Basis
	Actor actor.Actor
	At    time.Time
	// Undone is true after a successful Undo; UndoneAt is then when.
	Undone   bool
	UndoneAt time.Time
	// Rows is the number of ledger rows the judgment wrote.
	Rows int
}

// RepositorySettings are the per-repository settings the judgment store edits.
type RepositorySettings struct {
	// WatchingPaused stops the daemon from watching the repository's files until it is resumed.
	WatchingPaused bool
	// Values is the user layer of the repository's service settings (core/settings): a JSON object of key to
	// value, nil when none was stored. The store keeps it as given; the settings schema validates it.
	Values []byte
}

// JudgmentStore keeps the human judgments of the ledger (finding states and their history, attention marks, document
// overrides, verifications with their lockfile, refutations) with the actor, the basis and the ledger change-feed
// row of every mutation in the same transaction (S4). Units run on the ledger's writer lane (S31).
//
// Only a human judges (never-break rule 10): the store itself refuses what the actor's kind may not write, whatever
// the caller checked. A companion may set finding states and attention marks; an agent may set finding states
// (attested, "Agent says") and record attested verifications; everything else is human only.
//
// The method is UpdateJudgments, not Update, because the implementation also implements LedgerStore.
type JudgmentStore interface {
	// UpdateJudgments runs fn as one unit of work for who. If fn returns an error, nothing is written.
	UpdateJudgments(ctx context.Context, who actor.Actor, fn func(JudgmentTx) error) error
	// FindingStates lists the finding_states rows of repo ordered by fingerprint and then writer kind (S9, S10).
	FindingStates(ctx context.Context, repo repo.RepoID, page Page) ([]FindingStateRecord, Cursor, error)
	// Judgment returns the judgment with the given id, or ErrNotFound.
	Judgment(ctx context.Context, id JudgmentID) (Judgment, error)
	// DocOverride returns the override of a document, or ErrNotFound.
	DocOverride(ctx context.Context, repo repo.RepoID, doc core.DocUID) (DocOverride, error)
	// Verifications lists the verifications of one document, newest first (S9, S10).
	Verifications(ctx context.Context, repo repo.RepoID, doc core.DocUID, page Page) ([]Verification, Cursor, error)
	// Refutations lists the refutations of repo, oldest first (S9, S10).
	Refutations(ctx context.Context, repo repo.RepoID, page Page) ([]Refutation, Cursor, error)
	// RepositorySettings returns the settings of a registered repository, or ErrNotFound.
	RepositorySettings(ctx context.Context, repo repo.RepoID) (RepositorySettings, error)
}

// JudgmentTx is the write handle of one UpdateJudgments; it is valid only until fn returns. Every method is one
// judgment (one id) and appends its feed rows: the judgment (EntityJudgment) and each row it wrote.
type JudgmentTx interface {
	// SetFindingStates sets the states for the actor's kind and writes a finding_state_history row for each.
	SetFindingStates(repo repo.RepoID, states []FindingStateWrite) (JudgmentID, error)
	// MarkAttention marks the items for the actor; until is the end of a snooze (zero for none).
	MarkAttention(repo repo.RepoID, items []string, mark AttentionMark, until time.Time) (JudgmentID, error)
	// OverrideDoc replaces the document's override. Human only.
	OverrideDoc(repo repo.RepoID, doc core.DocUID, o *DocOverride) (JudgmentID, error)
	// RecordVerification stores a verification and its lockfile; the returned id is the verification's id. A human's
	// is judged, an agent's attested; a companion cannot verify.
	RecordVerification(repo repo.RepoID, v *VerificationWrite) (JudgmentID, error)
	// RecordRefutation stores a refutation; the returned id is the refutation's id. Human only.
	RecordRefutation(repo repo.RepoID, r *RefutationWrite) (JudgmentID, error)
	// SetDecisionWatch writes the person's switch for a decision watch (the row's id is w.ID, replacing the row of that
	// id). Human only: an agent or a companion cannot decide what a decision is watched for.
	SetDecisionWatch(repo repo.RepoID, w *DecisionWatchWrite) (JudgmentID, error)
	// Undo restores the rows the judgment replaced (and removes the ones it added). It fails with ErrConflict
	// when a later judgment changed them or the judgment was already undone, and with ErrNotFound for an unknown
	// id. A human may undo any judgment; a companion or an agent only those of its own kind.
	Undo(id JudgmentID) error
	// SetRepositoryWatching pauses or resumes watching in the repository's settings. Human only.
	SetRepositoryWatching(repo repo.RepoID, paused bool) error
	// SetRepositorySettings replaces the user layer of the repository's service settings (RepositorySettings.Values):
	// values must be a JSON object; nil or "{}" clears it. Human only.
	SetRepositorySettings(repo repo.RepoID, values []byte) error
	// SetRepositoryName changes the name the app shows for the repository (Repository.DisplayName). The caller has
	// trimmed and checked it (repo.CleanDisplayName); the folder is never renamed. Human only.
	SetRepositoryName(repo repo.RepoID, name string) error
}
