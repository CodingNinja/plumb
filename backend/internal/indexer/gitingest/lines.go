package gitingest

import (
	"context"
	"fmt"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/git/history"
	"plumb.app/backend/internal/store"
)

// lineCounter is the optional extension of a repo.Source that counts changed lines without reading the files it is
// told to skip (the git source implements it). A source without it (a fake, a plain folder) leaves every count nil, as a binary file's.
type lineCounter interface {
	LineCounts(ctx context.Context, wanted []history.CommitChanges) (map[core.ObjectID][]repo.FileChange, error)
}

// countLines fills LinesAdded and LinesDeleted of the files in batch whose kind the index uses (countsLines),
// asking the source once for the batch and telling it to skip the other files: those keep nil counts and git never
// reads their content for them.
func (g *Ingester) countLines(ctx context.Context, batch []store.CommitRecord) error {
	counter, ok := g.src.(lineCounter)
	if !ok {
		return nil
	}
	var wanted []history.CommitChanges
	for i := range batch {
		w := history.CommitChanges{Commit: batch[i].Commit.OID}
		used := false
		for j := range batch[i].Files {
			if f := &batch[i].Files[j]; countsLines(f.Kind) {
				used = true
			} else {
				w.Skip = append(w.Skip, f.Path)
			}
		}
		if used {
			wanted = append(wanted, w)
		}
	}
	counted, err := counter.LineCounts(ctx, wanted)
	if err != nil {
		return fmt.Errorf("gitingest: line counts: %w", err)
	}
	for i := range batch {
		byPath := map[core.RepoPath]repo.FileChange{}
		for _, c := range counted[batch[i].Commit.OID] {
			byPath[c.Path] = c
		}
		for j := range batch[i].Files {
			f := &batch[i].Files[j]
			if c, ok := byPath[f.Path]; ok && countsLines(f.Kind) {
				f.LinesAdded, f.LinesDeleted = c.LinesAdded, c.LinesDeleted
			}
		}
	}
	return nil
}
