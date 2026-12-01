package reposource

import (
	"context"
	"errors"
	"maps"
	"slices"
	"sync"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/git/topology"
)

// full is a local Source with the ancestry and ignore extensions of repo.Full (S27). Each worktree gets one
// long-lived ignore oracle, opened on first use and closed by Close.
type full struct {
	*local
	merge topology.MergeChecker

	mu      sync.Mutex
	oracles map[string]*topology.IgnoreOracle
	closed  bool
}

var _ repo.Full = (*full)(nil)

// OpenFull is Open plus the ancestry and ignore extensions. Close ends the cat-file sessions and every ignore
// oracle; later calls fail with ErrClosed.
func OpenFull(ctx context.Context, deps Deps) (repo.Full, error) { //nolint:gocritic // hugeParam: built once per repository.
	src, err := Open(ctx, deps)
	if err != nil {
		return nil, err
	}
	l, ok := src.(*local)
	if !ok {
		return nil, errors.New("reposource: unexpected source type")
	}
	return &full{
		local:   l,
		merge:   topology.MergeChecker{Runner: l.runner, Worktree: l.facts.WorktreeRoot},
		oracles: map[string]*topology.IgnoreOracle{},
	}, nil
}

// MergeBase returns the best common ancestor of a and b; ok is false when they share no history.
func (f *full) MergeBase(ctx context.Context, a, b core.ObjectID) (core.ObjectID, bool, error) {
	if err := f.check(); err != nil {
		return core.ObjectID{}, false, err
	}
	return f.merge.MergeBase(ctx, a, b)
}

// IsAncestor reports whether ancestor is reachable from descendant (a commit is its own ancestor).
func (f *full) IsAncestor(ctx context.Context, ancestor, descendant core.ObjectID) (bool, error) {
	if err := f.check(); err != nil {
		return false, err
	}
	return f.merge.IsAncestor(ctx, ancestor, descendant)
}

// AheadBehind counts the commits reachable from tip but not base (ahead) and from base but not tip (behind).
// rev-list --left-right prints the left side (base) first, so the counts are swapped here.
func (f *full) AheadBehind(ctx context.Context, base, tip core.ObjectID) (ahead, behind int, err error) {
	if err := f.check(); err != nil {
		return 0, 0, err
	}
	baseOnly, tipOnly, err := f.merge.LeftRight(ctx, base, tip)
	if err != nil {
		return 0, 0, err
	}
	return tipOnly, baseOnly, nil
}

// Ignored answers, for each path, whether git ignores it in the worktree at the absolute path worktree, which must
// be a worktree of this repository.
func (f *full) Ignored(ctx context.Context, worktree string, paths []core.RepoPath) ([]bool, error) {
	if err := f.check(); err != nil {
		return nil, err
	}
	if err := f.requireWorktree(ctx, worktree); err != nil {
		return nil, err
	}
	oracle, err := f.oracle(worktree)
	if err != nil {
		return nil, err
	}
	return oracle.Ignored(ctx, paths)
}

// oracle returns the worktree's ignore oracle, creating it on first use. It starts no git process itself.
func (f *full) oracle(worktree string) (*topology.IgnoreOracle, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		return nil, ErrClosed
	}
	o, ok := f.oracles[worktree]
	if !ok {
		o = topology.NewIgnoreOracle(f.runner, worktree)
		f.oracles[worktree] = o
	}
	return o, nil
}

// Close ends every ignore oracle, then the cat-file sessions. Safe to call more than once.
func (f *full) Close() error {
	f.mu.Lock()
	f.closed = true
	oracles := f.oracles
	f.oracles = map[string]*topology.IgnoreOracle{}
	f.mu.Unlock()
	var errs []error
	for _, dir := range slices.Sorted(maps.Keys(oracles)) {
		errs = append(errs, oracles[dir].Close())
	}
	errs = append(errs, f.local.Close())
	return errors.Join(errs...)
}
