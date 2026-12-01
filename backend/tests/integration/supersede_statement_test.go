package integration

import (
	"os"
	"path/filepath"
	"testing"

	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport/m4env"
)

// supersedeRepo writes a small repository whose documents talk about supersession in the ways real ones do:
//
//   - docs/decisions/0001-poll.md carries its own notice under the title ("Superseded on … by [ADR-0002](…)."):
//     the one statement that is about the document it is written in.
//   - docs/decisions/0002-push.md is the replacement and says nothing.
//   - docs/index.md annotates each entry: "[ADR-0001 …](…): superseded by ADR-0002." and "[ADR-0002 …](…):
//     supersedes ADR-0001." The index is not replaced by anything, and ADR-0002 is not replaced by the index.
//   - docs/notes/log.md narrates: a decision superseded by another, a ticket replaced by a ticket, a tool replaced
//     by a tool, each in a sentence that also links a document.
func supersedeRepo(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	storetest.NoErr(t, err, "EvalSymlinks")
	root := filepath.Join(dir, "ferrylog")
	storetest.NoErr(t, os.MkdirAll(root, 0o750), "MkdirAll")
	gfGit(t, root, "", "init", "-q", "-b", "master")
	gfWriteAll(t, root, map[string]string{
		"README.md": "# Ferrylog\n\nTimetables for a ferry. Start at [the index](docs/index.md).\n",
		"docs/index.md": "# Documents\n\n## Decisions\n\n" +
			"- [ADR-0001: Poll the pier every minute](decisions/0001-poll.md): superseded by ADR-0002.\n" +
			"- [ADR-0002: Push on change](decisions/0002-push.md): supersedes ADR-0001.\n\n" +
			"## Notes\n\n- [The build log](notes/log.md)\n- [Tool notes](notes/tool.md)\n",
		"docs/decisions/0001-poll.md": "# ADR-0001: Poll the pier every minute\n\n" +
			"Superseded on 2026-03-04 by [ADR-0002](0002-push.md).\n\n## Context\n\nThe pier publishes a feed.\n\n" +
			"## Decision\n\nPoll it every minute.\n",
		"docs/decisions/0002-push.md": "# ADR-0002: Push on change\n\n## Context\n\nPolling wasted requests.\n\n" +
			"## Decision\n\nThe pier pushes each change.\n",
		"docs/notes/log.md": "# The build log\n\n## 4 March\n\n" +
			"- 09:10 Plan trimmed: ADR-0001 superseded by ADR-0002, two lines of [the index](../index.md) reworded, and " +
			"[the old record](../decisions/0001-poll.md) kept for history.\n" +
			"- 09:40 Ticket 32 is cancelled and replaced by ticket 52; details in [the tool notes](tool.md).\n" +
			"- 10:05 The old runner has since been replaced by the new one, see [the tool notes](tool.md).\n",
		"docs/notes/tool.md": "# Tool notes\n\nHow the runner is started.\n",
	})
	gfGit(t, root, "", "add", "-A")
	gfGit(t, root, "2026-03-04T09:00:00Z", "commit", "-q", "-m", "Ferry log documents")
	return root
}

// TestSupersessionIsAboutWhatTheSentenceNames holds the rule: a sentence that says something was superseded or
// replaced is about the things it names. It marks the document it is written in only when it names no other subject.
func TestSupersessionIsAboutWhatTheSentenceNames(t *testing.T) {
	env := m4env.OpenDir(t, supersedeRepo(t), m4env.Options{})
	for _, p := range []string{"docs/index.md", "docs/notes/log.md", "docs/notes/tool.md", "docs/decisions/0002-push.md", "README.md"} {
		if l := env.Label(t, p); l.LifecycleFinal == "superseded" || l.Authority == "superseded" {
			t.Errorf("%s is marked superseded (lifecycle %q, label %q); nothing replaces it", p, l.LifecycleFinal, l.Authority)
		}
	}
	// The other direction: the notice under the old record's own title still counts.
	if l := env.Label(t, "docs/decisions/0001-poll.md"); l.LifecycleFinal != "superseded" {
		t.Errorf("docs/decisions/0001-poll.md has lifecycle %q (label %q); its own notice says ADR-0002 replaced it", l.LifecycleFinal, l.Authority)
	}
}
