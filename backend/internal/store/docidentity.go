package store

import (
	"context"
	"errors"
	"iter"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/core/repo"
)

// Errors of the doc-identity ledger.
var (
	// ErrAliasCycle reports an alias that would make a document its own canonical (directly or through a chain).
	ErrAliasCycle = errors.New("store: alias would form a cycle")
	// ErrInvalidAlias reports an alias row that breaks the rules: a method and reason that do not fit the writer,
	// a zero id, or a document aliased to itself.
	ErrInvalidAlias = errors.New("store: invalid doc alias")
	// ErrInvalidAnchor reports an anchor with a missing field or a signature that is not AnchorMinHashValues long.
	ErrInvalidAnchor = errors.New("store: invalid doc anchor")
	// ErrAnchorConflict reports a second, different anchor for a (document, captured_at) that already has one:
	// anchors are append-only (§9.1.2).
	ErrAnchorConflict = errors.New("store: doc anchor already captured with other values")
)

// AliasMethod says how an alias was found (§9.1.2): the automatic steps, or a person's decision.
type AliasMethod string

// The alias methods; the ledger CHECK ties MethodUser to a deciding actor.
const (
	MethodExact   AliasMethod = "exact"
	MethodPath    AliasMethod = "path"
	MethodLineage AliasMethod = "lineage"
	MethodUser    AliasMethod = "user"
)

// Automatic reports whether m is one of the three automatic re-attachment methods.
func (m AliasMethod) Automatic() bool {
	return m == MethodExact || m == MethodPath || m == MethodLineage
}

// AliasReason says why the identity changed (§9.1.2); the user_* reasons go with MethodUser only.
type AliasReason string

// The alias reasons, as the ledger CHECK lists them.
const (
	ReasonProvisionalCommitted AliasReason = "provisional_committed"
	ReasonSquashMerge          AliasReason = "squash_merge"
	ReasonRebase               AliasReason = "rebase"
	ReasonUnshallow            AliasReason = "unshallow"
	ReasonHistoryDeepened      AliasReason = "history_deepened"
	ReasonHistoryRewrite       AliasReason = "history_rewrite"
	ReasonUserMergeLineage     AliasReason = "user_merge_lineage"
	ReasonUserSplitLineage     AliasReason = "user_split_lineage"
	ReasonUserReattach         AliasReason = "user_reattach"
)

// Valid reports whether r is one of the eight reasons.
func (r AliasReason) Valid() bool { return r.User() || r.automatic() }

// User reports whether r is one of the user_* reasons.
func (r AliasReason) User() bool {
	return r == ReasonUserMergeLineage || r == ReasonUserSplitLineage || r == ReasonUserReattach
}

func (r AliasReason) automatic() bool {
	return r == ReasonProvisionalCommitted || r == ReasonSquashMerge || r == ReasonRebase || r == ReasonUnshallow ||
		r == ReasonHistoryRewrite || r == ReasonHistoryDeepened
}

// Alias is one row of ledger.doc_aliases: Doc now means Canonical.
type Alias struct {
	// Doc is the old identity (the alias).
	Doc core.DocUID
	// Canonical is the identity that took over. Stored rows are one hop: Canonical is never itself an alias.
	Canonical core.DocUID
	Reason    AliasReason
	Method    AliasMethod
	// At is when the alias was decided (the pass's as_of), kept in Unix milliseconds.
	At time.Time
	// OrgID is the repository's organisation (read only; set by the store).
	OrgID actor.OrgID
	// ActorID is the person who decided; empty exactly for automatic rows (read only; set by the store).
	ActorID actor.SubjectID
}

// Anchor is how a ledger-referenced document looked when it was judged (§9.1.2): one row of ledger.doc_anchors.
type Anchor struct {
	Doc              core.DocUID
	Path             core.RepoPath
	ContentOID       core.ContentOID
	NormalizedSHA256 string
	// MinHash is the first AnchorMinHashValues values of the content's MinHash (AnchorPrefix).
	MinHash    []uint32
	CapturedAt time.Time
}

// DocIdentityLedger keeps what the ledger needs to find judged documents again after a history rewrite (§9.1.2,
// AM1 §4.5): anchors and aliases. Every write goes through the ledger's writer lane (S31) and appends a ledger
// change-feed row per mutation, with the repository's org (S4); the entity kinds are EntityDocAlias and
// EntityDocAnchor, the entity id the document id, the feed row's repo the repository.
//
// Aliases are always one hop: writing a -> b where b is itself an alias stores a -> canonical(b); writing b -> c
// later repoints every x -> b to c in the same unit; an alias that would close a cycle fails with ErrAliasCycle.
type DocIdentityLedger interface {
	// UpdateAliases runs fn as one unit of work for the automatic re-attachment pass of repo. org must be the
	// repository's org. Nothing is written if fn fails. ErrNotFound for an unknown repository.
	UpdateAliases(ctx context.Context, repo repo.RepoID, org actor.OrgID, fn func(AliasTx) error) error
	// UserAlias records a person's decision (method user, a user_* reason). who must be a human of the repository's
	// org; the row carries who as its actor.
	UserAlias(ctx context.Context, who actor.Actor, repo repo.RepoID, a *Alias) error
	// CaptureAnchor appends an anchor. Capturing identical values again is a no-op; other values for the same
	// (document, captured_at) fail with ErrAnchorConflict. Anchors are never deleted.
	CaptureAnchor(ctx context.Context, repo repo.RepoID, a *Anchor) error
	// Anchors lists every anchor of repo ordered by captured_at and then document id (S9, S10).
	Anchors(ctx context.Context, repo repo.RepoID, page Page) ([]Anchor, Cursor, error)
	// LatestAnchors yields the newest anchor of each document, ordered by document id.
	LatestAnchors(ctx context.Context, repo repo.RepoID) iter.Seq2[Anchor, error]
	// Aliases lists the alias rows of repo ordered by at and then alias id (S9, S10).
	Aliases(ctx context.Context, repo repo.RepoID, page Page) ([]Alias, Cursor, error)
	// Resolve returns the canonical identity of uid, or uid itself when it is not an alias.
	Resolve(ctx context.Context, repo repo.RepoID, uid core.DocUID) (core.DocUID, error)
	// Referenced yields every document id the ledger refers to (anchored or pinned), ordered by id.
	Referenced(ctx context.Context, repo repo.RepoID) iter.Seq2[core.DocUID, error]
	// Orphans returns, ordered by id, the referenced document ids that are not live and not aliased: the
	// "Judgments waiting for their document" (§9.1.2). They are listed, never deleted.
	Orphans(ctx context.Context, repo repo.RepoID, liveUIDs iter.Seq[core.DocUID]) ([]core.DocUID, error)
}

// AliasTx is the write handle of one UpdateAliases unit; valid only until fn returns.
type AliasTx interface {
	// Add stores an automatic alias (method exact, path or lineage; a non-user reason; no actor), collapsing
	// chains as DocIdentityLedger describes.
	Add(a *Alias) error
}

// Change-feed entity kinds of the doc-identity rows.
const (
	EntityDocAlias  = "doc_alias"
	EntityDocAnchor = "doc_anchor"
)
