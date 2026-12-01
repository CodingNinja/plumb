package findings

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strconv"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/markdown/parse"
	mdrender "plumb.app/backend/internal/markdown/render"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// pins is the kit.OverlayProvider of finding pins: one pin for each finding the user still has to judge whose
// subject is the document, anchored to the block that holds the finding's line and to the finding's own lines.
type pins struct {
	kit.Provider
	rt kit.Runtime
}

// Bind implements kit.Binder.
func (p *pins) Bind(c *kit.Catalogue) { p.rt = c.Runtime() }

// Overlays implements kit.OverlayProvider. The cursor is the number of pins already sent.
func (p *pins) Overlays(ctx context.Context, r kit.Repo, snap store.Snapshot, d core.DocUID, content core.ContentOID, page store.Page) ([]gen.ReaderOverlay, store.Cursor, error) { //nolint:gocritic // hugeParam: kit.OverlayProvider passes the snapshot by value.
	offset, err := strconv.Atoi(string(page.Cursor))
	if page.Cursor != "" && (err != nil || offset < 0) {
		return nil, "", fmt.Errorf("%w: cursor", store.ErrInvalidCursor)
	}
	fr, err := findingReader(r)
	if err != nil {
		return nil, "", err
	}
	v, err := loadView(ctx, p.rt, r, fr, snap.Key)
	if err != nil {
		return nil, "", err
	}
	var recs []store.FindingRecord
	err = eachFinding(ctx, fr, snap.Key, store.FindingFilter{SubjectKind: engine.NodeDoc, SubjectID: d.String()}, func(rec *store.FindingRecord) error {
		if e := v.effectiveOf(rec); open(e.State) && rec.Subject.Line > 0 {
			recs = append(recs, *rec)
		}
		return nil
	})
	if err != nil || len(recs) == 0 {
		return nil, "", err
	}
	data, blocks, err := blocksOf(ctx, r, &snap, d, content, recs[0].Subject.Path)
	if err != nil || blocks == nil {
		return nil, "", err
	}
	starts := lineStarts(data)
	out := []gen.ReaderOverlay{}
	for i := range recs {
		rec := &recs[i]
		first, last := lineSpan(rec)
		block := blockAt(blocks, first)
		if block == "" || first > len(starts) {
			continue
		}
		last = min(last, len(starts))
		e := v.effectiveOf(rec)
		row := v.row(r.ID().String(), rec, &e)
		out = append(out, gen.ReaderOverlay{
			OverlayKind: gen.OverlayKindFinding, BlockID: block, Range: lineRange(data, starts, first, last), Basis: row.Basis,
			FindingID: row.FindingID, Severity: row.Severity, Resolved: true, Label: row.Title,
		})
	}
	if offset > len(out) {
		offset = len(out)
	}
	out = out[offset:]
	var next store.Cursor
	if page.Limit > 0 && len(out) > page.Limit {
		out, next = out[:page.Limit], store.Cursor(strconv.Itoa(offset+page.Limit))
	}
	return out, next, nil
}

// lineSpan is the lines a finding points at: its subject line, to the end of the evidence that starts on it.
func lineSpan(rec *store.FindingRecord) (first, last int) {
	first = rec.Subject.Line
	last = first
	for i := range rec.Evidence {
		if e := &rec.Evidence[i]; e.Path == rec.Subject.Path && e.StartLine == first {
			last = max(last, e.EndLine)
		}
	}
	return first, last
}

// blocksOf renders the content the pins are anchored in and returns its bytes and top-level blocks; nil blocks when the
// document at path is not that content any more (the pins belong to another version of it).
func blocksOf(ctx context.Context, r kit.Repo, snap *store.Snapshot, d core.DocUID, content core.ContentOID, path string) ([]byte, []gen.RenderBlock, error) {
	rp, err := core.ParseRepoPath(path)
	if err != nil {
		return nil, nil, nil //nolint:nilerr // a finding whose path is not a repository path has no block to pin to
	}
	file, err := r.Readers().Overlays.EffectiveFile(ctx, snap.Key, rp)
	if errors.Is(err, store.ErrNotFound) || err == nil && file.Content != content {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	blob, av, err := r.Source().ReadBlob(ctx, file.Content)
	if err != nil {
		return nil, nil, err
	}
	data := blob.Data
	if av != repo.Present {
		if data, av, err = r.Source().ReadFile(ctx, snap.Key.Name, rp); err != nil {
			return nil, nil, err
		}
		if av != repo.Present || core.HashBlob(content.Algo(), data) != content {
			return nil, nil, fmt.Errorf("%w: %s", kit.ErrBlobUnavailable, path)
		}
	}
	parsed, err := parse.Parse(ctx, data, parse.Options{Path: path})
	if err != nil {
		return nil, nil, fmt.Errorf("parse %s: %w", path, err)
	}
	page, err := mdrender.Build(ctx, parsed, &mdrender.Options{
		DocUID: d.String(), ContentOID: content.String(), Path: path,
		Resolve: func(*doc.Link) gen.LinkResolution { return gen.LinkResolution{Status: gen.LinkStatusOk} },
	})
	if err != nil {
		return nil, nil, fmt.Errorf("render %s: %w", path, err)
	}
	return data, page.Blocks, nil
}

// blockAt is the id of the top-level block that holds the 1-based line, or the last block that starts before it.
func blockAt(blocks []gen.RenderBlock, line int) string {
	id := ""
	for i := range blocks {
		if int(blocks[i].Range.StartLine) > line {
			break
		}
		id = blocks[i].ID
	}
	return id
}

// lineStarts are the byte offsets at which each line starts.
func lineStarts(data []byte) []int {
	starts := []int{0}
	for i, b := range data {
		if b == '\n' && i+1 < len(data) {
			starts = append(starts, i+1)
		}
	}
	return starts
}

// lineRange is the source range of whole lines first..last (1-based), the end exclusive and before the newline.
func lineRange(data []byte, starts []int, first, last int) gen.SourceRange {
	s := starts[first-1]
	end := len(data)
	if last < len(starts) {
		end = starts[last] - 1
	}
	end = max(end, s)
	if end > s && data[end-1] == '\r' {
		end--
	}
	return gen.SourceRange{
		StartLine: int64(first), StartColumn: 1, EndLine: int64(last), EndColumn: int64(end - bytes.LastIndexByte(data[:end], '\n')),
		StartOffset: int64(s), EndOffset: int64(end),
	}
}
