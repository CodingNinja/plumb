package store

import (
	"context"
	"iter"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/agentkind"
)

// DocumentUnitRows is the most rows a backend writes in one unit of a document write (AM1 §12 S10, S31): the same
// bound as IndexUnitRows. A document counts as one row plus one per path, and a step is never split.
const DocumentUnitRows = IndexUnitRows

// MaxDocumentPaths is the most paths one document may have: a document's paths come back whole from Paths and
// Document, so they are bounded when written (S10).
const MaxDocumentPaths = MaxLimit

// LineageRuleID is the rule id of the relationship rows ReplaceLineageEdges owns.
const LineageRuleID = "lineage@1"

// DocumentWriter writes one repository's documents: identities, paths, revisions, bursts, the documents of each
// snapshot, lineage edges and the first-seen times of uncommitted paths. It follows the unit-of-work contract of
// this package: writes are applied in order in units of at most DocumentUnitRows rows, each atomic with its
// change-feed rows (S4) and applied on the repository's writer lane (S31). A write of up to DocumentUnitRows rows is
// one unit and so all or nothing; a larger one can stop between units, never half a unit. Every write is
// idempotent, so a re-run completes an interrupted one.
type DocumentWriter interface {
	// Update runs fn, which records writes on the DocumentTx, and then applies them. If fn returns an error, or a
	// call on the DocumentTx rejects its input, nothing is written.
	Update(ctx context.Context, fn func(DocumentTx) error) error
}

// DocumentTx is the write handle of one DocumentWriter.Update. It is valid only until fn returns, and nothing is
// read inside it. Iterators passed to it are read while Update runs, after fn returns, and must stay valid until
// it returns. Feed entities (S4): "document" (entity id the uid, view "primary"), "snapshot_document" (entity id
// the uid, view the snapshot's feed view: "primary" for the default snapshot) and "burst" (entity id the BurstID,
// view "primary"). Revisions, paths and lineage edges have no feed rows of their own: a change to a document's
// paths or revisions is a "document" upsert.
type DocumentTx interface {
	// ReplaceDocuments makes the repository's documents exactly docs. A document is added or updated by uid and
	// its paths are replaced with d.Paths; a stored document that docs does not have is deleted together with its
	// paths, revisions and snapshot memberships (a burst left with fewer documents is updated, an empty one
	// deleted). A uid that appears twice, a path list longer than MaxDocumentPaths or a commit that is not stored
	// (ErrNotFound when applied) is rejected.
	ReplaceDocuments(docs iter.Seq[DocumentRecord]) error
	// PutRevisions adds or updates revisions by (document, commit), consuming the input in groups of
	// DocumentUnitRows. A revision keeps the burst it belongs to. A document or commit that is not stored fails
	// with ErrNotFound when applied.
	PutRevisions(revs iter.Seq[RevisionRecord]) error
	// ReplaceBursts makes the stored bursts exactly bursts and sets the burst of each member revision (a revision
	// no burst names has none). A member without a stored revision fails with ErrNotFound when applied.
	ReplaceBursts(bursts []BurstRecord) error
	// ReplaceSnapshotDocuments makes the documents of the snapshot exactly docs: rows are added or updated by uid
	// and the rest deleted. The columns the intent engine owns (SnapshotDocumentRecord) keep their stored value
	// when the record leaves them empty. An unknown snapshot, document or content fails with ErrNotFound when
	// applied.
	ReplaceSnapshotDocuments(key SnapshotKey, docs iter.Seq[SnapshotDocumentRecord]) error
	// ReplaceLineageEdges makes the lineage relationships of the default snapshot (rule LineageRuleID) exactly
	// edges. Other relationships are left alone.
	ReplaceLineageEdges(edges iter.Seq[LineageEdge]) error
	// RecordFirstSeen stores the moment a path that git does not track was first seen; it keeps the earliest
	// moment if one is already stored, so a provisional uid never changes (§9.1). at is stored in milliseconds.
	RecordFirstSeen(path core.RepoPath, at time.Time) error
	// ForgetFirstSeen removes a path's first-seen moment (the path was committed or is gone).
	ForgetFirstSeen(path core.RepoPath) error
}

// DocumentReader reads what DocumentWriter wrote. Lists take a Page (S9, S10) and return the cursor of the next
// page, empty after the last. No method returns a row id (S8).
type DocumentReader interface {
	// Documents lists documents by uid, each with its paths.
	Documents(ctx context.Context, page Page) ([]DocumentRecord, Cursor, error)
	// Document returns one document with its paths, or ErrNotFound.
	Document(ctx context.Context, uid core.DocUID) (DocumentRecord, error)
	// DocumentAt returns the document the snapshot has at path; ErrNotFound for an unknown snapshot or path.
	DocumentAt(ctx context.Context, key SnapshotKey, path core.RepoPath) (SnapshotDocumentRecord, error)
	// SnapshotDocuments lists a snapshot's documents by path; ErrNotFound for an unknown snapshot.
	SnapshotDocuments(ctx context.Context, key SnapshotKey, page Page) ([]SnapshotDocumentRecord, Cursor, error)
	// Revisions lists a document's revisions, newest first (committer time, then commit oid, both descending);
	// ErrNotFound for an unknown document.
	Revisions(ctx context.Context, uid core.DocUID, page Page) ([]RevisionRecord, Cursor, error)
	// RevisionsWithContent lists the revisions, over all documents, whose content is oid (re-attachment's lineage
	// step), newest first, then by document uid descending. Nothing indexes revisions by content, so the lookup
	// scans them.
	RevisionsWithContent(ctx context.Context, oid core.ContentOID, page Page) ([]RevisionRecord, Cursor, error)
	// Paths returns every path of a document, oldest first (at most MaxDocumentPaths); ErrNotFound for an
	// unknown document.
	Paths(ctx context.Context, uid core.DocUID) ([]DocumentPath, error)
	// RenameSuccessor returns the current path of the document that used to live at path and moved away, for a
	// link's renamed_to. ok is false if a document is at path now, or none ever left it for another path.
	RenameSuccessor(ctx context.Context, path core.RepoPath) (successor core.RepoPath, ok bool, err error)
	// Bursts lists bursts, newest first (started time, ended time, id, all descending), each with its members.
	Bursts(ctx context.Context, page Page) ([]BurstRecord, Cursor, error)
	// DivergenceCounts returns, for each non-default snapshot that is not evicted and has at least one document
	// that is added, modified or missing against the default, those counts ("Not yet in main", §4.5.14),
	// ordered by snapshot kind, then name. Snapshots that do not differ are absent.
	DivergenceCounts(ctx context.Context) ([]SnapshotDivergence, error)
	// LineageEdges lists the lineage relationships of the default snapshot by type, source, then destination.
	LineageEdges(ctx context.Context, page Page) ([]LineageEdge, Cursor, error)
	// FirstSeen returns when a path git does not track was first seen; ok is false if none is stored.
	FirstSeen(ctx context.Context, path core.RepoPath) (at time.Time, ok bool, err error)
}

// LineageBasis says how a document's identity was established (documents.lineage_basis).
type LineageBasis string

// The lineage bases.
const (
	LineageGit       LineageBasis = "git"
	LineageHeuristic LineageBasis = "heuristic"
	LineageUser      LineageBasis = "user"
)

// Valid reports whether b is a known basis.
func (b LineageBasis) Valid() bool {
	return b == LineageGit || b == LineageHeuristic || b == LineageUser
}

// PathVia says how a document came to a path (document_paths.via).
type PathVia string

// The ways a document reaches a path.
const (
	ViaAdd              PathVia = "add"
	ViaGitRename        PathVia = "git_rename"
	ViaLineageHeuristic PathVia = "lineage_heuristic"
	ViaUserLink         PathVia = "user_link"
)

// Valid reports whether v is a known way.
func (v PathVia) Valid() bool {
	switch v {
	case ViaAdd, ViaGitRename, ViaLineageHeuristic, ViaUserLink:
		return true
	default:
		return false
	}
}

// DocumentPath is one path a document has had. From is the commit that gave it the path (required: the schema keys
// a path by it, so an uncommitted document has no stored paths and lives at its origin path) and To the commit that
// took it away; a zero To means the path is current.
type DocumentPath struct {
	Path     core.RepoPath
	From, To core.ObjectID
	Via      PathVia
	// Similarity is the lineage similarity of a rename; nil if none.
	Similarity *float64
}

// DocumentRecord is a document with its paths. Times are stored in whole seconds (git's precision).
type DocumentRecord struct {
	UID core.DocUID
	// Origin is the commit that added the document; zero for a provisional document.
	Origin     core.ObjectID
	OriginPath core.RepoPath
	AdapterID  string
	// Basis defaults to LineageGit when empty.
	Basis LineageBasis
	// Created is zero if unknown.
	Created        time.Time
	CreatedByAgent agentkind.Kind
	Paths          []DocumentPath
}

// RevisionChange says what a commit did to a document (revisions.change).
type RevisionChange string

// The revision changes.
const (
	RevisionAdded    RevisionChange = "added"
	RevisionModified RevisionChange = "modified"
	RevisionRenamed  RevisionChange = "renamed"
	RevisionDeleted  RevisionChange = "deleted"
	RevisionRestored RevisionChange = "restored"
)

// Valid reports whether c is a known change.
func (c RevisionChange) Valid() bool {
	switch c {
	case RevisionAdded, RevisionModified, RevisionRenamed, RevisionDeleted, RevisionRestored:
		return true
	default:
		return false
	}
}

// BurstID names a burst without a database id (S8): the smallest member key, "<doc uid>@<commit oid>" in byte
// order. It is stable while that member stays in the burst.
type BurstID string

// RevisionRecord is one revision of a document: what a commit did to it. The counts are nil until a diff has
// filled them.
type RevisionRecord struct {
	Doc    core.DocUID
	Commit core.ObjectID
	// CommitTime is the commit's committer time. It is set on read and ignored on write.
	CommitTime  time.Time
	Path        core.RepoPath
	OldPath     core.RepoPath // zero unless renamed
	Change      RevisionChange
	Content     core.ContentOID // zero for a deletion
	PrevContent core.ContentOID // zero for an addition

	LinesAdded, LinesDeleted                         *int
	SectionsAdded, SectionsModified, SectionsRemoved *int
	ClaimsChanged, TasksCompleted                    *int
	// Burst is the burst the revision belongs to. It is set on read; write it with ReplaceBursts.
	Burst BurstID
}

// BurstMember is one revision of a burst.
type BurstMember struct {
	Doc    core.DocUID
	Commit core.ObjectID
}

// BurstRecord is a run of document revisions by one agent on one branch. Times are stored in whole seconds.
type BurstRecord struct {
	// ID is set on read and ignored on write.
	ID             BurstID
	Started, Ended time.Time
	AgentKind      agentkind.Kind
	Branch         string
	Members        []BurstMember
}

// Intent-engine columns of a snapshot document (M4 owns them).
const (
	DefaultIntent         = "other"
	DefaultIntentBasis    = "structure"
	DefaultLifecycleBase  = "active"
	DefaultLifecycleBasis = "unclassified"
	DefaultStance         = "current"
)

// Divergence says how a snapshot's document differs from the default snapshot's.
type Divergence string

// The divergences.
const (
	DivergeNone     Divergence = ""
	DivergeSame     Divergence = "same"
	DivergeAdded    Divergence = "added"
	DivergeModified Divergence = "modified"
	DivergeMissing  Divergence = "missing"
)

// Valid reports whether d is a known divergence or none.
func (d Divergence) Valid() bool {
	switch d {
	case DivergeNone, DivergeSame, DivergeAdded, DivergeModified, DivergeMissing:
		return true
	default:
		return false
	}
}

// SnapshotDocumentRecord is a document as one snapshot shows it. The intent group (Intent, IntentConfidence,
// IntentBasis), the lifecycle group (LifecycleBase, LifecycleBaseBasis) and Stance belong to the M4 intent engine:
// a write that leaves a group empty (Intent "", LifecycleBase "", Stance "") keeps the stored values, and a new row
// gets DefaultIntent with confidence 0 and DefaultIntentBasis, DefaultLifecycleBase with DefaultLifecycleBasis and
// DefaultStance. A read returns what is stored.
type SnapshotDocumentRecord struct {
	Doc     core.DocUID
	Path    core.RepoPath
	Content core.ContentOID
	// Status is FileClean, FileModified or FileUntracked.
	Status FileStatus
	// LastChanged is the commit that last changed the document in the snapshot; zero if none.
	LastChanged        core.ObjectID
	Intent             string
	IntentConfidence   float64
	IntentBasis        string
	Stance             string
	LifecycleBase      string
	LifecycleBaseBasis string
	// Diverges is DivergeNone for the default snapshot.
	Diverges Divergence
}

// SnapshotDivergence is the number of documents of a snapshot that are added, modified or missing against the
// default snapshot.
type SnapshotDivergence struct {
	Key                      SnapshotKey
	Added, Modified, Missing int
}

// LineageEdgeType is the relationship type of a lineage edge.
type LineageEdgeType string

// The lineage edge types. The edge goes from the newer document (the copy, the renamed document) to the older one.
const (
	EdgeDerivedFrom LineageEdgeType = "DERIVED_FROM"
	EdgeRenamedFrom LineageEdgeType = "RENAMED_FROM"
)

// EdgeTier is the evidence tier of an edge: git's own report is direct, the heuristic structural.
type EdgeTier string

// The tiers lineage uses.
const (
	TierDirect     EdgeTier = "direct"
	TierStructural EdgeTier = "structural"
)

// LineageEdge is one lineage relationship between two documents.
type LineageEdge struct {
	Type       LineageEdgeType
	Src, Dst   core.DocUID
	Tier       EdgeTier
	Confidence float64 // 0..1: 1 for a git rename or copy, the similarity for the heuristic
}
