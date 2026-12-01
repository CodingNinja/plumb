// Package render serves the reader's content: documents.render (the document's render tree, paged), documents.source
// (the raw file's lines, paged) and code.peek (lines of a file or of a named symbol), APP_DESIGN §4.5.9, §10.3.
//
// The bytes come from the repository source (kit.Repo.Source): the committed blob, or for a worktree snapshot the
// file as it is on disk when the blob is not in Git. A dataless or offline file, or a blob a partial clone never
// fetched, answers blob_unavailable; nothing is ever fetched. The render tree is built by markdown/render over a
// fresh parse of those bytes, with every link resolved from the resolutions the index stored for the snapshot. The
// built tree is cached in memory only, keyed by content, renderer version, snapshot view and generation, bounded
// by entries and bytes (decisions/mp-08-render-cache.md); nothing is persisted.
package render

import (
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
)

const version = "1"

// Page sizes (S10): the protocol's own limits are above the store's page cap, so the ops clamp them themselves.
const (
	renderDefault, renderMax = 400, 2000
	sourceDefault, sourceMax = 2000, 10000
	// pageBytes caps the encoded size of one page of blocks or lines; a page always holds at least one item.
	pageBytes = 768 << 10
	// sourceOnlyBytes is the size above which a document is read in Source mode only.
	sourceOnlyBytes = 2 << 20
	// peekMaxLines is the most lines code.peek returns (the protocol's CodeLines limit).
	peekMaxLines = 400
	// peekDefaultLines is the window of a path peek without a line range.
	peekDefaultLines = 40
)

// Contributions are the constructors service.Register takes: the three ops, sharing one render cache.
func Contributions() []func() kit.Contribution {
	cache := newCache(maxEntries, maxCacheBytes)
	return []func() kit.Contribution{
		func() kit.Contribution {
			return kit.Op{Pack: kit.CorePack, Version: version, Method: gen.MethodDocumentsRender, Handler: renderOp(cache)}
		},
		func() kit.Contribution {
			return kit.Op{Pack: kit.CorePack, Version: version, Method: gen.MethodDocumentsSource, Handler: sourceOp}
		},
		func() kit.Contribution {
			return kit.Op{Pack: kit.CorePack, Version: version, Method: gen.MethodCodePeek, Handler: peekOp}
		},
	}
}
