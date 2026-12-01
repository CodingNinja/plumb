package integrity

import "strings"

// Deletion is what the repository's history says about a path or a symbol that is gone: the newest commit of the
// default branch's first-parent history that removed it (a delete, or the old side of a rename), as the adapter read
// it from commit_files. The engine never asks git; a name with no Deletion never existed in that history (or the
// index has not walked that far), and is not a missing reference.
type Deletion struct {
	// Commit is the object id of the deleting commit (shown shortened).
	Commit string
	// At is the commit's time in Unix milliseconds (orders deletions) and Date its UTC date, "2006-01-02" (shown).
	At   int64
	Date string
	// RenamedTo is the path the deleting commit moved the file to ("" for a plain delete).
	RenamedTo string
}

// shortCommit is the length of a commit id in a title or fix prompt.
const shortCommit = 7

func (d Deletion) short() string {
	if len(d.Commit) > shortCommit {
		return d.Commit[:shortCommit]
	}
	return d.Commit
}

// DeletedPath returns the deletion of the file or directory p, or false when history knows no such deletion. A
// directory counts as deleted at the newest deletion of anything under it.
func (t *Tree) DeletedPath(p string) (Deletion, bool) {
	p = strings.Trim(p, "/")
	if p == "" {
		return Deletion{}, false
	}
	if d, ok := t.DeletedPaths[p]; ok {
		return d, true
	}
	if t.deletedDirs == nil {
		t.deletedDirs = map[string]Deletion{}
		for f, d := range t.DeletedPaths {
			for dir := parentDir(f); dir != ""; dir = parentDir(dir) {
				if old, ok := t.deletedDirs[dir]; !ok || d.At > old.At || (d.At == old.At && d.Commit > old.Commit) {
					d.RenamedTo = "" // a directory is not renamed by one of its files
					t.deletedDirs[dir] = d
				}
			}
		}
	}
	d, ok := t.deletedDirs[p]
	return d, ok
}

// DeletedSymbol returns the deletion of the code symbol called name, or false when history knows none.
func (t *Tree) DeletedSymbol(name string) (Deletion, bool) {
	d, ok := t.DeletedSymbols[name]
	return d, ok
}

func parentDir(p string) string {
	dir, _, ok := strings.CutLast(p, "/")
	if !ok {
		return ""
	}
	return dir
}

// DiskState is what the disk says about a path the index does not have. "" means nothing is there.
type DiskState string

// Disk answers whether a repository path that is not in the snapshot exists in the working copy anyway (kept out of
// git on purpose). The adapter supplies it (indexer/diskfacts); a nil Disk knows nothing and checks nothing.
type Disk interface {
	Lookup(path string) DiskState
}

// KeptOutOfGit reports whether the file or folder p, which the snapshot does not list, is kept out of git on
// purpose: it exists in the working copy, or the repository's ignore rules cover it. Such a path is neither
// missing, nor deleted, nor "not built yet".
func (t *Tree) KeptOutOfGit(p string) bool { return t.onDisk(p) }

// onDisk reports whether the file or folder p exists on the disk although the snapshot does not list it, or is
// covered by an ignore rule.
func (t *Tree) onDisk(p string) bool {
	if t == nil || t.Disk == nil {
		return false
	}
	p = strings.Trim(p, "/")
	return p != "" && t.Disk.Lookup(p) != ""
}
