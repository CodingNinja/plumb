package content

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/store/infra"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport"
	"plumb.app/backend/internal/testsupport/m2env"
)

func TestAttrMatcher(t *testing.T) {
	type file struct{ dir, text string }
	tests := []struct {
		name  string
		files []file
		want  map[string]bool
	}{
		{"star and suffix", []file{{"", "*.gen.md linguist-generated"}}, map[string]bool{
			"a.gen.md": true, "x/y/a.gen.md": true, "a.md": false, "gen.md": false,
		}},
		{"anchored double star", []file{{"", "docs/api/** linguist-generated=true"}}, map[string]bool{
			"docs/api/a.md": true, "docs/api/x/y/b.md": true, "docs/api": false, "docs/b.md": false, "x/docs/api/a.md": false,
		}},
		{"leading slash and middle double star", []file{{"", "/gen/**/out.md linguist-generated\n/top.md linguist-generated"}}, map[string]bool{
			"gen/out.md": true, "gen/a/b/out.md": true, "gen/a/other.md": false, "top.md": true, "x/top.md": false,
		}},
		{"later line wins", []file{{"", "*.md linguist-generated\ndocs/keep.md -linguist-generated\n*.txt linguist-generated"}}, map[string]bool{
			"docs/a.md": true, "docs/keep.md": false, "a.txt": true,
		}},
		{"explicit false and unspecified", []file{{"", "* linguist-generated\nb.md linguist-generated=false\nc.md !linguist-generated"}}, map[string]bool{
			"a.md": true, "b.md": false, "c.md": false,
		}},
		{"deeper file wins", []file{{"", "*.md linguist-generated"}, {"docs", "keep.md -linguist-generated\n*.x linguist-generated"}}, map[string]bool{
			"a.md": true, "docs/a.md": true, "docs/keep.md": false, "docs/s/keep.md": false, "docs/z.x": true, "z.x": false,
		}},
		{"nested file scopes to its directory", []file{{"sub", "a.md linguist-generated\nx/b.md linguist-generated"}}, map[string]bool{
			"sub/a.md": true, "sub/d/a.md": true, "a.md": false, "other/a.md": false, "sub/x/b.md": true, "sub/b.md": false,
		}},
		{"order of files given does not matter", []file{{"docs", "keep.md -linguist-generated"}, {"", "*.md linguist-generated"}}, map[string]bool{
			"docs/keep.md": false, "docs/o.md": true,
		}},
		{"classes, escapes and ranges", []file{{"", "[a-c]?.md linguist-generated\nweird\\*.md linguist-generated\nn[!0-9].md linguist-generated"}}, map[string]bool{
			"b1.md": true, "d1.md": false, "weird*.md": true, "weirdx.md": false, "na.md": true, "n5.md": false,
		}},
		{"other attributes, comments, macros, dir patterns", []file{{"", "# c\n[attr]gen linguist-generated\n*.md text\nd/ linguist-generated\n\"q.md\" linguist-generated\n*.go -text linguist-generated"}}, map[string]bool{
			"a.md": false, "d/a.md": false, "q.md": false, "m.go": true,
		}},
		{"last mention on a line wins", []file{{"", "*.md linguist-generated -linguist-generated"}}, map[string]bool{"a.md": false}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var fs []attrFile
			for _, f := range tc.files {
				fs = append(fs, parseAttrFile(f.dir, []byte(f.text)))
			}
			m := newAttrMatcher(fs)
			for p, want := range tc.want {
				if got := m.Generated(p); got != want {
					t.Errorf("Generated(%q) = %v, want %v", p, got, want)
				}
			}
		})
	}
}

func TestNormalizeHeading(t *testing.T) {
	tests := []struct {
		level int
		in    string
		want  string
	}{
		{1, "Class C0001", "class"},
		{1, "Interface: `IFoo`", "interface"},
		{2, "Method getFooBar (v2)", "method id #"},
		{2, "Defined in", "defined in"},
		{3, "snake_case.thing", "id"},
		{2, "  ", ""},
	}
	for _, tc := range tests {
		if got := normalizeHeading(tc.level, tc.in); got != tc.want {
			t.Errorf("normalizeHeading(%d, %q) = %q, want %q", tc.level, tc.in, got, tc.want)
		}
	}
	a := skeletonSignature([]skeletonHeading{{1, "Class A1"}, {2, "Methods"}})
	b := skeletonSignature([]skeletonHeading{{1, "Class B22"}, {2, "methods"}})
	c := skeletonSignature([]skeletonHeading{{1, "Class A1"}, {3, "Methods"}})
	if a != b || a == c || skeletonSignature(nil) != "" {
		t.Errorf("signatures a=%s b=%s c=%s", a, b, c)
	}
}

// headingAdapter reads headings with a trivial '#' scan (test helper only).
type headingAdapter struct{ *fakeAdapter }

func (a headingAdapter) Extract(ctx context.Context, in contract.Input) (contract.Output, error) {
	out, err := a.fakeAdapter.Extract(ctx, in)
	if err != nil {
		return out, err
	}
	out.Sections = nil
	out.Links = nil
	for i, line := range strings.Split(string(in.Bytes), "\n") {
		level := len(line) - len(strings.TrimLeft(line, "#"))
		if level == 0 || level > 6 || !strings.HasPrefix(line[level:], " ") {
			continue
		}
		text := strings.TrimSpace(line[level:])
		out.Sections = append(out.Sections, contract.SectionRecord{
			Ordinal: len(out.Sections), Parent: doc.NoSection, Level: level, Heading: text, Anchor: strings.ToLower(strings.ReplaceAll(text, " ", "-")),
			Range: doc.SourceRange{StartLine: i + 1, EndLine: i + 1},
		})
	}
	if strings.Contains(string(in.Bytes[:min(len(in.Bytes), 4096)]), "Do not edit") {
		out.Content.Generated = doc.GeneratedMarker
	}
	return out, nil
}

func (a headingAdapter) Match(core.RepoPath, contract.Sniff) (int, bool) { return 1, true }

// headingSelector sends every file the fake selector would give its main adapter to the heading adapter.
type headingSelector struct {
	*fakeSelector
	heading headingAdapter
}

func (s *headingSelector) Select(p core.RepoPath, sniff []byte) (contract.Adapter, bool) {
	a, ok := s.fakeSelector.Select(p, sniff)
	if ok && a == contract.Adapter(s.main) {
		return s.heading, true
	}
	return a, ok
}

func generatedEnv(t *testing.T, name string) *env {
	t.Helper()
	root := filepath.Join(testsupport.Sandbox(t, "edge", name), name)
	e := newEnv(t, root, func(g *m2env.Git, db *infra.DB, id repo.RepoID) *m2env.Repo { return g.Open(t, root, db, id) })
	ha := headingAdapter{newFake("fake-md", false)}
	sel := &headingSelector{fakeSelector: e.sel, heading: ha}
	var err error
	e.pass, err = New(&Deps{Source: e.spy, Index: e.r.Reader, Overlays: e.overlays, Content: e.contents, Selector: sel, Clock: e.clock})
	storetest.NoErr(t, err, "New")
	storetest.NoErr(t, e.r.Ingester.Ingest(t.Context()), "Ingest")
	return e
}

func TestGeneratedDocsFixture(t *testing.T) {
	e := generatedEnv(t, "generatedDocs")
	key := e.defaultKey()
	e.ingest(key)
	res, err := e.pass.MarkGenerated(t.Context(), key)
	storetest.NoErr(t, err, "MarkGenerated")

	reasons := map[string]map[string]int{}
	for _, f := range e.files(key) {
		name := f.Path.String()
		if !isKnowledgePath(name) {
			continue
		}
		c, err := e.contents.Content(t.Context(), f.Content)
		storetest.NoErr(t, err, "Content "+name)
		group := "other"
		if d := filepath.Dir(name); strings.HasPrefix(d, "docs/api/") {
			group = filepath.Base(d)
		}
		if reasons[group] == nil {
			reasons[group] = map[string]int{}
		}
		reasons[group][c.GeneratedReason]++
	}
	want := map[string]map[string]int{
		"classes":    {"linguist-generated": 1000},
		"interfaces": {"template-signature": 1012},
		"modules":    {"marker": 1000},
		"other":      {"": 0}, // filled from the count below: docs/api/index.md, docs/overview.md and the README
	}
	if n := reasons["other"][""]; n < 2 {
		t.Fatalf("other docs: %v", reasons["other"])
	}
	want["other"][""] = reasons["other"][""]
	for g, w := range want {
		for r, n := range w {
			if reasons[g][r] != n {
				t.Errorf("group %s reason %q: %d docs, want %d (all: %v)", g, r, reasons[g][r], n, reasons[g])
			}
		}
		if len(reasons[g]) != len(w) {
			t.Errorf("group %s has reasons %v, want only %v", g, reasons[g], w)
		}
	}
	if res.Linguist != 1000 || res.Template != 1012 || res.Marker != 1000 {
		t.Errorf("result %+v", res)
	}

	// A second run changes nothing.
	again, err := e.pass.MarkGenerated(t.Context(), key)
	storetest.NoErr(t, err, "MarkGenerated again")
	if again.Written != 0 || again.Linguist != res.Linguist || again.Template != res.Template {
		t.Errorf("rerun %+v after %+v", again, res)
	}
}
