package query

import (
	"testing"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/store"
)

// TestStatesSomething (P1): a table cell or a list of field names is no statement, so it is never a constraint; a
// sentence that says something about them is.
func TestStatesSomething(t *testing.T) {
	for text, want := range map[string]bool{
		"hive_id, apiary_id, keeper_ids": false,
		"smoker":                         false,
		"frame_count":                    false,
		"who and where":                  false,
		"pyproject.toml, uv.lock, Makefile, .gitignore, web/package.json": false,
		"brood, honey, pollen, wax":                                       false,
		"Weights are stored in grams by `core/weights.py`.":               true,
		"The feed poller retries 3 times with a 30 s pause.":              true,
		"Every weight crosses the boundary in grams, as an integer.":      true,
	} {
		if got := statesSomething(text); got != want {
			t.Errorf("statesSomething(%q) = %v, want %v", text, got, want)
		}
	}
}

// TestSupportNeedsARealLineInTheArea (P2): word overlap with an example file, evidence at line 0, evidence that only
// mentions, and evidence outside the area are no support.
func TestSupportNeedsARealLineInTheArea(t *testing.T) {
	a := newCapsuleArea(&store.SubsystemRecord{Key: "intake", Title: "Intake", RootPaths: []string{"intake"}}, nil)
	ev := func(p string, line int, stance string) store.ClaimEvidenceRecord {
		return store.ClaimEvidenceRecord{Stance: stance, Evidence: engine.Evidence{Path: p, StartLine: line}}
	}
	for _, c := range []struct {
		ev   store.ClaimEvidenceRecord
		want string
	}{
		{ev("intake/poller.py", 2, "supports"), "intake/poller.py:2"},
		{ev("intake/poller.py", 0, "supports"), ""},
		{ev("intake/poller.py", 2, "mentions"), ""},
		{ev("intake/examples/invalid/feed.json", 3, "supports"), ""},
		{ev("intake/testdata/feed.json", 3, "supports"), ""},
		{ev("config/regions/north.yaml", 5, "supports"), ""},
	} {
		if got := a.supportIn([]store.ClaimEvidenceRecord{c.ev}); got != c.want {
			t.Errorf("supportIn(%+v) = %q, want %q", c.ev, got, c.want)
		}
	}
	for p, want := range map[string]bool{
		"contracts/hive/examples/invalid/event.json": true, "tests/fixtures/real/README.md": true,
		"contracts/checks/vectors/table/fail/x.json": true, "core/weights.py": false, "docs/specs/hive-events.md": false,
	} {
		if got := isExampleData(p); got != want {
			t.Errorf("isExampleData(%q) = %v, want %v", p, got, want)
		}
	}
}

// TestAreaNames (P3, P4): a rule names the area by a path in it, the folder of a path asked about, or the
// subsystem's distinctive name; a repository-wide rule does not.
func TestAreaNames(t *testing.T) {
	core := newCapsuleArea(&store.SubsystemRecord{Key: "core", Title: "Core", RootPaths: []string{"core"}}, []string{"core/weights.py"})
	intake := newCapsuleArea(&store.SubsystemRecord{Key: "intake", Title: "Intake", RootPaths: []string{"intake"}}, nil)
	for _, c := range []struct {
		a    *capsuleArea
		text string
		want bool
	}{
		{core, "When converting weights: only through core/weights.py.", true},
		{core, "When writing anything under store/: go through the shared writers in core/.", true},
		{core, "Frontmatter has title, kind, state and day, and no other keys.", false},
		{core, "When adding a hive feed: register it in intake/feeds.py and add a test.", false},
		{intake, "When adding a hive feed: register it in intake/feeds.py and add a test.", true},
		{intake, "The intake retries three times.", true},
		{intake, "When converting weights: only through core/weights.py.", false},
	} {
		if got := c.a.names(c.text, nil); got != c.want {
			t.Errorf("%v names(%q) = %v, want %v", c.a.roots, c.text, got, c.want)
		}
	}
}

// TestDirectiveApplies: a root instruction file's rules are scoped "**" (everywhere) and apply to every part; a
// scoped rule applies where its scope and a root overlap.
func TestDirectiveApplies(t *testing.T) {
	for _, c := range []struct {
		glob, doc string
		roots     []string
		want      bool
	}{
		{"**", "CLAUDE.md", []string{"core"}, true},
		{"", "CLAUDE.md", []string{"core"}, true},
		{"", "core/CLAUDE.md", []string{"core"}, true},
		{"", "intake/CLAUDE.md", []string{"core"}, false},
		{"intake/**", "CLAUDE.md", []string{"core"}, false},
		{"core/**", "CLAUDE.md", []string{"core"}, true},
		{"core/db/*.py", "CLAUDE.md", []string{"core"}, true},
	} {
		if got := DirectiveApplies(c.glob, c.doc, c.roots); got != c.want {
			t.Errorf("DirectiveApplies(%q, %q, %v) = %v, want %v", c.glob, c.doc, c.roots, got, c.want)
		}
	}
}
