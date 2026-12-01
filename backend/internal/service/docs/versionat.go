package docs

import (
	"bytes"
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/indexer/pipeline"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// versionAtOp is documents.versionAt ("View at this commit"): the document's text as it was at one commit, paged
// by line. The commit maps to a content id through the document's stored revisions (the revision that commit made,
// else the latest one at or before the commit's time); the text is read by that content id, so a renamed file still
// reads as it did then.
func versionAtOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.DocumentsVersionAtParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	uid, err := parseDoc(p.DocUID)
	if err != nil {
		return nil, err
	}
	r, snap, err := call.Scope(ctx, p.Scope)
	if err != nil {
		return nil, err
	}
	if at, err := byUID(ctx, r, &snap, uid); err != nil {
		return nil, err
	} else {
		uid = at.Doc // a provisional uid the first scan replaced reads the real document's history
	}
	page, err := call.Page(p.Cursor, p.Limit)
	if err != nil {
		return nil, err
	}
	start := 0
	if page.Cursor != "" {
		if start, err = strconv.Atoi(string(page.Cursor)); err != nil || start < 0 {
			return nil, fmt.Errorf("%w: cursor", gen.ErrInvalidParams)
		}
	}
	oid, err := core.ParseObjectID(p.Commit)
	if err != nil {
		return nil, fmt.Errorf("%w: commit: %w", gen.ErrInvalidParams, err)
	}
	c, err := r.Readers().Index.Commit(ctx, oid)
	if err != nil {
		return nil, err
	}
	rev, err := revisionAt(ctx, r, uid, oid, c.Commit.CommittedAt)
	if err != nil {
		return nil, err
	}
	rec, err := r.Index().Repository(ctx)
	if err != nil {
		return nil, err
	}
	sel, err := pipeline.DefaultSelector()
	if err != nil {
		return nil, err
	}
	ex, err := derive.NewExtractor(&derive.ExtractorDeps{Source: r.Source(), Selector: sel, Worktree: kit.ActiveRoot(r, &rec)})
	if err != nil {
		return nil, err
	}
	b, avail, err := ex.Bytes(ctx, rev.Content, rev.Path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", rev.Path, err)
	}
	if avail != repo.Present {
		return nil, fmt.Errorf("%w: that version of %s is not available on this Mac", store.ErrNotFound, rev.Path)
	}
	all := splitLines(b)
	start = min(start, len(all))
	end := min(len(all), start+page.Limit)
	lines := all[start:end]
	if lines == nil {
		lines = []string{}
	}
	var next string
	if end < len(all) {
		next = call.Next(store.Cursor(strconv.Itoa(end)))
	}
	meta, err := kit.MetaOf(ctx, r, &snap)
	if err != nil {
		return nil, err
	}
	full := oid.String()
	return &gen.DocumentVersion{
		DocUID: uid.String(), Commit: full, Short: full[:min(7, len(full))], At: c.Commit.CommittedAt.UTC(),
		Path: rev.Path.String(), FirstLine: int64(start + 1), Lines: lines, TotalLines: int64(len(all)),
		NextCursor: next, Meta: meta,
	}, nil
}

// revisionAt is the document's revision at a commit: the one that commit made, else the latest one at or before the
// commit's time (a commit that did not touch the document leaves it as it was).
func revisionAt(ctx context.Context, r kit.Repo, uid core.DocUID, commit core.ObjectID, at time.Time) (store.RevisionRecord, error) {
	at = at.Truncate(1e9)
	gone := fmt.Errorf("%w: the document did not exist at that version", store.ErrNotFound)
	for page := (store.Page{Limit: 50}); ; {
		revs, next, err := r.Readers().Documents.Revisions(ctx, uid, page)
		if err != nil {
			return store.RevisionRecord{}, err
		}
		for i := range revs {
			if revs[i].Commit == commit || !revs[i].CommitTime.Truncate(1e9).After(at) {
				if revs[i].Content.IsZero() {
					return store.RevisionRecord{}, gone
				}
				return revs[i], nil
			}
		}
		if next == "" {
			return store.RevisionRecord{}, gone
		}
		page.Cursor = next
	}
}

func splitLines(b []byte) []string {
	if len(b) == 0 {
		return nil
	}
	b = bytes.TrimSuffix(b, []byte("\n"))
	ls := strings.Split(string(b), "\n")
	for i := range ls {
		ls[i] = strings.TrimSuffix(ls[i], "\r")
	}
	return ls
}
