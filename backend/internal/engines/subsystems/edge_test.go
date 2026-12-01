package subsystems

import (
	"fmt"
	"reflect"
	"slices"
	"testing"
)

func TestEmptyInput(t *testing.T) {
	res := Derive(&Input{})
	if len(res.Subsystems) != 0 || len(res.Members) != 0 {
		t.Fatalf("empty input gave %+v", res)
	}
}

func TestContainerExpansion(t *testing.T) {
	var fs []File
	fs = append(fs, files("src/alpha", 8)...)
	fs = append(fs, files("src/beta", 8)...)
	fs = append(fs, files("internal/gamma", 8)...)
	fs = append(fs, files("lib/delta", 8)...)
	fs = append(fs, files("zeta", 8)...)
	res := Derive(&Input{Files: fs})
	got := keys(res)
	for _, c := range []string{"src", "internal", "lib"} {
		if slices.Contains(got, c) {
			t.Errorf("container %s became a subsystem: %v", c, got)
		}
	}
	for _, want := range []string{"src-alpha", "src-beta", "internal-gamma", "lib-delta"} {
		if !slices.Contains(got, want) {
			t.Errorf("missing %s in %v", want, got)
		}
	}
}

func TestThresholds(t *testing.T) {
	// 5 files: below MinFiles even though the share is fine.
	var fs []File
	fs = append(fs, files("five", 5)...)
	fs = append(fs, files("aasix", 6)...)
	for i := range 10 {
		fs = append(fs, files(fmt.Sprintf("pad%d", i), 6)...)
	}
	res := Derive(&Input{Files: fs})
	got := keys(res)
	if slices.Contains(got, "five") || !slices.Contains(got, "aasix") {
		t.Errorf("keys = %v, want aasix but not five", got)
	}
	// A directory above 40% splits into children that qualify.
	fs = nil
	fs = append(fs, files("big/one", 10)...)
	fs = append(fs, files("big/two", 10)...)
	fs = append(fs, files("other1", 6)...)
	fs = append(fs, files("other2", 6)...)
	fs = append(fs, files("other3", 6)...)
	res = Derive(&Input{Files: fs})
	got = keys(res)
	if slices.Contains(got, "big") || !slices.Contains(got, "big-one") || !slices.Contains(got, "big-two") {
		t.Errorf("big not split: %v", got)
	}
	// A directory above 40% with no qualifying child stays whole.
	fs = nil
	fs = append(fs, files("huge", 50)...)
	fs = append(fs, files("a", 6)...)
	fs = append(fs, files("b", 6)...)
	res = Derive(&Input{Files: fs})
	if !slices.Contains(keys(res), "huge") {
		t.Errorf("huge not kept whole: %v", keys(res))
	}
	// Below 1%: 6 files among 1000 is 0.6%.
	fs = files("tiny", 6)
	for i := range 20 {
		fs = append(fs, files(fmt.Sprintf("d%02d", i), 47)...)
	}
	res = Derive(&Input{Files: fs})
	if slices.Contains(keys(res), "tiny") {
		t.Errorf("tiny below 1%% became a subsystem")
	}
}

func TestOtherRootsCapped(t *testing.T) {
	var fs []File
	for i := range 150 {
		fs = append(fs, files(fmt.Sprintf("leaf%03d", i), 1)...)
	}
	res := Derive(&Input{Files: fs})
	if len(res.Subsystems) != 1 || res.Subsystems[0].Key != OtherKey {
		t.Fatalf("keys = %v", keys(res))
	}
	if n := len(res.Subsystems[0].Roots); n != MaxOtherRoots {
		t.Errorf("other roots = %d, want %d", n, MaxOtherRoots)
	}
	if res.Subsystems[0].Kind != "other" || res.Subsystems[0].Title != "Other" {
		t.Errorf("other = %+v", res.Subsystems[0])
	}
}

func TestRootFilesBelongToNoSubsystem(t *testing.T) {
	fs := []File{{Path: "main.go", Lines: 5}, {Path: "go.mod", Lines: 1}}
	res := Derive(&Input{Files: fs})
	if len(res.Subsystems) != 0 {
		t.Errorf("root files made subsystems: %v", keys(res))
	}
}

func TestModuleWithoutFilesAndRootDirIgnored(t *testing.T) {
	fs := files("a", 10)
	res := Derive(&Input{Files: fs, Modules: []ModuleRoot{
		{Name: "Ghost", Dir: "ghost", Manifest: "ghost/Package.swift"},
		{Name: "Root", Dir: ".", Manifest: "Package.swift"},
		{Name: "Empty", Dir: "", Manifest: "x"},
	}})
	for _, s := range res.Subsystems {
		if s.Kind == "module" {
			t.Errorf("unexpected module %+v", s)
		}
	}
}

func TestKeyCollisionAndSlug(t *testing.T) {
	cases := map[string]string{"Kit/Sources/Core": "kit-sources-core", "a_b..c": "a-b-c", "/x/": "x", "": ""}
	for in, want := range cases {
		if got := Slug(in); got != want {
			t.Errorf("Slug(%q) = %q, want %q", in, got, want)
		}
	}
	// "a-b" and "a/b" both slug to a-b: keys stay unique.
	var fs []File
	fs = append(fs, files("a-b", 8)...)
	fs = append(fs, files("a_b", 8)...)
	fs = append(fs, files("c", 8)...)
	res := Derive(&Input{Files: fs})
	seen := map[string]bool{}
	for _, s := range res.Subsystems {
		if seen[s.Key] {
			t.Errorf("duplicate key %s", s.Key)
		}
		seen[s.Key] = true
	}
	if !seen["a-b"] || !seen["a-b-2"] {
		t.Errorf("keys = %v, want a-b and a-b-2", keys(res))
	}
}

func TestHumanise(t *testing.T) {
	cases := map[string]string{"store": "Store", "CanDecoder": "Can decoder", "my_pkg-name": "My pkg name", "": ""}
	for in, want := range cases {
		if got := Humanise(in); got != want {
			t.Errorf("Humanise(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCrossCuttingDocIsNoMember(t *testing.T) {
	var fs []File
	for _, d := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j"} {
		fs = append(fs, files(d, 8)...)
	}
	// One path reference to each of five subsystems: each share 0.2 < 0.25.
	in := &Input{Files: fs, Docs: []Doc{{ID: "x", Path: "docs/x.md"}}}
	for _, d := range []string{"a", "b", "c", "d", "e"} {
		in.Refs = append(in.Refs, Ref{Doc: "x", Kind: RefPath, Target: d + "/f0.go"})
	}
	res := Derive(in)
	for _, m := range res.Members {
		if m.Doc == "x" {
			t.Errorf("cross-cutting doc became member: %+v", m)
		}
	}
}

func TestWeights(t *testing.T) {
	fs := append(files("a", 8), files("b", 8)...)
	in := &Input{Files: fs, Docs: []Doc{{ID: "d", Path: "docs/d.md"}}, Refs: []Ref{
		{Doc: "d", Kind: RefLink, Target: "a/f0.go"},
		{Doc: "d", Kind: RefSymbol, Target: "b/f0.go"},
	}}
	res := Derive(in)
	by := map[string]Member{}
	for _, m := range res.Members {
		by[m.Subsystem] = m
	}
	const eps = 1e-9
	if w := by["a"].Weight; w < 1.0/1.6-eps || w > 1.0/1.6+eps {
		t.Errorf("a weight = %v, want %v", w, 1.0/1.6)
	}
	if w := by["b"].Weight; w < 0.6/1.6-eps || w > 0.6/1.6+eps {
		t.Errorf("b weight = %v, want %v", w, 0.6/1.6)
	}
	if by["a"].Tier != TierDirect || by["b"].Tier != TierDirect {
		t.Errorf("tiers = %v %v", by["a"].Tier, by["b"].Tier)
	}
	if by["b"].Reason != "symbol" || by["a"].Reason != "link" {
		t.Errorf("reasons = %q %q", by["a"].Reason, by["b"].Reason)
	}
}

func TestHeadingTokenCountsOncePerDocAndSubsystem(t *testing.T) {
	fs := append(files("a", 8), files("b", 8)...)
	in := &Input{Files: fs, Docs: []Doc{{ID: "d", Path: "docs/d.md"}}, Refs: []Ref{
		{Doc: "d", Kind: RefHeading, Target: "a"}, {Doc: "d", Kind: RefHeading, Target: "a"},
		{Doc: "d", Kind: RefPath, Target: "b/f1.go"},
	}}
	res := Derive(in)
	for _, m := range res.Members {
		if m.Subsystem == "a" && m.Doc == "d" {
			want := 0.3 / 1.1
			if m.Weight < want-1e-9 || m.Weight > want+1e-9 {
				t.Errorf("heading weight = %v, want %v", m.Weight, want)
			}
			return
		}
	}
	t.Error("d is not a member of a")
}

func TestDeterministicUnderInputOrder(t *testing.T) {
	var fs []File
	for _, d := range []string{"a", "b", "c", "d"} {
		fs = append(fs, files(d, 8)...)
	}
	in := &Input{Files: fs, Docs: []Doc{{ID: "d1", Path: "a/R.md"}, {ID: "d2", Path: "docs/b.md"}},
		Refs: []Ref{{Doc: "d2", Kind: RefLink, Target: "b/f0.go"}, {Doc: "d2", Kind: RefPath, Target: "c/f0.go"}}}
	want := Derive(in)
	for range 5 {
		in2 := &Input{Files: slices.Clone(fs), Docs: slices.Clone(in.Docs), Refs: slices.Clone(in.Refs)}
		slices.Reverse(in2.Files)
		slices.Reverse(in2.Refs)
		slices.Reverse(in2.Docs)
		if got := Derive(in2); !reflect.DeepEqual(got, want) {
			t.Fatalf("result depends on input order:\n%+v\n%+v", got, want)
		}
	}
	if !slices.IsSorted(keys(want)) {
		t.Errorf("subsystems not sorted by key: %v", keys(want))
	}
}

func TestDuplicateFilesCountedOnce(t *testing.T) {
	fs := files("a", 8)
	fs = append(fs, fs...)
	res := Derive(&Input{Files: fs})
	if len(res.Subsystems) != 1 || res.Subsystems[0].Files != 8 {
		t.Errorf("got %+v", res.Subsystems)
	}
}

func TestCoverageMoreCases(t *testing.T) {
	cases := []struct {
		in   []MemberDoc
		want string
	}{
		{[]MemberDoc{{TierDirect, "fresh"}}, Documented},
		{[]MemberDoc{{TierDirect, "unknown"}}, Documented},
		{[]MemberDoc{{TierDirect, "exempt"}}, Documented},
		{[]MemberDoc{{TierStructural, "fresh"}, {TierDirect, "stale"}}, Thin},
		{[]MemberDoc{{TierStructural, "fresh"}, {TierDirect, "fresh"}}, Documented},
		{[]MemberDoc{}, Missing},
	}
	for _, c := range cases {
		if got := Coverage(c.in); got != c.want {
			t.Errorf("Coverage(%v) = %s, want %s", c.in, got, c.want)
		}
	}
}

func TestOverrideErrorPaths(t *testing.T) {
	fs := append(files("a/x", 5), files("a/y", 5)...)
	fs = append(fs, files("b", 10)...)
	res := Derive(&Input{Files: fs})
	base := len(res.Subsystems)
	paths := map[string]string{}
	bad := []Override{
		{ID: "1", Op: OpRename, Key: "b", Value: "", At: 1},
		{ID: "2", Op: OpMerge, Key: "b", Value: "zzz", At: 2},
		{ID: "3", Op: OpMerge, Key: "b", Value: "b", At: 3},
		{ID: "4", Op: OpSplit, Key: "a", Value: "not json", At: 4},
		{ID: "5", Op: OpSplit, Key: "a", Value: `{"parts":[{"title":"X","root":"elsewhere"}]}`, At: 5},
		{ID: "6", Op: "bogus", Key: "b", Value: "x", At: 6},
	}
	for _, o := range bad {
		out := ApplyOverrides(&res, []Override{o}, fs, paths)
		if len(out.Subsystems) < base-0 && o.Op != OpNotASystem {
			t.Errorf("override %s lost subsystems: %v", o.ID, keys(out))
		}
	}
	// The input must not be mutated.
	again := Derive(&Input{Files: fs})
	if !reflect.DeepEqual(res, again) {
		t.Error("ApplyOverrides mutated its input")
	}
}

func TestOverridesOrderedByTimeThenID(t *testing.T) {
	fs := files("b", 10)
	res := Derive(&Input{Files: fs})
	a := ApplyOverrides(&res, []Override{
		{ID: "o2", Op: OpRename, Key: "b", Value: "Second", At: 2},
		{ID: "o1", Op: OpRename, Key: "b", Value: "First", At: 1},
	}, fs, nil)
	if a.Subsystems[0].Title != "Second" {
		t.Errorf("later override should win, got %q", a.Subsystems[0].Title)
	}
	b := ApplyOverrides(&res, []Override{
		{ID: "o1", Op: OpRename, Key: "b", Value: "First", At: 1},
		{ID: "o2", Op: OpRename, Key: "b", Value: "Second", At: 2},
	}, fs, nil)
	if !reflect.DeepEqual(a, b) {
		t.Error("override order in the slice changes the result")
	}
}
