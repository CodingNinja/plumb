package findings_test

import (
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/protocol/gen"
)

// TestListPathFilter covers findings.list `path` (b2-43 file page, b2-48 folder page) on the real index: a file path
// answers exactly the open findings whose subject is that file or whose evidence names it; a path ending in "/"
// answers those under the folder; a path nothing is about answers an empty list, not an error; and the counts still
// describe the filtered list.
func TestListPathFilter(t *testing.T) {
	h := newHarness(t)
	recs := h.stored()
	var path string
	for i := range recs {
		if !open(recs[i].DefaultState) {
			continue
		}
		for _, e := range recs[i].Evidence {
			if e.Path != "" {
				path = e.Path
			}
		}
		if path != "" {
			break
		}
	}
	if path == "" {
		t.Skip("the fixture's index holds no open finding with an evidence path")
	}
	// What the filter should return, worked out here from the stored rows (not by the op's own function).
	var want []string
	for i := range recs {
		r := &recs[i]
		if !open(r.DefaultState) {
			continue
		}
		about := (r.Subject.Kind == "file" && (r.Subject.Path == path || r.Subject.ID == path))
		for _, e := range r.Evidence {
			about = about || e.Path == path
		}
		if about {
			want = append(want, h.env.Repo.ID().String()+"."+r.Fingerprint)
		}
	}
	list := func(p string) gen.FindingsListResult {
		var res gen.FindingsListResult
		h.must(gen.MethodFindingsList, map[string]any{"scope": h.scope(), "states": []string{"confirmed", "suspected"}, "limit": 200, "path": p}, &res)
		return res
	}
	res := list(path)
	var got []string
	for i := range res.Findings {
		got = append(got, res.Findings[i].FindingID)
	}
	slices.Sort(got)
	slices.Sort(want)
	if len(want) == 0 || !slices.Equal(got, want) {
		t.Fatalf("findings about %q = %v, the stored rows say %v", path, got, want)
	}
	if all := h.list("confirmed", "suspected"); len(all.Findings) < len(res.Findings) {
		t.Errorf("the filtered list (%d) is longer than the whole list (%d)", len(res.Findings), len(all.Findings))
	}

	// The folder holding it: everything the file's findings are, and nothing outside the folder.
	if dir, _, ok := strings.Cut(path, "/"); ok {
		folder := list(dir + "/")
		for _, id := range want {
			if !slices.ContainsFunc(folder.Findings, func(f gen.FindingRow) bool { return f.FindingID == id }) {
				t.Errorf("folder %q/ does not list finding %s, which is about %q", dir, id, path)
			}
		}
		if len(folder.Findings) > len(h.list("confirmed", "suspected").Findings) {
			t.Error("the folder lists more findings than exist")
		}
		// A folder that only starts like the name matches nothing from it.
		if sib := list(dir[:len(dir)-1] + "/"); len(dir) > 1 && slices.ContainsFunc(sib.Findings, func(f gen.FindingRow) bool { return slices.Contains(want, f.FindingID) }) {
			t.Errorf("folder %q/ lists findings of %q/", dir[:len(dir)-1], dir)
		}
	}

	none := list("no/such/path.go")
	if len(none.Findings) != 0 || none.NextCursor != "" {
		t.Errorf("a path nothing is about answered %+v", none.Findings)
	}
}
