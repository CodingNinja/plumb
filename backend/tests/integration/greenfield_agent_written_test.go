package integration

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"plumb.app/backend/internal/testsupport/m4env"
)

// TestGreenfieldAgentWritten is WP10 of design/plans/greenfield-detection-report.md (row 14 of the WP0 table): in a
// project built by agents every line of CLAUDE.md was last written by an agent, and that is one card for the file,
// not one per line.
func TestGreenfieldAgentWritten(t *testing.T) {
	t.Parallel()
	// The shared fixture's CLAUDE.md has no use/prefer/should lines, so this test adds three (no paths, so rows
	// 3-7 are untouched) in one more agent-written commit, then indexes the result.
	root := greenfieldRepo(t)
	claude := filepath.Join(root, "CLAUDE.md")
	body, err := os.ReadFile(claude) //nolint:gosec // test path
	if err != nil {
		t.Fatal(err)
	}
	extra := "- Use metric units in every example you write.\n- Prefer small commits with a short message.\n- You should ask before adding a new dependency.\n"
	if err := os.WriteFile(claude, append(body, extra...), 0o600); err != nil {
		t.Fatal(err)
	}
	gfGit(t, root, "", "add", "-A")
	gfGit(t, root, "2026-10-09T09:00:00Z", "commit", "-q", "-m", "Add working rules\n\nCo-Authored-By: Claude <noreply@anthropic.com>")
	env := m4env.OpenDir(t, root, m4env.Options{WorkingCopy: true})

	t.Run("row 14: exactly one agent-written card, for CLAUDE.md", func(t *testing.T) {
		fs := env.Findings(t, "instructions.agent_written_unreviewed@2")
		if len(fs) != 1 || fs[0].Path != "CLAUDE.md" {
			t.Fatalf("instructions.agent_written_unreviewed: %d findings in %v, want exactly 1, on CLAUDE.md", len(fs), findingPaths(fs))
		}
		f := fs[0]
		if !strings.HasPrefix(f.Title, "CLAUDE.md has ") || !strings.HasSuffix(f.Title, " rules written by an AI agent that nobody has reviewed") {
			t.Errorf("title %q", f.Title)
		}
		var ex struct {
			Summary string `json:"summary"`
		}
		if err := json.Unmarshal([]byte(f.Explanation), &ex); err != nil {
			t.Fatalf("explanation %s: %v", f.Explanation, err)
		}
		if !strings.Contains(ex.Summary, " lines of `CLAUDE.md` were last written by an agent") || !strings.Contains(ex.Summary, "(lines ") {
			t.Errorf("summary %q", ex.Summary)
		}
		if f.Evidence < 2 || f.Evidence > 20 {
			t.Errorf("%d evidence rows, want one per line, between 2 and 20", f.Evidence)
		}
	})

	t.Run("the per-line version of the rule is gone", func(t *testing.T) {
		if old := env.Findings(t, "instructions.agent_written_unreviewed@1"); len(old) != 0 {
			t.Errorf("findings of the old rule version: %d", len(old))
		}
	})
}
