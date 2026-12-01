package topology

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/git/contract"
)

// MergeChecker answers how two commits relate.
type MergeChecker struct {
	Runner   contract.Runner
	Worktree string // absolute path of any worktree, or of a bare repository
}

// MergeBase returns the best common ancestor of a and b. ok is false when they share no history.
func (m MergeChecker) MergeBase(ctx context.Context, a, b core.ObjectID) (base core.ObjectID, ok bool, err error) {
	out, err := m.Runner.Run(ctx, contract.Invocation{
		Worktree: m.Worktree,
		Args:     []string{"merge-base", a.String(), b.String()},
	})
	if err != nil {
		if isExit(err, 1) {
			return core.ObjectID{}, false, nil
		}
		return core.ObjectID{}, false, err
	}
	base, err = core.ParseObjectID(strings.TrimSpace(string(out.Stdout)))
	if err != nil {
		return core.ObjectID{}, false, fmt.Errorf("topology: merge-base: %w", err)
	}
	return base, true, nil
}

// IsAncestor reports whether ancestor is reachable from descendant (a commit is its own ancestor). Exit status 1 is
// the answer "no", not a failure.
func (m MergeChecker) IsAncestor(ctx context.Context, ancestor, descendant core.ObjectID) (bool, error) {
	_, err := m.Runner.Run(ctx, contract.Invocation{
		Worktree: m.Worktree,
		Args:     []string{"merge-base", "--is-ancestor", ancestor.String(), descendant.String()},
	})
	if err == nil {
		return true, nil
	}
	if isExit(err, 1) {
		return false, nil
	}
	return false, err
}

// LeftRight counts the commits reachable from a but not b (left) and from b but not a (right).
func (m MergeChecker) LeftRight(ctx context.Context, a, b core.ObjectID) (left, right int, err error) {
	out, err := m.Runner.Run(ctx, contract.Invocation{
		Worktree: m.Worktree,
		Args:     []string{"rev-list", "--count", "--left-right", a.String() + "..." + b.String()},
	})
	if err != nil {
		return 0, 0, err
	}
	l, r, found := strings.Cut(strings.TrimSpace(string(out.Stdout)), "\t")
	if !found {
		return 0, 0, fmt.Errorf("topology: rev-list --count output %q", out.Stdout)
	}
	if left, err = strconv.Atoi(l); err != nil {
		return 0, 0, fmt.Errorf("topology: rev-list --count: %w", err)
	}
	if right, err = strconv.Atoi(r); err != nil {
		return 0, 0, fmt.Errorf("topology: rev-list --count: %w", err)
	}
	return left, right, nil
}

func isExit(err error, code int) bool {
	var exit *contract.ExitError
	return errors.As(err, &exit) && exit.Code == code
}
