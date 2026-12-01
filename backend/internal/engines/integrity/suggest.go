package integrity

import (
	"path"
	"strings"
)

// editDistance is the Levenshtein distance of a and b over runes.
func editDistance(a, b string) int {
	x, y := []rune(a), []rune(b)
	prev := make([]int, len(y)+1)
	cur := make([]int, len(y)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(x); i++ {
		cur[0] = i
		for j := 1; j <= len(y); j++ {
			cost := 1
			if x[i-1] == y[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(y)]
}

// closest returns the candidate nearest to name by edit distance, or "" when none is within
// MaxSuggestionDistanceShare of the longer of the two. Ties go to the smallest candidate, so the answer does not
// depend on the order of candidates. The comparison is exact-case: a case-only difference is the case_mismatch rule.
func closest(name string, candidates []string, base func(string) string) string {
	best, bestD := "", -1
	for _, c := range candidates {
		b := base(c)
		if b == name {
			continue
		}
		d := editDistance(name, b)
		if float64(d) > MaxSuggestionDistanceShare*float64(max(len([]rune(name)), len([]rune(b)))) {
			continue
		}
		if bestD < 0 || d < bestD || (d == bestD && c < best) {
			best, bestD = c, d
		}
	}
	return best
}

// Tree is what suggestions are drawn from: the paths of the snapshot's files and the heading anchors of its
// documents by path.
type Tree struct {
	// Files are the repository paths of the snapshot (any order).
	Files []string
	// Anchors are the heading anchors of each document, by path.
	Anchors map[string][]string
	// DeletedPaths and DeletedSymbols are the history of what is gone: for each path (a file) or symbol name that
	// some commit of the default branch's first-parent history removed and the snapshot does not have, the newest
	// such commit. A mention is a missing reference only when its target is here (APP_DESIGN §10.5).
	DeletedPaths   map[string]Deletion
	DeletedSymbols map[string]Deletion
	// Disk is checked before a file is called missing or deleted: a file that exists is never reported as gone (nil:
	// not checked).
	Disk Disk

	byDir       map[string][]string
	deletedDirs map[string]Deletion
}

// index builds the directory index on first use.
func (t *Tree) index() {
	if t.byDir != nil {
		return
	}
	t.byDir = map[string][]string{}
	for _, f := range t.Files {
		d := path.Dir(f)
		t.byDir[d] = append(t.byDir[d], f)
	}
}

// SuggestPath returns the existing file nearest to target, a repository path that does not exist: the closest base
// name in the same directory, or "" for none. A target without a directory part (a wikilink) is searched in the
// whole tree.
func (t *Tree) SuggestPath(target string) string {
	t.index()
	target = strings.TrimPrefix(target, "/")
	if target == "" {
		return ""
	}
	if !strings.Contains(target, "/") && !strings.Contains(target, ".") {
		return closest(target, t.Files, stem)
	}
	// The stems are compared and the extension must agree: "gone-a.md" is not "new.md", and never "new.go".
	ext := path.Ext(target)
	var same []string
	for _, c := range t.byDir[path.Dir(target)] {
		if path.Ext(c) == ext {
			same = append(same, c)
		}
	}
	return closest(stem(target), same, stem)
}

// SuggestAnchor returns the heading anchor of the document at p nearest to anchor, or "".
func (t *Tree) SuggestAnchor(p, anchor string) string {
	return closest(anchor, t.Anchors[p], func(s string) string { return s })
}

func stem(p string) string { return strings.TrimSuffix(path.Base(p), path.Ext(p)) }

// SameNameElsewhere returns the one file of the tree that has exactly target's file name in another folder, or ""
// when there is none or more than one: a file that was deleted from one folder and exists under the same name in
// another was most likely moved there.
func (t *Tree) SameNameElsewhere(target string) string {
	target = strings.Trim(target, "/")
	name := path.Base(target)
	if target == "" || name == "." || !strings.Contains(name, ".") {
		return ""
	}
	found := ""
	for _, f := range t.Files {
		if f != target && path.Base(f) == name {
			if found != "" {
				return ""
			}
			found = f
		}
	}
	return found
}
