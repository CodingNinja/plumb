package mcp

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"os"
	"path/filepath"
)

// An agent works in one checked-out copy of a repository (often a worktree of its own) and reads Plumb's answers as
// being about that copy. When the index has no copy of it, another copy answers: the default branch, usually. The
// envelope says which (index.worktree, branch, head), but agents do not compare envelopes with their own folder, so
// the text says it in one plain line.

// otherCopyNotice returns the line to put before an answer that is about a different copy than the one the caller
// works in, or "" when it is about the caller's own copy or nothing can be told. caller is the folder the call was
// made for (the working directory or repo_path); index is the answer's envelope.
func otherCopyNotice(caller string, index map[string]jsontext.Value) string {
	str := func(k string) string {
		var s string
		if v, ok := index[k]; ok {
			_ = json.Unmarshal(v, &s)
		}
		return s
	}
	answered := str("worktree")
	if caller == "" || answered == "" {
		return ""
	}
	mine := copyRootOf(caller)
	if mine == "" || samePath(mine, answered) {
		return ""
	}
	about := sanitise(answered, maxLine)
	if b := str("branch"); b != "" {
		about += ", branch " + sanitise(b, maxLine)
	}
	if h := str("head"); h != "" {
		about += ", commit " + sanitise(h, maxLine)
	}
	return "This answer is about another copy of the repository (" + about + "), not the copy you are working in (" +
		sanitise(mine, maxLine) + "): Plumb has not read your copy yet. Files you changed or added here are not in it."
}

// copyRootOf walks up from dir to the folder that holds a .git entry (a folder for the main checkout, a file for a
// linked worktree): the root of the copy dir is in. "" when there is none.
func copyRootOf(dir string) string {
	dir = filepath.Clean(dir)
	for {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

// samePath compares two folders with symbolic links resolved, so a linked working directory does not warn falsely.
func samePath(a, b string) bool {
	if ra, err := filepath.EvalSymlinks(a); err == nil {
		a = ra
	}
	if rb, err := filepath.EvalSymlinks(b); err == nil {
		b = rb
	}
	return filepath.Clean(a) == filepath.Clean(b)
}
