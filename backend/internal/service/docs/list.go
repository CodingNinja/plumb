package docs

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

func listOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.DocumentsListParams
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
	items, next, err := listPage(ctx, call.Catalogue, r, &snap, &p, page)
	if err != nil {
		return nil, err
	}
	meta, err := kit.MetaOf(ctx, r, &snap)
	if err != nil {
		return nil, err
	}
	return &gen.DocumentsListResult{Items: items, NextCursor: call.Next(next), Meta: meta}, nil
}

// listPage reads one page of rows in path order. The store pages by path, and a filter (path prefix, kinds) drops
// rows after the store has paged, so with a filter the store is read in quarter pages until the result holds more
// than three quarters of the limit; the result never exceeds the limit, and the cursor is always a store cursor.
func listPage(ctx context.Context, cat *kit.Catalogue, r kit.Repo, snap *store.Snapshot, p *gen.DocumentsListParams, page store.Page) ([]gen.DocumentRow, store.Cursor, error) {
	step := page.Limit
	filtered := p.PathPrefix != "" || len(p.Kinds) > 0
	if filtered {
		step = max(1, page.Limit/4)
	}
	rd := newReader(r, snap)
	rows := []gen.DocumentRow{}
	cur := page.Cursor
	for {
		recs, next, err := r.Readers().Documents.SnapshotDocuments(ctx, snap.Key, store.Page{Cursor: cur, Limit: step})
		if err != nil {
			return nil, "", err
		}
		for i := range recs {
			rec := &recs[i]
			if rec.Status == store.FileTombstone || !strings.HasPrefix(rec.Path.String(), p.PathPrefix) {
				continue
			}
			if len(p.Kinds) > 0 && !slices.Contains(p.Kinds, kindOf(rec.Path.String())) {
				continue
			}
			row, err := rd.row(ctx, rec)
			if err != nil {
				return nil, "", err
			}
			rows = append(rows, row)
		}
		cur = next
		if next == "" || len(rows) > page.Limit-step {
			break
		}
	}
	if err := enrichRows(ctx, cat, r, snap, rows); err != nil {
		return nil, "", err
	}
	return rows, cur, nil
}

// enrichRows lets every registered kit.RowEnricher fill the engine-backed columns of rows.
func enrichRows(ctx context.Context, cat *kit.Catalogue, r kit.Repo, snap *store.Snapshot, rows []gen.DocumentRow) error {
	if cat == nil || len(rows) == 0 {
		return nil
	}
	for _, e := range kit.All[kit.RowEnricher[gen.DocumentRow]](cat) {
		if err := e.EnrichRows(ctx, r, *snap, rows); err != nil {
			return fmt.Errorf("row enricher %s: %w", e.Key().ID, err)
		}
	}
	return nil
}

// row is the stored part of the document's list row; the engine columns stay absent.
func (rd *reader) row(ctx context.Context, rec *store.SnapshotDocumentRecord) (gen.DocumentRow, error) {
	c, has, err := rd.content(ctx, rec)
	if err != nil {
		return gen.DocumentRow{}, err
	}
	title, err := rd.title(ctx, rec, &c, has)
	if err != nil {
		return gen.DocumentRow{}, err
	}
	chg, err := rd.lastChange(ctx, rec)
	if err != nil {
		return gen.DocumentRow{}, err
	}
	return gen.DocumentRow{
		DocUID: rec.Doc.String(), Path: rec.Path.String(), Title: title, Kind: kindOf(rec.Path.String()),
		SizeBytes: int64(c.ByteSize), LastChangedAt: chg.at, LastAuthor: chg.by, Generated: has && c.GeneratedReason != "",
		Words: int64(c.WordCount), Summary: SummaryOf(c.FirstParagraph),
	}, nil
}

// SummaryMax is the most characters (runes) of a row's summary, the ellipsis included.
const SummaryMax = 280

// SummaryOf is the row summary of a first paragraph (already plain text from the parser): whitespace collapsed,
// and, when longer than SummaryMax, cut at a word with an ellipsis. It reads the content record the row already
// loaded, so it costs no query.
func SummaryOf(first string) string {
	s := strings.Join(strings.Fields(first), " ")
	r := []rune(s)
	if len(r) <= SummaryMax {
		return s
	}
	cut := string(r[:SummaryMax-1])
	if i := strings.LastIndexByte(cut, ' '); i > SummaryMax/2 {
		cut = cut[:i]
	}
	return strings.TrimRight(cut, " ,;:.-") + "…"
}
