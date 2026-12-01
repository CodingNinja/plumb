package objects

import (
	"bytes"
	"context"
	"iter"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
)

// TreeLister lists every file of a commit with `ls-tree -r -z --full-tree -l <commit>` (§10.2).
//
// In a partial clone `-l` is left out: it reads every blob's size and so lazily fetches each missing blob, even
// with GIT_NO_LAZY_FETCH=1 (decisions/m2-06-ls-tree-size-in-partial-clones.md). Entries then have Size -1; ask
// Reader.Info for the size of a blob that is present.
type TreeLister struct {
	target       Target
	partialClone bool
}

// NewTreeLister returns a lister for the repository in target.
func NewTreeLister(target Target, partialClone bool) *TreeLister {
	return &TreeLister{target: target, partialClone: partialClone}
}

// List yields the entries of the tree of commit (a commit or tree id) in git's order. Stopping early ends the git
// process. A failure is yielded as the last element.
func (l *TreeLister) List(ctx context.Context, commit core.ObjectID) iter.Seq2[repo.TreeEntry, error] {
	args := []string{"ls-tree", "-r", "-z", "--full-tree"}
	if !l.partialClone {
		args = append(args, "-l")
	}
	args = append(args, commit.String())
	return func(yield func(repo.TreeEntry, error) bool) {
		if commit.IsZero() {
			yield(repo.TreeEntry{}, malformed("zero commit id", nil))
			return
		}
		for record, err := range l.target.Runner.Records(ctx, l.target.invocation(args...), 0) {
			if err != nil {
				yield(repo.TreeEntry{}, err)
				return
			}
			entry, err := parseTreeRecord(record)
			if !yield(entry, err) || err != nil {
				return
			}
		}
	}
}

// parseTreeRecord parses `<mode> SP <type> SP <oid> [SP+ <size>] TAB <path>`.
func parseTreeRecord(record []byte) (repo.TreeEntry, error) {
	meta, path, ok := cut(record, '\t')
	if !ok {
		return repo.TreeEntry{}, malformed("tree record", record)
	}
	fields := bytes.Fields(meta)
	if len(fields) != 3 && len(fields) != 4 {
		return repo.TreeEntry{}, malformed("tree record", record)
	}
	mode, ok := parseOctal(fields[0])
	if !ok {
		return repo.TreeEntry{}, malformed("tree mode", record)
	}
	entry := repo.TreeEntry{Mode: repo.Mode(mode), Size: -1}
	var err error
	if entry.Path, err = parseRepoPath(path); err != nil {
		return repo.TreeEntry{}, err
	}
	switch string(fields[1]) {
	case "blob":
		entry.Blob, err = parseBlobID(fields[2])
	case "commit":
		entry.Gitlink, err = parseObjectID(fields[2])
	default:
		return repo.TreeEntry{}, malformed("tree entry type", record)
	}
	if err != nil {
		return repo.TreeEntry{}, err
	}
	if len(fields) == 4 && string(fields[3]) != "-" {
		if entry.Size, ok = parseDecimal(fields[3]); !ok {
			return repo.TreeEntry{}, malformed("tree size", record)
		}
	}
	return entry, nil
}
