package integration

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport/m4env"
)

// TestGreenfieldBriefing asserts row 12 of the WP0 table (report WP9): the agent briefing has a "Not built yet" line
// naming api, core, ingest and web, does not name PLAN.md (deleted on the branch), and shows CLAUDE.md with exactly
// one problem.
func TestGreenfieldBriefing(t *testing.T) {
	env := greenfield(t, m4env.Options{})
	names, err := filepath.Glob(filepath.Join(env.Files.Layout().Base, "run", "briefing", "*.txt"))
	storetest.NoErr(t, err, "glob briefing")
	if len(names) == 0 {
		t.Fatal("no briefing file was written")
	}
	var text string
	for _, n := range names {
		raw, err := os.ReadFile(n)
		storetest.NoErr(t, err, "read "+n)
		if strings.Contains(string(raw), "Not built yet") {
			text = string(raw)
			break
		}
	}
	if text == "" {
		t.Fatalf("no briefing has a Not built yet line (%d files)", len(names))
	}
	var line string
	for l := range strings.SplitSeq(text, "\n") {
		if strings.HasPrefix(l, "Not built yet (planned in the documents; create these, do not search for them): ") {
			line = l
		}
	}
	if line == "" {
		t.Fatalf("no Not built yet line:\n%s", text)
	}
	for _, s := range []string{"api", "core", "ingest", "web"} {
		if !strings.Contains(line, s) {
			t.Errorf("Not built yet line lacks %s: %s", s, line)
		}
	}
	if strings.Contains(text, "PLAN.md") {
		t.Errorf("briefing names PLAN.md:\n%s", text)
	}
	if !strings.Contains(text, "CLAUDE.md (1 problems)") {
		t.Errorf("CLAUDE.md should show 1 problem:\n%s", text)
	}
}
