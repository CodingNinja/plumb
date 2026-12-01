package instructions_test

import (
	"fmt"
	"math/rand"
	"reflect"
	"slices"
	"testing"

	"plumb.app/backend/internal/engines/instructions"
)

func ccm(layer string, globs ...string) []instructions.Membership {
	return []instructions.Membership{{Tool: "claude-code", Layer: layer, Globs: globs, Imports: true}}
}

func TestStacksDeterministicUnderInputOrder(t *testing.T) {
	files := []instructions.File{
		{Doc: "d1", Path: "CLAUDE.md", Bytes: 100, Members: ccm("root", "**")},
		{Doc: "d2", Path: "api/CLAUDE.md", Bytes: 50, Members: ccm("nested", "api/**")},
		{Doc: "d3", Path: "web/CLAUDE.md", Bytes: 50, Members: ccm("nested", "web/**")},
		{Doc: "d4", Path: "CLAUDE.local.md", Bytes: 5, Members: ccm("local", "**")},
		{Doc: "a", Path: "AGENTS.md", Bytes: 10, Members: []instructions.Membership{{Tool: "codex", Layer: "root", Globs: []string{"**"}}}},
	}
	want := instructions.Stacks(tools, slices.Clone(files))
	rng := rand.New(rand.NewSource(1))
	for i := 0; i < 20; i++ {
		f := slices.Clone(files)
		rng.Shuffle(len(f), func(a, b int) { f[a], f[b] = f[b], f[a] })
		if got := instructions.Stacks(tools, f); !reflect.DeepEqual(got, want) {
			t.Fatalf("order-dependent result:\n%+v\n%+v", got, want)
		}
	}
	// ordered by agent then directory
	for i := 1; i < len(want); i++ {
		a, b := want[i-1], want[i]
		if a.Agent > b.Agent || (a.Agent == b.Agent && a.Directory >= b.Directory) {
			t.Fatalf("not sorted: %v then %v", a, b)
		}
	}
}

func TestStacksEmptyAndUnrelated(t *testing.T) {
	if got := instructions.Stacks(tools, nil); len(got) != 0 {
		t.Fatalf("no files, want no stacks: %+v", got)
	}
	files := []instructions.File{{Doc: "x", Path: "notes.md", Bytes: 9}}
	if got := instructions.Stacks(tools, files); len(got) != 0 {
		t.Fatalf("file with no membership must not make a stack: %+v", got)
	}
	if _, ok := instructions.Lookup(nil, "claude-code", "a"); ok {
		t.Fatal("lookup in nothing")
	}
}

func TestStacksCollapseUnchangedDirectories(t *testing.T) {
	// A nested file whose scope starts at "api" but a second one whose scope starts at the root: only root and api differ.
	files := []instructions.File{
		{Doc: "d1", Path: "CLAUDE.md", Bytes: 36, Members: ccm("root", "**")},
		{Doc: "d2", Path: "api/CLAUDE.md", Bytes: 36, Members: ccm("nested", "api/**")},
	}
	st := instructions.Stacks(tools, files)
	var dirs []string
	for _, s := range st {
		dirs = append(dirs, s.Directory)
	}
	if !slices.Equal(dirs, []string{"", "api"}) {
		t.Fatalf("kept dirs %v", dirs)
	}
	deep, _ := instructions.Lookup(st, "claude-code", "api/v1/x/y")
	if deep.Directory != "api" {
		t.Fatalf("longest prefix: %q", deep.Directory)
	}
	sib, _ := instructions.Lookup(st, "claude-code", "apix")
	if sib.Directory != "" {
		t.Fatalf("apix is not under api: %q", sib.Directory)
	}
	// A nested scope that adds nothing new (same doc set) is collapsed.
	same := []instructions.File{{Doc: "d1", Path: "CLAUDE.md", Bytes: 36, Members: ccm("root", "**", "src/**")}}
	if st := instructions.Stacks(tools, same); len(st) != 1 {
		t.Fatalf("unchanged stack must not be repeated: %+v", st)
	}
}

func TestImportCycleAndSharedImport(t *testing.T) {
	files := []instructions.File{
		{Doc: "d1", Path: "CLAUDE.md", Bytes: 36, Members: ccm("root", "**"), Imports: []instructions.Import{
			{Raw: "b.md", Resolved: true, TargetDoc: "d2", TargetPath: "b.md"},
			{Raw: "c.md", Resolved: true, TargetDoc: "d3", TargetPath: "c.md"}}},
		{Doc: "d2", Path: "b.md", Bytes: 36, Imports: []instructions.Import{{Raw: "CLAUDE.md", Resolved: true, TargetDoc: "d1", TargetPath: "CLAUDE.md"},
			{Raw: "c.md", Resolved: true, TargetDoc: "d3", TargetPath: "c.md"}}},
		{Doc: "d3", Path: "c.md", Bytes: 36},
	}
	s, _ := instructions.Lookup(instructions.Stacks(tools, files), "claude-code", "")
	if got, want := paths(s), []string{"CLAUDE.md", "b.md", "c.md"}; !slices.Equal(got, want) {
		t.Fatalf("cycle/dup not deduplicated: %v", got)
	}
	if s.TokensEst != 30 {
		t.Fatalf("each doc counted once: %d", s.TokensEst)
	}
}

func TestImportsOnlyFollowedWhereToolAllows(t *testing.T) {
	files := []instructions.File{
		{Doc: "a", Path: "AGENTS.md", Bytes: 36, Members: []instructions.Membership{{Tool: "codex", Layer: "root", Globs: []string{"**"}}},
			Imports: []instructions.Import{{Raw: "x.md", Resolved: true, TargetDoc: "x", TargetPath: "x.md"}}},
		{Doc: "x", Path: "x.md", Bytes: 36},
	}
	s, _ := instructions.Lookup(instructions.Stacks(tools, files), "codex", "")
	if len(s.Entries) != 1 || len(s.Entries[0].Imports) != 0 {
		t.Fatalf("codex does not follow @imports: %+v", s)
	}
}

func TestImportDepthLimit(t *testing.T) {
	n := instructions.MaxImportDepth + 3
	var files []instructions.File
	for i := 0; i < n; i++ {
		f := instructions.File{Doc: fmt.Sprint("d", i), Path: fmt.Sprintf("f%d.md", i), Bytes: 36}
		if i == 0 {
			f.Path = "CLAUDE.md"
			f.Members = ccm("root", "**")
		}
		if i+1 < n {
			f.Imports = []instructions.Import{{Raw: "n", Resolved: true, TargetDoc: fmt.Sprint("d", i+1), TargetPath: "n"}}
		}
		files = append(files, f)
	}
	s, _ := instructions.Lookup(instructions.Stacks(tools, files), "claude-code", "")
	if len(s.Entries) != instructions.MaxImportDepth+1 {
		t.Fatalf("chain followed %d entries, want %d", len(s.Entries), instructions.MaxImportDepth+1)
	}
}

func TestResolvedImportToUnknownDocIsNotFollowed(t *testing.T) {
	files := []instructions.File{{Doc: "d1", Path: "CLAUDE.md", Bytes: 36, Members: ccm("root", "**"),
		Imports: []instructions.Import{{Raw: "img.png", Resolved: true, TargetDoc: "", TargetPath: "img.png"}}}}
	s, _ := instructions.Lookup(instructions.Stacks(tools, files), "claude-code", "")
	if len(s.Entries) != 1 || len(s.Entries[0].BrokenImports) != 0 || len(s.Entries[0].Imports) != 1 {
		t.Fatalf("%+v", s.Entries)
	}
}

func TestCursorLegacyFileLayerOrder(t *testing.T) {
	files := []instructions.File{
		{Doc: "l", Path: ".cursorrules", Bytes: 10, Members: []instructions.Membership{{Tool: "cursor", Layer: "legacy-file", Globs: []string{"**"}}}},
		{Doc: "r", Path: ".cursor/rules/a.mdc", Bytes: 10, Members: []instructions.Membership{{Tool: "cursor", Layer: "matching-rules", Globs: []string{"**"}}}},
	}
	s, _ := instructions.Lookup(instructions.Stacks(tools, files), "cursor", "src")
	if got, want := paths(s), []string{".cursor/rules/a.mdc", ".cursorrules"}; !slices.Equal(got, want) {
		t.Fatalf("%v", got)
	}
}

func TestSplitGlobsAndPrefixEdges(t *testing.T) {
	if got := instructions.SplitGlobs(""); len(got) != 0 {
		t.Errorf("empty: %v", got)
	}
	if got := instructions.SplitGlobs(" a/** , ,b/{x,y}/** "); !slices.Equal(got, []string{"a/**", "b/{x,y}/**"}) {
		t.Errorf("trim/braces: %v", got)
	}
	if got := instructions.SplitGlobs("a/{x,y"); !slices.Equal(got, []string{"a/{x,y"}) {
		t.Errorf("unbalanced: %v", got)
	}
	if got := instructions.Prefix("/a/b/"); got != "a" {
		t.Errorf("slashes: %q", got)
	}
	if got := instructions.Prefix(""); got != "" {
		t.Errorf("empty: %q", got)
	}
}

func TestDirectiveKey(t *testing.T) {
	a := instructions.DirectiveKey("doc1", "never push to main")
	if len(a) != 64 || a != instructions.DirectiveKey("doc1", "never push to main") {
		t.Fatal("stable 64-hex key")
	}
	if a == instructions.DirectiveKey("doc2", "never push to main") || a == instructions.DirectiveKey("doc1", "never push to dev") {
		t.Fatal("key depends on doc and text")
	}
}

func TestOriginPrecedenceAndNames(t *testing.T) {
	// unknown wins even if the commit value carries an agent kind
	if instructions.Origin(instructions.Commit{AgentKind: "x"}, false) != "unknown" {
		t.Error("not known")
	}
	for _, n := range []string{"Codex <c@x>", "Cursor Agent <a@cursor.com>", "GitHub Copilot <c@github.com>", "CLAUDE <x>"} {
		if instructions.Origin(instructions.Commit{CoAuthors: []string{"Ann <a@x>", n}}, true) != "agent" {
			t.Errorf("%q should be agent", n)
		}
	}
	if instructions.Origin(instructions.Commit{}, true) != "human" {
		t.Error("plain commit is human")
	}
	if instructions.Tokens(-5) != 0 || instructions.Tokens(1) != 1 || instructions.Tokens(360) != 100 {
		t.Error("tokens")
	}
}
