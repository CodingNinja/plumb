package store

import (
	"context"
	"iter"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/change"
	"plumb.app/backend/internal/core/repo"
)

// IndexUnitRows is the most rows a backend writes in one step of a bulk write (AM1 §12 S10, S31): a Put call
// consumes its input in groups of at most this many rows, so memory stays bounded however large the input is. A
// caller that wants the lane free between groups calls Update once per group of this size.
const IndexUnitRows = 500

// IndexWriter writes one repository's index (the git topology tables of §9.2). One writer serves one repository's
// index lane (S31); it follows the unit-of-work contract of this package: an Update is atomic and every mutation
// appends its change-feed rows in the same unit (S4).
type IndexWriter interface {
	// Update runs fn, which records writes on the IndexTx, and then applies them. If fn returns an error, nothing
	// is written. Atomicity holds only up to IndexUnitRows rows: a larger write is not all-or-nothing, and callers
	// must not assume it is; a re-run completes an interrupted write. The writes are applied in order in units of at most IndexUnitRows rows, each one atomic with its
	// change-feed rows (S4) and applied on the repository's writer lane (S31): a write of up to IndexUnitRows rows
	// is one unit and so all or nothing; a larger one can stop between units (a failure or the caller's context
	// ending), leaving the earlier units applied and the rest not, never half a unit. Every write is idempotent,
	// so the caller completes an interrupted one by running it again. Iterators passed to the IndexTx are read after
	// fn returns, while Update runs, and must stay valid until it returns.
	Update(ctx context.Context, fn func(IndexTx) error) error
}

// IndexTx is the write handle of one IndexWriter.Update. It is valid only until fn returns. Every mutating method
// is idempotent: running it again with the same input changes no row count and no stored identity. Feed entities:
// "repository" (entity id the repository id), "worktree" (its path), "ref" (its full name), "commit" (its oid) and
// "snapshot" (its SnapshotKey.ViewID()). View id is "primary" for the default snapshot's changes and for
// everything that is not about a snapshot.
type IndexTx interface {
	// UpsertRepository writes the repository row's git facts, volume kind and watch mode. It keeps the
	// generation, checkpoint and reconcile time of an existing row.
	UpsertRepository(facts repo.Facts, volume repo.VolumeKind, watch repo.WatchMode) error
	// ReplaceWorktrees makes the stored worktrees exactly ws: new paths are added, known ones updated in place,
	// and the rest deleted (with their worktree snapshots). A bare entry keeps no head, so it reads back with an
	// empty head and branch.
	ReplaceWorktrees(ws []repo.Worktree) error
	// UpsertRefs adds or updates refs by full name. It keeps a ref's tracking state.
	UpsertRefs(refs []repo.Ref) error
	// DeleteRefs removes refs by full name; names that are not stored are ignored.
	DeleteRefs(names []string) error
	// PutCommits adds or updates commits and replaces each commit's file changes. A stored commit becomes
	// reachable again. The input is consumed in groups of IndexUnitRows.
	PutCommits(commits iter.Seq[CommitRecord]) error
	// MarkUnreachable flags stored commits as no longer reachable from any ref (a force-push or a deleted
	// branch); unknown oids are ignored. The rows stay, so history Plumb has seen is never lost.
	MarkUnreachable(oids iter.Seq[core.ObjectID]) error
	// UpsertSnapshot adds or updates the snapshot named by s.Key. Making a snapshot the default demotes the
	// previous default. A tip, merge base or base that is not stored fails with ErrNotFound.
	UpsertSnapshot(s Snapshot) error
	// PutSnapshotFiles adds or updates files of a stored snapshot by path, consuming the input in groups of
	// IndexUnitRows. Other files of the snapshot are left alone.
	PutSnapshotFiles(key SnapshotKey, files iter.Seq[SnapshotFile]) error
	// DeleteSnapshotFiles removes files of a stored snapshot by path.
	DeleteSnapshotFiles(key SnapshotKey, paths iter.Seq[core.RepoPath]) error
	// RecordCheckpoint stores the point the repository's watcher resumes from (event id and per-root volume
	// identities, §10.1).
	RecordCheckpoint(cp change.Checkpoint) error
	// UpdateRootPath moves the repository: it sets root_path and the main worktree's path and changes nothing
	// else (no commit, ref or snapshot row).
	UpdateRootPath(newRoot string) error
	// BumpGeneration adds one to the repository row's generation: the pipeline's publish (§8.6 S7), after every step
	// of a run succeeded. Unlike the other methods it is not idempotent: each call is one publish. A missing
	// repository row fails with ErrNotFound.
	BumpGeneration() error
}

// IndexReader reads one repository's index. Every list method takes a Page (S9, S10) and returns the cursor of the
// next page, empty after the last. A cursor encodes the last sort key, never a row id (S8), and belongs to the list
// that issued it: any other use fails with ErrInvalidCursor.
type IndexReader interface {
	// Repository returns the repository row, or ErrNotFound before UpsertRepository.
	Repository(ctx context.Context) (RepositoryRecord, error)
	// Worktrees lists worktrees ordered by path.
	Worktrees(ctx context.Context, page Page) ([]repo.Worktree, Cursor, error)
	// Refs lists refs ordered by full name.
	Refs(ctx context.Context, page Page) ([]repo.Ref, Cursor, error)
	// Commits lists reachable commits, newest first (committer time, then oid, both descending), without their
	// file changes.
	Commits(ctx context.Context, page Page) ([]StoredCommit, Cursor, error)
	// Commit returns one commit (reachable or not) by oid, or ErrNotFound.
	Commit(ctx context.Context, oid core.ObjectID) (StoredCommit, error)
	// CommitFiles lists a commit's file changes ordered by path; ErrNotFound for an unknown commit.
	CommitFiles(ctx context.Context, oid core.ObjectID, page Page) ([]CommitFile, Cursor, error)
	// Snapshots lists snapshots ordered by kind, then by name.
	Snapshots(ctx context.Context, page Page) ([]Snapshot, Cursor, error)
	// SnapshotFiles lists a snapshot's files ordered by path; ErrNotFound for an unknown snapshot.
	SnapshotFiles(ctx context.Context, key SnapshotKey, page Page) ([]SnapshotFile, Cursor, error)
	// HomeFiles returns, for each of oids that some snapshot file holds, the file that decides how the content is
	// extracted (one adapter per content): the smallest path holding the blob in the default snapshot, else the
	// smallest path holding it in any other snapshot (decisions/m3b-27-path-independent-content.md). Tombstones
	// hold no blob; oids no snapshot holds are absent.
	HomeFiles(ctx context.Context, oids []core.ContentOID) (map[core.ContentOID]SnapshotFile, error)
	// Checkpoint returns the stored watcher checkpoint; ok is false if none was recorded.
	Checkpoint(ctx context.Context) (cp change.Checkpoint, ok bool, err error)
	// Counts returns the number of stored rows per kind.
	Counts(ctx context.Context) (IndexCounts, error)
}

// RepositoryRecord is the repository row.
type RepositoryRecord struct {
	ID     repo.RepoID
	Facts  repo.Facts
	Volume repo.VolumeKind
	Watch  repo.WatchMode
	// Generation counts publishes; the index starts at 0.
	Generation int64
	// WasShallow is true once the repository has been unshallowed (§10.2).
	WasShallow bool
}

// FileKind classifies a file by its role (commit_files.file_kind, snapshot_files.file_kind).
type FileKind string

// The file kinds.
const (
	FileKnowledge FileKind = "knowledge"
	FileSource    FileKind = "source"
	FileConfig    FileKind = "config"
	FileManifest  FileKind = "manifest"
	FileTest      FileKind = "test"
	FileAsset     FileKind = "asset"
	FileOther     FileKind = "other"
)

// Valid reports whether k is a known file kind.
func (k FileKind) Valid() bool {
	switch k {
	case FileKnowledge, FileSource, FileConfig, FileManifest, FileTest, FileAsset, FileOther:
		return true
	default:
		return false
	}
}

// CommitFile is one file change of a commit with its classification.
type CommitFile struct {
	repo.FileChange
	Kind FileKind
}

// CommitRecord is a commit with its file changes, as PutCommits takes it.
type CommitRecord struct {
	Commit repo.Commit
	Files  []CommitFile
}

// StoredCommit is a commit as the index keeps it.
type StoredCommit struct {
	Commit repo.Commit
	// Reachable is false after MarkUnreachable until the commit is put again.
	Reachable bool
	// TouchesKnowledge is true if any file change has kind FileKnowledge.
	TouchesKnowledge bool
	// FileCount is the number of stored file changes.
	FileCount int
}

// SnapshotKind says what a snapshot shows.
type SnapshotKind string

// The snapshot kinds (§10.2).
const (
	SnapshotBranch   SnapshotKind = "branch"
	SnapshotWorktree SnapshotKind = "worktree"
	SnapshotCommit   SnapshotKind = "commit"
	SnapshotFolder   SnapshotKind = "folder"
)

// Valid reports whether k is a known snapshot kind.
func (k SnapshotKind) Valid() bool {
	switch k {
	case SnapshotBranch, SnapshotWorktree, SnapshotCommit, SnapshotFolder:
		return true
	default:
		return false
	}
}

// SnapshotState is where a snapshot is in its life.
type SnapshotState string

// The snapshot states.
const (
	SnapshotPending  SnapshotState = "pending"
	SnapshotIndexing SnapshotState = "indexing"
	SnapshotReady    SnapshotState = "ready"
	SnapshotStale    SnapshotState = "stale"
	SnapshotEvicted  SnapshotState = "evicted"
)

// Valid reports whether s is a known state.
func (s SnapshotState) Valid() bool {
	switch s {
	case SnapshotPending, SnapshotIndexing, SnapshotReady, SnapshotStale, SnapshotEvicted:
		return true
	default:
		return false
	}
}

// SnapshotKey names a snapshot without a database id (S8): the kind plus what it follows. Name is the full ref name
// of a branch snapshot, the worktree path of a worktree snapshot, the commit oid of a commit snapshot and empty for
// the folder snapshot of a plain folder. A snapshot's key does not change when it becomes or stops being the default.
type SnapshotKey struct {
	Kind SnapshotKind
	Name string
}

// ViewID returns the change-feed view the snapshot's changes belong to when it is not the default: "branch:<ref>",
// "worktree:<path>" or "commit:<oid>"; the folder snapshot is "primary".
func (k SnapshotKey) ViewID() string {
	if k.Kind == SnapshotFolder {
		return "primary"
	}
	return string(k.Kind) + ":" + k.Name
}

// Snapshot is one snapshot row (§10.2).
type Snapshot struct {
	Key SnapshotKey
	// Tip is the commit the snapshot shows; zero for a folder.
	Tip core.ObjectID
	// Base is the snapshot this one overlays; nil for a full snapshot.
	Base *SnapshotKey
	// MergeBase is the merge base with the default ref; zero if unknown.
	MergeBase           core.ObjectID
	IncludesUncommitted bool
	// Default marks the one default snapshot of the repository (feed view "primary").
	Default               bool
	MergedIntoDefault     bool
	Ahead, Behind         *int // commits ahead of and behind the default ref; nil if unknown
	State                 SnapshotState
	Generation            int64
	LastUsedAt, IndexedAt time.Time // zero if never
}

// FileStatus is a snapshot file's state against its snapshot's tip.
type FileStatus string

// The snapshot file statuses.
const (
	FileClean     FileStatus = "clean"
	FileModified  FileStatus = "modified"
	FileUntracked FileStatus = "untracked"
	FileTombstone FileStatus = "tombstone" // an overlay's deletion; has no content
)

// Valid reports whether s is a known status.
func (s FileStatus) Valid() bool {
	switch s {
	case FileClean, FileModified, FileUntracked, FileTombstone:
		return true
	default:
		return false
	}
}

// SnapshotFile is one file of a snapshot.
type SnapshotFile struct {
	Path core.RepoPath
	// Content is the blob id; zero for a tombstone or a file whose blob is not known.
	Content core.ContentOID
	Status  FileStatus
	Kind    FileKind
	// Language and Adapter are empty if not classified.
	Language, Adapter string
	// Size is the content size in bytes; nil if unknown.
	Size *int64
	// IgnoredUntracked marks a file that exists only on disk and is ignored by git: knowledge at risk.
	IgnoredUntracked bool
	// Availability says whether the content can be read without side effects (§10.17).
	Availability repo.Availability
}

// IndexCounts is the number of stored rows per kind.
type IndexCounts struct {
	Worktrees, Refs, Commits, CommitFiles, Snapshots, SnapshotFiles int64
}
