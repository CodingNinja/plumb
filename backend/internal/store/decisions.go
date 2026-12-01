package store

import (
	"context"
	"iter"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/engine"
)

// DecisionUnitRows is the most rows a backend writes in one unit of a decision or idea write (AM1 §12 S10, S31): the
// same bound as IndexUnitRows. A decision counts as one row plus one per option, and a step is never split.
const DecisionUnitRows = IndexUnitRows

// MaxDecisionOptions is the most options one decision may have: a decision's options come back whole from Decision
// and PriorCorpus, so they are bounded when written (S10).
const MaxDecisionOptions = 50

// MaxPriorCorpus is the most decisions, and the most ideas, PriorCorpus returns (S10). The prior-rejection check
// reads the whole corpus in one call; a repository with more rejected knowledge than this gets the first
// MaxPriorCorpus of each kind in key order, and PriorCorpus.Truncated says so.
const MaxPriorCorpus = 500

// DecisionStore is the store of decisions, their options, ideas, per-snapshot visibility and the effective decision
// state (tables decisions, decision_options, ideas, knowledge_visibility and decision_effective, §9.2).
type DecisionStore interface {
	DecisionWriter
	DecisionReader
}

// DecisionWriter writes one repository's decisions and ideas. It follows the unit-of-work contract of this package:
// writes are applied in order in units of at most DecisionUnitRows rows, each atomic with its change-feed rows (S4) and
// applied on the repository's writer lane (S31). Every write is idempotent, so a re-run completes an interrupted
// one.
type DecisionWriter interface {
	// Update runs fn, which records writes on the DecisionTx, and then applies them. If fn returns an error, or a
	// call on the DecisionTx rejects its input, nothing is written.
	Update(ctx context.Context, fn func(DecisionTx) error) error
}

// DecisionTx is the write handle of one DecisionWriter.Update. It is valid only until fn returns, and nothing is
// read inside it. Iterators passed to it are read while Update runs, after fn returns, and must stay valid until it
// returns. Feed entities (S4): "decisions" and "ideas", entity id "content:<oid>" or "repo:<source>", view primary
// (knowledge is repository-wide; visibility is per snapshot), one row per replace
// (decisions/m5-04-store-decisions.md).
type DecisionTx interface {
	// ReplaceDecisionsForContent makes the decisions whose source is the content oid exactly decisions (an ADR, doc
	// sections or code comments of one content): the stored ones are deleted with their options and the given ones
	// written. Visibility follows the content (the snapshots that hold it). A decision must have that content as its
	// source (SourceContent zero or equal), a valid status, source kind, basis (never judged, L1), option outcome,
	// a unique key, at most MaxDecisionOptions options and a source kind that is not commit_trailer, commit_pattern
	// or agent. An unknown content fails with ErrNotFound when applied.
	ReplaceDecisionsForContent(oid core.ContentOID, decisions iter.Seq[DecisionRecord]) error
	// ReplaceRepoDecisions makes the decisions without source content whose source kind is in kinds (commit trailers
	// and patterns, agent registrations) exactly decisions, and their visibility exactly visible. Every decision must
	// have no SourceContent and a kind in kinds. visible names, per snapshot, the keys of the written decisions that
	// the snapshot sees: the caller computes reachability (the history walker), and there is no blanket join. A
	// visible key that was not written, or an unknown snapshot (ErrNotFound when applied), rejects the replace.
	ReplaceRepoDecisions(kinds []DecisionSourceKind, decisions iter.Seq[DecisionRecord], visible []Visibility) error
	// ReplaceIdeasForContent is ReplaceDecisionsForContent for ideas: ideas of one content are replaced as a set.
	ReplaceIdeasForContent(oid core.ContentOID, ideas iter.Seq[IdeaRecord]) error
	// ReplaceRepoIdeas is ReplaceRepoDecisions for ideas without source content whose extractor is in extractors.
	ReplaceRepoIdeas(extractors []string, ideas iter.Seq[IdeaRecord], visible []Visibility) error
	// ReplaceEffective makes the effective decision rows (L2, after the ledger's accepted registrations) exactly
	// rows.
	ReplaceEffective(rows iter.Seq[EffectiveDecision]) error
	// SetDecisionSystems sets the system (subsystem key) of the decisions with those keys, every row of a key; an
	// empty System clears it. Keys without a row are ignored. It changes nothing else, so it is the way a later pass
	// attributes decisions to systems once the systems are known.
	SetDecisionSystems(systems []DecisionSystem) error
	// SetIdeaSystems is SetDecisionSystems for ideas (pp-06): every row of each idea key.
	SetIdeaSystems(systems []DecisionSystem) error
}

// DecisionSystem is one decision (or idea) key and the system it belongs to ("" for none).
type DecisionSystem struct{ Key, System string }

// DecisionReader reads what DecisionWriter wrote, through the decisions_visible and ideas_visible views: a decision
// is visible in a snapshot when its content is part of it, or when the caller wrote visibility for it. Lists take a
// Page (S9, S10) and return the cursor of the next page, empty after the last. No method returns a row id (S8).
type DecisionReader interface {
	// Visible lists the decisions visible in the snapshot that match f, without their options, ordered by key, then
	// source content oid (decisions without a content first). An unknown snapshot fails with ErrNotFound.
	Visible(ctx context.Context, key SnapshotKey, f DecisionFilter, page Page) ([]DecisionRecord, Cursor, error)
	// Decision returns the decision with that key visible in the snapshot, with its options. If several contents of
	// the snapshot define it, the first in Visible order wins. ErrNotFound if there is none.
	Decision(ctx context.Context, key SnapshotKey, decisionKey string) (DecisionRecord, error)
	// Options returns the options of that decision, in ordinal order; as Decision for which row is read.
	Options(ctx context.Context, key SnapshotKey, decisionKey string) ([]DecisionOption, error)
	// Ideas lists the ideas visible in the snapshot that match f, ordered by key, then source content oid.
	Ideas(ctx context.Context, key SnapshotKey, f IdeaFilter, page Page) ([]IdeaRecord, Cursor, error)
	// Effective lists the effective decision rows of the repository ordered by key.
	Effective(ctx context.Context, page Page) ([]EffectiveDecision, Cursor, error)
	// PriorCorpus returns what the prior-rejection check compares against: the visible decisions with status
	// rejected, deferred, superseded or reverted (with their options), the visible decisions of any other status
	// that turned an option down or put one off (with their options), and the visible ideas with status rejected,
	// abandoned or deferred, each in key order and at most MaxPriorCorpus of each kind.
	PriorCorpus(ctx context.Context, key SnapshotKey) (PriorCorpus, error)
}

// DecisionStatus is the lifecycle state of a decision.
type DecisionStatus string

// The decision statuses.
const (
	DecisionProposed   DecisionStatus = "proposed"
	DecisionAccepted   DecisionStatus = "accepted"
	DecisionRejected   DecisionStatus = "rejected"
	DecisionDeferred   DecisionStatus = "deferred"
	DecisionSuperseded DecisionStatus = "superseded"
	DecisionReverted   DecisionStatus = "reverted"
	DecisionUnknown    DecisionStatus = "unknown"
)

// Valid reports whether s is a known decision status.
func (s DecisionStatus) Valid() bool {
	switch s {
	case DecisionProposed, DecisionAccepted, DecisionRejected, DecisionDeferred, DecisionSuperseded, DecisionReverted, DecisionUnknown:
		return true
	}
	return false
}

// DecisionSourceKind is where a decision was found.
type DecisionSourceKind string

// The decision source kinds.
const (
	SourceADR           DecisionSourceKind = "adr"
	SourceDocSection    DecisionSourceKind = "doc_section"
	SourceCommitTrailer DecisionSourceKind = "commit_trailer"
	SourceCommitPattern DecisionSourceKind = "commit_pattern"
	SourceCodeComment   DecisionSourceKind = "code_comment"
	SourceAgent         DecisionSourceKind = "agent"
	SourceAIExtracted   DecisionSourceKind = "ai_extracted"
)

// Valid reports whether k is a known decision source kind.
func (k DecisionSourceKind) Valid() bool {
	switch k {
	case SourceADR, SourceDocSection, SourceCommitTrailer, SourceCommitPattern, SourceCodeComment, SourceAgent, SourceAIExtracted:
		return true
	}
	return false
}

// WithoutContent reports whether decisions of this kind have no source content (they are found in commits or come
// from the ledger), so they are written per repository with explicit visibility.
func (k DecisionSourceKind) WithoutContent() bool {
	return k == SourceCommitTrailer || k == SourceCommitPattern || k == SourceAgent
}

// OptionOutcome is what became of one option of a decision.
type OptionOutcome string

// The option outcomes.
const (
	OptionChosen     OptionOutcome = "chosen"
	OptionRejected   OptionOutcome = "rejected"
	OptionDeferred   OptionOutcome = "deferred"
	OptionConsidered OptionOutcome = "considered"
)

// Valid reports whether o is a known outcome.
func (o OptionOutcome) Valid() bool {
	return o == OptionChosen || o == OptionRejected || o == OptionDeferred || o == OptionConsidered
}

// DecisionOption is one option of a decision (decision_options).
type DecisionOption struct {
	Title   string
	Outcome OptionOutcome
	Pros    string
	Cons    string
	Reason  string
	// SubjectTokens is JSON that seeds tripwire suggestions; empty when there is none.
	SubjectTokens string
}

// DecisionRecord is one decisions row with, where the read says so, its options. Its natural key is (Key,
// SourceContent); there is no row id (S8).
type DecisionRecord struct {
	// Key is the decision's identity across rebuilds: "adr:0007", "doc:<doc uid>#<anchor>", "commit:<oid>" or
	// "ledger:<uuid>" (§9.1.1).
	Key      string
	Title    string
	Question string
	Status   DecisionStatus
	// DecidedAt and DecidedCommit are zero when unknown.
	DecidedAt     time.Time
	DecidedCommit core.ObjectID
	SourceKind    DecisionSourceKind
	// SourceContent is the content the decision was found in; zero for commit trailers, commit patterns and agent
	// registrations.
	SourceContent                              core.ContentOID
	SourceDocID, SourceAnchor, SourcePath      string
	SourceLine                                 int
	Context, Decision, Consequences, Rationale string
	// Assumptions is JSON [{text, evidence_ids, state}]; empty when there is none.
	Assumptions  string
	SupersededBy string
	Subsystem    string
	// Basis is observed, inferred, hypothesis or attested; never judged (L1).
	Basis      engine.Basis
	AICacheKey string
	// Options is filled by Decision and PriorCorpus; on write it is the whole option list, in ordinal order.
	Options []DecisionOption
}

// IdeaStatus is the lifecycle state of an idea.
type IdeaStatus string

// The idea statuses.
const (
	IdeaProposed     IdeaStatus = "proposed"
	IdeaExploring    IdeaStatus = "exploring"
	IdeaDeferred     IdeaStatus = "deferred"
	IdeaRejected     IdeaStatus = "rejected"
	IdeaAbandoned    IdeaStatus = "abandoned"
	IdeaOpenQuestion IdeaStatus = "open_question"
	IdeaImplemented  IdeaStatus = "implemented"
)

// Valid reports whether s is a known idea status.
func (s IdeaStatus) Valid() bool {
	switch s {
	case IdeaProposed, IdeaExploring, IdeaDeferred, IdeaRejected, IdeaAbandoned, IdeaOpenQuestion, IdeaImplemented:
		return true
	}
	return false
}

// IdeaRecord is one ideas row. Its natural key is (Key, SourceContent); there is no row id (S8).
type IdeaRecord struct {
	Key     string
	Title   string
	Summary string
	Status  IdeaStatus
	// SourceContent is zero for ideas found in commits or registered by agents.
	SourceContent                  core.ContentOID
	SourceDocID, SourceAnchor      string
	SourceLine                     int
	SourceCommit                   core.ObjectID
	Reasoning, WhyNot, RevisitWhen string
	RelatedDecision, Subsystem     string
	RelatedPaths                   string // JSON; empty when there is none
	Extractor                      string // "rule:madr-options@1", "agent", "ai:ideas.extract@N"
	Basis                          engine.Basis
	AICacheKey                     string
}

// EffectiveDecision is one decision_effective row: the basis and status of a decision after the ledger's accepted
// registrations. EffectiveBasis may be judged.
type EffectiveDecision struct {
	Key            string
	EffectiveBasis engine.Basis
	Status         DecisionStatus
	// AcceptedAt is zero when no registration was accepted.
	AcceptedAt time.Time
}

// Visibility names the decision or idea keys one snapshot sees among a replace's rows.
type Visibility struct {
	Snapshot SnapshotKey
	Keys     []string
}

// DecisionFilter selects decisions. An empty list matches everything; the fields are combined with AND, and the
// values of one list with OR.
type DecisionFilter struct {
	Statuses  []DecisionStatus
	Subsystem string
	Kinds     []DecisionSourceKind
}

// IdeaFilter selects ideas, as DecisionFilter.
type IdeaFilter struct {
	Statuses  []IdeaStatus
	Subsystem string
}

// PriorCorpus is what the prior-rejection check compares a change against.
type PriorCorpus struct {
	Decisions []DecisionRecord
	// Weighed are the decisions of any other status (accepted, proposed, unknown) with at least one rejected or
	// deferred option: a decision that stands still turned those options down, and they are prior decisions too.
	Weighed []DecisionRecord
	Ideas   []IdeaRecord
	// Truncated is set when any list hit MaxPriorCorpus.
	Truncated bool
}
