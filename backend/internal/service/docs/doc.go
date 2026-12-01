// Package docs serves the Documents list and the reader's header from the index: documents.get (the document's
// header, three clocks, banners, provenance, tab counts, size limits and read problems), documents.list (one row per
// document of a snapshot, paged by path) and their topics documents.detail and documents.list (APP_DESIGN §4.5.8,
// §4.5.9).
//
// Everything here comes from the stored index: titles and sizes from the content record, "last changed" and
// "created" from the revisions and the first-seen moments of untracked files, authorship from the commit author with
// the agent kind M3b attributed. A field only an engine can fill (intent, authority label, freshness, validity,
// lifecycle, the findings, lock and claim counts) is left in its "not computed" form (decisions/mp-02-not-computed.md)
// unless a registered kit.DetailEnricher or kit.RowEnricher fills it.
package docs

import (
	"context"
	"fmt"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

const version = "1"

// Contributions are the constructors service.Register takes: the two ops and the two topics.
func Contributions() []func() kit.Contribution {
	return []func() kit.Contribution{
		func() kit.Contribution {
			return kit.Op{
				Pack: kit.CorePack, Version: version, Method: gen.MethodDocumentsGet,
				Handler: getOp, Limits: kit.Limits{Default: 100, Max: 200},
			}
		},
		func() kit.Contribution {
			return kit.Op{
				Pack: kit.CorePack, Version: version, Method: gen.MethodDocumentsList,
				Handler: listOp, Limits: kit.Limits{Default: 100, Max: 200},
			}
		},
		func() kit.Contribution {
			return kit.Op{
				Pack: kit.CorePack, Version: version, Method: gen.MethodDocumentsVersionAt,
				Handler: versionAtOp, Limits: kit.Limits{Default: 400, Max: 1000},
			}
		},
		func() kit.Contribution { return detailTopic() },
		func() kit.Contribution { return listTopic() },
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

// byUID finds the document uid in snap: its stored row at the path it has there. A provisional uid the first scan
// replaced finds the real document now at its path (the row's Doc is then not uid: kit.Moved). A document the
// snapshot does not hold fails with store.ErrNotFound.
func byUID(ctx context.Context, r kit.Repo, snap *store.Snapshot, uid core.DocUID) (store.SnapshotDocumentRecord, error) {
	return kit.DocumentIn(ctx, r.Readers().Documents, snap.Key, uid)
}

// byPath finds the document the snapshot has at path; a malformed path is invalid_params.
func byPath(ctx context.Context, r kit.Repo, snap *store.Snapshot, path string) (store.SnapshotDocumentRecord, error) {
	p, err := core.ParseRepoPath(path)
	if err != nil {
		return store.SnapshotDocumentRecord{}, fmt.Errorf("%w: path: %w", gen.ErrInvalidParams, err)
	}
	return r.Readers().Documents.DocumentAt(ctx, snap.Key, p)
}

// locate resolves a documents.get request's doc_uid or path (exactly one) in the snapshot.
func locate(ctx context.Context, r kit.Repo, snap *store.Snapshot, docUID, path string) (store.SnapshotDocumentRecord, error) {
	if (docUID == "") == (path == "") {
		return store.SnapshotDocumentRecord{}, fmt.Errorf("%w: documents.get needs exactly one of doc_uid and path", gen.ErrInvalidParams)
	}
	if path != "" {
		return byPath(ctx, r, snap, path)
	}
	uid, err := parseDoc(docUID)
	if err != nil {
		return store.SnapshotDocumentRecord{}, err
	}
	return byUID(ctx, r, snap, uid)
}
