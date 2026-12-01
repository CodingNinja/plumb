package daemon

import (
	"context"
	"fmt"
	"iter"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/service/kit"
)

// offlineSource is the Source of a repository whose source is not open (its folder or volume is missing, or opening
// it failed): every read fails with an error wrapping kit.ErrRepoMissing.
type offlineSource struct {
	id     repo.RepoID
	reason string
}

var _ repo.Full = offlineSource{}

func (o offlineSource) err() error {
	return fmt.Errorf("%w: repository %s is offline (%s)", kit.ErrRepoMissing, o.id, o.reason)
}

func failing[T any](err error) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		var zero T
		yield(zero, err)
	}
}

func (o offlineSource) Facts(context.Context) (repo.Facts, error) { return repo.Facts{}, o.err() }

func (o offlineSource) Worktrees(context.Context) ([]repo.Worktree, error) { return nil, o.err() }

func (o offlineSource) Refs(context.Context) iter.Seq2[repo.Ref, error] {
	return failing[repo.Ref](o.err())
}

func (o offlineSource) Commits(context.Context, repo.Range) iter.Seq2[repo.Commit, error] {
	return failing[repo.Commit](o.err())
}

func (o offlineSource) Diff(context.Context, core.ObjectID, core.ObjectID) iter.Seq2[repo.FileChange, error] {
	return failing[repo.FileChange](o.err())
}

func (o offlineSource) Tree(context.Context, core.ObjectID) iter.Seq2[repo.TreeEntry, error] {
	return failing[repo.TreeEntry](o.err())
}

func (o offlineSource) Status(context.Context, string) iter.Seq2[repo.StatusEntry, error] {
	return failing[repo.StatusEntry](o.err())
}

func (o offlineSource) ReadBlob(context.Context, core.ContentOID) (repo.Blob, repo.Availability, error) {
	return repo.Blob{}, "", o.err()
}

func (o offlineSource) ReadFile(context.Context, string, core.RepoPath) ([]byte, repo.Availability, error) {
	return nil, "", o.err()
}

func (o offlineSource) MergeBase(context.Context, core.ObjectID, core.ObjectID) (core.ObjectID, bool, error) {
	return core.ObjectID{}, false, o.err()
}

func (o offlineSource) IsAncestor(context.Context, core.ObjectID, core.ObjectID) (bool, error) {
	return false, o.err()
}

func (o offlineSource) AheadBehind(context.Context, core.ObjectID, core.ObjectID) (ahead, behind int, err error) {
	return 0, 0, o.err()
}

func (o offlineSource) Ignored(context.Context, string, []core.RepoPath) ([]bool, error) {
	return nil, o.err()
}

func (offlineSource) Close() error { return nil }
