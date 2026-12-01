package history

import (
	"context"
	"iter"

	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/git/contract"
)

// TreeDiffer runs `git diff-tree -r -z --raw -M50% <base> <tip>`. Line counts are never computed (LinesAdded and
// LinesDeleted are nil). With the partial-clone flag the command is --no-renames: rename detection reads blobs,
// which a partial clone may not have and which git 2.40 would fetch lazily (V49); a move then shows as a delete
// plus an add.
type TreeDiffer struct {
	runner   contract.Runner
	worktree string
	treeOnly bool
}

// NewTreeDiffer returns a differ for the repository at worktree (an absolute path).
func NewTreeDiffer(runner contract.Runner, worktree string, partialClone bool) *TreeDiffer {
	return &TreeDiffer{runner: runner, worktree: worktree, treeOnly: partialClone}
}

// Changes yields the changes from base to tip, which are commits or trees. Pass the merge base as base to see what
// a branch changed. The output is parsed completely before the first change is yielded, so a malformed or
// truncated output yields only the error.
func (t *TreeDiffer) Changes(ctx context.Context, base, tip string) iter.Seq2[repo.FileChange, error] {
	return func(yield func(repo.FileChange, error) bool) {
		args := []string{"diff-tree", "-r", "-z", "--raw", "--no-abbrev", "--no-ext-diff", "--no-textconv"}
		if t.treeOnly {
			args = append(args, "--no-renames")
		} else {
			args = append(args, "-M50%")
		}
		args = append(args, base, tip)
		section := newDiffSection("diff-tree")
		for record, err := range t.runner.Records(ctx, contract.Invocation{Worktree: t.worktree, Args: args, Lane: contract.P3}, 0) {
			if err != nil {
				yield(repo.FileChange{}, err)
				return
			}
			if err := section.push(record); err != nil {
				yield(repo.FileChange{}, err)
				return
			}
		}
		files, err := section.finished()
		if err != nil {
			yield(repo.FileChange{}, err)
			return
		}
		for _, f := range files {
			if !yield(f, nil) {
				return
			}
		}
	}
}

// Diff collects Changes.
func (t *TreeDiffer) Diff(ctx context.Context, base, tip string) ([]repo.FileChange, error) {
	var all []repo.FileChange
	for f, err := range t.Changes(ctx, base, tip) {
		if err != nil {
			return nil, err
		}
		all = append(all, f)
	}
	return all, nil
}
