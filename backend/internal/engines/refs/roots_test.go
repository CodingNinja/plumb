package refs

import (
	"slices"
	"testing"
)

// TestRoots builds a small tree and checks which documents are roots and why.
func TestRoots(t *testing.T) {
	docs := []Doc{
		{UID: "readme", Path: "README.md", Links: []string{"docs/adr/0001-use-go.md", "docs/guide.md"}},
		{UID: "readme-docs", Path: "docs/README.md"},
		{UID: "readme-deep", Path: "a/b/README.md"},
		{UID: "readme-too-deep", Path: "a/b/c/README.md"},
		{UID: "readme-lower", Path: "pkg/readme.rst.md"},
		{UID: "index", Path: "docs/index.md"},
		{UID: "index-mdx", Path: "docs/Index.mdx"},
		{UID: "index-other", Path: "other/index.md"},
		{UID: "summary", Path: "book/src/SUMMARY.md"},
		{UID: "guide", Path: "docs/guide.md"},
		{UID: "nav", Path: "docs/guides/start.md"},
		{UID: "claude", Path: "CLAUDE.md", Agent: true},
		{UID: "cursor", Path: ".cursor/rules/x.mdc", Intent: "agent_instructions"},
		{UID: "adr1", Path: "docs/adr/0001-use-go.md"},
		{UID: "adr2", Path: "docs/adr/0002-sqlite.md"},
		{UID: "adr-nested", Path: "docs/adr/accepted/0003.md"},
		{UID: "adr-unlisted", Path: "arch/adr/0001.md"},
		{UID: "decisions-unlisted", Path: "docs/decisions/0001.md"},
		{UID: "notes", Path: "notes/todo.md"},
	}
	got := Roots(docs, []string{"./docs/guides/start.md", "missing.md"})
	want := []string{"adr-nested", "adr1", "adr2", "claude", "cursor", "index", "index-mdx", "nav", "readme", "readme-deep", "readme-docs", "readme-lower", "summary"}
	if !slices.Equal(got, want) {
		t.Errorf("Roots = %v\nwant     %v", got, want)
	}
}

func TestRootsReadmeListsDirectory(t *testing.T) {
	docs := []Doc{
		{UID: "readme", Path: "README.md", Links: []string{"architecture/decisions"}},
		{UID: "d1", Path: "architecture/decisions/0001.md"},
		{UID: "d2", Path: "docs/decisions/0001.md"},
	}
	if got, want := Roots(docs, nil), []string{"d1", "readme"}; !slices.Equal(got, want) {
		t.Errorf("Roots = %v, want %v", got, want)
	}
}

func TestRootsOnlyReadmeLinksListADRs(t *testing.T) {
	docs := []Doc{
		{UID: "guide", Path: "docs/guide.md", Links: []string{"docs/adr/0001.md"}},
		{UID: "adr", Path: "docs/adr/0001.md"},
	}
	if got := Roots(docs, nil); len(got) != 0 {
		t.Errorf("Roots = %v, want none", got)
	}
}

func TestRootsDeterministicAndEmpty(t *testing.T) {
	if got := Roots(nil, nil); len(got) != 0 {
		t.Errorf("Roots(nil) = %v", got)
	}
	docs := []Doc{{UID: "b", Path: "README.md"}, {UID: "a", Path: "docs/index.md"}, {UID: "c", Path: "SUMMARY.md"}}
	want := Roots(docs, nil)
	slices.Reverse(docs)
	if got := Roots(docs, nil); !slices.Equal(got, want) || !slices.IsSorted(got) {
		t.Errorf("Roots = %v, want %v sorted", got, want)
	}
}
