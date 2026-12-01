package engine

import "path"

// DocName is the file's own name ("SPEC.md") for a repository path: the subject a card title leads with
// (design/copy/finding-cards.md, rule 2).
func DocName(p string) string { return path.Base(p) }

// DocNames are the names of two documents a title mentions together. When both files have the same name (two
// README.md files in different folders) the names alone would not say which is which, so the paths are used.
func DocNames(a, b string) (string, string) {
	if path.Base(a) == path.Base(b) {
		return a, b
	}
	return path.Base(a), path.Base(b)
}
