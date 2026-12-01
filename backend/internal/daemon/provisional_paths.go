package daemon

import (
	"context"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/store"
)

// withProvisionalPaths wraps the document reader the services use so that a provisional (p_) document, which the
// store gives no path row (a path row needs the commit that gave it the path, and an uncommitted file has none), has
// the one path it lives at: where it began. Every service finds a document in a snapshot through its paths, so this
// one place serves them all, for the files of a plain folder and the untracked files of a git worktree alike.
func withProvisionalPaths(r store.DocumentReader) store.DocumentReader {
	return provisionalPaths{DocumentReader: r}
}

type provisionalPaths struct{ store.DocumentReader }

func fill(d *store.DocumentRecord) {
	if len(d.Paths) == 0 && d.UID.Kind() == core.DocProvisional && !d.OriginPath.IsZero() {
		d.Paths = []store.DocumentPath{{Path: d.OriginPath, Via: store.ViaAdd}}
	}
}

func (p provisionalPaths) Documents(ctx context.Context, page store.Page) ([]store.DocumentRecord, store.Cursor, error) {
	docs, next, err := p.DocumentReader.Documents(ctx, page)
	for i := range docs {
		fill(&docs[i])
	}
	return docs, next, err
}

func (p provisionalPaths) Document(ctx context.Context, uid core.DocUID) (store.DocumentRecord, error) {
	d, err := p.DocumentReader.Document(ctx, uid)
	fill(&d)
	return d, err
}

func (p provisionalPaths) Paths(ctx context.Context, uid core.DocUID) ([]store.DocumentPath, error) {
	d, err := p.Document(ctx, uid)
	return d.Paths, err
}
