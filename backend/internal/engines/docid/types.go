package docid

import (
	"errors"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/agentkind"
	"plumb.app/backend/internal/engines/lineage"
)

// ErrInput reports an input the engine cannot reconcile (a change at a path that has no document, a broken
// first-parent chain, a lineage link that matches no change, a missing first own commit). Errors wrap it.
var ErrInput = errors.New("docid: inconsistent input")

// Change is one knowledge-file change of a default-chain commit against its FIRST parent (or against the empty
// tree for a parentless commit and the shallow boundary). LinesKnown says whether the line counts were computed.
type Change struct {
	lineage.Change

	LinesAdded, LinesDeleted int
	LinesKnown               bool
}

// Commit is one commit of the default branch's first-parent chain.
type Commit struct {
	OID     string
	Parents []string // Parents[0] is the first parent; empty for a root or the shallow boundary
	// CommitterTime and AuthorTime are git times in Unix seconds.
	CommitterTime, AuthorTime int64
	AuthorEmail               string
	Agent                     agentkind.Kind // "" for a human commit
	Changes                   []Change
}

// SnapshotKind says what a non-default snapshot is.
type SnapshotKind string

// Snapshot kinds.
const (
	KindBranch   SnapshotKind = "branch"
	KindWorktree SnapshotKind = "worktree"
)

// SnapChange is one knowledge-file change of a snapshot. In Snapshot.Committed it is the snapshot's HEAD tree
// against the default tip; in Snapshot.Uncommitted it is the worktree against its HEAD.
type SnapChange struct {
	lineage.Change

	// LastChanged is the newest commit on the snapshot that changed the path (Committed only).
	LastChanged string
	// FirstSeen is when the caller first saw an uncommitted new path, Unix milliseconds (Uncommitted adds only).
	FirstSeen int64
}

// Snapshot is a non-default snapshot laid over the default tip.
type Snapshot struct {
	Key  string
	Kind SnapshotKind
	// FirstOwnCommit is the oldest commit of merge-base..tip along the first parent; empty for a worktree on the
	// default branch. A worktree checked out on a branch passes the branch's first own commit.
	FirstOwnCommit string
	Committed      []SnapChange
	Uncommitted    []SnapChange // worktrees only
}

// Input is everything Build needs. Chain runs oldest to newest; Lineage is lineage.Detect over the same chain.
type Input struct {
	RepoID     string // as stored in repositories.id
	Chain      []Commit
	Shallow    bool
	Boundaries []string // the shallow boundary commits (.git/shallow)
	Lineage    lineage.Result
	Snapshots  []Snapshot
}

// Basis is documents.lineage_basis.
type Basis string

// Lineage bases.
const (
	BasisGit       Basis = "git"
	BasisHeuristic Basis = "heuristic"
)

// Document is one documents row. OriginCommit is empty for b_ and p_ docs. CreatedTime is the origin commit's
// author time (s) for d_ docs, first_seen / 1000 for p_ docs and 0 (unknown) for b_ docs.
type Document struct {
	UID           core.DocUID
	OriginCommit  string
	OriginPath    string
	Basis         Basis
	CreatedTime   int64
	CreatedAgent  agentkind.Kind
	ShallowOrigin bool // the origin is the shallow boundary (re-attachment reason unshallow)
}

// Via is document_paths.via.
type Via string

// Path origins.
const (
	ViaAdd              Via = "add"
	ViaGitRename        Via = "git_rename"
	ViaLineageHeuristic Via = "lineage_heuristic"
)

// DocPath is one document_paths row: the doc lived at Path from FromCommit until ToCommit ("" while it still
// does). Similarity is set for git_rename and lineage_heuristic rows, 0 for add rows (NULL).
type DocPath struct {
	UID        core.DocUID
	Path       string
	FromCommit string
	ToCommit   string
	Via        Via
	Similarity float64
}

// ChangeKind is revisions.change.
type ChangeKind string

// Revision kinds.
const (
	Added    ChangeKind = "added"
	Modified ChangeKind = "modified"
	Renamed  ChangeKind = "renamed"
	Deleted  ChangeKind = "deleted"
	Restored ChangeKind = "restored"
)

// Revision is one revisions row; at most one per (doc, commit).
type Revision struct {
	UID                      core.DocUID
	Commit                   string
	Path, OldPath            string
	Change                   ChangeKind
	Blob, PrevBlob           string
	LinesAdded, LinesDeleted int
	LinesKnown               bool
}

// Derived is a DERIVED_FROM pair: Doc was copied from From. Commit is the copying commit (for a snapshot copy,
// the change's LastChanged); Snapshot is "" on the default chain.
type Derived struct {
	Doc, From core.DocUID
	Commit    string
	Snapshot  string
}

// Status is snapshot_documents.status.
type Status string

// Member statuses.
const (
	StatusClean     Status = "clean"
	StatusModified  Status = "modified"
	StatusUntracked Status = "untracked"
)

// Divergence is snapshot_documents.diverges_from_default.
type Divergence string

// Divergences.
const (
	Same        Divergence = "same"
	DivAdded    Divergence = "added"
	DivModified Divergence = "modified"
	DivMissing  Divergence = "missing"
)

// Member is one document of a snapshot. A default doc the snapshot deleted is listed with Present false,
// Diverges missing and its default path and blob.
type Member struct {
	UID         core.DocUID
	Path        string
	Blob        string
	Present     bool
	Status      Status
	Diverges    Divergence
	LastChanged string // "" for uncommitted docs
}

// SnapshotResult is the membership of one non-default snapshot, sorted by path.
type SnapshotResult struct {
	Key     string
	Kind    SnapshotKind
	Members []Member
	// Err is set when the snapshot's input was inconsistent (an ErrInput error). Members is then empty and the
	// snapshot left no document or DERIVED_FROM pair behind; the default chain and other snapshots are intact.
	Err error
}

// Result is the engine output, every list sorted.
type Result struct {
	Documents []Document // by uid
	Paths     []DocPath  // by uid, then chain order
	Revisions []Revision // by chain order, then uid
	Derived   []Derived  // by doc, from, snapshot
	Default   []Member   // the default tip, by path
	Snapshots []SnapshotResult
}
