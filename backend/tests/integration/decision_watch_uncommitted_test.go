package integration

import (
	"path/filepath"
	"slices"
	"testing"

	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport/m4env"
)

// The rule under test: a decision watch reads the words of a document that is not committed yet, the same as a
// committed one, and a sentence that only reports the decision ("Redis was rejected in ADR-0003") is not a hit while
// the sentence that proposes the rejected thing is. The watch here is the package watch Plumb suggests itself for a
// rejected option ("redis"); the running app has no judge for keyword watches, and a package watch needs none.
const (
	watchADRPath = "docs/adr/0003-use-sqlite.md"
	watchADR     = "# ADR-0003: Use SQLite for the session store\n\n* Status: accepted\n* Date: January 5, 2022\n\n" +
		"## Context\n\nSessions need a small durable store.\n\n## Decision\n\nWe use SQLite in WAL mode.\n\n" +
		"## Considered Options\n\n- SQLite (chosen)\n- Redis. Rejected: needs a server process.\n"
	// proposing words a watch must catch; the line is 3.
	watchProposePath = "docs/notes/sessions.md"
	watchPropose     = "# Session speed\n\nTo speed sessions up, run npm install redis and keep them there.\n"
	// reporting words it must not catch: the sentence names the decision by its id.
	watchReportPath = "docs/notes/history.md"
	watchReport     = "# History\n\nSession stores we compared: npm install redis was rejected in ADR-0003.\n"
)

// watchWritten are the two notes written after the decision was made. The decision itself is committed in the base:
// a watch only counts words added after its decision, so a note committed with the decision would be dropped.
var watchWritten = map[string]string{watchProposePath: watchPropose, watchReportPath: watchReport}

func watchBase(t *testing.T) string {
	t.Helper()
	root := docBytesBase(t)
	gfWriteAll(t, root, map[string]string{watchADRPath: watchADR})
	gfGit(t, root, "", "add", "-A")
	gfGit(t, root, "2026-04-02T09:00:00Z", "commit", "-q", "-m", "Decide on SQLite")
	return root
}

// watchEveryVariant runs check on a copy of the small invented repository in each of the four states a document can
// be in: committed, written but not committed, one local commit ahead of the remote, and in a linked worktree.
func watchEveryVariant(t *testing.T, check func(t *testing.T, root string)) {
	t.Helper()
	t.Run("committed", func(t *testing.T) {
		root := watchBase(t)
		gfWriteAll(t, root, watchWritten)
		gfGit(t, root, "", "add", "-A")
		gfGit(t, root, "2026-04-05T09:00:00Z", "commit", "-q", "-m", "Session notes")
		check(t, root)
	})
	t.Run("uncommitted", func(t *testing.T) {
		root := watchBase(t)
		gfWriteAll(t, root, watchWritten)
		check(t, root)
	})
	t.Run("one commit ahead of the remote", func(t *testing.T) {
		origin := watchBase(t)
		dir, err := filepath.EvalSymlinks(t.TempDir())
		storetest.NoErr(t, err, "EvalSymlinks")
		clone := filepath.Join(dir, "kilnlog")
		gfGit(t, dir, "", "clone", "-q", origin, clone)
		gfWriteAll(t, clone, map[string]string{"docs/guide.md": "# Guide\n\nWrite one line per firing, with the date.\n"})
		gfGit(t, clone, "", "add", "-A")
		gfGit(t, clone, "2026-04-03T09:00:00Z", "commit", "-q", "-m", "One local commit")
		gfWriteAll(t, clone, watchWritten)
		check(t, clone)
	})
	t.Run("linked worktree", func(t *testing.T) {
		root := watchBase(t)
		linked := filepath.Join(filepath.Dir(root), "kilnlog-feature")
		gfGit(t, root, "", "worktree", "add", "-q", "-b", "feature", linked)
		gfWriteAll(t, linked, watchWritten)
		check(t, linked)
	})
}

// watchHits is the files the decision-watch findings of the working copy of root point at (the file of the words).
func watchHits(t *testing.T, root string) []string {
	t.Helper()
	env := m4env.OpenDir(t, root, m4env.Options{WorkingCopy: true})
	var got []string
	for _, f := range env.Findings(t, "decision.tripwire_hit@1") {
		if f.Evidence == 0 {
			t.Errorf("watch finding at %q has no evidence", f.Path)
		}
		got = append(got, f.Path)
	}
	return got
}

// TestDecisionWatchReadsUncommittedDocuments: the sentence that proposes the rejected option is a hit in every
// state; the sentence that names ADR-0003 is not; each hit's subject path is the file of the words, not
// the decision's document (a row of `plumb check` prints that path; the integration harness cannot reach the check
// output, so the finding's path is asserted, and the row text is covered by TestCheckDecisionWatchRowNamesWhereTheWordsAre).
func TestDecisionWatchReadsUncommittedDocuments(t *testing.T) {
	watchEveryVariant(t, func(t *testing.T, root string) {
		got := watchHits(t, root)
		want := []string{watchProposePath}
		if !slices.Equal(got, want) {
			t.Errorf("watch hits = %v, want %v (the sentence naming ADR-0003 must give none)", got, want)
		}
	})
}
