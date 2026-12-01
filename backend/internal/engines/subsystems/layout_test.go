package subsystems

import (
	"slices"
	"testing"
)

func folders(es []LayoutEntry) []string {
	var out []string
	for _, e := range es {
		out = append(out, e.Folder)
	}
	return out
}

// The indented list under a root line: the root line is the repository's name and is dropped; a file line
// ("Makefile") and deeper lines are not entries.
func TestLayoutIndentedListUnderARootLine(t *testing.T) {
	body := "# Layout\n\nSome text.\n\n```\nharbour/\n  Makefile      build and check\n  engine/       the tide engine\n" +
		"    sub/        ignored, deeper\n  site/         the web pages; site/src/ holds the code\n  notes/\n" +
		"  cache/        downloads (git-ignored)\n```\n"
	got := ParseLayout("docs/arch.md", []byte(body))
	if want := []string{"engine", "site", "notes", "cache"}; !slices.Equal(folders(got), want) {
		t.Fatalf("folders = %v, want %v", folders(got), want)
	}
	if got[0].Description != "the tide engine" || got[0].Doc != "docs/arch.md" || got[0].Line != 8 {
		t.Errorf("engine entry = %+v", got[0])
	}
	if got[2].Description != "" {
		t.Errorf("notes has no description, got %q", got[2].Description)
	}
	if got[1].Description != "the web pages; site/src/ holds the code" {
		t.Errorf("site description = %q", got[1].Description)
	}
}

// The boxed list with "│" at both ends: no root line, every entry kept, the box's right edge is not part of the
// description, and the box's other lines are not entries.
func TestLayoutBoxedList(t *testing.T) {
	body := "```\n ┌──────── the shed computer ────────┐\n │ pull/    fetches feeds, retries   │\n" +
		" │ shape/   regrids and blends       │\n │          a continuation line      │\n" +
		" │ serve/   answers queries          │\n └───────────────┬───────────────────┘\n" +
		"                 │ copies when online\n```\n"
	got := ParseLayout("a.md", []byte(body))
	if want := []string{"pull", "shape", "serve"}; !slices.Equal(folders(got), want) {
		t.Fatalf("folders = %v, want %v", folders(got), want)
	}
	if got[0].Description != "fetches feeds, retries" || got[2].Description != "answers queries" {
		t.Errorf("descriptions = %q, %q", got[0].Description, got[2].Description)
	}
}

func TestLayoutTreeDrawingAndDescriptionMarks(t *testing.T) {
	body := "~~~text\nproj/\n├── app/      # the app\n│   └── deep/ ignored\n├── lib/      — shared code\n" +
		"└── cli/      : the command line\n~~~\n"
	got := ParseLayout("r.md", []byte(body))
	if want := []string{"app", "lib", "cli"}; !slices.Equal(folders(got), want) {
		t.Fatalf("folders = %v, want %v", folders(got), want)
	}
	for _, e := range got {
		if e.Description == "" || e.Description[0] == '#' || e.Description[0] == ':' {
			t.Errorf("description of %s = %q", e.Folder, e.Description)
		}
	}
}

func TestLayoutNeedsThreeLinesInsideAFence(t *testing.T) {
	two := "```\napi/   the service\nweb/   the app\n```\n"
	if got := ParseLayout("a.md", []byte(two)); got != nil {
		t.Errorf("two lines are not a layout: %v", got)
	}
	outside := "api/   the service\nweb/   the app\ncore/  shared\n"
	if got := ParseLayout("a.md", []byte(outside)); got != nil {
		t.Errorf("lines outside a fence are not a layout: %v", got)
	}
	unclosed := "```\napi/ a\nweb/ b\ncore/ c\n"
	if got := ParseLayout("a.md", []byte(unclosed)); got != nil {
		t.Errorf("an unclosed fence is not read: %v", got)
	}
	// A root line with a description is an entry, and then the shallower lines win.
	withDescr := "```\nrepo/  the whole thing\n  api/ a\n  web/ b\n```\n"
	if got := folders(ParseLayout("a.md", []byte(withDescr))); !slices.Equal(got, []string{"repo"}) {
		t.Errorf("folders = %v, want [repo]", got)
	}
}
