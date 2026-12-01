package repo

import (
	"context"
	"io"

	"plumb.app/backend/internal/core"
)

// Ancestry answers commit-graph questions (§10.2 MergeChecker: `git merge-base`, `merge-base --is-ancestor`,
// `rev-list --count --left-right`). It extends Source under the same S27 rules:
//   - It never fetches: in a shallow or partial clone it answers from the objects present; a commit missing locally
//     is an error, never a download.
//   - It never writes: not to the worktree, the git dir or the object store.
//   - Every call is bounded: one answer per call, no listing.
type Ancestry interface {
	// MergeBase returns the best common ancestor of a and b. ok is false when they share no history (or the shared
	// history is cut off by a shallow boundary); that is not an error.
	MergeBase(ctx context.Context, a, b core.ObjectID) (base core.ObjectID, ok bool, err error)
	// IsAncestor reports whether ancestor is reachable from descendant (a commit is its own ancestor).
	IsAncestor(ctx context.Context, ancestor, descendant core.ObjectID) (bool, error)
	// AheadBehind counts the commits reachable from tip but not base (ahead) and from base but not tip (behind).
	AheadBehind(ctx context.Context, base, tip core.ObjectID) (ahead, behind int, err error)
}

// IgnoreOracle answers whether worktree paths are ignored by git's exclude rules (§10.2 IgnoreOracle:
// `git check-ignore --stdin -z -v -n`, long-lived). It extends Source under the same S27 rules: it never fetches,
// never writes, and never opens the files it is asked about.
type IgnoreOracle interface {
	// Ignored answers for each path, in order, whether it is ignored in the worktree at the given absolute path (one
	// of Source.Worktrees). The result has len(paths) elements. Callers pass bounded batches (S10), not whole trees.
	Ignored(ctx context.Context, worktree string, paths []core.RepoPath) ([]bool, error)
}

// Full is everything the indexer reads from one repository: Source plus the ancestry and ignore extensions. Close
// stops the long-lived git processes behind it. Ancestry and IgnoreOracle are separate interfaces so an
// implementation of Source alone keeps compiling; git/reposource implements Full (m3b-15).
type Full interface {
	Source
	Ancestry
	IgnoreOracle
	io.Closer
}
