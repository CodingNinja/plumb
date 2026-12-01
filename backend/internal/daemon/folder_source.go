package daemon

import (
	"context"
	"iter"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/git/reposource/plain"
	"plumb.app/backend/internal/store"
)

// folderSource is a plain folder's source as the rest of Plumb reads it. A folder has no object store, but every
// reader asks the source for a content's bytes with ReadBlob (the snapshot's file rows carry the content oid), so
// the oid is answered from the file that holds it: the index says which path that is, the folder gives its bytes, and
// they count only when they still hash to the oid (a file edited since it was indexed is unavailable, as a blob a
// repository no longer has would be). A snapshot of kind folder has an empty name, which stands for the folder itself.
type folderSource struct {
	repo.Full
	root  string
	index func() store.IndexReader
}

func (f *folderSource) folder(worktree string) string {
	if worktree == "" {
		return f.root
	}
	return worktree
}

// ReadBlob implements repo.Source.
func (f *folderSource) ReadBlob(ctx context.Context, oid core.ContentOID) (repo.Blob, repo.Availability, error) {
	homes, err := f.index().HomeFiles(ctx, []core.ContentOID{oid})
	if err != nil {
		return repo.Blob{}, "", err
	}
	home, ok := homes[oid]
	if !ok {
		return repo.Blob{}, repo.BlobUnavailable, nil
	}
	data, avail, err := f.Full.ReadFile(ctx, f.root, home.Path)
	if err != nil {
		return repo.Blob{}, "", err
	}
	if avail != repo.Present {
		return repo.Blob{}, avail, nil
	}
	if plain.BlobOID(data) != oid {
		return repo.Blob{}, repo.BlobUnavailable, nil
	}
	return repo.Blob{OID: oid, Size: int64(len(data)), Data: data}, repo.Present, nil
}

// ReadFile implements repo.Source.
func (f *folderSource) ReadFile(ctx context.Context, worktree string, path core.RepoPath) ([]byte, repo.Availability, error) {
	return f.Full.ReadFile(ctx, f.folder(worktree), path)
}

// Status implements repo.Source.
func (f *folderSource) Status(ctx context.Context, worktree string) iter.Seq2[repo.StatusEntry, error] {
	return f.Full.Status(ctx, f.folder(worktree))
}
