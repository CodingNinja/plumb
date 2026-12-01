package objects

import (
	"context"
	"iter"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
)

// IndexEntry is one record of `ls-files -z -s --cached --others --exclude-standard`: an index entry, or an
// untracked path that is not ignored.
type IndexEntry struct {
	Path      core.RepoPath
	Untracked bool            // true: not in the index (Mode, Blob, Gitlink and Stage are zero)
	Mode      repo.Mode       // the index entry's mode
	Blob      core.ContentOID // set for files and symlinks
	Gitlink   core.ObjectID   // set for a submodule (ModeGitlink)
	Stage     int             // 0, or 1 to 3 for the sides of a conflict
}

// IndexLister enumerates the files git considers part of the repository (§10.1: git is the oracle for ignores).
type IndexLister struct{ target Target }

// NewIndexLister returns a lister for the repository in target.
func NewIndexLister(target Target) *IndexLister { return &IndexLister{target: target} }

// List yields tracked and untracked-not-ignored paths. Stopping early ends the git process.
func (l *IndexLister) List(ctx context.Context) iter.Seq2[IndexEntry, error] {
	inv := l.target.invocation("ls-files", "-z", "-s", "--cached", "--others", "--exclude-standard")
	return func(yield func(IndexEntry, error) bool) {
		for record, err := range l.target.Runner.Records(ctx, inv, 0) {
			if err != nil {
				yield(IndexEntry{}, err)
				return
			}
			entry, err := parseIndexRecord(record)
			if !yield(entry, err) || err != nil {
				return
			}
		}
	}
}

// parseIndexRecord tells a staged record from an untracked path by shape (decisions/m2-06-ls-files-untracked-shape.md):
// six octal digits, a space, a 40 or 64 hex id, a space, a stage digit 0 to 3 and a tab.
func parseIndexRecord(record []byte) (IndexEntry, error) {
	if entry, ok := parseStaged(record); ok {
		return entry, nil
	}
	path, err := parseRepoPath(record)
	if err != nil {
		return IndexEntry{}, err
	}
	return IndexEntry{Path: path, Untracked: true}, nil
}

func parseStaged(record []byte) (IndexEntry, bool) {
	const modeLen = 6
	for _, hexLen := range []int{40, 64} {
		head := modeLen + 1 + hexLen + 1 + 1
		if len(record) <= head || record[head] != '\t' || record[modeLen] != ' ' || record[modeLen+1+hexLen] != ' ' {
			continue
		}
		mode, ok := parseOctal(record[:modeLen])
		oid := record[modeLen+1 : modeLen+1+hexLen]
		stage := record[head-1]
		if !ok || !isHex(oid) || stage < '0' || stage > '3' {
			continue
		}
		path, err := core.ParseRepoPath(string(record[head+1:]))
		if err != nil {
			continue
		}
		entry := IndexEntry{Path: path, Mode: repo.Mode(mode), Stage: int(stage - '0')}
		var perr error
		if entry.Mode == repo.ModeGitlink {
			entry.Gitlink, perr = core.ParseObjectID(string(oid))
		} else {
			entry.Blob, perr = core.ParseContentOID(string(oid))
		}
		if perr != nil {
			continue
		}
		return entry, true
	}
	return IndexEntry{}, false
}
