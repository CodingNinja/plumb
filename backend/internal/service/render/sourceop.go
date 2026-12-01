package render

import (
	"bytes"
	"context"
	"fmt"
	"strings"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// lineIndex is the start offset of every line of a text. A final newline ends the last line, it does not start
// another; an empty text has no lines.
type lineIndex []int

func indexLines(data []byte) lineIndex {
	if len(data) == 0 {
		return lineIndex{}
	}
	idx := lineIndex{0}
	for off := 0; ; {
		i := bytes.IndexByte(data[off:], '\n')
		if i < 0 || off+i+1 >= len(data) {
			return idx
		}
		off += i + 1
		idx = append(idx, off)
	}
}

// text is line i (0-based) of data without its line ending (LF or CRLF).
func (x lineIndex) text(data []byte, i int) string {
	end := len(data)
	if i+1 < len(x) {
		end = x[i+1]
	}
	line := bytes.TrimSuffix(data[x[i]:end], []byte("\n"))
	line = bytes.TrimSuffix(line, []byte("\r"))
	if i == 0 {
		line = bytes.TrimPrefix(line, []byte("\xef\xbb\xbf"))
	}
	return strings.ToValidUTF8(string(line), "�")
}

// sourceOp is documents.source: a page of the raw file's lines.
func sourceOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.DocumentsSourceParams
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
	start, err := decodePos(call, p.Cursor, oid)
	if err != nil {
		return nil, err
	}
	data, err := readBytes(ctx, r, &snap, &d.file)
	if err != nil {
		return nil, err
	}
	meta, err := kit.MetaOf(ctx, r, &snap)
	if err != nil {
		return nil, err
	}
	idx := indexLines(data)
	if start > len(idx) {
		return nil, fmt.Errorf("%w: position beyond the end of the file", store.ErrInvalidCursor)
	}
	out := &gen.SourcePage{
		DocUID: d.rec.Doc.String(), ContentOid: oid.String(), Lines: []gen.SourceLine{},
		TotalLines: int64(len(idx)), SizeBytes: int64(len(data)), Meta: meta,
	}
	n, budget := limitOf(p.Limit, sourceDefault, sourceMax), pageBytes-1024
	end := start
	for end < len(idx) && end-start < n {
		t := idx.text(data, end)
		size := len(t) + 48 // the line's member names and numbers
		if end > start && budget < size {
			break
		}
		budget -= size
		out.Lines = append(out.Lines, gen.SourceLine{Number: int64(end + 1), StartOffset: int64(idx[end]), Text: t})
		end++
	}
	if end < len(idx) {
		out.NextCursor = encodePos(call, oid, end)
	}
	return out, nil
}
