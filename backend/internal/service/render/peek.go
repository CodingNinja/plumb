package render

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/source/contract"
	"plumb.app/backend/internal/store"
)

// peekOp is code.peek: the current lines of a file, or of a named symbol, from the scope's snapshot.
func peekOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.CodePeekParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	if p.Path == "" && p.Symbol == "" {
		return nil, fmt.Errorf("%w: code.peek needs a path or a symbol", gen.ErrInvalidParams)
	}
	r, snap, err := call.Scope(ctx, p.Scope)
	if err != nil {
		return nil, err
	}
	file, sym, err := peekTarget(ctx, r, &snap, &p)
	if err != nil {
		return nil, err
	}
	data, err := readBytes(ctx, r, &snap, &file)
	if err != nil {
		return nil, err
	}
	if bytes.IndexByte(data[:min(len(data), 8192)], 0) >= 0 {
		return nil, fmt.Errorf("%w: %s is not a text file", gen.ErrInvalidParams, file.Path)
	}
	idx := indexLines(data)
	first, last, err := peekWindow(&p, sym, len(idx))
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", gen.ErrInvalidParams, file.Path, err)
	}
	meta, err := kit.MetaOf(ctx, r, &snap)
	if err != nil {
		return nil, err
	}
	lang := file.Language
	if lang == "" {
		if l, ok := contract.LanguageOf(file.Path); ok {
			lang = string(l)
		}
	}
	out := &gen.CodePeek{
		Path: file.Path.String(), Symbol: p.Symbol, ContentOid: file.Content.String(), ChangedHunks: []gen.DiffHunk{}, Meta: meta,
		Lines: gen.CodeLines{Path: file.Path.String(), StartLine: int64(first), Lines: make([]string, 0, last-first+1), Language: lang},
	}
	for i := first; i <= last; i++ {
		out.Lines.Lines = append(out.Lines.Lines, idx.text(data, i-1))
	}
	return out, nil
}

// peekWindow is the 1-based inclusive line window to show of a file of total lines: the requested range, else the
// symbol's own lines, else the first lines; never more than peekMaxLines.
func peekWindow(p *gen.CodePeekParams, sym *store.SymbolRecord, total int) (first, last int, err error) {
	switch {
	case p.LineRange != nil:
		first, last = int(p.LineRange.Start), int(p.LineRange.End)
	case sym != nil:
		first, last = sym.StartLine, sym.EndLine
	default:
		first, last = 1, peekDefaultLines
	}
	if first < 1 || last < first {
		return 0, 0, fmt.Errorf("line range %d-%d is empty", first, last)
	}
	if first > total {
		return 0, 0, fmt.Errorf("line %d is past the end of the file (%d lines)", first, total)
	}
	return first, min(last, total, first+peekMaxLines-1), nil
}

// peekTarget finds the file to read, and for a symbol the symbol's record. A path names the file in the snapshot
// (with a symbol, the symbol must be in that file); a symbol alone is looked up in the indexed code symbols and
// must live in a file of the snapshot.
func peekTarget(ctx context.Context, r kit.Repo, snap *store.Snapshot, p *gen.CodePeekParams) (store.SnapshotFile, *store.SymbolRecord, error) {
	if p.Path != "" {
		path, err := core.ParseRepoPath(p.Path)
		if err != nil {
			return store.SnapshotFile{}, nil, fmt.Errorf("%w: path: %w", gen.ErrInvalidParams, err)
		}
		file, err := r.Readers().Overlays.EffectiveFile(ctx, snap.Key, path)
		if err != nil {
			return store.SnapshotFile{}, nil, err
		}
		if p.Symbol == "" {
			return file, nil, nil
		}
		syms, err := symbolsIn(ctx, r, snap, p.Symbol, &file)
		if err != nil {
			return store.SnapshotFile{}, nil, err
		}
		if len(syms) == 0 {
			return store.SnapshotFile{}, nil, fmt.Errorf("%w: symbol %q in %s", store.ErrNotFound, p.Symbol, path)
		}
		return file, &syms[0].sym, nil
	}
	syms, err := symbolsIn(ctx, r, snap, p.Symbol, nil)
	if err != nil {
		return store.SnapshotFile{}, nil, err
	}
	if len(syms) == 0 {
		return store.SnapshotFile{}, nil, fmt.Errorf("%w: symbol %q", store.ErrNotFound, p.Symbol)
	}
	return syms[0].file, &syms[0].sym, nil
}

type located struct {
	sym  store.SymbolRecord
	file store.SnapshotFile
}

// symbolsIn lists the symbols called name (the last segment of a qualified one) that live in a file of the
// snapshot, a symbol whose qualified name is exactly the request first, then the index's order. only restricts
// them to one file.
func symbolsIn(ctx context.Context, r kit.Repo, snap *store.Snapshot, symbol string, only *store.SnapshotFile) ([]located, error) {
	name := symbol
	if i := strings.LastIndexAny(name, ".:#/"); i >= 0 && i+1 < len(name) {
		name = name[i+1:]
	}
	var out []located
	for page := (store.Page{}).Normalize(); ; {
		recs, next, err := r.Readers().Contents.SymbolsNamed(ctx, name, page)
		if err != nil {
			return nil, err
		}
		homes := map[core.ContentOID]store.SnapshotFile{}
		if only != nil {
			homes[only.Content] = *only
		} else if homes, err = homesOf(ctx, r, snap, recs); err != nil {
			return nil, err
		}
		for i := range recs {
			if f, ok := homes[recs[i].ContentOID]; ok && matches(&recs[i], symbol) {
				out = append(out, located{sym: recs[i], file: f})
			}
		}
		if next == "" {
			break
		}
		page.Cursor = next
	}
	slices.SortStableFunc(out, func(a, b located) int {
		return exactRank(&a.sym, symbol) - exactRank(&b.sym, symbol)
	})
	return out, nil
}

func exactRank(s *store.SymbolRecord, symbol string) int {
	if s.QualifiedName == symbol {
		return 0
	}
	return 1
}

// matches reports whether rec is what symbol names: its name, its qualified name, or a qualified name that ends in
// what was asked for ("decode" or "CanFrame.decode" for "pkg.CanFrame.decode").
func matches(rec *store.SymbolRecord, symbol string) bool {
	return rec.Name == symbol || rec.QualifiedName == symbol || strings.HasSuffix(rec.QualifiedName, symbol)
}

// homesOf maps the contents of recs to the file of the snapshot that holds them (the file the index names as the
// content's home, when the snapshot shows that very content there).
func homesOf(ctx context.Context, r kit.Repo, snap *store.Snapshot, recs []store.SymbolRecord) (map[core.ContentOID]store.SnapshotFile, error) {
	var oids []core.ContentOID
	for i := range recs {
		if !slices.Contains(oids, recs[i].ContentOID) {
			oids = append(oids, recs[i].ContentOID)
		}
	}
	out := map[core.ContentOID]store.SnapshotFile{}
	for chunk := range slices.Chunk(oids, store.MaxLimit) {
		homes, err := r.Readers().Index.HomeFiles(ctx, chunk)
		if err != nil {
			return nil, err
		}
		for oid := range homes {
			f, err := r.Readers().Overlays.EffectiveFile(ctx, snap.Key, homes[oid].Path)
			if err != nil {
				if errors.Is(err, store.ErrNotFound) {
					continue
				}
				return nil, err
			}
			if f.Content == oid {
				out[oid] = f
			}
		}
	}
	return out, nil
}
