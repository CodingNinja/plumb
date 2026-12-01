// Package links serves the document inspector's connections, history and changes tabs from the index
// (documents.connections, documents.history, documents.sectionDiff; APP_DESIGN §4.5.9, §10.5).
//
// documents.connections asks every registered kit.ConnectionProvider; this package registers "core/links": a
// document's own links and the links that target it, read straight from the link records and their resolutions
// (a direct read, not a traversal; later packs add relationship edges through the graph as another provider).
// documents.sectionDiff compares a document's sections with the previous revision's, or with the base a registered
// kit.DiffBaseProvider names.
package links

import (
	"context"
	"fmt"
	"strings"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

const version = "1"

// Contributions are the constructors service.Register takes: the ops and the core/links provider.
func Contributions() []func() kit.Contribution {
	return []func() kit.Contribution{
		func() kit.Contribution {
			return kit.Op{
				Pack: kit.CorePack, Version: version, Method: gen.MethodDocumentsConnections,
				Handler: connectionsOp, Limits: kit.Limits{Default: 100, Max: 500},
			}
		},
		func() kit.Contribution {
			return kit.Op{
				Pack: kit.CorePack, Version: version, Method: gen.MethodDocumentsHistory,
				Handler: historyOp, Limits: kit.Limits{Default: 50, Max: 200},
			}
		},
		func() kit.Contribution {
			return kit.Op{
				Pack: kit.CorePack, Version: version, Method: gen.MethodDocumentsSectionDiff,
				Handler: sectionDiffOp, Limits: kit.Limits{Default: 200, Max: 1000},
			}
		},
		func() kit.Contribution {
			return kit.Op{Pack: kit.CorePack, Version: version, Method: gen.MethodLinksSuggest, Handler: suggestOp}
		},
		func() kit.Contribution {
			return kit.Op{
				Pack: kit.CorePack, Version: version, Method: gen.MethodFilesPage,
				Handler: filePageOp, Limits: kit.Limits{Default: 50, Max: 200},
			}
		},
		func() kit.Contribution {
			return kit.Op{
				Pack: kit.CorePack, Version: version, Method: gen.MethodFoldersList,
				Handler: foldersListOp, Limits: kit.Limits{Default: 200, Max: 1000},
			}
		},
		func() kit.Contribution { return newCoreLinks() },
	}
}

// parseDoc parses a request's doc_uid; a malformed one is invalid_params.
func parseDoc(s string) (core.DocUID, error) {
	uid, err := core.ParseDocUID(s)
	if err != nil {
		return core.DocUID{}, fmt.Errorf("%w: doc_uid: %w", gen.ErrInvalidParams, err)
	}
	return uid, nil
}

// locate finds the document uid in snap: its stored row at the path it has there. A document the snapshot does not
// hold fails with store.ErrNotFound.
func locate(ctx context.Context, r kit.Repo, snap *store.Snapshot, uid core.DocUID) (store.SnapshotDocumentRecord, error) {
	return kit.DocumentIn(ctx, r.Readers().Documents, snap.Key, uid)
}

// offset reads an offset cursor this package issued ("" is 0).
func offset(c store.Cursor) (int, error) {
	if c == "" {
		return 0, nil
	}
	var n int
	if _, err := fmt.Sscanf(string(c), "o%d", &n); err != nil || n < 0 || fmt.Sprintf("o%d", n) != string(c) {
		return 0, store.ErrInvalidCursor
	}
	return n, nil
}

// slicePage returns the page of all that starts at the cursor and the cursor of the next page.
func slicePage[T any](all []T, page store.Page) ([]T, store.Cursor, error) {
	start, err := offset(page.Cursor)
	if err != nil {
		return nil, "", err
	}
	if start > len(all) {
		return nil, "", store.ErrInvalidCursor
	}
	end := min(start+page.Limit, len(all))
	var next store.Cursor
	if end < len(all) {
		next = store.Cursor(fmt.Sprintf("o%d", end))
	}
	return all[start:end], next, nil
}

func short(oid string) string {
	return oid[:min(len(oid), 7)]
}

func splitPath(p string) []string {
	if p == "" {
		return []string{}
	}
	return strings.Split(p, " › ")
}
