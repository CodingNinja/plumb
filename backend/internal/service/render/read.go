package render

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// byUID finds the document uid in snap: its stored row at the path it has there (a provisional uid the first scan
// replaced finds the real document at its path: kit.DocumentIn).
func byUID(ctx context.Context, r kit.Repo, snap *store.Snapshot, s string) (store.SnapshotDocumentRecord, error) {
	uid, err := core.ParseDocUID(s)
	if err != nil {
		return store.SnapshotDocumentRecord{}, fmt.Errorf("%w: doc_uid: %w", gen.ErrInvalidParams, err)
	}
	rec, err := kit.DocumentIn(ctx, r.Readers().Documents, snap.Key, uid)
	if errors.Is(err, store.ErrNotFound) {
		return scanFor(ctx, r, snap, uid)
	}
	return rec, err
}

// scanFor finds uid among the snapshot's documents. A document the index knows no path for (a provisional one, an
// untracked file no commit has touched) has no entry for DocumentAt to follow, so the snapshot's list is searched.
func scanFor(ctx context.Context, r kit.Repo, snap *store.Snapshot, uid core.DocUID) (store.SnapshotDocumentRecord, error) {
	for page := (store.Page{}).Normalize(); ; {
		rows, next, err := r.Readers().Documents.SnapshotDocuments(ctx, snap.Key, page)
		if err != nil {
			return store.SnapshotDocumentRecord{}, err
		}
		for i := range rows {
			if rows[i].Doc == uid {
				return rows[i], nil
			}
		}
		if next == "" {
			return store.SnapshotDocumentRecord{}, fmt.Errorf("%w: document %s is not in the snapshot", store.ErrNotFound, uid)
		}
		page.Cursor = next
	}
}

// document is a located document: its row and the file row of its snapshot.
type document struct {
	rec  store.SnapshotDocumentRecord
	file store.SnapshotFile
}

// locate finds the document and checks that something can be read for it: a deleted document is not found, and a
// document without a content record, or whose file cannot be read here, is blob_unavailable.
func locate(ctx context.Context, r kit.Repo, snap *store.Snapshot, docUID string) (*document, error) {
	rec, err := byUID(ctx, r, snap, docUID)
	if err != nil {
		return nil, err
	}
	if rec.Status == store.FileTombstone {
		return nil, fmt.Errorf("%w: document %s is deleted in the snapshot", store.ErrNotFound, rec.Doc)
	}
	if rec.Content.IsZero() {
		return nil, fmt.Errorf("%w: %s has no content in the index", kit.ErrBlobUnavailable, rec.Path)
	}
	file, err := r.Readers().Overlays.EffectiveFile(ctx, snap.Key, rec.Path)
	if err != nil {
		return nil, err
	}
	return &document{rec: rec, file: file}, nil
}

// readable reports whether a file's bytes may be looked for at all: a dataless or offline file, or a blob a partial
// clone never fetched, is never read (reading it would fetch or hang).
func readable(a repo.Availability) bool {
	switch a {
	case repo.Dataless, repo.BlobUnavailable, repo.OfflineVolume:
		return false
	case repo.Present, repo.NotCheckedOut:
		return true
	}
	return true
}

// readBytes reads the content oid of the file at path: the Git object, else (an uncommitted edit has none) the
// worktree file, which must still hash to oid or the index is behind the disk (store.ErrCursorExpired, answered
// stale_snapshot). Content that cannot be read here fails with kit.ErrBlobUnavailable.
func readBytes(ctx context.Context, r kit.Repo, snap *store.Snapshot, file *store.SnapshotFile) ([]byte, error) {
	if !readable(file.Availability) {
		return nil, fmt.Errorf("%w: %s is %s", kit.ErrBlobUnavailable, file.Path, file.Availability)
	}
	blob, av, err := r.Source().ReadBlob(ctx, file.Content)
	if err != nil {
		return nil, err
	}
	if av == repo.Present {
		return blob.Data, nil
	}
	if snap.Key.Kind == store.SnapshotWorktree {
		data, av, err := r.Source().ReadFile(ctx, snap.Key.Name, file.Path)
		if err != nil {
			return nil, err
		}
		if av == repo.Present {
			if got := core.HashBlob(file.Content.Algo(), data); got != file.Content {
				return nil, fmt.Errorf("%w: %s changed on disk since it was indexed", store.ErrCursorExpired, file.Path)
			}
			return data, nil
		}
	}
	return nil, fmt.Errorf("%w: %s", kit.ErrBlobUnavailable, file.Path)
}

// pageCursor is a cursor into one content: the oid it was issued for and the index of the next item.
func encodePos(call *kit.Call, oid core.ContentOID, next int) string {
	return call.Next(store.Cursor(oid.String() + "/" + strconv.Itoa(next)))
}

// decodePos reads a cursor issued by encodePos for this op. "" is the start. A cursor of another content (the
// document changed between pages) fails with store.ErrCursorExpired.
func decodePos(call *kit.Call, cursor string, oid core.ContentOID) (int, error) {
	if cursor == "" {
		return 0, nil
	}
	sc, err := kit.DecodeCursor(call.Method, cursor)
	if err != nil {
		return 0, err
	}
	o, n, ok := strings.Cut(string(sc), "/")
	if !ok {
		return 0, fmt.Errorf("%w: malformed position", store.ErrInvalidCursor)
	}
	pos, err := strconv.Atoi(n)
	if err != nil || pos < 0 {
		return 0, fmt.Errorf("%w: malformed position", store.ErrInvalidCursor)
	}
	if o != oid.String() {
		return 0, fmt.Errorf("%w: the document changed since the cursor was issued", store.ErrCursorExpired)
	}
	return pos, nil
}

// limitOf is a request's page size: the default when 0 or less, else clamped to the maximum.
func limitOf(limit int64, def, maxLimit int) int {
	if limit <= 0 {
		return def
	}
	return int(min(limit, int64(maxLimit)))
}
