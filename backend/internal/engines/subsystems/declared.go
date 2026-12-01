package subsystems

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// folderName is one path segment a planned system may be named by.
var folderName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// candidate is a folder the documents name as a part of the project (report WP8, 8c).
type candidate struct {
	folder string
	layout *LayoutEntry
	docs   map[string]bool
}

// MentionFolder returns the folder a missing path mention names files under: its first segment, or its first two
// when the first is one of Containers ("src/ingest/noaa.py" is under "src/ingest"). It reports false for a target
// that names no folder: no slash, a segment that is not a plain name, or something that does not look like a path
// at all ("HTTP/2": the last segment is neither a folder, written with a trailing "/", nor a file with an extension,
// and there are only two segments).
func MentionFolder(target string) (string, bool) {
	t := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(target), "./"), "/")
	dir := strings.HasSuffix(t, "/")
	segs := strings.Split(strings.TrimSuffix(t, "/"), "/")
	if len(segs) < 2 {
		return "", false
	}
	for _, s := range segs {
		if !folderName.MatchString(s) {
			return "", false
		}
	}
	if last := segs[len(segs)-1]; !dir && len(segs) == 2 && !strings.Contains(strings.TrimLeft(last, "."), ".") {
		return "", false
	}
	if Containers[segs[0]] && (len(segs) > 2 || dir) {
		return segs[0] + "/" + segs[1], true
	}
	return segs[0], true
}

// skipPlanned reports whether a folder is never a declared system (step 1): a segment in SkipPlanned or starting
// with ".".
func skipPlanned(folder string) bool {
	for s := range strings.SplitSeq(folder, "/") {
		if strings.HasPrefix(s, ".") || SkipPlanned[strings.ToLower(s)] {
			return true
		}
	}
	return false
}

// declared adds the systems the documents declare (report WP8, 8c): a layout-block entry, or a folder at least
// MinMentionDocs documents name files under. A folder with no file of any kind is planned; a layout-block folder
// with files is implemented, so a planned system keeps its place when its first file arrives. A folder that is a
// system root already, lies inside one or contains one is left alone. An "Other" root at or under a new
// implemented system moves to it. paths are every file of the snapshot, sorted.
func declared(subs []Subsystem, in *Input, paths []string, files []File) []Subsystem {
	cands := map[string]*candidate{}
	get := func(f string) *candidate {
		c := cands[f]
		if c == nil {
			c = &candidate{folder: f, docs: map[string]bool{}}
			cands[f] = c
		}
		return c
	}
	layout := slices.Clone(in.Layout)
	slices.SortStableFunc(layout, func(a, b LayoutEntry) int {
		return cmp.Or(cmp.Compare(a.Doc, b.Doc), cmp.Compare(a.Line, b.Line))
	})
	for i := range layout {
		e := &layout[i]
		f := strings.Trim(e.Folder, "/")
		if !folderName.MatchString(f) {
			continue
		}
		if c := get(f); c.layout == nil {
			c.layout = e
		}
	}
	for _, r := range in.Missing {
		if f, ok := MentionFolder(r.Target); ok {
			get(f).docs[r.Doc] = true
		}
	}
	if len(cands) == 0 {
		return subs
	}
	var roots []string
	var other *Subsystem
	for i := range subs {
		if subs[i].Kind == "other" {
			other = &subs[i]
			continue
		}
		roots = append(roots, subs[i].Roots...)
	}
	folders := make([]string, 0, len(cands))
	for f := range cands {
		folders = append(folders, f)
	}
	slices.Sort(folders)
	var moved []string
	for _, f := range folders {
		c := cands[f]
		if c.layout == nil && len(c.docs) < MinMentionDocs {
			continue
		}
		if skipPlanned(f) || overlaps(roots, f) {
			continue
		}
		i, _ := slices.BinarySearch(paths, f+"/") // paths are sorted
		has := i < len(paths) && under(paths[i], f)
		if has && c.layout == nil {
			continue // a folder only mentions name, with files: the size rules decide
		}
		s := Subsystem{
			Title: Humanise(lastSegment(f)), TitleBasis: "path", Kind: "directory", Roots: []string{f},
			Rule: RuleDeclared, Status: StatusImplemented,
		}
		if c.layout != nil {
			if c.layout.Description != "" {
				s.Reasons = append(s.Reasons, fmt.Sprintf("Listed in the layout in %s: %q", c.layout.Doc, c.layout.Description))
			} else {
				s.Reasons = append(s.Reasons, fmt.Sprintf("Listed in the layout in %s", c.layout.Doc))
			}
		}
		if n := len(c.docs); n == 1 {
			s.Reasons = append(s.Reasons, fmt.Sprintf("1 document names files under %s/", f))
		} else if n > 1 {
			s.Reasons = append(s.Reasons, fmt.Sprintf("%d documents name files under %s/", n, f))
		}
		if !has {
			s.Status = StatusPlanned
			s.Reasons = append(s.Reasons, "No files yet")
		} else {
			moved = append(moved, f)
		}
		subs = append(subs, s)
		roots = append(roots, f)
	}
	if other != nil && len(moved) > 0 {
		subs = reshapeOther(subs, roots, files, moved)
	}
	return subs
}

// overlaps reports whether folder f is one of roots, lies inside one, or contains one.
func overlaps(roots []string, f string) bool {
	for _, r := range roots {
		if r == f || under(f, r) || under(r, f) {
			return true
		}
	}
	return false
}

// under reports whether path p lies strictly inside folder dir.
func under(p, dir string) bool { return strings.HasPrefix(p, dir+"/") }

// reshapeOther moves the "Other" roots at or under the moved folders to their new systems and counts again the
// source files outside every system; "Other" is dropped when no root is left.
func reshapeOther(subs []Subsystem, roots []string, files []File, moved []string) []Subsystem {
	out := subs[:0]
	for _, s := range subs {
		if s.Kind != "other" {
			out = append(out, s)
			continue
		}
		s.Roots = slices.DeleteFunc(slices.Clone(s.Roots), func(r string) bool {
			return slices.ContainsFunc(moved, func(m string) bool { return r == m || under(r, m) })
		})
		if len(s.Roots) == 0 {
			continue
		}
		set := map[string]bool{}
		for _, r := range roots {
			set[r] = true
		}
		n := 0
		for _, f := range files {
			if _, ok := longestRoot(set, f.Path); !ok {
				n++
			}
		}
		s.Reasons = []string{fmt.Sprintf("%d source files outside every subsystem", n)}
		out = append(out, s)
	}
	return out
}
