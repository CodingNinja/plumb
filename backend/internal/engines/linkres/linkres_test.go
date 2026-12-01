package linkres

import (
	"reflect"
	"slices"
	"testing"

	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/markdown/parse"
)

type fake struct {
	files    map[string]Availability
	dirs     []string
	ignored  []string
	defExact []string
	anchors  map[string][]string
	docs     map[string]string
	stems    map[string][]string
	renames  map[string]string
	symbols  map[string][]string
	cmds     Commands
}

func (f *fake) InTree(p string) (Availability, bool) { a, ok := f.files[p]; return a, ok }
func (f *fake) IsDir(p string) bool                  { return slices.Contains(f.dirs, p) }
func (f *fake) CaseFold(p string) []string {
	var out []string
	for q := range f.files {
		if lower(q) == lower(p) {
			out = append(out, q)
		}
	}
	return out
}
func (f *fake) DefaultTreeHasExact(p string) bool { return slices.Contains(f.defExact, p) }
func (f *fake) IgnoredOnDisk(p string) bool       { return slices.Contains(f.ignored, p) }
func (f *fake) Anchors(p string) (map[string]struct{}, bool) {
	a, ok := f.anchors[p]
	m := map[string]struct{}{}
	for _, x := range a {
		m[x] = struct{}{}
	}
	return m, ok
}
func (f *fake) DocAt(p string) string                   { return f.docs[p] }
func (f *fake) Stems(s string) []string                 { return f.stems[s] }
func (f *fake) RenameSuccessor(p string) (string, bool) { r, ok := f.renames[p]; return r, ok }
func (f *fake) SymbolsNamed(n string) []string          { return f.symbols[n] }
func (f *fake) Commands() Commands                      { return f.cmds }
func (f *fake) PathsEndingWith(s string) []string {
	var out []string
	for q := range f.files {
		if q == s || len(q) > len(s) && q[len(q)-len(s)-1] == '/' && q[len(q)-len(s):] == s {
			out = append(out, q)
		}
	}
	return out
}

func lower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}

func world() *fake {
	return &fake{
		files: map[string]Availability{
			"docs/a.md": OnDisk, "docs/b.md": OnDisk, "docs/Guide.md": OnDisk, "src/main.go": OnDisk,
			"sparse/far.md": NotCheckedOut, "cloud/x.md": Dataless, "lfs/blob.bin": BlobUnavailable,
			"x/util.go": OnDisk, "y/util.go": OnDisk, "z/only.go": OnDisk, "README.md": OnDisk,
			"notes/Plan.md": OnDisk, "other/plan.md": OnDisk, "scripts/run.sh": OnDisk,
		},
		dirs:     []string{"docs", "src", "."},
		ignored:  []string{"build/out.txt"},
		defExact: []string{"readme.md"},
		anchors:  map[string][]string{"docs/a.md": {"intro", "Setup"}, "docs/b.md": {"top"}},
		docs:     map[string]string{"docs/a.md": "uid-a", "docs/Guide.md": "uid-g", "sparse/far.md": "uid-far"},
		stems:    map[string][]string{"a": {"docs/a.md"}, "Plan": {"other/plan.md", "notes/Plan.md", "notes/Plan.md"}},
		renames:  map[string]string{"docs/old.md": "docs/a.md"},
		symbols:  map[string][]string{"parse_packet_v2": {"k2"}, "decode": {"k9", "k1"}, "Both": {"b", "a"}},
		cmds: Commands{
			Scripts: []string{"build", "lint"}, MakeTargets: []string{"test", "lint"},
			JustTargets: []string{"ship"}, PackageManager: "pnpm",
		},
	}
}

// rel is a link in docs/b.md to path, written root-relative ("/path") so that the cases read as repo paths.
func rel(path, anchor string) Link {
	if path != "" {
		path = "/" + path
	}
	return Link{Kind: doc.LinkInline, TargetPath: path, TargetAnchor: anchor, FromDocPath: "docs/b.md"}
}

// near is a link in docs/b.md to target as written, relative to docs/.
func near(target string) Link {
	return Link{Kind: doc.LinkInline, TargetPath: target, FromDocPath: "docs/b.md"}
}

func TestResolve(t *testing.T) {
	tests := []struct {
		name string
		l    Link
		want Resolution
	}{
		{"external", Link{Kind: doc.LinkInline, External: true, Raw: "https://x"}, Resolution{Status: ExternalUnchecked}},
		{"url mention", Link{Kind: doc.LinkURLMention}, Resolution{Status: ExternalUnchecked}},
		{"outside leading ..", rel("../x.md", ""), Resolution{Status: OutsideRepo}},
		{"outside bare ..", rel("..", ""), Resolution{Status: OutsideRepo}},
		{"outside relative", near("../../x.md"), Resolution{Status: OutsideRepo}},
		{"relative sibling", near("a.md"), Resolution{Status: OK, TargetPath: "docs/a.md", TargetDoc: "uid-a"}},
		{"relative up", near("../README.md"), Resolution{Status: OK, TargetPath: "README.md"}},
		{"relative own dir", near("."), Resolution{Status: OK, TargetPath: "docs"}},
		{"outside empty", rel("", ""), Resolution{Status: OutsideRepo}},
		{"ok", rel("docs/a.md", ""), Resolution{Status: OK, TargetPath: "docs/a.md", TargetDoc: "uid-a"}},
		{"ok anchor", rel("docs/a.md", "intro"), Resolution{Status: OK, TargetPath: "docs/a.md", TargetDoc: "uid-a"}},
		{"anchor case", rel("docs/a.md", "setup"), Resolution{Status: OK, TargetPath: "docs/a.md", TargetDoc: "uid-a"}},
		{"missing anchor", rel("docs/a.md", "nope"), Resolution{Status: MissingAnchor, TargetPath: "docs/a.md", TargetDoc: "uid-a"}},
		{"anchor into source", rel("src/main.go", "L10"), Resolution{Status: OK, TargetPath: "src/main.go"}},
		{"fragment only", rel("", "top"), Resolution{Status: OK, TargetPath: "docs/b.md"}},
		{"fragment only missing", rel("", "zzz"), Resolution{Status: MissingAnchor, TargetPath: "docs/b.md"}},
		{"sparse", rel("sparse/far.md", "anything"), Resolution{Status: OKNotCheckedOut, TargetPath: "sparse/far.md", TargetDoc: "uid-far"}},
		{"dataless", rel("cloud/x.md", ""), Resolution{Status: OKNotCheckedOut, TargetPath: "cloud/x.md"}},
		{"blob unavailable", rel("lfs/blob.bin", ""), Resolution{Status: OKNotCheckedOut, TargetPath: "lfs/blob.bin"}},
		{"case mismatch", rel("docs/guide.md", ""), Resolution{Status: CaseMismatch, TargetPath: "docs/Guide.md", TargetDoc: "uid-g", Candidates: []string{"docs/Guide.md"}}},
		{"case-only rename suppressed", rel("readme.md", ""), Resolution{Status: OK, TargetPath: "readme.md"}},
		{"ignored", rel("build/out.txt", ""), Resolution{Status: IgnoredTarget, TargetPath: "build/out.txt"}},
		{"dir", rel("docs", ""), Resolution{Status: OK, TargetPath: "docs"}},
		{"root dir", rel(".", ""), Resolution{Status: OK, TargetPath: "."}},
		{"missing", rel("docs/none.md", ""), Resolution{Status: MissingFile, TargetPath: "docs/none.md"}},
		{"renamed", rel("docs/old.md", ""), Resolution{Status: MissingFile, TargetPath: "docs/old.md", RenamedTo: "docs/a.md"}},
		{"import ok", Link{Kind: doc.LinkImport, TargetPath: "docs/a.md"}, Resolution{Status: OK, TargetPath: "docs/a.md", TargetDoc: "uid-a"}},
		{"import missing", Link{Kind: doc.LinkImport, TargetPath: "docs/zz.md"}, Resolution{Status: MissingFile, TargetPath: "docs/zz.md"}},
		{"wikilink unique", Link{Kind: doc.LinkWikilink, Destination: "a"}, Resolution{Status: OK, TargetPath: "docs/a.md", TargetDoc: "uid-a"}},
		{"wikilink anchor missing", Link{Kind: doc.LinkWikilink, Destination: "a", TargetAnchor: "q"}, Resolution{Status: MissingAnchor, TargetPath: "docs/a.md", TargetDoc: "uid-a"}},
		{"wikilink ambiguous", Link{Kind: doc.LinkWikilink, Destination: "Plan"}, Resolution{Status: Ambiguous, Candidates: []string{"notes/Plan.md", "other/plan.md"}}},
		{"wikilink missing", Link{Kind: doc.LinkWikilink, Destination: "nope"}, Resolution{Status: MissingFile}},
		{"path mention unique", Link{Kind: doc.LinkPathMention, TargetPath: "only.go"}, Resolution{Status: OK, TargetPath: "z/only.go"}},
		{"path mention ambiguous", Link{Kind: doc.LinkPathMention, TargetPath: "util.go"}, Resolution{Status: Ambiguous, Candidates: []string{"x/util.go", "y/util.go"}}},
		{"path mention exact wins", Link{Kind: doc.LinkPathMention, TargetPath: "docs/a.md"}, Resolution{Status: OK, TargetPath: "docs/a.md", TargetDoc: "uid-a"}},
		{"path mention sparse", Link{Kind: doc.LinkPathMention, TargetPath: "far.md"}, Resolution{Status: OKNotCheckedOut, TargetPath: "sparse/far.md", TargetDoc: "uid-far"}},
		{"path mention directory", Link{Kind: doc.LinkPathMention, TargetPath: "docs/"}, Resolution{Status: OK, TargetPath: "docs"}},
		{"path mention directory bare", Link{Kind: doc.LinkPathMention, TargetPath: "src"}, Resolution{Status: OK, TargetPath: "src"}},
		{"path mention missing", Link{Kind: doc.LinkPathMention, TargetPath: "docs/old.md"}, Resolution{Status: MissingFile, TargetPath: "docs/old.md", RenamedTo: "docs/a.md"}},
		{"symbol ok", Link{Kind: doc.LinkSymbolMention, Destination: "parse_packet_v2()"}, Resolution{Status: OK, TargetSymbolKey: "k2"}},
		{"symbol qualified", Link{Kind: doc.LinkSymbolMention, Destination: "CanFrame.decode"}, Resolution{Status: OK, TargetSymbolKey: "k1", Candidates: []string{"k1", "k9"}}},
		{"symbol missing", Link{Kind: doc.LinkSymbolMention, Destination: "nothing"}, Resolution{Status: MissingSymbol}},
		{"cmd pnpm script", Link{Kind: doc.LinkCommandMention, Destination: "pnpm build"}, Resolution{Status: OK}},
		{"cmd pnpm run", Link{Kind: doc.LinkCommandMention, Destination: "pnpm run lint"}, Resolution{Status: OK}},
		{"cmd builtin", Link{Kind: doc.LinkCommandMention, Destination: "pnpm install"}, Resolution{Status: OK}},
		{"cmd missing script", Link{Kind: doc.LinkCommandMention, Destination: "pnpm run deploy"}, Resolution{Status: MissingCommand}},
		{"cmd wrong manager", Link{Kind: doc.LinkCommandMention, Destination: "npm run build"}, Resolution{Status: MissingCommand}},
		{"cmd make ok", Link{Kind: doc.LinkCommandMention, Destination: "$ make test lint"}, Resolution{Status: OK}},
		{"cmd make missing", Link{Kind: doc.LinkCommandMention, Destination: "make deploy"}, Resolution{Status: MissingCommand}},
		{"cmd make chained", Link{Kind: doc.LinkCommandMention, Destination: "make test && make ship"}, Resolution{Status: MissingCommand}},
		{"cmd make -C", Link{Kind: doc.LinkCommandMention, Destination: "make -C sub deploy"}, Resolution{Status: OK}},
		{"cmd just", Link{Kind: doc.LinkCommandMention, Destination: "just ship now"}, Resolution{Status: OK}},
		{"cmd just missing", Link{Kind: doc.LinkCommandMention, Destination: "just nope"}, Resolution{Status: MissingCommand}},
		{"cmd script file", Link{Kind: doc.LinkCommandMention, Destination: "./scripts/run.sh"}, Resolution{Status: OK}},
		{"cmd script file missing", Link{Kind: doc.LinkCommandMention, Destination: "./scripts/gone.sh"}, Resolution{Status: MissingCommand}},
		{"cmd other tool", Link{Kind: doc.LinkCommandMention, Destination: "swift test --filter X"}, Resolution{Status: OK}},
		{"cmd pnpm filter value", Link{Kind: doc.LinkCommandMention, Destination: "pnpm --filter app build"}, Resolution{Status: OK}},
		{"cmd pnpm filter missing script", Link{Kind: doc.LinkCommandMention, Destination: "pnpm --filter app deploy"}, Resolution{Status: MissingCommand}},
		{"cmd make -j number", Link{Kind: doc.LinkCommandMention, Destination: "make -j 4 test"}, Resolution{Status: OK}},
		{"cmd make -j bare", Link{Kind: doc.LinkCommandMention, Destination: "make -j deploy"}, Resolution{Status: MissingCommand}},
		{"cmd env prefix", Link{Kind: doc.LinkCommandMention, Destination: "CI=1 make lint"}, Resolution{Status: OK}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := Resolve(&tc.l, world())
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestWrittenThenJoinIsNormalizeTarget: storing the written form and joining it with the document's path later
// resolves a destination exactly as the adapter's parse.NormalizeTarget does at that path.
func TestWrittenThenJoinIsNormalizeTarget(t *testing.T) {
	dests := []string{
		"a.md", "./a.md", "../a.md", "../../a.md", "../../../a.md", "/a.md", "/docs/../a.md", "/../a.md", "sub/../../x",
		"a%20b.md", "a.md?raw=1#top", "#top", "", "https://x.org/a.md", "//cdn/a.md", ".", "./", "/", "..", "dir/",
		" spaced.md ", "%2e%2e/x.md",
	}
	docs := []string{"README.md", "docs/b.md", "docs/deep/c.md", "a/b/c/d.md"}
	for _, d := range docs {
		for _, dest := range dests {
			want := parse.NormalizeTarget(d, dest).Path
			if got := Join(Written(dest), d); got != want {
				t.Errorf("doc %q, destination %q: Join(Written) = %q, NormalizeTarget = %q", d, dest, got, want)
			}
		}
	}
}

func TestCaseMismatchOrdering(t *testing.T) {
	w := world()
	w.files["docs/GUIDE.md"] = OnDisk
	got := Resolve(new(rel("docs/guide.md", "")), w)
	want := []string{"docs/GUIDE.md", "docs/Guide.md"}
	if got.Status != CaseMismatch || !reflect.DeepEqual(got.Candidates, want) || got.TargetPath != want[0] {
		t.Fatalf("got %+v", got)
	}
}

func TestDeterministic(t *testing.T) {
	l := Link{Kind: doc.LinkPathMention, TargetPath: "util.go"}
	first := Resolve(&l, world())
	for range 50 {
		if got := Resolve(&l, world()); !reflect.DeepEqual(got, first) {
			t.Fatalf("got %+v, first %+v", got, first)
		}
	}
}
