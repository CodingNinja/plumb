package timeline

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// reader builds entries for one request or one subscription's event.
type reader struct {
	r kit.Repo
	// byPath maps a path to the documents that ever had it; built on first use.
	byPath map[string][]core.DocUID
}

func newReader(r kit.Repo) *reader { return &reader{r: r} }

// docsAt lists the documents that ever had path.
func (rd *reader) docsAt(ctx context.Context, path core.RepoPath) ([]core.DocUID, error) {
	if rd.byPath == nil {
		rd.byPath = map[string][]core.DocUID{}
		for page := (store.Page{}).Normalize(); ; {
			recs, next, err := rd.r.Readers().Documents.Documents(ctx, page)
			if err != nil {
				rd.byPath = nil
				return nil, err
			}
			for i := range recs {
				for _, p := range recs[i].Paths {
					k := p.Path.String()
					if !slices.Contains(rd.byPath[k], recs[i].UID) {
						rd.byPath[k] = append(rd.byPath[k], recs[i].UID)
					}
				}
			}
			if next == "" {
				break
			}
			page.Cursor = next
		}
	}
	return rd.byPath[path.String()], nil
}

// revisionAt finds the revision of uid that commit made at path. Revisions are listed newest first, so the scan
// stops once it is past the commit's time.
func (rd *reader) revisionAt(ctx context.Context, uid core.DocUID, c *store.StoredCommit, path core.RepoPath) (store.RevisionRecord, bool, error) {
	at := c.Commit.CommittedAt.Truncate(time.Second)
	for page := (store.Page{Limit: 50}); ; {
		revs, next, err := rd.r.Readers().Documents.Revisions(ctx, uid, page)
		if err != nil {
			return store.RevisionRecord{}, false, err
		}
		for i := range revs {
			if revs[i].Commit == c.Commit.OID && revs[i].Path == path {
				return revs[i], true, nil
			}
			if revs[i].CommitTime.Truncate(time.Second).Before(at) {
				return store.RevisionRecord{}, false, nil
			}
		}
		if next == "" {
			return store.RevisionRecord{}, false, nil
		}
		page.Cursor = next
	}
}

// changeOf maps what a commit did to a document to the protocol's change; a restored document counts as added.
func changeOf(c store.RevisionChange) gen.CommitChange {
	switch c {
	case store.RevisionAdded, store.RevisionRestored:
		return gen.CommitChangeAdded
	case store.RevisionRenamed:
		return gen.CommitChangeRenamed
	case store.RevisionDeleted:
		return gen.CommitChangeDeleted
	default:
		return gen.CommitChangeModified
	}
}

func docChange(rev *store.RevisionRecord) gen.TimelineDocChange {
	d := gen.TimelineDocChange{DocUID: rev.Doc.String(), Path: rev.Path.String(), Change: changeOf(rev.Change)}
	if rev.Change == store.RevisionRenamed && !rev.OldPath.IsZero() {
		d.RenamedFrom = rev.OldPath.String()
	}
	return d
}

func commitInfo(c *store.StoredCommit) *gen.TimelineCommit {
	a := gen.ActorInfo{Kind: gen.ActorKindHuman, Name: strings.TrimSpace(c.Commit.AuthorName)}
	if c.Commit.AgentKind != "" {
		a.Kind = gen.ActorKindAgent
		if a.Name == "" {
			a.Name = c.Commit.AgentKind
		}
	}
	if a.Name == "" {
		a.Name = "unknown"
	}
	return &gen.TimelineCommit{Oid: c.Commit.OID.String(), Subject: c.Commit.Subject, Author: a}
}

func commitEntry(c *store.StoredCommit, docs []gen.TimelineDocChange) gen.TimelineEntry {
	return gen.TimelineEntry{
		EntryID: "commit:" + c.Commit.OID.String(), Kind: kindCommit, At: c.Commit.CommittedAt.UTC(),
		Commit: commitInfo(c), Docs: docs,
	}
}

// commitDocs maps the knowledge files a commit changed to the documents it changed. complete is false when a file
// could not be mapped (the document records are not written yet), so the caller may try again later.
func (rd *reader) commitDocs(ctx context.Context, c *store.StoredCommit) (docs []gen.TimelineDocChange, complete bool, err error) {
	complete = true
	for page := (store.Page{}).Normalize(); ; {
		files, next, err := rd.r.Readers().Index.CommitFiles(ctx, c.Commit.OID, page)
		if err != nil {
			return nil, false, err
		}
		for i := range files {
			f := &files[i]
			if f.Kind != store.FileKnowledge {
				continue
			}
			found, err := rd.fileDocs(ctx, c, f)
			if err != nil {
				return nil, false, err
			}
			if len(found) == 0 {
				complete = false
			}
			docs = append(docs, found...)
		}
		if next == "" {
			return dropRenamedAway(docs), complete, nil
		}
		page.Cursor = next
	}
}

// dropRenamedAway removes the deletion of the old path of a rename: git lists a rename as a file added and a file
// deleted, and the document's rename already says both.
func dropRenamedAway(docs []gen.TimelineDocChange) []gen.TimelineDocChange {
	return slices.DeleteFunc(docs, func(d gen.TimelineDocChange) bool {
		return d.Change == gen.CommitChangeDeleted && slices.ContainsFunc(docs, func(r gen.TimelineDocChange) bool {
			return r.Change == gen.CommitChangeRenamed && r.DocUID == d.DocUID && r.RenamedFrom == d.Path
		})
	})
}

// fileDocs maps one changed file to the documents the commit changed. Revisions follow the default history, so a
// commit on another branch has none: then the file's only document ever (if there is exactly one) stands for it,
// with the change git saw.
func (rd *reader) fileDocs(ctx context.Context, c *store.StoredCommit, f *store.CommitFile) ([]gen.TimelineDocChange, error) {
	path := f.Path
	cands, err := rd.docsAt(ctx, path)
	if err != nil {
		return nil, err
	}
	var out []gen.TimelineDocChange
	for _, uid := range cands {
		rev, ok, err := rd.revisionAt(ctx, uid, c, path)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, docChange(&rev))
		}
	}
	if len(out) == 0 && len(cands) == 1 {
		d := gen.TimelineDocChange{DocUID: cands[0].String(), Path: path.String(), Change: gitChange(f.Status)}
		if d.Change == gen.CommitChangeRenamed && !f.OldPath.IsZero() {
			d.RenamedFrom = f.OldPath.String()
		}
		out = append(out, d)
	}
	return out, nil
}

// gitChange maps git's status letter to the protocol's change; a copy is a new document.
func gitChange(s repo.ChangeStatus) gen.CommitChange {
	switch s {
	case repo.Added, repo.Copied:
		return gen.CommitChangeAdded
	case repo.Deleted:
		return gen.CommitChangeDeleted
	case repo.Renamed:
		return gen.CommitChangeRenamed
	default:
		return gen.CommitChangeModified
	}
}

// workingTree is the entry of the active worktree's uncommitted knowledge files, newest by the snapshot's index
// time; ok is false when there are none (or no worktree snapshot). only, when not zero, narrows it to one document.
func (rd *reader) workingTree(ctx context.Context, only core.DocUID) (e gen.TimelineEntry, ok bool, err error) {
	snap, err := kit.ResolveScope(ctx, rd.r, gen.Scope{RepoID: rd.r.ID().String(), Kind: gen.ScopeKindWorkingTree})
	if errors.Is(err, store.ErrNotFound) {
		return gen.TimelineEntry{}, false, nil
	}
	if err != nil {
		return gen.TimelineEntry{}, false, err
	}
	if snap.Key.Kind == store.SnapshotFolder {
		return gen.TimelineEntry{}, false, nil // a plain folder has nothing committed to be "uncommitted" against
	}
	rows, err := rd.dirtyRows(ctx, &snap)
	if err != nil {
		return gen.TimelineEntry{}, false, err
	}
	var docs []gen.TimelineDocChange
	for i := range rows {
		f := &rows[i]
		uid, found, err := rd.snapshotDoc(ctx, &snap, f.Path)
		if err != nil {
			return gen.TimelineEntry{}, false, err
		}
		if !found || !only.IsZero() && uid != only {
			continue
		}
		ch := gen.CommitChangeModified
		switch f.Status {
		case store.FileUntracked:
			ch = gen.CommitChangeAdded
		case store.FileTombstone:
			ch = gen.CommitChangeDeleted
		case store.FileClean, store.FileModified:
		}
		docs = append(docs, gen.TimelineDocChange{DocUID: uid.String(), Path: f.Path.String(), Change: ch})
	}
	if len(docs) == 0 {
		return gen.TimelineEntry{}, false, nil
	}
	return gen.TimelineEntry{EntryID: workingTreeID, Kind: kindWorkingTree, At: snap.IndexedAt.UTC(), Docs: docs}, true, nil
}

// dirtyRows are the snapshot's own knowledge rows that are not committed: modified and untracked files, and files
// deleted from the disk. A tombstone also stands for a deletion the worktree's branch committed against the default
// snapshot, so tombstones count only when git status lists the path.
func (rd *reader) dirtyRows(ctx context.Context, snap *store.Snapshot) ([]store.SnapshotFile, error) {
	var rows []store.SnapshotFile
	var tombs []store.SnapshotFile
	for page := (store.Page{}).Normalize(); ; {
		files, next, err := rd.r.Readers().Overlays.OverlayRows(ctx, snap.Key, page)
		if err != nil {
			return nil, err
		}
		for i := range files {
			if files[i].Kind != store.FileKnowledge {
				continue
			}
			switch files[i].Status {
			case store.FileModified, store.FileUntracked:
				rows = append(rows, files[i])
			case store.FileTombstone:
				tombs = append(tombs, files[i])
			case store.FileClean:
			}
		}
		if next == "" {
			break
		}
		page.Cursor = next
	}
	if len(tombs) > 0 && snap.Key.Kind == store.SnapshotWorktree {
		dirty := map[core.RepoPath]bool{}
		for e, err := range rd.r.Source().Status(ctx, snap.Key.Name) {
			if err != nil {
				return nil, err
			}
			dirty[e.Path] = true
		}
		for i := range tombs {
			if dirty[tombs[i].Path] {
				rows = append(rows, tombs[i])
			}
		}
	}
	slices.SortFunc(rows, func(a, b store.SnapshotFile) int { return a.Path.Compare(b.Path) })
	return rows, nil
}

// snapshotDoc is the document the snapshot (or the snapshot it overlays) has at path.
func (rd *reader) snapshotDoc(ctx context.Context, snap *store.Snapshot, path core.RepoPath) (core.DocUID, bool, error) {
	keys := []store.SnapshotKey{snap.Key}
	if snap.Base != nil {
		keys = append(keys, *snap.Base)
	}
	for _, k := range keys {
		rec, err := rd.r.Readers().Documents.DocumentAt(ctx, k, path)
		switch {
		case err == nil:
			return rec.Doc, true, nil
		case !errors.Is(err, store.ErrNotFound):
			return core.DocUID{}, false, err
		}
	}
	return core.DocUID{}, false, nil
}
