package links

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/source/contract"
	"plumb.app/backend/internal/store"
)

// afterPath is the smallest string greater than p that can still be a path: a path holds no control characters, so
// nothing sorts between p and p+"\x01". It lets a walk resume just past a file.
func afterPath(p string) string { return p + "\x01" }

// folderPageTail is the byte after '/', so [dir+"/", dir+"0") holds exactly the paths under dir.
const folderPageTail = "0"

// foldersListOp is folders.list: the direct children of a folder, subfolders and every file of any kind, read from the
// snapshot's stored rows (design/ideas.directory-links.md §6.4). The rows are path-ordered, so each page is a few
// index seeks: after a subfolder's first row the walk jumps past its whole subtree instead of reading it, which keeps
// the cost proportional to the children, not to the size of the tree below them.
func foldersListOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.FoldersListParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	dir := strings.Trim(p.Path, "/")
	if dir != "" {
		path, err := core.ParseRepoPath(dir)
		if err != nil {
			return nil, fmt.Errorf("%w: path: %w", gen.ErrInvalidParams, err)
		}
		dir = path.String()
	}
	r, snap, err := call.Scope(ctx, p.Scope)
	if err != nil {
		return nil, err
	}
	page, err := call.Page(p.Cursor, p.Limit)
	if err != nil {
		return nil, err
	}
	prefix, upper := "", ""
	if dir != "" {
		prefix, upper = dir+"/", dir+folderPageTail
	}
	from := prefix
	if page.Cursor != "" {
		from = string(page.Cursor)
		if !strings.HasPrefix(from, prefix) {
			return nil, store.ErrInvalidCursor
		}
	}
	ov := r.Readers().Overlays
	res := &gen.FoldersListResult{Path: dir, Entries: []gen.FolderEntry{}, Known: dir == "" || page.Cursor != ""}
	for len(res.Entries) < page.Limit {
		files, err := ov.EffectiveFilesBetween(ctx, snap.Key, from, upper, page.Limit-len(res.Entries))
		if err != nil {
			return nil, err
		}
		if len(files) == 0 {
			from = ""
			break
		}
		res.Known = true
		for i := range files {
			f := &files[i]
			name, _, nested := strings.Cut(strings.TrimPrefix(f.Path.String(), prefix), "/")
			if nested {
				res.Entries = append(res.Entries, gen.FolderEntry{
					Name: name, Path: prefix + name, IsFolder: true, Kind: "folder",
				})
				from = prefix + name + folderPageTail
				break
			}
			e, err := fileEntry(ctx, r, &snap, f, name)
			if err != nil {
				return nil, err
			}
			res.Entries = append(res.Entries, e)
			from = afterPath(f.Path.String())
		}
	}
	// More only when something sorts after the last child: one more seek, never a scan.
	if from != "" {
		rest, err := ov.EffectiveFilesBetween(ctx, snap.Key, from, upper, 1)
		if err != nil {
			return nil, err
		}
		if len(rest) > 0 {
			res.NextCursor = call.Next(store.Cursor(from))
		}
	}
	if res.Meta, err = kit.MetaOf(ctx, r, &snap); err != nil {
		return nil, err
	}
	return res, nil
}

// fileEntry is a file's row of the folder listing; a document also carries its uid and title.
func fileEntry(ctx context.Context, r kit.Repo, snap *store.Snapshot, f *store.SnapshotFile, name string) (gen.FolderEntry, error) {
	e := gen.FolderEntry{Name: name, Path: f.Path.String(), Kind: string(f.Kind), Language: f.Language}
	if e.Language == "" {
		if l, ok := contract.LanguageOf(f.Path); ok {
			e.Language = string(l)
		}
	}
	if f.Size != nil {
		e.SizeBytes = *f.Size
	}
	if f.Kind != store.FileKnowledge {
		return e, nil
	}
	switch doc, err := r.Readers().Documents.DocumentAt(ctx, snap.Key, f.Path); {
	case err == nil:
		e.IsDocument, e.DocUID, e.Title = true, doc.Doc.String(), name
	case !errors.Is(err, store.ErrNotFound):
		return e, err
	default:
		return e, nil
	}
	if !f.Content.IsZero() {
		switch c, err := r.Readers().Contents.Content(ctx, f.Content); {
		case err == nil && strings.TrimSpace(c.Title) != "":
			e.Title = strings.TrimSpace(c.Title)
		case err != nil && !errors.Is(err, store.ErrNotFound):
			return e, err
		}
	}
	return e, nil
}
