package render

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/markdown/parse"
	mdrender "plumb.app/backend/internal/markdown/render"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/source/highlight"
	"plumb.app/backend/internal/store"
)

// renderOp is documents.render: a page of the document's render tree.
func renderOp(c *cache) kit.Handler {
	return func(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
		var p gen.DocumentsRenderParams
		if err := kit.DecodeParams(decode, &p); err != nil {
			return nil, err
		}
		r, snap, err := call.Scope(ctx, p.Scope)
		if err != nil {
			return nil, err
		}
		d, err := locate(ctx, r, &snap, p.DocUID)
		if err != nil {
			return nil, err
		}
		oid := d.rec.Content
		if p.ContentOid != "" && p.ContentOid != oid.String() {
			return nil, fmt.Errorf("%w: the document is now %s, not %s", store.ErrCursorExpired, oid, p.ContentOid)
		}
		start, err := decodePos(call, p.Cursor, oid)
		if err != nil {
			return nil, err
		}
		b, err := treeOf(ctx, c, r, &snap, d)
		if err != nil {
			return nil, err
		}
		meta, err := kit.MetaOf(ctx, r, &snap)
		if err != nil {
			return nil, err
		}
		return pageOf(call, b, oid, start, limitOf(p.Limit, renderDefault, renderMax), meta)
	}
}

// treeOf returns the built tree of the document: from the cache, or parsed and built from its bytes.
func treeOf(ctx context.Context, c *cache, r kit.Repo, snap *store.Snapshot, d *document) (*built, error) {
	key := cacheKey{
		repo: r.ID().String(), oid: d.rec.Content.String(), renderer: mdrender.RendererVersion,
		view: snap.Key.ViewID(), path: d.rec.Path.String(), generation: snap.Generation,
	}
	if b, ok := c.get(&key); ok {
		return b, nil
	}
	cr, err := r.Readers().Contents.Content(ctx, d.rec.Content)
	if errors.Is(err, store.ErrNotFound) {
		return nil, fmt.Errorf("%w: %s has no content record", kit.ErrBlobUnavailable, d.rec.Path)
	}
	if err != nil {
		return nil, err
	}
	switch {
	case cr.IsLFSPointer:
		return nil, fmt.Errorf("%w: %s is a Git LFS pointer", kit.ErrBlobUnavailable, d.rec.Path)
	case cr.ParseStatus == string(doc.ParseSourceOnly) || cr.ByteSize > sourceOnlyBytes:
		return nil, fmt.Errorf("%w: %s is read in source mode only (documents.source)", gen.ErrInvalidParams, d.rec.Path)
	}
	data, err := readBytes(ctx, r, snap, &d.file)
	if err != nil {
		return nil, err
	}
	res, err := resolutions(ctx, r, snap, d.rec.Content)
	if err != nil {
		return nil, err
	}
	parsed, err := parse.Parse(ctx, data, parse.Options{Path: d.rec.Path.String()})
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", d.rec.Path, err)
	}
	page, err := mdrender.Build(ctx, parsed, &mdrender.Options{
		DocUID: d.rec.Doc.String(), ContentOID: d.rec.Content.String(), Path: d.rec.Path.String(),
		Resolve: resolver(parsed.Doc, res, probableFor(ctx, r, snap, &d.rec, res)), Highlighter: highlight.Default(),
	})
	if err != nil {
		return nil, fmt.Errorf("render %s: %w", d.rec.Path, err)
	}
	b, err := measure(page)
	if err != nil {
		return nil, err
	}
	c.put(&key, b)
	return b, nil
}

// measure encodes each block once to know what a page of them weighs.
func measure(page *gen.RenderPage) (*built, error) {
	b := &built{page: page, sizes: make([]int, len(page.Blocks))}
	for i := range page.Blocks {
		enc, err := json.Marshal(&page.Blocks[i])
		if err != nil {
			return nil, fmt.Errorf("encode block: %w", err)
		}
		b.sizes[i] = len(enc) + 1
		b.bytes += b.sizes[i]
	}
	head, err := json.Marshal(struct {
		F *gen.RenderFrontmatter `json:"frontmatter,omitzero"`
		A []gen.RenderAnchor     `json:"anchors"`
	}{page.Frontmatter, page.Anchors})
	if err != nil {
		return nil, fmt.Errorf("encode anchors: %w", err)
	}
	b.head = len(head)
	b.bytes += b.head
	return b, nil
}

// pageOf cuts the page starting at block start: at most n blocks and pageBytes encoded, at least one block. The
// first page carries the frontmatter and every anchor.
func pageOf(call *kit.Call, b *built, oid core.ContentOID, start, n int, meta gen.ResultMeta) (*gen.RenderPage, error) {
	blocks := b.page.Blocks
	if start > len(blocks) {
		return nil, fmt.Errorf("%w: position beyond the end of the document", store.ErrInvalidCursor)
	}
	out := &gen.RenderPage{
		DocUID: b.page.DocUID, ContentOid: b.page.ContentOid, RendererVersion: b.page.RendererVersion,
		Anchors: []gen.RenderAnchor{}, TotalBlocks: int64(len(blocks)), Meta: meta,
	}
	budget := pageBytes - 1024
	if start == 0 {
		out.Frontmatter, out.Anchors = b.page.Frontmatter, b.page.Anchors
		budget -= b.head
	}
	end := start
	for end < len(blocks) && end-start < n && (end == start || budget >= b.sizes[end]) {
		budget -= b.sizes[end]
		end++
	}
	out.Blocks = blocks[start:end:end]
	if end < len(blocks) {
		out.NextCursor = encodePos(call, oid, end)
	}
	return out, nil
}
