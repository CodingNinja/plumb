package timeline

import (
	"context"
	"errors"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// maxScan bounds how many commits one page reads while it looks for commits that touch documents (S10). A page
// that hits the bound returns what it has with a cursor to continue from.
const maxScan = 500

// afterWorkingTree is the cursor of a page that held only the working-tree entry: the commits start next.
const afterWorkingTree store.Cursor = "@commits"

func listOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.TimelineListParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	r, snap, err := call.Scope(ctx, p.Scope)
	if err != nil {
		return nil, err
	}
	page, err := call.Page(p.Cursor, p.Limit)
	if err != nil {
		return nil, err
	}
	var only core.DocUID
	if p.DocUID != "" {
		if only, err = parseDoc(p.DocUID); err != nil {
			return nil, err
		}
	}
	entries, next, err := listPage(ctx, r, only, page)
	if err != nil {
		return nil, err
	}
	meta, err := kit.MetaOf(ctx, r, &snap)
	if err != nil {
		return nil, err
	}
	return &gen.TimelineListResult{Entries: entries, NextCursor: call.Next(next), Meta: meta}, nil
}

// listPage reads one page: on the first page the working-tree entry, then commits that touch documents, newest
// first. only, when not zero, narrows the page to one document.
func listPage(ctx context.Context, r kit.Repo, only core.DocUID, page store.Page) ([]gen.TimelineEntry, store.Cursor, error) {
	rd := newReader(r)
	entries := []gen.TimelineEntry{}
	cur := page.Cursor
	if cur == "" {
		wt, ok, err := rd.workingTree(ctx, only)
		if err != nil {
			return nil, "", err
		}
		if ok {
			entries = append(entries, wt)
			if page.Limit == 1 {
				return entries, afterWorkingTree, nil
			}
		}
	}
	if cur == afterWorkingTree {
		cur = ""
	}
	var next store.Cursor
	var err error
	if only.IsZero() {
		next, err = rd.commits(ctx, &entries, cur, page.Limit)
	} else {
		next, err = rd.revisions(ctx, &entries, only, cur, page.Limit)
	}
	return entries, next, err
}

// commits appends commit entries to out until it holds limit entries or the scan bound is reached, and returns the
// cursor to continue from. Each store read asks for just the entries still missing, so the cursor always lies
// right after the last commit read.
func (rd *reader) commits(ctx context.Context, out *[]gen.TimelineEntry, cur store.Cursor, limit int) (store.Cursor, error) {
	for scanned := 0; len(*out) < limit && scanned < maxScan; {
		want := min(limit-len(*out), maxScan-scanned)
		commits, next, err := rd.r.Readers().Index.Commits(ctx, store.Page{Cursor: cur, Limit: want})
		if err != nil {
			return "", err
		}
		scanned += len(commits)
		for i := range commits {
			c := &commits[i]
			if !c.TouchesKnowledge {
				continue
			}
			docs, _, err := rd.commitDocs(ctx, c)
			if err != nil {
				return "", err
			}
			if len(docs) > 0 {
				*out = append(*out, commitEntry(c, docs))
			}
		}
		cur = next
		if cur == "" {
			break
		}
	}
	return cur, nil
}

// revisions appends one commit entry per revision of the document, newest first.
func (rd *reader) revisions(ctx context.Context, out *[]gen.TimelineEntry, uid core.DocUID, cur store.Cursor, limit int) (store.Cursor, error) {
	for len(*out) < limit {
		revs, next, err := rd.r.Readers().Documents.Revisions(ctx, uid, store.Page{Cursor: cur, Limit: limit - len(*out)})
		if err != nil {
			return "", err
		}
		for i := range revs {
			c, err := rd.r.Readers().Index.Commit(ctx, revs[i].Commit)
			if errors.Is(err, store.ErrNotFound) {
				continue
			}
			if err != nil {
				return "", err
			}
			if c.Reachable {
				*out = append(*out, commitEntry(&c, []gen.TimelineDocChange{docChange(&revs[i])}))
			}
		}
		cur = next
		if cur == "" {
			break
		}
	}
	return cur, nil
}
