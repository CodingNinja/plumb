package subsystems

import (
	"fmt"
	"slices"
	"testing"
)

func files(dir string, n int) []File {
	var out []File
	for i := range n {
		out = append(out, File{Path: fmt.Sprintf("%s/f%d.go", dir, i), Lines: 10})
	}
	return out
}

func keys(r Result) []string {
	var k []string
	for _, s := range r.Subsystems {
		k = append(k, s.Key)
	}
	return k
}

func TestModulesWinAndDirectoriesSegment(t *testing.T) {
	var fs []File
	fs = append(fs, files("kit/Sources/Core", 8)...)
	fs = append(fs, files("backend/internal/store", 10)...)
	fs = append(fs, files("backend/internal/derive", 10)...)
	fs = append(fs, files("backend/internal/tiny", 2)...)
	fs = append(fs, files("tools", 3)...)
	res := Derive(&Input{Files: fs, Modules: []ModuleRoot{{Name: "Core", Dir: "kit/Sources/Core", Manifest: "kit/Package.swift"}}})
	got := keys(res)
	want := []string{"backend-internal-derive", "backend-internal-store", "kit-sources-core", "other"}
	if !slices.Equal(got, want) {
		t.Fatalf("keys = %v, want %v", got, want)
	}
	for _, s := range res.Subsystems {
		if s.Key == "kit-sources-core" && (s.Kind != "module" || s.Title != "Core" || s.Files != 8 || s.Lines != 80) {
			t.Errorf("module = %+v", s)
		}
		if s.Key == "backend-internal-store" && (s.Kind != "directory" || s.Title != "Store" || len(s.Reasons) == 0) {
			t.Errorf("directory = %+v", s)
		}
	}
}

func TestStopsAtEightyPercent(t *testing.T) {
	var fs []File
	fs = append(fs, files("a", 40)...)
	fs = append(fs, files("b", 40)...)
	fs = append(fs, files("c", 10)...)
	fs = append(fs, files("d", 10)...)
	res := Derive(&Input{Files: fs})
	if got, want := keys(res), []string{"a", "b", "other"}; !slices.Equal(got, want) {
		t.Fatalf("keys = %v, want %v", got, want)
	}
}

func TestMembership(t *testing.T) {
	var fs []File
	fs = append(fs, files("a", 10)...)
	fs = append(fs, files("b", 10)...)
	in := &Input{
		Files: fs,
		Docs:  []Doc{{ID: "d1", Path: "a/README.md"}, {ID: "d2", Path: "docs/x.md"}, {ID: "d3", Path: "docs/y.md"}},
		Refs: []Ref{
			{Doc: "d2", Kind: RefLink, Target: "a/f1.go"}, {Doc: "d2", Kind: RefPath, Target: "b/f2.go"},
			{Doc: "d2", Kind: RefPath, Target: "b/f3.go"}, {Doc: "d3", Kind: RefHeading, Target: "a"},
		},
	}
	res := Derive(in)
	by := map[string]Member{}
	for _, m := range res.Members {
		by[m.Subsystem+"/"+m.Doc] = m
	}
	if m, ok := by["a/d1"]; !ok || m.Weight != 1 || m.Tier != TierStructural {
		t.Errorf("d1 in a = %+v %v", m, ok)
	}
	if m, ok := by["a/d2"]; !ok || m.Tier != TierDirect {
		t.Errorf("d2 in a = %+v %v", m, ok)
	}
	if _, ok := by["b/d2"]; !ok {
		t.Error("d2 is a member of b (share 1.6/2.6)")
	}
	if m, ok := by["a/d3"]; !ok || m.Tier != TierStructural || m.Reason != "heading" {
		t.Errorf("d3 in a = %+v %v", m, ok)
	}
}

func TestCoverage(t *testing.T) {
	cases := []struct {
		in   []MemberDoc
		want string
	}{
		{nil, Missing},
		{[]MemberDoc{{TierStructural, "fresh"}}, Thin},
		{[]MemberDoc{{TierDirect, "stale"}}, Thin},
		{[]MemberDoc{{TierDirect, "stale"}, {TierDirect, "drifting"}}, Documented},
	}
	for _, c := range cases {
		if got := Coverage(c.in); got != c.want {
			t.Errorf("Coverage(%v) = %s, want %s", c.in, got, c.want)
		}
	}
}

func TestOverrides(t *testing.T) {
	var fs []File
	fs = append(fs, files("a/x", 5)...)
	fs = append(fs, files("a/y", 5)...)
	fs = append(fs, files("b", 10)...)
	res := Derive(&Input{Files: fs, Docs: []Doc{{ID: "d1", Path: "a/x/R.md"}, {ID: "d2", Path: "b/R.md"}}})
	paths := map[string]string{"d1": "a/x/R.md", "d2": "b/R.md"}

	r := ApplyOverrides(&res, []Override{
		{ID: "o1", Op: OpRename, Key: "b", Value: "Bee", At: 1},
		{ID: "o2", Op: OpNotASystem, Key: "nope", At: 2},
	}, fs, paths)
	for _, s := range r.Subsystems {
		if s.Key == "b" && (s.Title != "Bee" || s.TitleBasis != "user" || s.Reasons[len(s.Reasons)-1] != "override o1: rename") {
			t.Errorf("rename = %+v", s)
		}
	}
	if len(r.Subsystems) != len(res.Subsystems) {
		t.Error("an override of an unknown key changed the set")
	}

	m := ApplyOverrides(&res, []Override{{ID: "o3", Op: OpMerge, Key: "b", Value: "a", At: 1}}, fs, paths)
	if got := keys(m); !slices.Equal(got, []string{"a"}) {
		t.Fatalf("merge keys = %v", got)
	}
	if m.Subsystems[0].Files != 20 || len(m.Subsystems[0].Roots) != 2 {
		t.Errorf("merged = %+v", m.Subsystems[0])
	}

	n := ApplyOverrides(&res, []Override{{ID: "o4", Op: OpNotASystem, Key: "a", At: 1}}, fs, paths)
	if got := keys(n); !slices.Equal(got, []string{"b"}) {
		t.Errorf("not_a_system keys = %v", got)
	}

	sp := ApplyOverrides(&res, []Override{{ID: "o5", Op: OpSplit, Key: "a", At: 1,
		Value: `{"parts":[{"title":"X","root":"a/x"},{"title":"Y","root":"a/y"}]}`}}, fs, paths)
	if got := keys(sp); !slices.Equal(got, []string{"a-x", "a-y", "b"}) {
		t.Fatalf("split keys = %v", got)
	}
	if sp.Subsystems[0].Files != 5 {
		t.Errorf("part files = %d", sp.Subsystems[0].Files)
	}
	for _, mm := range sp.Members {
		if mm.Doc == "d1" && mm.Subsystem != "a-x" {
			t.Errorf("d1 went to %s", mm.Subsystem)
		}
	}
}
