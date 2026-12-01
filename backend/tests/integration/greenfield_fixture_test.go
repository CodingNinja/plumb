package integration

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport"
	"plumb.app/backend/internal/testsupport/m4env"
)

// greenfield builds the greenfield fixture and indexes it cold with every registered engine. Use it in every
// TestGreenfield<Name> test, one test per file (greenfield_<name>_test.go); never add assertions to this file:
//
//	func TestGreenfieldPlanned(t *testing.T) {
//		t.Parallel()
//		env := greenfield(t, m4env.Options{})
//		fs := env.Findings(t, "instructions.not_built_yet@1") // reads the working copy (branch build-docs)
//		...
//	}
//
// What it is: "tidewatch", an invented tide-table app with documents and almost no code, the shape of a project
// being planned before its first line of code (design/plans/greenfield-detection-report.md, WP0). The repository
// is made with git in t.TempDir() and has:
//
//   - branch master, one commit (2026-10-01): PLAN.md and NOTES.md at the root, and docs/old/setup.md;
//   - branch build-docs, checked out in the indexed folder, three more commits:
//     1. 2026-10-05: PLAN.md split into docs/plans/roadmap.md, three specs in docs/specs/ and three ADRs in
//     docs/decisions/, and deleted; NOTES.md renamed (git mv) to CLAUDE.md;
//     2. 2026-10-06: docs/old/setup.md deleted (a deleted path with a slash);
//     3. 2026-10-08: README.md, docs/index.md, docs/architecture.md, .gitignore and tools/check_docs.py (the only
//     code) added, CLAUDE.md rewritten, and a "Dagster" line added to docs/specs/ingest.md. This commit carries a
//     "Co-Authored-By: Claude" trailer, so CLAUDE.md's lines are agent-written.
//
// What each file on build-docs plants (gfPaths lists the documents):
//
//   - README.md: "Nothing is built yet"; links docs/index.md.
//   - docs/index.md: links every other document, so every Markdown link in the fixture resolves.
//   - CLAUDE.md: planned files in backticks (`core/units.py`, `api/routes.py`, `web/src/tokens.ts`), the git-ignored
//     runtime folder `data/raw/` (.gitignore lists it), and the deleted docs/old/setup.md in a plain instruction
//     sentence.
//   - docs/architecture.md (type: architecture): a fenced layout block naming core/, ingest/, api/, web/, tools/,
//     data/ (git-ignored) and tests/. Only tools/ exists.
//   - docs/specs/units.md, ingest.md, api.md (type: specification, status: active): `core/units.py`,
//     `ingest/noaa.py` and `HTTP/2` in backticks, a bare output.json, a call `convert(value, unit)`, and the deleted
//     `docs/old/setup.md` in backticks (in gfSpecWithDeletedPath only). api.md has an "Open questions" list.
//     "Dagster" appears in ingest.md only, on the line the last commit added (after the ADRs' commit). The words
//     "files", "order", "another" and "language" appear in every spec.
//   - docs/decisions/0001..0003 (type: decision, status: accepted): MADR "Considered Options" bullets such as
//     "- SQLite. Chosen: one file, no server.", "- PostgreSQL with TimescaleDB. Rejected: a server to run.",
//     "- Storing files in order. Rejected: too slow.", "- Another language (Rust, for example). Deferred: only for
//     one measured hot loop." and "- Dagster. Deferred, as in ADR-0002.".
//   - docs/plans/roadmap.md (type: plan, status: planned).
//
// The Env's readers (Findings, Doc, Label, Dump, ...) read the working copy (branch build-docs: the snapshot
// env.WorkingCopy() names, which env.Key returns), not the default snapshot (master). env.Root is the repository
// folder. The as_of is m4env.DefaultAsOf (2026-11-01), after every commit, unless o.AsOf says otherwise. o goes to
// m4env.OpenDir with WorkingCopy set. Each call builds and indexes a fresh repository (about as slow as one entropy
// fixture), so call it once per test function and share the Env between subtests.
func greenfield(t *testing.T, o m4env.Options) *m4env.Env { //nolint:gocritic // hugeParam: an Options literal.
	t.Helper()
	o.WorkingCopy = true
	return m4env.OpenDir(t, greenfieldRepo(t), o)
}

// gfPaths are the documents of the greenfield fixture's working copy (branch build-docs), sorted.
var gfPaths = []string{
	"CLAUDE.md",
	"README.md",
	"docs/architecture.md",
	"docs/decisions/0001-store-readings-in-sqlite.md",
	"docs/decisions/0002-run-ingest-from-cron.md",
	"docs/decisions/0003-write-the-service-in-python.md",
	"docs/index.md",
	"docs/plans/roadmap.md",
	"docs/specs/api.md",
	"docs/specs/ingest.md",
	"docs/specs/units.md",
}

// gfSpecWithDeletedPath is the one spec that names the deleted docs/old/setup.md (and the one that names Dagster).
const gfSpecWithDeletedPath = "docs/specs/ingest.md"

// greenfieldRepo writes the tidewatch repository (see greenfield) into a fresh temporary folder and returns it.
func greenfieldRepo(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	storetest.NoErr(t, err, "EvalSymlinks")
	root := filepath.Join(dir, "tidewatch")
	storetest.NoErr(t, os.MkdirAll(root, 0o750), "MkdirAll")
	git := func(date string, args ...string) { gfGit(t, root, date, args...) }

	git("", "init", "-q", "-b", "master")
	gfWriteAll(t, root, gfMaster)
	git("", "add", "-A")
	git("2026-10-01T09:00:00Z", "commit", "-q", "-m", "Plan the tide-table app")

	git("", "checkout", "-q", "-b", "build-docs")
	git("", "rm", "-q", "PLAN.md")
	git("", "mv", "NOTES.md", "CLAUDE.md")
	gfWriteAll(t, root, gfSplit)
	git("", "add", "-A")
	git("2026-10-05T09:00:00Z", "commit", "-q", "-m", "Split the plan into a roadmap, specs and decisions")

	git("", "rm", "-q", "docs/old/setup.md")
	git("2026-10-06T09:00:00Z", "commit", "-q", "-m", "Remove the old setup notes")

	gfWriteAll(t, root, gfRest)
	git("", "add", "-A")
	git("2026-10-08T09:00:00Z", "commit", "-q", "-m",
		"Add the docs index, architecture and the docs checker\n\nCo-Authored-By: Claude <noreply@anthropic.com>")
	return root
}

// gfGit runs git in root with a fixed identity, no user or system config and, when date is set, that author and
// committer date, so the history is the same on every run.
func gfGit(t *testing.T, root, date string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{ //nolint:gosec // G204: test helper on a temp dir.
		"-c", "user.name=Tide Writer", "-c", "user.email=writer@tidewatch.example", "-c", "core.fsmonitor=false",
	}, args...)...)
	cmd.Dir = root
	cmd.Env = testsupport.ScratchEnv(t)
	if date != "" {
		cmd.Env = append(cmd.Env, "GIT_AUTHOR_DATE="+date, "GIT_COMMITTER_DATE="+date)
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, out)
	}
}

func gfWriteAll(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, text := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		storetest.NoErr(t, os.MkdirAll(filepath.Dir(p), 0o750), "MkdirAll")
		storetest.NoErr(t, os.WriteFile(p, []byte(text), 0o600), "WriteFile "+rel)
	}
}

// gfMaster is commit 1 on master.
var gfMaster = map[string]string{
	"PLAN.md": `# Tidewatch plan

Tidewatch shows the next high and low tides for a harbour, in the units the reader picks.

## What we build first

- Read tide predictions from the national service.
- Convert heights between metres and feet.
- Serve the table to a small web page.

## Storage

Keep the readings in one SQLite file. A server database is more than we need.
`,
	"NOTES.md": `# Notes

Loose notes while planning.

- Harbours publish predictions a year ahead.
- Heights come in metres; some readers want feet.
`,
	"docs/old/setup.md": `# Setup

Install Python 3.12, then create a virtual environment in the project folder.
`,
}

// gfIngestSpec is docs/specs/ingest.md as the split commit writes it; the last commit appends gfDagsterLine.
const gfIngestSpec = `---
type: specification
status: active
---

# Ingest

Each source has one module; the first is ` + "`ingest/noaa.py`" + `. It downloads the
prediction files for a harbour and stores them with ` + "`core/units.py`" + `.

The old instructions in ` + "`docs/old/setup.md`" + ` described a manual download; ingest replaces them.

Files are fetched in date order. Another source can be added as another module.
The module's language is Python, like the rest of the service.
`

// gfDagsterLine is the one line of a spec that names Dagster, added after the ADRs' commit.
const gfDagsterLine = "If one cron job is not enough, we will look at Dagster again.\n"

// gfSplit is the first commit on build-docs (with PLAN.md removed and NOTES.md renamed to CLAUDE.md).
var gfSplit = map[string]string{
	"docs/plans/roadmap.md": `---
type: plan
status: planned
---

# Roadmap

1. Units: convert tide heights, see [the units spec](../specs/units.md).
2. Ingest: download predictions, see [the ingest spec](../specs/ingest.md).
3. API: serve the table, see [the API spec](../specs/api.md).
4. Web: show the table in the browser.
`,
	"docs/specs/units.md": `---
type: specification
status: active
---

# Units

The module ` + "`core/units.py`" + ` converts tide heights. Every reading passes through
` + "`convert(value, unit)`" + `, which takes metres or feet and returns metres.

Readings arrive in the order the source lists them; we keep that order.
Source files give heights in metres. Another unit, fathoms, is out of scope.
Labels use the reader's language for "high" and "low".
`,
	"docs/specs/ingest.md": gfIngestSpec,
	"docs/specs/api.md": `---
type: specification
status: active
---

# API

The service answers over ` + "`HTTP/2`" + ` and returns the next tides for a harbour.
Each answer is also written to output.json for the web app to read.

Tides are listed in time order. The files it reads come from ingest.
Another client can use the same answer. Text is in the reader's language.

## Open questions

- Should the answer include the moon phase?
- How many days ahead should one answer cover?
`,
	"docs/decisions/0001-store-readings-in-sqlite.md": `---
type: decision
status: accepted
---

# 1. Store readings in SQLite

## Context and Problem Statement

Tidewatch keeps a year of predictions per harbour and needs to read them back fast.

## Considered Options

- SQLite. Chosen: one file, no server.
- PostgreSQL with TimescaleDB. Rejected: a server to run.
- Storing files in order. Rejected: too slow.

## Decision Outcome

Chosen option: SQLite, because one file is enough for a year of tides.
`,
	"docs/decisions/0002-run-ingest-from-cron.md": `---
type: decision
status: accepted
---

# 2. Run ingest from cron

## Context and Problem Statement

Predictions change once a day, so ingest runs on a timer.

## Considered Options

- Cron. Chosen: already on every server.
- A long-running worker. Rejected: one more process to watch.

## Decision Outcome

Chosen option: cron, because a daily job needs nothing more.
`,
	"docs/decisions/0003-write-the-service-in-python.md": `---
type: decision
status: accepted
---

# 3. Write the service in Python

## Context and Problem Statement

The service is small and reads a lot of dates and units.

## Considered Options

- Python. Chosen: the team knows it.
- Another language (Rust, for example). Deferred: only for one measured hot loop.
- Dagster. Deferred, as in ADR-0002.

## Decision Outcome

Chosen option: Python, because the team knows it.
`,
}

// gfRest is the last commit on build-docs (the agent-written one).
var gfRest = map[string]string{
	"README.md": `# Tidewatch

Next high and low tides for a harbour. Nothing is built yet: the plan is in [the docs](docs/index.md).
`,
	"docs/index.md": `# Tidewatch documents

- [Roadmap](plans/roadmap.md)
- [Architecture](architecture.md)
- Specs: [Units](specs/units.md), [Ingest](specs/ingest.md), [API](specs/api.md)
- Decisions: [SQLite](decisions/0001-store-readings-in-sqlite.md), [Cron](decisions/0002-run-ingest-from-cron.md),
  [Python](decisions/0003-write-the-service-in-python.md)
- [Instructions for agents](../CLAUDE.md) and the [readme](../README.md)
`,
	"docs/architecture.md": `---
type: architecture
---

# Architecture

` + "```" + `
tidewatch/
  core/     shared units and checks
  ingest/   one module per source
  api/      the HTTP service
  web/      the browser app
  tools/    check_docs.py
  data/     downloads (git-ignored)
  tests/    fixtures and golden outputs
` + "```" + `

Ingest writes to the database; the API reads it; the web app calls the API.
`,
	"CLAUDE.md": `# Working on Tidewatch

- Unit conversion goes in ` + "`core/units.py`" + `; routes go in ` + "`api/routes.py`" + `.
- Colours and spacing for the web app live in ` + "`web/src/tokens.ts`" + `.
- Downloads are kept under ` + "`data/raw/`" + ` (git-ignored).
- Follow docs/old/setup.md to set up your machine before you run anything.
- Run tools/check_docs.py before you commit a document.
`,
	".gitignore": "data/raw/\n",
	"tools/check_docs.py": `"""Check that every document in docs/ is linked from docs/index.md."""

import pathlib
import sys


def main() -> int:
    index = pathlib.Path("docs/index.md").read_text()
    missing = [p for p in pathlib.Path("docs").rglob("*.md") if p.name != "index.md" and p.name not in index]
    for p in missing:
        print(f"not linked from docs/index.md: {p}")
    return 1 if missing else 0


if __name__ == "__main__":
    sys.exit(main())
`,
	"docs/specs/ingest.md": gfIngestSpec + gfDagsterLine,
}

// TestGreenfieldFixture is WP0 of design/plans/greenfield-detection-report.md: the fixture builds and indexes cold
// with every registered engine, and this asserts only what is true today. Every other row of the WP0 table belongs
// to its own greenfield_<name>_test.go.
func TestGreenfieldFixture(t *testing.T) {
	t.Parallel()
	env := greenfield(t, m4env.Options{})
	docs := snapshotDocs(t, env.Env, env.Key(t))

	t.Run("the working copy is branch build-docs with its documents", func(t *testing.T) {
		if want := (store.SnapshotKey{Kind: store.SnapshotWorktree, Name: env.Root}); env.Key(t) != want {
			t.Errorf("the readers read %v, want the working copy %v", env.Key(t), want)
		}
		// Every document of build-docs is there. The documents deleted on build-docs (PLAN.md, NOTES.md,
		// docs/old/setup.md) are still listed today; WP1 (row 1) removes them and asserts it.
		for _, p := range gfPaths {
			if _, ok := docs[p]; !ok {
				t.Errorf("the working copy has no document %s", p)
			}
		}
		branches := strings.Fields(testsupport.ScratchGit(t, env.Root, "branch", "--format=%(refname:short)"))
		if !slices.Equal(branches, []string{"build-docs", "master"}) {
			t.Errorf("branches %v, want build-docs and master", branches)
		}
		if head := strings.TrimSpace(testsupport.ScratchGit(t, env.Root, "branch", "--show-current")); head != "build-docs" {
			t.Errorf("checked out %q, want build-docs", head)
		}
		if n := strings.TrimSpace(testsupport.ScratchGit(t, env.Root, "rev-list", "--count", "master")); n != "1" {
			t.Errorf("master has %s commits, want 1", n)
		}
		if n := strings.TrimSpace(testsupport.ScratchGit(t, env.Root, "rev-list", "--count", "master..build-docs")); n != "3" {
			t.Errorf("build-docs has %s commits of its own, want 3", n)
		}
	})

	t.Run("3 decisions are detected", func(t *testing.T) {
		x, err := env.Files.Index(t.Context(), env.ID)
		storetest.NoErr(t, err, "Files.Index")
		ds, err := recindex.NewDecisions(x.DB(), env.ID.String())
		storetest.NoErr(t, err, "NewDecisions")
		got := pageAll(t, "Decisions", func(p store.Page) ([]store.DecisionRecord, store.Cursor, error) {
			return ds.Visible(t.Context(), env.Key(t), store.DecisionFilter{}, p)
		})
		var keys []string
		for i := range got {
			keys = append(keys, got[i].Key)
		}
		if len(got) != 3 {
			t.Errorf("%d decisions %v, want 3 (the ADRs in docs/decisions)", len(got), keys)
		}
	})

	t.Run("every real Markdown link resolves", func(t *testing.T) {
		x, err := env.Files.Index(t.Context(), env.ID)
		storetest.NoErr(t, err, "Files.Index")
		contents, err := recindex.NewContents(x.DB(), env.ID.String())
		storetest.NoErr(t, err, "NewContents")
		lr, err := recindex.NewLinkResolutions(x.DB(), env.ID.String())
		storetest.NoErr(t, err, "NewLinkResolutions")
		status := map[store.LinkKey]store.LinkStatus{}
		for _, r := range pageAll(t, "Resolutions", func(p store.Page) ([]store.LinkResolution, store.Cursor, error) {
			return lr.Effective().Resolutions(t.Context(), env.Key(t), p)
		}) {
			status[r.Link] = r.Status
		}
		markdown := map[string]bool{
			string(doc.LinkInline): true, string(doc.LinkReference): true, string(doc.LinkWikilink): true,
			string(doc.LinkImage): true,
		}
		var checked int
		for _, p := range gfPaths {
			oid := docs[p].Content
			for _, l := range pageAll(t, "Links", func(pg store.Page) ([]store.LinkRecord, store.Cursor, error) {
				return contents.Links(t.Context(), oid, pg)
			}) {
				if !markdown[l.Kind] || l.IsExternal {
					continue
				}
				checked++
				if s := status[l.Key]; s != store.LinkOK {
					t.Errorf("%s:%d link %q is %q, want %q", p, l.Line, l.Raw, s, store.LinkOK)
				}
			}
		}
		// README.md 1, docs/index.md 10, docs/plans/roadmap.md 3.
		if checked != 14 {
			t.Errorf("checked %d Markdown links, want the fixture's 14", checked)
		}
		for _, rule := range []string{"integrity.broken_link@1", "integrity.broken_anchor@1", "integrity.case_mismatch@1"} {
			if fs := env.Findings(t, rule); len(fs) != 0 {
				t.Errorf("%s: %d findings in %v, want none", rule, len(fs), findingPaths(fs))
			}
		}
	})

	t.Run("row 7: one missing reference, docs/old/setup.md", func(t *testing.T) {
		fs := env.Findings(t, "integrity.missing_reference@1")
		if len(fs) != 1 || fs[0].Path != gfSpecWithDeletedPath {
			t.Fatalf("integrity.missing_reference: %d findings in %v, want exactly 1, in %s", len(fs), findingPaths(fs),
				gfSpecWithDeletedPath)
		}
		if !strings.Contains(fs[0].Title+fs[0].Explanation, "docs/old/setup.md") {
			t.Errorf("the missing reference %q (%s) does not name docs/old/setup.md", fs[0].Title, fs[0].Explanation)
		}
	})

	if n := env.WithoutEvidence(t); n != 0 {
		t.Errorf("%d findings without evidence, want 0", n)
	}
}
