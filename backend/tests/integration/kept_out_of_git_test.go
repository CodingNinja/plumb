package integration

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport/m4env"
)

// keptOutRepo writes a small repository with three ways a document can name a path git does not have:
//
//   - docs/plans/run-log.md was tracked, then taken out of git and kept (`git rm --cached`, listed in
//     .git/info/exclude). It is in the working copy, and docs/plans/handover.md links and mentions it.
//   - tests/fixtures/old/ and docs/specs/scope.md were deleted, and docs/notes/changes.md says so in the sentences
//     that name them.
//   - scripts/old.sh was deleted, and docs/guide.md still tells the reader to run it: the one real dead end.
//
// AGENTS.md names `data/raw/`, which .gitignore covers and nothing has created. docs/notes/draft.md is uncommitted and
// says the old script "is gone".
func keptOutRepo(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	storetest.NoErr(t, err, "EvalSymlinks")
	root := filepath.Join(dir, "tidegauge")
	storetest.NoErr(t, os.MkdirAll(root, 0o750), "MkdirAll")
	gfGit(t, root, "", "init", "-q", "-b", "master")
	gfWriteAll(t, root, map[string]string{
		".gitignore": "data/\n",
		"README.md": "# Tidegauge\n\nReads a tide gauge. See [the guide](docs/guide.md), [the handover](docs/plans/handover.md), " +
			"[the changes](docs/notes/changes.md) and [the scope](docs/specs/scope.md).\n",
		"AGENTS.md":                 "# Rules for agents\n\nRaw readings land in `data/raw/` and are never committed there by hand.\n",
		"docs/guide.md":             "# Guide\n\nRun `scripts/old.sh` before every release.\n",
		"docs/plans/handover.md":    "# Handover\n\nThe record of the run is [the run log](run-log.md). Append to `docs/plans/run-log.md` as you go.\n",
		"docs/plans/run-log.md":     "# Run log\n\n- 09:00 started\n",
		"docs/notes/changes.md":     "# Changes\n\nNothing yet.\n",
		"docs/specs/scope.md":       "# Scope\n\nThe first release reads one gauge.\n",
		"tests/fixtures/old/a.json": "{}\n",
		"scripts/old.sh":            "#!/bin/sh\necho old\n",
		"gauge/read.py":             "def read():\n    return 1\n",
	})
	gfGit(t, root, "", "add", "-A")
	gfGit(t, root, "2026-03-01T09:00:00Z", "commit", "-q", "-m", "Tide gauge")

	gfGit(t, root, "", "rm", "-q", "--cached", "docs/plans/run-log.md")
	exclude := filepath.Join(root, ".git", "info", "exclude")
	storetest.NoErr(t, os.MkdirAll(filepath.Dir(exclude), 0o750), "MkdirAll info")
	storetest.NoErr(t, os.WriteFile(exclude, []byte("docs/plans/run-log.md\n"), 0o600), "write exclude")
	gfGit(t, root, "", "rm", "-q", "-r", "tests/fixtures/old", "scripts/old.sh", "docs/specs/scope.md")
	gfWriteAll(t, root, map[string]string{
		"README.md": "# Tidegauge\n\nReads a tide gauge. See [the guide](docs/guide.md), [the handover](docs/plans/handover.md) " +
			"and [the changes](docs/notes/changes.md).\n",
		"docs/notes/changes.md": "# Changes\n\nThe sample readings were in `tests/fixtures/old/` (since removed: the gauge changed its format).\n\n" +
			"- Scope folded into the guide: delete `docs/specs/scope.md`, done on 2 March.\n",
	})
	gfGit(t, root, "", "add", "-A")
	gfGit(t, root, "2026-03-02T09:00:00Z", "commit", "-q", "-m", "Keep the run log out of git; drop the old fixtures, the scope and the old script")
	// A note that is being written and is not committed yet. It records a removal too, in a relative clause. Its
	// words can only be read from the working copy: git holds no object for it.
	gfWriteAll(t, root, map[string]string{
		"docs/notes/draft.md": "# Draft\n\nA note in progress. The old script lived in `scripts/old.sh`, which is gone.\n",
	})
	return root
}

// TestOnlyARealDeadEndIsReported holds three rules about a path a document names and git does not have:
//
//  1. a file kept out of git on purpose (in the working copy, or covered by an ignore rule) is not missing, not
//     deleted and not "not built yet";
//  2. a sentence that itself says the thing was removed records history and is not a dead mention;
//  3. a sentence that sends the reader to a deleted file is still reported.
func TestOnlyARealDeadEndIsReported(t *testing.T) {
	for _, copyOf := range []struct {
		name    string
		working bool
	}{{"default branch", false}, {"working copy", true}} {
		t.Run(copyOf.name, func(t *testing.T) {
			env := m4env.OpenDir(t, keptOutRepo(t), m4env.Options{WorkingCopy: copyOf.working})
			var dead []string
			for _, f := range env.Findings(t, "") {
				text := f.Title + " " + f.Explanation
				for _, kept := range []string{"run-log.md", "tests/fixtures/old", "docs/specs/scope.md", "data/raw"} {
					if strings.Contains(text, kept) {
						t.Errorf("%s: finding about %s, which is kept out of git or narrated as removed: %s", f.Rule, kept, f.Title)
					}
				}
				if strings.HasPrefix(f.Rule, "integrity.") {
					dead = append(dead, f.Title)
				}
			}
			if len(dead) != 1 || !strings.Contains(dead[0], "scripts/old.sh") {
				t.Errorf("integrity findings = %q, want exactly the mention of scripts/old.sh in the guide", dead)
			}
		})
	}
}

// TestKeptOutOfGitHoldsWhenAheadOfTheRemote: a clone whose local branch is one commit ahead of its remote has a
// default branch (the remote's) that no folder has checked out. The file kept out of git on this machine is still
// kept out of git, so the default branch's findings must not call it missing or deleted; and the real dead end is
// still reported there.
func TestKeptOutOfGitHoldsWhenAheadOfTheRemote(t *testing.T) {
	origin := keptOutRepo(t)
	dir, err := filepath.EvalSymlinks(t.TempDir())
	storetest.NoErr(t, err, "EvalSymlinks")
	clone := filepath.Join(dir, "tidegauge")
	gfGit(t, dir, "", "clone", "-q", origin, clone)
	// The same local facts as the original: the run log on disk, listed in this copy's own exclude file.
	gfWriteAll(t, clone, map[string]string{"docs/plans/run-log.md": "# Run log\n\n- 09:00 started\n"})
	storetest.NoErr(t, os.WriteFile(filepath.Join(clone, ".git", "info", "exclude"), []byte("docs/plans/run-log.md\n"), 0o600), "write exclude")
	// One local commit, not pushed.
	gfWriteAll(t, clone, map[string]string{"docs/notes/changes.md": "# Changes\n\nThe sample readings were in `tests/fixtures/old/` (since removed).\n\nOne more line.\n"})
	gfGit(t, clone, "", "add", "-A")
	gfGit(t, clone, "2026-03-03T09:00:00Z", "commit", "-q", "-m", "One local commit")

	env := m4env.OpenDir(t, clone, m4env.Options{})
	if k := env.Default(t); !strings.Contains(k.Name, "origin") {
		t.Fatalf("the default snapshot is %+v; the test needs the remote's branch as the default", k)
	}
	var dead []string
	for _, f := range env.Findings(t, "") {
		if strings.Contains(f.Title+" "+f.Explanation, "run-log.md") {
			t.Errorf("%s on the default branch: %s", f.Rule, f.Title)
		}
		if strings.HasPrefix(f.Rule, "integrity.") {
			dead = append(dead, f.Title)
		}
	}
	if len(dead) != 1 || !strings.Contains(dead[0], "scripts/old.sh") {
		t.Errorf("integrity findings on the default branch = %q, want exactly the mention of scripts/old.sh", dead)
	}
}
