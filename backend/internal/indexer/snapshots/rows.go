package snapshots

import (
	"context"
	"errors"
	"fmt"
	"io/fs"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/git/reposource"
	"plumb.app/backend/internal/store"
)

// committedRow is one row of the difference between the default tip and another tip.
type committedRow struct {
	file store.SnapshotFile
	// newVsDefault is true when the default tip does not have the path at all (an added file).
	newVsDefault bool
}

// committed returns the rows of Diff(defaultTip, tip): added, modified and type-changed files as clean rows, a
// deleted file as a tombstone, a rename as a tombstone of the old path and a row of the new one. Availability is
// not set here (see probe). The result is cached by (base, tip) for the length of the next Sync.
func (b *Builder) committed(ctx context.Context, base, tip core.ObjectID) ([]committedRow, error) {
	k := pair{base, tip}
	if rows, ok := b.diffs.get(k); ok {
		return rows, nil
	}
	var rows []committedRow
	if base != tip {
		for c, err := range b.d.Source.Diff(ctx, base, tip) {
			if err != nil {
				return nil, fmt.Errorf("snapshots: diff %s..%s: %w", base, tip, err)
			}
			switch c.Status {
			case repo.Deleted:
				rows = append(rows, tombstone(c.Path))
			case repo.Renamed:
				rows = append(rows, tombstone(c.OldPath), changed(c))
			default:
				if !c.Blob.IsZero() {
					rows = append(rows, changed(c))
				}
			}
		}
	}
	b.diffs.put(k, rows)
	return rows, nil
}

func tombstone(p core.RepoPath) committedRow {
	return committedRow{file: file(p, store.SnapshotFile{Status: store.FileTombstone, Availability: repo.Present})}
}

func changed(c repo.FileChange) committedRow {
	return committedRow{
		file:         file(c.Path, store.SnapshotFile{Content: c.Blob, Status: store.FileClean, Availability: repo.Present}),
		newVsDefault: c.Status == repo.Added || c.Status == repo.Copied || c.Status == repo.Renamed,
	}
}

// probe decides a row's availability exactly as gitingest does for the default snapshot: the disk is asked
// (ReadFile, which reports dataless, offline and not-checked-out without opening the file) only for a sparse
// checkout or a cloud volume, and the object store (ReadBlob, which never fetches) only in a partial clone.
type probe struct {
	b       *Builder
	root    string
	disk    bool
	partial bool
	blobs   map[core.ContentOID]repo.Availability
}

func (b *Builder) newProbe(st *state, root string) *probe {
	cloud := st.volume == repo.VolumeICloudDrive || st.volume == repo.VolumeCloudFiles
	return &probe{
		b: b, root: root, disk: st.facts.Sparse || cloud, partial: st.facts.PartialClone,
		blobs: map[core.ContentOID]repo.Availability{},
	}
}

func (p *probe) availability(ctx context.Context, path core.RepoPath, blob core.ContentOID) (repo.Availability, error) {
	if p.disk {
		_, avail, err := p.b.d.Source.ReadFile(ctx, p.root, path)
		switch {
		case err != nil && !errors.Is(err, fs.ErrNotExist):
			return "", fmt.Errorf("snapshots: disk state of %s: %w", path, err)
		case err == nil && avail != repo.Present:
			return avail, nil
		}
	}
	if p.partial && !blob.IsZero() {
		if a, ok := p.blobs[blob]; ok {
			return a, nil
		}
		_, a, err := p.b.d.Source.ReadBlob(ctx, blob)
		if err != nil {
			return "", fmt.Errorf("snapshots: blob %s: %w", blob, err)
		}
		p.blobs[blob] = a
		return a, nil
	}
	return repo.Present, nil
}

// rowSet is the rows of one snapshot by path, with the rows' "new against default" flag.
type rowSet struct {
	files map[core.RepoPath]store.SnapshotFile
	isNew map[core.RepoPath]bool
}

// newRowSet turns the committed rows into a row set, probing availability of the rows that have content.
func (b *Builder) newRowSet(ctx context.Context, rows []committedRow, p *probe) (*rowSet, error) {
	rs := &rowSet{files: make(map[core.RepoPath]store.SnapshotFile, len(rows)), isNew: map[core.RepoPath]bool{}}
	for _, r := range rows {
		f := r.file
		if b.filter.Skip(f.Path, f.Kind, f.Size) {
			continue // left out by the repository's settings (pathfilter)
		}
		if f.Status != store.FileTombstone {
			a, err := p.availability(ctx, f.Path, f.Content)
			if err != nil {
				return nil, err
			}
			f.Availability = a
		}
		rs.files[f.Path] = f
		if r.newVsDefault {
			rs.isNew[f.Path] = true
		}
	}
	return rs, nil
}

// addStatus layers the uncommitted changes of a worktree over its committed rows: a modified or staged-new file is
// a row with the content oid of its bytes (core.HashBlob), an untracked one the same with status untracked, and a
// file deleted from the disk a tombstone. A directory that holds a .git (a nested repository) is never entered.
func (b *Builder) addStatus(ctx context.Context, st *state, wt repo.Worktree, rs *rowSet) error {
	for e, err := range b.d.Source.Status(ctx, wt.Path) {
		if err != nil {
			return fmt.Errorf("snapshots: status: %w", err)
		}
		if e.FileMode == repo.ModeGitlink || e.FileMode == repo.ModeSymlink {
			b.logger.DebugContext(ctx, "snapshots: status entry is a submodule or symlink; skipped", "path", e.Path.String())
			continue
		}
		if b.filter.Skip(e.Path, classify(e.Path), nil) {
			continue // left out by the repository's settings: never read
		}
		data, avail, rerr := b.d.Source.ReadFile(ctx, wt.Path, e.Path)
		switch {
		case errors.Is(rerr, fs.ErrNotExist):
			b.deleted(rs, e)
			continue
		case errors.Is(rerr, reposource.ErrNotRegular):
			if e.Kind == repo.StatusUntracked {
				b.nested(ctx, wt, e.Path)
			}
			continue
		case errors.Is(rerr, reposource.ErrFileTooLarge):
			b.logger.WarnContext(ctx, "snapshots: file too large to hash; row has no content", "path", e.Path.String())
			avail, data = repo.Present, nil
		case rerr != nil:
			return fmt.Errorf("snapshots: read %s: %w", e.Path, rerr)
		}
		f := file(e.Path, store.SnapshotFile{Availability: avail, Status: store.FileModified})
		if e.Kind == repo.StatusUntracked || (e.Kind == repo.StatusTracked && e.HeadBlob.IsZero()) {
			f.Status = store.FileUntracked
		}
		switch {
		case avail == repo.Present && data != nil:
			f.Content = core.HashBlob(st.algo, data)
			size := int64(len(data))
			f.Size = &size
			if b.filter.Skip(e.Path, f.Kind, f.Size) {
				continue // larger than the repository's limit for its kind
			}
			if f.Status == store.FileModified && f.Content == e.HeadBlob {
				continue // a mode or timestamp change: the content is what HEAD has
			}
		case avail != repo.Present:
			f.Content = e.HeadBlob // the bytes are not readable here; HEAD's blob is the best known
		}
		rs.files[e.Path] = f
	}
	return nil
}

// deleted records a tracked file that is gone from the disk.
func (b *Builder) deleted(rs *rowSet, e repo.StatusEntry) {
	if e.Kind != repo.StatusTracked || e.HeadBlob.IsZero() {
		return // untracked and gone, or staged-new and gone: neither HEAD nor the default shows it
	}
	if rs.isNew[e.Path] {
		delete(rs.files, e.Path) // HEAD added it against the default and the disk removed it again
		return
	}
	rs.files[e.Path] = tombstone(e.Path).file
}

// nested logs a directory that holds its own .git. A file or directory named .git means a repository (or a
// worktree or submodule checkout) lives there; it is offered as a separate repository and never indexed here.
func (b *Builder) nested(ctx context.Context, wt repo.Worktree, dir core.RepoPath) {
	gitPath, err := core.ParseRepoPath(dir.String() + "/.git")
	if err != nil {
		return
	}
	_, _, err = b.d.Source.ReadFile(ctx, wt.Path, gitPath)
	if err == nil || errors.Is(err, reposource.ErrNotRegular) {
		b.logger.InfoContext(ctx, "snapshots: nested repository skipped, offered as a separate repository",
			"path", dir.String(), "worktree", wt.Path)
	}
}
