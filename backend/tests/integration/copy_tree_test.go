package integration

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport/m4env"
)

// copyTreeRepo writes a small repository with the property the test is about: the checked-out copy is the default
// branch itself, with nothing uncommitted. Plumb stores such a copy as its difference from the default branch,
// which is nothing at all, so an engine that reads the copy's stored rows instead of the files it shows sees an
// empty tree.
//
// One commit on master:
//
//   - README.md: a layout block naming api/, core/, jobs/ and web/; links the decision.
//   - api/server.py and core/units.py: committed code. jobs/ and web/ do not exist.
//   - docs/decisions/0001-keep-conversions-in-one-module.md: its context relies on `core/units.py`.
//
// A second commit adds docs/specs/units.md, which names the folders `core/` and `api/` (a mention and a link).
func copyTreeRepo(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	storetest.NoErr(t, err, "EvalSymlinks")
	root := filepath.Join(dir, "harbourlog")
	storetest.NoErr(t, os.MkdirAll(root, 0o750), "MkdirAll")
	gfGit(t, root, "", "init", "-q", "-b", "master")
	gfWriteAll(t, root, map[string]string{
		"README.md": "# Harbourlog\n\nA log of harbour sensor readings.\n\n## Layout\n\n```\nharbourlog/\n" +
			"  api/     the HTTP service\n  core/    shared units and checks\n  jobs/    scheduled downloads\n" +
			"  web/     the browser app\n```\n\n" +
			"See [the decision on conversions](docs/decisions/0001-keep-conversions-in-one-module.md).\n",
		"api/server.py": "from core.units import to_metres\n\n\ndef depth(reading):\n    return to_metres(reading)\n",
		"api/fixtures/valid/one.json": "{}\n",
		"core/units.py": "def to_metres(feet):\n    return feet * 0.3048\n",
		"docs/decisions/0001-keep-conversions-in-one-module.md": "---\ntitle: Keep conversions in one module\ntype: decision\nstatus: accepted\ndate: 2026-10-01\n---\n\n" +
			"# ADR-0001: Keep conversions in one module\n\n## Context\n\n" +
			"Every reading is converted before it is stored, because `core/units.py` is the only place that knows the factors.\n\n" +
			"## Considered Options\n\n- One module. Chosen: one place to check.\n- A function per service. Rejected: the factors drift apart.\n\n" +
			"## Decision\n\nKeep every conversion in `core/units.py`.\n\n## Consequences\n\nThe service imports it.\n",
	})
	gfGit(t, root, "", "add", "-A")
	gfGit(t, root, "2026-10-01T09:00:00Z", "commit", "-q", "-m", "Harbour log: service, units and the first decision")
	// A later commit changes the code, and a spec written before it names the folders (not files) it describes.
	gfWriteAll(t, root, map[string]string{
		"docs/specs/units.md": "---\ntitle: Units\ntype: specification\nstatus: active\ndate: 2026-10-02\n---\n\n# Units\n\n" +
			"Conversions live under `core/` and the service under `api/`. See also the [core folder](../../core/).\n" +
			"Each service keeps its samples in `fixtures/valid/` (written relative to the service's own folder).\n" +
			"The factors are in `core/units.py`.\n",
		"README.md": "# Harbourlog\n\nA log of harbour sensor readings.\n\n## Layout\n\n```\nharbourlog/\n" +
			"  api/     the HTTP service\n  core/    shared units and checks\n  jobs/    scheduled downloads\n" +
			"  web/     the browser app\n```\n\n" +
			"See [the decision on conversions](docs/decisions/0001-keep-conversions-in-one-module.md) and [units](docs/specs/units.md).\n",
	})
	gfGit(t, root, "", "add", "-A")
	gfGit(t, root, "2026-10-02T09:00:00Z", "commit", "-q", "-m", "Units spec")
	return root
}

// TestCopyShowsItsWholeTree holds the rule: what Plumb says about a checked-out copy is said about every file the
// copy shows, not only about the files that differ from the default branch. On a copy that is the default branch
// (the usual state of a main checkout, and of an agent's fresh worktree):
//
//   - a folder the documents name that holds committed code is a built system, and only the folders with no files
//     are planned;
//   - the agent briefing's "Not built yet" line names the planned folders only;
//   - a decision that relies on a file which is there raises no "what this decision relies on has changed" finding.
func TestCopyShowsItsWholeTree(t *testing.T) {
	env := m4env.OpenDir(t, copyTreeRepo(t), m4env.Options{WorkingCopy: true})
	x, err := env.Files.Index(t.Context(), env.ID)
	storetest.NoErr(t, err, "Files.Index")
	subs, err := recindex.NewSubsystems(x.DB(), env.ID.String())
	storetest.NoErr(t, err, "NewSubsystems")
	rows, _, err := subs.Subsystems(t.Context(), env.Key(t), store.Page{Limit: store.MaxLimit})
	storetest.NoErr(t, err, "Subsystems")
	status := map[string]string{}
	for _, r := range rows {
		for _, root := range r.RootPaths {
			status[root] = r.Status
		}
	}
	for root, want := range map[string]string{
		"api": store.SubsystemImplemented, "core": store.SubsystemImplemented,
		"jobs": store.SubsystemPlanned, "web": store.SubsystemPlanned,
	} {
		if status[root] != want {
			t.Errorf("system %s/ has status %q, want %q (all: %v)", root, status[root], want, status)
		}
	}

	names, err := filepath.Glob(filepath.Join(env.Files.Layout().Base, "run", "briefing", "*worktree*.txt"))
	storetest.NoErr(t, err, "glob briefing")
	if len(names) != 1 {
		t.Fatalf("briefing files of the working copy = %v, want one", names)
	}
	raw, err := os.ReadFile(names[0])
	storetest.NoErr(t, err, "read briefing")
	var line string
	for l := range strings.SplitSeq(string(raw), "\n") {
		if strings.HasPrefix(l, "Not built yet") {
			line = l
		}
	}
	if !strings.HasSuffix(line, ": jobs, web") {
		t.Errorf("the briefing's Not built yet line should name jobs and web only, got %q in:\n%s", line, raw)
	}

	if got := env.Findings(t, "decision.assumption_changed@1"); len(got) != 0 {
		t.Errorf("a decision that relies on a file the copy has raised %d finding(s): %+v", len(got), got)
	}
}

// TestNamedFolderThatHoldsFilesExists holds the rule: a document that names a folder names something that exists as
// long as the folder holds a file. A folder is never a row of the file list, so looking it up as a file fails; that
// made "N things it mentions no longer exist" true of every spec that names the folders it describes, and pushed
// them to "out of date" on the day they were written.
func TestNamedFolderThatHoldsFilesExists(t *testing.T) {
	for _, copyOf := range []struct {
		name    string
		working bool
	}{{"default branch", false}, {"working copy", true}} {
		t.Run(copyOf.name, func(t *testing.T) {
			env := m4env.OpenDir(t, copyTreeRepo(t), m4env.Options{WorkingCopy: copyOf.working})
			s := env.Doc(t, "docs/specs/units.md").Scores
			if strings.Contains(s.Explanation, "no longer exist") || strings.Contains(s.Explanation, `"id":"missing"`) {
				t.Errorf("docs/specs/units.md names only folders and files that exist, but its score says something is missing: %s", s.Explanation)
			}
			if s.Validity == store.ValidityEvidenceBroken {
				t.Errorf("validity is evidence_broken: %s", s.Explanation)
			}
			if s.Band == store.BandStale || s.Band == store.BandDrifting {
				t.Errorf("band %s on the day it was written: %s", s.Band, s.Explanation)
			}
		})
	}
}
