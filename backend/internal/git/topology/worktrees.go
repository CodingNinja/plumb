package topology

import (
	"bytes"
	"context"
	"fmt"
	"strings"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/git/contract"
)

// WorktreeReader lists a repository's worktrees.
type WorktreeReader struct {
	Runner   contract.Runner
	Worktree string // absolute path of any worktree, or of a bare repository
}

// List returns the worktrees in git's order; the first is the main one (a bare repository's first entry is the
// bare directory itself). Paths are the ones git reports.
func (r WorktreeReader) List(ctx context.Context) ([]repo.Worktree, error) {
	out, err := r.Runner.Run(ctx, contract.Invocation{
		Worktree: r.Worktree,
		Args:     []string{"worktree", "list", "--porcelain", "-z"},
	})
	if err != nil {
		return nil, err
	}
	return parseWorktrees(out.Stdout)
}

// parseWorktrees reads the -z porcelain: NUL-terminated "key value" fields, an empty field ends an entry.
func parseWorktrees(data []byte) ([]repo.Worktree, error) {
	var (
		list []repo.Worktree
		cur  *repo.Worktree
	)
	for field := range bytes.SplitSeq(data, []byte{0}) {
		if len(field) == 0 {
			cur = nil
			continue
		}
		key, value, _ := strings.Cut(string(field), " ")
		if key == "worktree" {
			list = append(list, repo.Worktree{Path: value, Main: len(list) == 0})
			cur = &list[len(list)-1]
			continue
		}
		if cur == nil {
			return nil, fmt.Errorf("topology: worktree field %q outside an entry", field)
		}
		if err := applyWorktreeField(cur, key, value); err != nil {
			return nil, err
		}
	}
	return list, nil
}

func applyWorktreeField(w *repo.Worktree, key, value string) error {
	switch key {
	case "HEAD":
		if strings.Trim(value, "0") == "" {
			return nil // unborn branch: no commit yet
		}
		oid, err := core.ParseObjectID(value)
		if err != nil {
			return fmt.Errorf("topology: worktree %s: %w", w.Path, err)
		}
		w.Head = oid
	case "branch":
		w.Branch = value
	case "bare":
		w.Bare = true
	case "detached":
		w.Detached = true
	case "locked":
		w.Locked = true
	case "prunable":
		w.Prunable = true
	}
	return nil
}
