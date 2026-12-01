package repo

import (
	"context"
	"iter"

	"plumb.app/backend/internal/core"
)

// Source is the only way the indexer and later engines read a repository (S27). One Source serves one repository.
//
// Rules every implementation keeps:
//   - It never fetches: no network access, and in a partial clone a missing object is reported as BlobUnavailable,
//     never lazily downloaded.
//   - It never writes: not to the worktree, not to the git dir (no index refresh, no fsmonitor cookies, no lock
//     files), not to the object store.
//   - It never opens a dataless or placeholder file (APFS dataless, Windows recall-on-data-access): such a file is
//     reported as Dataless without reading it, because reading would download it.
//   - Worktree reads go through os.Root opened read-only on the worktree, so no path can escape it.
//
// Methods that list return an iterator: the caller may stop early, and an implementation streams rather than
// building the whole list (S10). An iterator yields at most one non-nil error, as its last element.
type Source interface {
	// Facts describes the repository as a whole.
	Facts(ctx context.Context) (Facts, error)
	// Worktrees lists the main worktree first, then the linked ones.
	Worktrees(ctx context.Context) ([]Worktree, error)
	// Refs lists branches, remote branches and tags.
	Refs(ctx context.Context) iter.Seq2[Ref, error]
	// Commits walks the commits in r, newest first, with their trailers and L1 agent attribution.
	Commits(ctx context.Context, r Range) iter.Seq2[Commit, error]
	// Diff lists the paths that differ between the trees of base and tip, with rename detection. A zero base means
	// the empty tree.
	Diff(ctx context.Context, base, tip core.ObjectID) iter.Seq2[FileChange, error]
	// Tree lists every entry of commit's tree, recursively.
	Tree(ctx context.Context, commit core.ObjectID) iter.Seq2[TreeEntry, error]
	// Status lists the changed and untracked paths of the worktree at the given absolute path (one of Worktrees).
	Status(ctx context.Context, worktree string) iter.Seq2[StatusEntry, error]
	// ReadBlob returns an object's content, or an Availability other than Present (and a zero Blob) when it cannot be
	// read without fetching. The error is for failures, not for unavailability.
	ReadBlob(ctx context.Context, oid core.ContentOID) (Blob, Availability, error)
	// ReadFile reads a file in a worktree, or reports why it is not readable (Dataless, NotCheckedOut,
	// OfflineVolume) with nil data.
	ReadFile(ctx context.Context, worktree string, path core.RepoPath) ([]byte, Availability, error)
}
