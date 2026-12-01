# Greenfield repositories: what Plumb gets wrong, and the exact changes that fix it

Written 2026-11-28. Audience: the agent that implements these changes (Opus), and the lead who schedules them.
You have not seen the investigation, so everything you need is here or in a file this report names.

> **Status, 2026-11-28: built.** Every work package except WP7 has landed on master (tickets gf-00 to gf-12 and
> t-01). The measured result on fish-mfd, the open items and the way to repeat the measurement are in
> `handoffs/lead-handover-2026-11-28-greenfield.md`. WP7 still waits for the PO's yes. The text below is the plan
> as it was written before the build, so it describes the code as it was then.

Code references are under `backend/internal/` unless they start with another folder. They were read at commit
`1a82c43e` (master, 2026-11-28). Other sessions are landing work, so treat a function name as the anchor and a
line number as a hint.

Each fact carries its source:

- **[V]** read in the code or measured in the frozen index during this investigation.
- **[A]** reported by a sub-investigation and not re-read. Re-check it before you rely on it.

---

## 0. Rules for whoever implements this

1. **Never quit, restart or reinstall `/Applications/Plumb.app`,** and never open or write
   `~/Library/Application Support/Plumb`. A real project is being built on that install. Run a development daemon
   only with an explicit `-data <scratch folder>` (section 6.2). The Makefile sets `PLUMB_DATA_DIR` for development
   runs; do not rely on it, pass `-data`.
2. **Never write to `/Users/davidmann/www/fish-mfd`.** It is under active development by another session. Use the
   frozen copy in `backups/fish-mfd-2026-11-28/repo/fish-mfd` and copy it again into scratch before indexing it.
3. **Never wait in a loop.** No `sleep`, `until`, `tail -f` or polling. Under about 9 minutes run in the foreground;
   longer, use `tools/agents/job start <name> -- <cmd>` and `tools/agents/job wait <name> --for 9`.
4. **Timing checks only warn.** No assertion about how long something takes may fail a test.
5. **One work package per fresh agent.** Commit small, write what remains, stop. Do not carry one context through
   several packages.
6. **Follow the order in section 5.** Packages share files (`engines/instrules`, `indexer/derive`), so they are
   sequenced to avoid two agents in one file.
7. **Bump versions when output changes** (`engines/engine/spec.go`, `Spec.Version`: "bumped whenever the engine's
   output for the same input changes"). Each package names the constants.
8. **Review every golden diff before committing it.** Regenerate with the `-update` flag each package names.
   `make approve-golden` is for people only.
9. **Plain words in anything a user reads.** `service/rules/rules_test.go` rejects catalogue copy containing words
   such as "reference" and "drift" [A]. The strings in this report were written to pass; run the test.
10. **The Mac app must keep building.** Package WP7 is the only one that needs a Swift change. Build with the
    normal targets; never install the result.

---

## 1. The answer in one page

**Question asked:** fish-mfd is a new project (72 documents, no product code yet). Plumb's result for it was poor.
Do we change detection, or change how we tell people to structure repositories?

**Answer: change detection.** fish-mfd follows the day-one conventions we wrote on 2026-11-27
(`design/plans/greenfield-plumb-readiness.md` section 3) almost line by line, and its real Markdown links are 869
correct out of 869. It still got a bad result. Nine defects cause that. Seven are ordinary bugs or unfinished
rules that a new project happens to hit hardest. Two are missing features the spec already describes.

There is **no greenfield mode** in this plan, on purpose (decision D1, section 3). Every fix is correct for one
reference, one document or one decision at a time, so a project moves from "all plan" to "all built" without
anyone flipping a switch.

### What Plumb says about fish-mfd today, and what it should say

Measured on the frozen index, working copy (snapshot 2), unless noted.

| What the user or an agent sees | Today | After this plan | Package |
|---|---|---|---|
| Critical cards: "CLAUDE.md points agents to a file that no longer exists" | 11 | 0 | WP2 |
| Documents marked "Needs review" on the day they were written | 30 of 75 | 0 | WP2 |
| Documents scored "drifting" at age 0 days | 17 | 0 | WP2 |
| Suggested decision watches (one ordinary word each: "files", "another", "example") | 77 | about 15, all distinctive terms | WP4 |
| Watch hits ("raw-archive.md matches files, which decision adr:0003 rejected") | 93 | at most 2 | WP1, WP4 |
| Decisions showing "Something this decision relies on has changed" | 17 of 22 | at most 2 | WP4 |
| Ideas whose title ends in ". Chosen", ". Rejected" or ". Deferred" | 43 | 0 | WP5 |
| A decision's chosen option listed as a "proposed" idea | about 21 | 0 | WP5 |
| Systems | 1: "Tools" (the folder with one script) | 11: Tools, plus 10 marked "Planned, no code yet" | WP8 |
| Documents that were deleted on this branch but are still scored, flagged and listed | 2 (`MVP.md`, `PLAN.md`) | 0 | WP1 |
| Agent briefing, first lines | "CLAUDE.md (32 problems)", "Systems: tools", "Active work: PLAN.md" | no false problems, a "Not built yet" line, no deleted documents | WP1, WP2, WP9 |
| "New document" items | 75 (every document) | only documents changed after the repository was added | WP6 |
| Cards about `CLAUDE.md` being agent-written | 15, one per line | 1 for the file | WP10 |

### The nine defects, in order of harm

1. **Planned things are reported as broken.** A backticked path or function name that has never existed is
   treated as evidence that "no longer exists". That one mistake produces the critical cards, the "Needs review"
   labels and the "drifting" scores. The integrity engine already knows better (it stays silent unless git history
   shows a deletion); three other engines never got that rule. → WP2.
2. **Documents deleted on a branch are still treated as live documents of that branch.** → WP1.
3. **Suggested watches are ordinary words.** → WP4.
4. **The app and Today open on the default branch even when it is a one-commit stub** and all the work is on the
   checked-out branch. → WP7 (needs the PO's yes, section 3 D6).
5. **The only system is the folder with one script,** while the architecture document lists the planned folders
   and says none exists yet. The spec and the Mac app already have a "Planned" status; nothing produces it. → WP8.
6. **Every document is "new",** and the Today service ignores the engine's own quiet-start decision. → WP6.
7. **Ideas double-count decision options** and mislabel the chosen one. → WP5.
8. **One card per agent-written line** of an instruction file. → WP10.
9. **No published page says what Plumb reads.** → WP11.

---

## 2. Evidence

### 2.1 Where it is

Everything is in `backups/fish-mfd-2026-11-28/` (git-ignored; `README.md` there lists the contents).

- `repo/fish-mfd/`: the repository as Plumb indexed it. Branch `reorganise-notes` at `cb8c206`, checked out;
  branch `master` at the first commit (five loose notes at the root).
- `plumb-index-dump/db/index.sqlite`: the index. Snapshot 1 = branch `master` (the default, 5 documents);
  2 = the working copy (75); 3 = branch `reorganise-notes` (74).
- `plumb-index-dump/readable/*.csv`: the main tables as CSV.
- `plumb-data-raw/run/briefing/`: the text Plumb injects into agent sessions.

The live fish-mfd repository has moved on since the copy (it now commits straight to `master`, and the branch is
gone). The copy is the state that produced the poor result; use the copy.

### 2.2 The project followed the conventions

Readiness plan section 3, checked against the copy:

| Convention | fish-mfd | Outcome |
|---|---|---|
| `docs/decisions/NNNN-title.md`, `# ADR-NNNN:`, Context / Considered Options / Decision / Consequences | yes, 22 files | 22 decisions detected, options and outcomes correct |
| Frontmatter `title`, `type`, `status`, `date` only | yes, on 70 of 72 files | intent comes from frontmatter on almost every document |
| `docs/specs`, `docs/plans`, `docs/research`, `docs/notes` | yes, plus `docs/proposals` | intents correct |
| `README.md` and `docs/index.md` link every document | yes | 869 of 869 links resolve; no real orphans |
| Root `CLAUDE.md` with real paths, linking the key documents | yes | 11 critical cards, because the paths are planned |
| Code laid out as systems | no code yet | one bogus system |

The repository also states its stage three times in plain words: `README.md` ("It is not built yet"),
`CLAUDE.md` line 7 ("Nothing is built yet"), and `docs/architecture.md` ("None of the code folders exist yet").

### 2.3 Unresolved mentions, by kind [V]

All 157 unresolved file and symbol targets in the working copy are *mentions* (148 `path_mention`, 9
`symbol_mention`). Not one is a real Markdown link. Grouped by hand [A]:

| Group | Occurrences | Examples |
|---|---|---|
| Planned source, config or contract file | 64 | `core/units.py`, `contracts/grid.yaml`, `web/src/design/tokens.ts` |
| Bare file name | 33 | `output.json`, `revision.json`, `manifest.json` |
| Old document name (did exist; renamed or deleted on this branch) | 23 | `PLAN.md`, `MVP.md`, `HOW-WE-WORK.md` |
| Runtime data path | 12 | `data/raw/`, `data/tmp/` |
| Planned directory | 6 | `tests/fixtures/himawari/`, `docs/archive/` |
| Not a path at all | 6 | `HTTP/2`, `HTTP/3`, `ntfy.sh`, `sydney/20261127` |
| Planned document or fixture | 4 | `docs/plans/marathon-log.md` |

Only the 23 old document names ever existed. None of them contains a slash.

### 2.4 What the agent is told [V]

`plumb-data-raw/run/briefing/…@worktree-….txt`, in full apart from the tool line:

```
Agent files: CLAUDE.md (32 problems)
Read first: docs/index.md, README.md, docs/architecture.md, docs/overview.md, CLAUDE.md, docs/decisions/0022-…
Languages: python 1
Systems: tools
Decisions: docs/decisions/0022-…, … (8 listed)
Active work: PLAN.md, docs/plans/accounts.md, …
Thin spots (no doc): tools
Documents: 75
```

`PLAN.md` does not exist on that branch. The 32 "problems" are 11 false critical cards, 15 "written by an agent"
cards, 3 "always or never" cards, and 3 more that the stored findings do not account for [A].

---

## 3. Decisions this plan makes

The PO can veto any of these before work starts. Each package depends on the ones named.

**D1. No greenfield mode, profile or setting.** A project is never purely new or purely built, a mode has to be
switched off again, and our main users are not technical. `design/ideas.profiles-packs-graph.md` (a v2 idea)
describes a Greenfield profile; nothing here blocks it, and nothing here needs it.

**D2. An unresolved *mention* counts against a document only when git history shows the thing was deleted or
renamed.** A real Markdown link is still checked as before. This is the existing rule of
`integrity.missing_reference` (decision m4-32, `engines/integrity/integrity.go`, `classify` and
`definiteMention`) applied to validity, freshness and the instruction-file rule. Three consequences to accept:

- A mistyped or invented path in a backticked mention no longer makes a document "evidence broken". It appears in
  the new "not built yet" lists.
- When history is incomplete (shallow clone, backfill not finished, or a deletion older than the 10,000-commit
  bound in `integrityHistory`), Plumb says nothing. Silence over a wrong accusation is the rule already written
  at the top of `engines/instrules/refclaim.go`.
- It matches `design/APP_DESIGN.md` §10.7: "A future-stance doc is never 'stale because code changed'".

**D3. Plumb only suggests a watch when it finds a distinctive term.** Some decisions will get no automatic watch.
That narrows the PO's dw-01 decision ("every decision is checked from day one"): a decision is still checked from
day one when Plumb has something worth checking for. The Mac app already has the sentence for the empty case
("Plumb has nothing to watch for on this decision yet. Add your own below.") [V].

**D4. A document deleted on a branch is not a document of that branch.** It is no longer written to
`snapshot_documents`, and the "Not yet in main: +N docs" count stops including it.

**D5. A folder the repository's own documents name as a part of the project is a system,** with status "Planned"
until it has files. This is the answer to readiness task T4 for v1. The spec (§4.5.4) and the Mac app already
define and render "Planned".

**D6. The app opens on the branch that is checked out, when that is not the default branch.** Xcode, Finder and
every Git client show the working copy; the spec's rule (start on the default branch) differs. **This one needs
the PO's yes before WP7 starts,** because it changes a spec rule and the Mac client.

**D7. One card per instruction file for "written by an agent and not reviewed",** and the briefing counts only
rules that say the file is wrong.

**D8. A document that was already in the repository when it was added to Plumb is not "new".** Mail does not mark
ten years of archive unread when you add an account's folder; the same applies here. The Today service also starts
honouring the engine's quiet-start decision, which the spec (P7, §4.5.3) already requires.

---

## 4. Work packages

Format: problem, cause, change, wording, versions and tests, done when.

### WP0. A greenfield fixture and one acceptance test (do this first)

**Why:** nothing in the test corpus is a new project. Every fixture comes from `tools/entropy` profiles (small,
edge, refusals, injection, secrets), all with code. Without a fixture these defects return.

**Build** `backend/tests/integration/greenfield_test.go`. It creates a git repository in `t.TempDir()`, indexes it
cold with every registered engine, and asserts the conditions below. Patterns to copy:

- An ad-hoc git repository in a test: `indexer/pipeline/overlay_reuse_test.go` [V, the file exists and does this].
- Indexing a folder with derive: `testsupport/m4env/m4env.go`, function `open` [V]. It calls
  `m3env.Open(t, root, m3env.Options{Clock, WithLedger: true, ParseTimeout})`, then `pipeline.New(pipeline.Deps{…})`
  and `Pipeline.Cold`. `m3env.Open` takes any folder; `m4env.Open` only takes entropy fixtures. Either add a
  `Root` option to `m4env.Options` or repeat those few lines in the test.
- Reading results: `m4env.Env.Findings(rule)`, `.Doc(path)`, `.Dump(...)`.

**The fixture is synthetic.** Do not copy fish-mfd's text into this repository: it is another project's private
plan. Write a small invented project (for example a tide-table app) with this shape:

History:

1. Commit 1 on `master`: `PLAN.md`, `NOTES.md` at the root (loose notes), and `docs/old/setup.md`.
2. Branch `build-docs`, checked out, three commits:
   - split `PLAN.md` into `docs/plans/roadmap.md` and `docs/specs/*.md` and delete it; `git mv NOTES.md CLAUDE.md`;
   - delete `docs/old/setup.md` (so one path with a slash really was deleted);
   - add the rest, and `tools/check_docs.py`.

Files on `build-docs`:

- `README.md`: says "Nothing is built yet", links `docs/index.md`.
- `docs/index.md`: links every document.
- `CLAUDE.md`: names planned files in backticks (`core/units.py`, `api/routes.py`, `web/src/tokens.ts`), one
  git-ignored runtime folder ("kept under `data/raw/` (git-ignored)"), and one deleted file (`docs/old/setup.md`)
  in a plain instruction sentence. Commit it with a `Co-Authored-By: Claude` trailer so its lines are agent-written.
- `docs/architecture.md` (frontmatter `type: architecture`) with a fenced layout block:

  ```
  tidewatch/
    core/     shared units and checks
    ingest/   one module per source
    api/      the HTTP service
    web/      the browser app
    tools/    check_docs.py
    data/     downloads (git-ignored)
    tests/    fixtures and golden outputs
  ```

- Three specs under `docs/specs/` (frontmatter `type: specification`, `status: active`). Between them: mention
  `core/units.py` and `ingest/noaa.py` in backticks, `HTTP/2` in backticks, a bare `output.json`, a call
  `` `convert(value, unit)` ``, and the deleted `docs/old/setup.md` in backticks. Give one an "Open questions" list.
- Three ADRs under `docs/decisions/` (`type: decision`, `status: accepted`) whose "Considered Options" bullets use
  fish-mfd's form: `- SQLite. Chosen: one file, no server.` / `- PostgreSQL with TimescaleDB. Rejected: a server
  to run.` / `- Dagster. Deferred, as in ADR-0002.` / `- Another language (Rust, for example). Deferred: only for
  one measured hot loop.` / `- Storing files in order. Rejected: too slow.`
- `docs/plans/roadmap.md` (`type: plan`, `status: planned`).
- Make sure common words from the rejected options ("files", "order", "another", "language") appear in several
  specs, and that "Dagster" appears in exactly one spec in a line added after the ADR's commit.

**Who writes which assertion.** WP0 writes the fixture as a helper in
`backend/tests/integration/greenfield_fixture_test.go` (build the repository, index it cold, return the
environment) and one test, `TestGreenfieldFixture`, that asserts only what is already true today: the fixture
indexes without error, 3 decisions are detected, every real Markdown link resolves, and row 7 below. Each later
package adds **its own** test file, `greenfield_<name>_test.go`, with a test named `TestGreenfield<Name>` that
uses the helper and asserts its rows. No skipped tests and no shared test file, so two packages never edit the
same file. On the working copy snapshot:

| # | Assert | Package |
|---|---|---|
| 1 | No snapshot document has path `PLAN.md` or `docs/old/setup.md` | WP1 |
| 2 | No finding, score, idea or attention item names `PLAN.md` | WP1 |
| 3 | `instructions.dead_reference`: exactly 1, for `docs/old/setup.md`; none for `core/units.py` | WP2 |
| 4 | `instructions.not_built_yet`: exactly 1, on `CLAUDE.md`; it lists `core/units.py`, `api/routes.py`, `web/src/tokens.ts` and does not list `data/raw` | WP2 |
| 5 | Validity is `evidence_broken` for exactly the spec that mentions `docs/old/setup.md`; every other document is not | WP2 |
| 6 | No document except that one has freshness band `drifting` or `stale`; none has `lifecycle_final = needs_review` except that one | WP2 |
| 7 | `integrity.missing_reference`: exactly 1 (`docs/old/setup.md`) — already true; it guards the shared helper | WP2 |
| 8 | Suggested watches include `timescaledb`, `dagster`, `rust`; exclude `files`, `order`, `another`, `language`, `storing` | WP4 |
| 9 | `decision.tripwire_hit`: exactly 1 (the "Dagster" line), and its `subject_path` is that spec's path | WP4 |
| 10 | No idea title ends in "Chosen", "Rejected" or "Deferred"; no idea titled "SQLite"; one idea "Dagster" with status deferred and a related decision key | WP5 |
| 11 | Systems: `core`, `ingest`, `api`, `web` with status planned; `tools` implemented; no `data`, no `tests` | WP8 |
| 12 | Briefing text contains a "Not built yet" line naming `api`, `core`, `ingest`, `web`; does not contain `PLAN.md`; the `CLAUDE.md` problem count is 1 | WP9 |
| 13 | With the repository's added-time set after the last commit: no `newdoc` attention item | WP6 |
| 14 | `instructions.agent_written_unreviewed`: exactly 1 finding for `CLAUDE.md` | WP10 |

**Done when** `go test ./tests/integration -run TestGreenfieldFixture` is green and the helper is documented in a
comment a later builder can follow without reading this report. Size: M.

---

### WP1. Documents deleted on a branch are not documents of that branch

**Problem [V].** Snapshots 2 and 3 hold rows for `MVP.md` and `PLAN.md`, which exist only on `master`. They carry
`diverges_from_default = 'missing'`, status `clean`, a content id, an intent and a lifecycle. Every engine then
treats them as live: they have scores, 4 orphan findings, 45 watch hits, 2 "new document" items, a place in the
briefing ("Active work: PLAN.md") and in the document count. This affects any branch that deletes a document, not
only new projects.

**Cause [V].**

- `engines/docid/snapshot.go`, `(*snapState).members`: a default-branch document the snapshot deleted is emitted
  as `Member{… Diverges: DivMissing}` with `Present` left false, carrying the default branch's path and blob.
- `indexer/docs/output.go`, `memberships`, inner func `add`: writes every member as a normal
  `store.SnapshotDocumentRecord`. It never looks at `m.Present`.
- No reader filters these rows. `store/records/index/documents_read.go` (`snapshotDocumentColumns`,
  `SnapshotDocuments`, `DocumentAt`) selects them like any other. The service layer guards on
  `Status == store.FileTombstone`, which these rows never have [A].
- The only consumer of the rows as such is `DivergenceCounts` (same file), which feeds "Not yet in main: +N docs"
  in `service/repos/ops.go` (`notInMain`) [V].

**Change.** In `indexer/docs/output.go`, `add`: return without writing when `!m.Present`. Nothing else.

- `DivergenceCounts` then reports 0 for `missing`. Leave the query alone.
- Bump `pipeline.EngineVersion` in `indexer/pipeline/job.go` (now 1): the docs pass writes different rows for
  the same repository, and a job planned under another version runs deep, which rebuilds existing indexes [A].
- Update `decisions/m3b-04-doc-identity.md` (rules 9, 10 and 14 describe the old behaviour) with a dated note.

**Tests.** `indexer/docs/pass_test.go` (about line 417) asserts `Diverges == DivergeMissing` for
`docs/dashboard.md` on a branch; change it to assert the document is absent. `engines/docid/docid_test.go` is about
`members` and stays. Search tests for `Missing` counts on "+N docs" and update them.

**If a test shows a consumer that needs the rows,** stop and report; the fallback is a read-side filter
(`AND sd.diverges_from_default IS NOT 'missing'`) in the readers listed above plus `scores_read.go`,
`directives_read.go` and `claims.go` [A]. Do not do both.

**Done when** WP0 assertions 1 and 2 pass. On the fish-mfd copy: 73 documents in the working copy, no row for
`MVP.md` or `PLAN.md` in `findings`, `doc_scores` or `attention_items`. Size: S.

---

### WP2. "Not built yet" is a state, not an error

**Problem [V].**

- `instructions.dead_reference@1`: 11 findings, raised to **critical**, titled "CLAUDE.md points agents to a file
  that no longer exists: core/units.py". The file is planned.
- Validity `evidence_broken` on 30 documents ("2 missing direct references"), which becomes "Needs review".
- Freshness signal "N referenced items no longer exist": 29 documents, 15 points each up to 40; 17 documents land
  in "drifting" on the day they were written.
- `HTTP/2`, `HTTP/3`, `ntfy.sh` and `sydney/20261127` count as missing files.

**Cause [V].** The resolver only knows "not in this snapshot's tree" (`engines/linkres/linkres.go`,
`resolvePathMention` → `missing_file`). Three consumers take that as "gone":

- `indexer/derive/eng_validity.go`, `(*validityBuild).gone`: any `missing_file` or `missing_symbol` resolution
  (except URL and command mentions) becomes a `validity.Gone`. `engines/validity/validity.go`, `Evaluate`: one is
  enough for `EvidenceBroken`. `engines/judged/final.go`, `Resolve` then gives `needs_review` [A].
- `indexer/derive/eng_freshness.go`, `(*freshnessBuild).linkDeps`: the same statuses become
  `Dependency{Missing: true, Tier: engine.Direct}`. `engines/freshness/score.go` charges
  `min(40, 15 × direct)`.
- `indexer/derive/eng_instrules.go`, `(*instrulesBuild).refs`: every non-external link with `LinkMissingFile`
  becomes a `RefMissing`. `engines/instrules/refclaim.go`, `claimMissing` filters by sentence cues only, and
  `engines/findings/findings.go` raises High to Critical on instruction files (`BumpForInstructionFile`) [A].

The fourth consumer is right. `indexer/derive/eng_integrity.go`, `integrityHistory` walks the tip's first-parent
commits (bounded by `integrityMaxChain = 10_000`) through `env.Index.Commit` and `CommitFiles`, and
`engines/integrity/integrity.go`, `classify` drops a mention with no recorded deletion: "the name never existed in
the repository (a file the product writes at runtime, a plan, a typo) and is not a reference to something that is
gone". `definiteMention` also requires a path to contain a slash.

Document stance cannot do this job: of the 30 wrongly broken documents only 6 have stance `future`; 14 are
specifications and 5 are accepted decisions with stance `current` [A].

**Change, step by step.**

*2a. One exported answer in `engines/integrity`.* Add to `integrity.go`:

```go
// Deleted reports whether history shows that the target of an unresolved path or symbol mention was deleted or
// renamed away. False means: not in the repository, and as far as the index knows it never was.
func Deleted(l *Link, t *Tree) (Deletion, bool)

// Gone is Deleted for a mention that is a claim that something exists (definiteMention): the test every engine
// uses before it calls a mention broken.
func Gone(l *Link, t *Tree) (Deletion, bool)
```

`Deleted` is the existing lookup: `t.DeletedPath(shown)` for a path, `deletedSymbol(l, t)` for a symbol, with
`shown := firstNonEmpty(l.TargetFile, l.Written, l.Raw)`. `Gone` is `definiteMention(l) && Deleted(l, t)`.
Make `classify` call `Gone`. No behaviour change in integrity.

*2b. One history walk per derive run.* New file `indexer/derive/gone.go`:

- `func goneHistory(ctx context.Context, env *Env) (*integrity.Tree, error)` returns a `Tree` with only
  `DeletedPaths` and `DeletedSymbols` filled.
- It builds an `integrity.Doc` with `Links` for **every** snapshot document, agent instruction files included
  (`integrityLinks` does this per document), and calls `integrityHistory`.
- In `integrityHistory`, widen the wanted set: today it takes `KindPathMention` with `StatusMissingFile`; take
  **any** link kind with `StatusMissingFile` and a target, so a real Markdown link in an instruction file can be
  looked up too.
- Remember the result on the `Env` for the length of one `Runner.Run`: add an unexported field to `Env`
  (`indexer/derive/contract.go`) and clear it at the top of `(*Runner).Run` (`runner.go`). Engines run one after
  another in a run [V], so no lock is needed. Do not keep it across runs: a working copy changes without its tip
  commit changing.
- `integrityEngine.Run` uses it too, in place of its own call.
- Each engine that calls it adds `"commits.oid"`, `"commits.parent_oids"` and the `commit_files` columns it reads
  to `Spec().Reads` (copy the names validity already declares for commits; find the `commit_files` column names in
  `engines/engine` input columns) [A: exact column identifiers].

*2c. Validity.* In `gone` (second loop, link resolutions): for `KindPathMention` and symbol mentions, call
`integrity.Gone`. True → append to `Gone` as today. False → append to a new list `NotBuilt`. Other link kinds are
unchanged. The first loop (edges to file and symbol nodes) is unchanged.

- `engines/validity/validity.go`: add `Input.NotBuilt []Gone` and an explanation field
  `NotBuilt []explGone` with JSON name `not_built`, omitted when empty, de-duplicated and sorted like `Missing`.
  It never affects the state.
- `Rule` becomes `"validity@2"`; `validityEngine` `Spec.Version` 2.

*2d. Freshness.* In `linkDeps`: for the `statusMissingSymbol` and `statusMissingFile` cases of a mention, call
`integrity.Gone`; when false, do not `deps.put`. Keep `in.Links++` so the document does not fall to the "unknown"
band. The non-mention branch (`BrokenLinks`) is unchanged. No new signal: the detail lives in validity's
`not_built`.

- Rule ids `freshness@3` → `freshness@4` and `staleness.freshness@3` → `@4` (`engines/freshness/rules.go`);
  engine `Spec.Version` +1.
- Goldens: `engines/freshness/testdata/worked_example.golden.json` and `testdata/telltale/*.golden.json`.
  Regenerate with `go test ./internal/indexer/derive -run 'Freshness' -update` (flag defined in
  `eng_freshness_golden_test.go`) [A: package path], then read the diff: scores may only rise, and only where a
  mention had no deletion in history.

*2e. Instruction files.* In `refs` (`eng_instrules.go`): for `store.LinkMissingFile`, set a new field
`Ref.Gone` from `integrity.Deleted` (**not** `Gone`: a bare `PLAN.md` that was deleted is exactly what this rule is
for). Do **not** copy history's rename target into `Ref.RenamedTo`; `claimMissing` returns true at once when
`RenamedTo` is set, which would skip the sentence cues and raise new false cards (fish-mfd's `CLAUDE.md` line 151
names `HOW-WE-WORK.md` as history).

In `engines/instrules/evaluate.go`, replace the `RefMissing` branch with:

1. `r.RenamedTo != "" || r.Gone` → emit `dead_reference` when `claimMissing(r, lines)` is true (unchanged checks).
2. Otherwise, collect `r` for the file when all hold: `plainPath(written, target)`; the target contains a slash
   or has a document extension (`documentExts`); the sentence matches neither `externalCue` nor `exampleCue` nor
   a new `ignoredCue` = `(?i)(git-?ignored|\.gitignore|not committed|never committed|kept out of git)`.
3. After the loop, emit **one** `instructions.not_built_yet@1` finding per file that collected anything.

New rule in `engines/instrules/rules.go`:

| Field | Value |
|---|---|
| id | `instructions.not_built_yet@1` |
| category, basis | `instructions`, observed |
| default severity | info (the instruction-file bump makes it low) |
| label | "Instruction that names a file not created yet" |
| description | "An instruction file names files or folders that have never been in the repository. This is usual while a project is still being built." |
| title | `{doc_name} names {count} files that are not in the repository yet` (singular: "names a file that is not in the repository yet: {target}") |
| summary | "`{path}` tells agents to use {targets}{more? \" and {more} more\" : \"\"}. None of them is in the repository, and none ever was.\nIf they are planned, there is nothing to do: this card closes by itself as they are created. If one is a mistake, correct it, because an agent that follows it finds nothing." |
| fix prompt | "`{path}` names files that are not in the repository yet: {targets}. For each one, either create it as planned or correct the path. Do not remove a path that is part of the plan." |

`{targets}` is the first five targets, sorted, each in backticks. Evidence: one row per collected reference
(path, line, excerpt), capped at 20; follow how `b.conflict` builds several evidence rows. Subject: the document.
Evidence key: the file's content id plus the sorted targets, so the card changes when the list changes.

- `instructions.dead_reference@1` → `@2`. Wording unchanged: it is now true.
- `instrules` engine `Spec.Version` +1. Register the new rule wherever `derive.FindingRules()` collects them.

**Wording elsewhere.** Nothing else changes: "no longer exists" is now only said when history shows it.

**Tests.**

- `engines/integrity/integrity_test.go`: add cases for `Deleted` and `Gone`.
- `engines/validity/validity_test.go`: a document with only not-built mentions is `unknown`, not
  `evidence_broken`, and its explanation lists them under `not_built`.
- `indexer/derive/eng_validity_test.go`, `eng_freshness_test.go`: the same through the adapters.
- `engines/instrules/telltale_regression_test.go` (`TestMissingFileClaims`, `TestTelltaleClaudeMd`) and
  `instrules_test.go` (`TestRefs`): refs now need `Gone` or `RenamedTo` to be claimed. Update the inputs so the
  cases that should still fire carry `Gone: true`.
- `indexer/derive/eng_instrules_titles_test.go`: add the new title.
- `service/rules/rules_test.go`: must pass with the new label and description.
- `Fixtures/entropy-small/expectations.json` lists expected `instructions.dead_reference` and
  `"resolution": "missing_file"` cases [A]. If a scenario plants a mention of a file that never existed and expects
  a card, the scenario is wrong under D2: change the scenario in `tools/entropy` so the file is created and then
  deleted, and regenerate with `make fixtures`.

**Done when** WP0 assertions 3 to 7 pass. On the fish-mfd copy: 0 `instructions.dead_reference`, 1
`instructions.not_built_yet` on `CLAUDE.md`, 0 documents `evidence_broken`, 0 `needs_review`, 0 `drifting`.
Size: M.

---

### WP4. Decision watches: only suggest a distinctive term

(There is no WP3: adjusting the freshness "related documents changed" signal was considered and dropped. After
WP2 it can cost at most 10 points, which cannot move a document out of "fresh".)

**Problem [V].** 77 suggested watches per snapshot, 75 of them a single ordinary word. 93 hits. 17 of 22 decisions
show "Something this decision relies on has changed" on day one. `findings.subject_path` is empty on every hit.

**Cause [V].**

- `adapters/adr/options.go`, `optionsOf`: every option gets `SubjectTokens: []doc.SubjectToken{}`. The seam that
  should feed watches is never filled.
- `engines/tripwires/suggest.go`, `Suggest`: with no tokens it splits the option's title on spaces and
  punctuation, and keeps the first three words that match `wordShape`, have at least `MinKeywordLen = 5` letters
  and are not in a 70-word stop list. No test of how common the word is. The comment on `Suggestion` ("stored only
  when a person ticks it") is stale.
- `engines/tripwires/watch.go`: a suggested watch is on until a person turns it off (dw-01) [A].
- `engines/tripwires/candidates.go`, `Candidates`: the subject is the decision, with no `Path` [A].

**Change.**

*4a. A keyword taken from a title must be distinctive.* In `Suggest`, apply this only in the fallback (when
`tokensOf(o.SubjectTokens)` is empty). Keep the raw tokens in order so "previous token" is known. A title token
becomes a keyword only when one of these holds:

1. It is in `lexicon` (unchanged: it becomes a package watch).
2. It contains a digit, a hyphen or an underscore, and has at least 3 characters (`gap-filler`, `issued_time`,
   `http3`).
3. It has an upper-case letter after its first character, and at least 3 characters (`TimescaleDB`, `PostGIS`,
   `VPS`).
4. It starts with an upper-case letter, is not the title's first token, the raw token before it does not end in
   `.`, `:`, `?` or `!`, and it has at least 4 characters (`Rust` in "Another language (Rust, for example)").
5. The title has at most two tokens: each token of at least 4 characters that is not a stop word (`Dagster`).

Everything else is dropped. Stop words still apply to all five. Patterns stay lower-cased.

*4b. Drop a word the repository uses everywhere.* In `indexer/derive/eng_tripwires.go`, `Run`: load the document
texts **before** `suggestWatches` (today it is after). For each suggested keyword watch, count the documents whose
text contains the word, using the same whole-word, case-insensitive test as `tripwires.Check` (expose a small
helper from `engines/tripwires/check.go`). Drop the watch when the count is greater than
`max(3, ceil(0.10 × documents))`. Dropped watches are not stored in `decision_watches`, so the app never lists a
watch that cannot be useful. Name the two numbers as constants in `engines/tripwires/rules.go`.

*4c. Say where the hit is.* In `Candidates`, set the subject's `Path` to the hit's path. The fingerprint uses only
the rule name, the subject key and the evidence key (`engines/engine/hash.go`) [A], so triage state is unaffected.

*4d.* Fix the stale comment in `suggest.go`. Tripwires engine `Spec.Version` 5 → 6.

**Not in this package:** multi-word phrase watches; skipping a line that cites the decision (`ADR-0012` or its
file name). Both are good follow-ups. Neither is needed for the numbers below.

**Tests.** `engines/tripwires/tripwires_more_test.go` (`TestSuggestMaxThreeAndOrder`,
`TestSuggestFiltersAndFallback`, `TestSuggestKinds`), `watch_test.go`, and the three
`indexer/derive/eng_tripwires*_test.go` files. Add a table test for rules 1 to 5 using fish-mfd's real option
titles from `plumb-index-dump/readable/decision-options.csv` (titles only; they are short and carry nothing
private worth guarding, but keep it to a dozen).

**Done when** WP0 assertions 8 and 9 pass. On the fish-mfd copy, with WP1 in place: suggested watches per
snapshot about 15 or fewer, none of `files`, `source`, `order`, `example`, `another`, `design`, `written`,
`record`, `owner`; at most 2 `decision.tripwire_hit` findings; at most 2 decisions with a hit. Size: M.

---

### WP5. Ideas: read "Title. Chosen: reason" the way the decision reader does

**Problem [V].** Each decision's "Considered Options" list is read twice. `rule:madr-options@1` gets it right
(41 rows). `rule:alternatives-section@1` reads the same bullets and produces 43 titles ending in ". Chosen",
". Rejected" or ". Deferred", all with status `proposed`, including each decision's chosen option.

**Cause [V].** `engines/ideas/ideas.go`:

- `splitTitle` takes the earliest of `": "`, `" — "`, `" – "`, `" - "`, and only tries `". "` when none exists.
  For `- Wired Ethernet. Chosen: Wi-Fi is unreliable…` the title becomes `Wired Ethernet. Chosen`.
- `fromItem` then finds no status word at the start of the title or of the rest, so the heading's default
  (`proposed`) stands, and the "chosen is not an idea" check never runs.
- `Derive` merges an ADR option into a section idea by `slug(title)`. The polluted title has a different slug, so
  nothing merges.

The decision reader already handles this form (`adapters/adr/options.go`, `outcomeWord`).

**Change.** In `fromItem`, before `splitTitle(text)`:

- Look for the first `". "` or `"; "` in `text` such that the text after it starts with a `statusWords` match
  **and** that match is followed by `:`, `,`, `.` or the end of the text. ("Use Postgres. Later we may add Redis."
  must not match: "Later" is followed by a space and a word.)
- When found: the title is the text before it; the status comes from the matched word; the rest is the text after
  the word, trimmed of `" .,:;-—–"`. A `chosen` match returns no idea. Mark the status explicit and skip the
  existing two `matchStatus` branches.

With clean titles the existing merge by slug joins the section item to the option, so each option yields one idea.

- Ideas engine `Spec.Version` 2 → 3 (`indexer/derive/eng_ideas.go`). Keep the extractor ids at `@1`.
- Idea keys are `idea:` + slug(title), so the 43 keys change. fish-mfd's ledger holds no judgments. Note it in the
  commit message.

**Left alone on purpose:** "Open questions" items are ideas by design (`APP_DESIGN.md` near lines 876 and 5184)
[A], and their titles are cut at the first colon ("Depth levels"). That reads acceptably with the summary beside
it.

**Tests.** `engines/ideas/ideas_more_test.go` (`TestExplicitStatusWordsAndChosen`,
`TestMADRMergeUpgradesProposed`): add the three forms and the "Later we may" counter-example.

**Done when** WP0 assertion 10 passes. On the fish-mfd copy: no idea title matching
`\. (Chosen|Rejected|Deferred|Accepted)$`; no idea whose title equals a chosen option. Size: S.

---

### WP6. Today: honour the quiet start, and do not call existing documents new

**Problem [V].**

- The attention engine files 97 of the working copy's 108 items under "later" and marks them
  `held_by_quiet_start` (payload JSON). The Today service ignores both fields and shows every unmarked item under
  "needs you".
- Every document is a "new document" item, in every snapshot, forever.

**Cause [V].**

- `service/findings/today.go`, `sectionOf`: files an item by the human's marks only; the default is
  `gen.TodaySectionNeedsYou`. The `payload` struct has no `list` field. `summaryOf` returns
  `QuietStart: []gen.QuietStart{}` and lists `"quiet_start"` under `NotComputed`.
- `engines/attention/attention.go`, `docItem`: a document is new when no `inbox_marks` row exists for it. No
  production code writes `inbox_marks` [A], so every document is new.

**Change.**

*6a.* In `today.go`: add `List string` (`json:"list"`) and `Held bool` (`json:"held_by_quiet_start"`) to
`payload`; decode the item's payload in `queueOf`. In `sectionOf`, after the mark cases, return
`gen.TodaySectionLater` when no mark applies and `List == "later"`. A human's "kept" or "flagged" mark still wins.
Fill `QuietStart` in `summaryOf` from the held count and the repository's quiet-start end, and remove
`"quiet_start"` from `NotComputed`. Read `gen.QuietStart` in `protocol/gen/types.go` for its fields; if the Mac
client does not render it yet, say so in the handoff (do not hide it).

*6b.* In the attention engine: add the repository's added-time to the input (it is already read beside
`quietDay` in `indexer/derive/eng_attention.go`, from the ledger's repository row [A]). In `docItem`, when the
document has no mark **and** its newest commit time is known and earlier than the added-time, return no item.
A document changed after the repository was added, and an uncommitted one, behave as today.

- Attention engine `Spec.Version` 3 → 4.

**Found on the way, not fixed here:** nothing marks a document as seen when a person reads it, so a document that
changes after the repository was added stays "new" until that is built. Name the missing writer in the handoff.

**Tests.** `engines/attention/attention_test.go`; `indexer/derive/eng_attention_test.go` (about line 175, new and
changed documents); a new test for `sectionOf` with a held item (none exists today [A]);
`service/findings/quietstart_test.go` stays green.

**Done when** WP0 assertion 13 passes, and on the fish-mfd copy the Today queue's "needs you" section holds only
items the engine filed as `needs_you`. Size: S to M.

---

### WP7. Open on the branch that is checked out (needs the PO's yes first, D6)

**Problem [V].** The default branch was a one-commit stub (five loose notes) and all 72 documents were on the
checked-out branch. The Mac window opens on the default branch (`clients/apple/…/PlumbShell/Core/WindowRoute.swift`,
`init(scope: = .defaultBranch)`; also `Scope/ScopeModel.swift` and `Window/Model/WindowModel.swift`), and the
Today queue always reads the default snapshot (`service/findings/today.go`, `queueOf` → `defaultSnapshot`). So the
first thing the user saw was a repository of five old notes, with the real project behind "Not yet in main".
Agents were not affected: MCP and hooks resolve the working copy from the folder they run in [A].

`git/discovery/facts.go`, `defaultRef` picks `origin/HEAD`, else `main`, `master`, `trunk`. That is right; the
default branch is not the problem. What the app shows first is.

**Requirement.** When the main checkout's branch is not the default branch, a new window for that repository
starts on the working copy (`ScopeSelection.workingTree`), and Today for that repository reads the same snapshot.
When the main checkout is on the default branch, nothing changes. The scope control must name what is shown; never
show the working copy under the default branch's name ("Never mix realities silently", spec §4.2).

**What is known.**

- The scope kinds exist end to end: `gen.ScopeKindWorkingTree` resolves to the main checkout's snapshot in
  `service/kit/scope.go`, `ResolveScope` [V].
- `repos.scopes` (`service/repos/ops.go`, `scopesOp`) lists the scopes and already knows which is the default [V].

**What to trace before writing code (not done in this investigation).**

1. Whether `repos.scopes` (or the repository row) tells the client which branch the main checkout is on. If not,
   add one field and regenerate the protocol (`go generate` in `backend/internal/protocol/gen`; bump the minor
   version in `openrpc.json`).
2. Whether the Today operations take a scope. If they always use the default, add the resolution in one place on
   the server, so the Mac app, the iPhone reader and MCP agree.
3. How a saved window route restores, so an existing window is not moved.

**Done when** a window opened on the frozen fish-mfd copy shows 73 documents and names the branch, and Today for
it lists items from that snapshot. Size: M. Until then, the guidance in section 7 (keep the default branch
current) avoids the problem, and the live fish-mfd repository already does.

---

### WP8. Planned systems

**Problem [V].** One system, "Tools": kind directory, status implemented, "1 source files, 100.0% of the
repository; no child directory qualifies, so it stays whole". `docs/architecture.md` has a "Repository layout"
block naming 13 folders with a description each, and says none of the code folders exists yet.

**What already exists.**

- Schema: `subsystems.status` allows `implemented`, `planned`, `removed`; `title_basis` allows `heading` [V].
- Spec §4.5.4: "Planned (only plan/proposal docs, inferred)", with a planned row in the mock-up [V].
- Mac app: "Planned, no code yet", tooltip "Only plans or proposals mention it so far.", a dashed-circle icon, a
  gallery summary "Mentioned in documents, with no code yet"
  (`clients/apple/…/PlumbShell/Knowledge/KnowledgeWords.swift`, `Gallery/SystemCard.swift`) [A].
- Protocol: `SystemRow.status` is an open string and `service/lists/systems.go` passes it through [A].

**What is missing [A, except where marked].**

- `engines/subsystems/derive.go`, `Derive`: only manifest modules and folders with source files. With no source
  files it returns nothing [V: `segment` returns nil when `total == 0`].
- `indexer/derive/eng_subsystems.go`, `writeSubsystems` (about line 207): writes `store.SubsystemImplemented` for
  every row.
- Documents attach to a system through edges to files that exist (`attach`), so a mention of a planned path
  attaches to nothing.

**Change.**

*8a. Read layout blocks.* In `indexer/derive/eng_subsystems.go`, `loadSubsystemInput`: for each snapshot document
with intent `architecture`, `readme` or `agent_instructions`, read its bytes (`env.Extractor.Bytes`, as
`eng_tripwires.go` does) and parse fenced code blocks with a new pure function in `engines/subsystems`:

- For each line in a fenced block: strip leading spaces and the characters `│ ├ └ ─ | + \` - *`; call the number
  of stripped columns the indent. The remainder must match `^([A-Za-z0-9][A-Za-z0-9._-]*)/(\s+(.*))?$`. The name
  is one path segment. The description is group 3 with trailing `│`, `|` and spaces removed, and a leading `#`,
  `-`, `—` or `:` removed.
- A block is a layout block when at least 3 lines match.
- If the first matching line has the smallest indent, has no description, and every other matching line is
  deeper, it is the repository's own name: drop it.
- Keep the lines at the smallest remaining indent. Deeper lines are ignored in v1.
- Result per entry: folder, description, document path, line. Across documents, the first by (document path,
  line) wins a folder's description.

*8b. Count mentions of planned folders.* In the same loader, for each document, read its link resolutions with
kind `path_mention`, status `missing_file` and a target containing a slash. Add each as a `RefPath` reference of
that document (so `attach` can use it), and record the target's first segment. When that segment is in
`Containers` (`src`, `packages`, `apps`, …), use the first two segments.

*8c. Derive.* In `engines/subsystems`, after module roots and directory segmentation, add declared and planned
systems. A folder is a candidate when it is a layout-block entry, or when at least 2 different documents mention
a path under it (8b). Then:

1. Skip names in a new list `SkipPlanned`: `docs doc documentation test tests fixtures data tmp temp build dist
   out target logs log assets static public vendor node_modules`, and any name starting with `.`.
2. Skip a folder that is already a system root, lies inside one, or contains one.
3. A candidate with **no file of any kind** under it in the snapshot → a system with status planned.
4. A layout-block candidate **with** files that step 2 did not skip → a system with status implemented. This keeps
   a planned system in place when its first file arrives, before it is big enough for the size rule. A candidate
   that comes only from mentions and has files is left to the existing rules.
5. Fields: key `Slug(folder)` (same collision suffixes as today); title `Humanise(lastSegment(folder))`;
   `TitleBasis: "path"`; `Kind: "directory"`; `Roots: [folder]`; rule `subsystems.declared@1`; reasons, in order:
   `Listed in the layout in <doc path>: "<description>"` when from a block; `<n> documents name files under
   <folder>/` when n ≥ 1; `No files yet` when planned.
6. Add a `Status` field to `subsystems.Subsystem` (default implemented) and write it in `writeSubsystems`.

The loader needs every snapshot file's path for step 3, not only source files; it reads snapshot files already
and filters to source [A].

*8d.* `subsystems` engine `Spec.Version` 1 → 2. Add to `Spec().Reads`: `snapshot_documents.intent`, `links.kind`,
`links.target_path`, `link_resolutions.status`. Check `engine.Validate` still orders it after the intent engine
with no cycle.

*8e. Check the consumers.* `eng_islands_subsystems.go`, `eng_sysgraph.go`, `service/claims/counts.go` and
`indexer/query/capsule.go` skip only `removed` [A]; confirm a planned row with zero source files does not divide
by zero or count as "thin". `engines/briefing` lists a thin spot only when `SourceFiles > 0` [V].
`service/lists/systems.go` and the Mac `SystemsScreen` sort and filter were not read: open the Systems page on the
copy and look.

**Known limit, accepted for v1:** a folder that was deleted but is still in a layout block shows as planned, not
removed. `removed` stays unbuilt.

**Not in this package:** extracting a bare `` `api/` `` as a path mention (today a code span needs a second
segment or a known extension: `markdown/parse/mentions.go`, `pathCandidate`). It would help repositories with no
layout block, and it changes every parse golden. Do it later, alone.

**Tests.** New unit tests in `engines/subsystems` for the parser (fish-mfd's two block shapes: the indented list
under a root line, and the boxed list with `│` at both ends) and for steps 1 to 5. Existing
`subsystems_test.go` and `edge_test.go` must stay green unchanged: if one changes, the new code is claiming
folders it should not. Then run `tests/eval/m5` and `tests/integration/m5_fixtures_test.go`; if a fixture's
systems change because its README has a layout block, check each change against the fixture's own documents and
say so in the handoff.

**Done when** WP0 assertion 11 passes. On the fish-mfd copy, the working copy has these systems: `tools`
(implemented), and `api`, `boat`, `config`, `contracts`, `core`, `eval`, `ingest`, `process`, `publish`, `web`
(planned). No `data`, no `tests`. Each planned system's "Why is this a system?" shows the layout line. Size: L.

---

### WP9. The agent briefing

**Problem [V]:** section 2.4. **Cause [V]:** `indexer/derive/eng_briefing.go` counts every candidate of seven
instruction rules as a "problem" (`instructionRuleIDs`), and `engines/briefing/briefing.go`, `Brief` knows nothing
of planned systems. The deleted documents come from WP1's defect.

**Change.**

1. `instructionRuleIDs`: keep the rules that say the file is wrong (`RuleDeadReference`,
   `RulePointsToSuperseded`, `RuleConflict`, `RuleDuplicateDrift`, `RuleStaleVsDecision`). Remove
   `RuleAbsoluteUnscoped` and `RuleAgentWrittenUnreviewed`: they ask a person to review, they do not tell an agent
   the file is wrong. Do not add the new `not_built_yet` rule.
2. Pass each system's status into `briefing.Input.Systems`. In `Brief`, planned systems go to a new list and are
   left out of `Systems` and `Thin`.
3. Render one new line after "Systems:", only when the list is not empty:
   `Not built yet (planned in the documents; create these, do not search for them): api, boat, config, …`
   capped at `TopN`, sorted.
4. Briefing engine `Spec.Version` 1 → 2.

**Done when** WP0 assertion 12 passes. On the fish-mfd copy the briefing has no `PLAN.md`, shows `CLAUDE.md` with
no problem count, and has the "Not built yet" line. Size: S. Needs WP1, WP2 and WP8.

---

### WP10. One card per instruction file for "written by an agent"

**Problem [V].** 15 medium cards, one per directive line of `CLAUDE.md`. In a project built by agents, every line
of every instruction file qualifies.

**Cause [V].** `engines/instrules/evaluate.go`: `if d.Origin == OriginAgent { add(b.agentWritten(d)) }`, once per
directive. No roll-up exists.

**Change.** Collect agent-written directives per file and emit one finding per file.

- Rule id `instructions.agent_written_unreviewed@1` → `@2`.
- Title: `{doc_name} has {count} rules written by an AI agent that nobody has reviewed` (singular: "has a rule
  written by an AI agent that nobody has reviewed, on line {line}").
- Summary: "{count} lines of `{path}` were last written by an agent, and no person has changed them since (lines
  {lines}). Agents treat instruction files as orders, so a mistaken line steers every later agent.\nRead the file
  and keep, reword or remove each line. This card closes by itself once a person has edited them."
- `{lines}` is the first ten line numbers. Evidence: one row per line, capped at 20. Subject: the document.
  Evidence key: the file's content id.
- The fingerprint changes, so old per-line triage state is orphaned. No repository in use has any; say so in the
  commit message.
- `instrules` engine `Spec.Version` +1 (after WP2's bump).

`instructions.absolute_unscoped` stays one card per line: there are few, and each needs its own answer.

**Tests.** `engines/instrules/instrules_test.go` (`TestAbsoluteAndAgentWritten`), `edge_test.go`
(`TestAbsoluteAndAgentNegatives`), `indexer/derive/eng_instrules_titles_test.go`.

**Done when** WP0 assertion 14 passes. Size: S. Do it after WP2: same files.

---

### WP11. Publish what Plumb reads

**Problem [A].** No page tells a user or an agent how Plumb reads a repository. Readiness task T3 is not done. The
conventions exist only in Go (`adapters/adr/adapter.go`, `engines/intent/classify.go`,
`engines/lifecycle/classify.go`, `engines/refs/roots.go`). The website says only "a project folder that uses Git".

This gap already cost a day: on 2026-11-28 the fish-mfd coordinating agent saw one bogus system, concluded
"nothing in a document can declare one", and started reshaping its specs around the gap. An agent can only guess
what Plumb wants from Plumb's results, so wrong results teach wrong habits.

**Change.** Write `docs/plumb-ready-repository.md` from section 7 below, in plain words for a non-technical
reader, with one worked example folder tree. Link it from `README.md`. Each statement on the page must be true of
the code after WP1 to WP10: check each against the fixture test.

End the page with a short section for agents, "Reading Plumb's results": what each result means, that a result
about a planned file is information and not a task, and the rule "do not restructure documents to change what
Plumb reports; ask the owner". Do not add website, in-app or MCP tool-description surfaces in this package; list
them in the handoff as the next step, with the MCP tool descriptions and the session briefing first, because
those are what an agent actually reads. Size: S.

---

## 5. Order, size and dependencies

| Step | Package | Size | Needs | Touches |
|---|---|---|---|---|
| 1 | WP0 fixture and acceptance test | M | — | `tests/integration`, `testsupport/m4env` |
| 2 | WP1 deleted documents | S | WP0 | `indexer/docs`, `indexer/pipeline/job.go` |
| 3 | WP2 not built yet | M | WP0 | `engines/integrity`, `validity`, `freshness`, `instrules`; `indexer/derive` |
| 4 | WP10 one card per file | S | WP2 | `engines/instrules` |
| 5 | WP4 watches | M | WP1 | `engines/tripwires`, `eng_tripwires.go` |
| 6 | WP5 ideas | S | WP0 | `engines/ideas` |
| 7 | WP6 Today | S–M | WP0 | `service/findings`, `engines/attention` |
| 8 | WP8 planned systems | L | WP0 | `engines/subsystems`, `eng_subsystems.go` |
| 9 | WP9 briefing | S | WP1, WP2, WP8 | `engines/briefing`, `eng_briefing.go` |
| 10 | WP11 the page | S | all above | `docs/` |
| 11 | WP7 open on the checked-out branch | M | the PO's yes | `service/kit`, `service/findings`, `clients/apple` |

Steps 5, 6, 7 and 8 touch different files and can run at the same time once steps 2 and 3 have landed. Steps 2,
3 and 4 alone remove every critical card, every false "Needs review" and the deleted documents: if only three
things get done, do those.

After the last step, run the whole acceptance on the frozen copy (section 6) and put the before and after table
in the handoff.

---

## 6. Measuring

### 6.1 The gate

`go test ./tests/integration -run TestGreenfield` is the gate: it runs the fixture test from WP0 and every
package's own test. It needs no daemon and no fixture download.

### 6.2 The frozen fish-mfd copy, for the before and after table

```
S=<your scratch folder>/gf
rm -rf "$S" && mkdir -p "$S/s" && chmod 700 "$S/s"
cp -R backups/fish-mfd-2026-11-28/repo/fish-mfd "$S/repo"
(cd backend && go build -o "$S/plumbd" ./cmd/plumbd)     # into the scratch folder: .build/bin is shared
cd "$S"
tools/agents/job start gf-plumbd -- ./plumbd -mode standalone -data "$S/data" -repo "$S/repo" -socket s/p.sock
tools/agents/job wait gf-plumbd --until 'snapshot published.*snapshot=worktree' --for 9 --stall off
```

These commands were corrected after the run of 2026-11-28 [V]. The socket path has a system limit of about 100
characters and its folder must be private (mode 700), so a long scratch path needs the short relative `-socket`.
The daemon logs `pipeline: snapshot published` with a `snapshot` attribute for each snapshot; the working copy is
`snapshot=worktree:<path>`. Then stop the job (`tools/agents/job stop gf-plumbd`, from the same folder) and query
`"$S"/data/Repos/*/index.sqlite`. Never omit `-data`: the default is the installed app's own data.

The working copy is the snapshot with `kind = 'worktree'`:

```sql
-- :w = (select id from snapshots where kind = 'worktree')
select 'documents', count(*) from snapshot_documents where snapshot_id = :w;
select 'deleted documents still listed', count(*) from snapshot_documents
  where snapshot_id = :w and diverges_from_default = 'missing';
select rule_id, severity, count(*) from findings where snapshot_id = :w group by 1, 2 order by 3 desc;
select 'needs review', count(*) from snapshot_documents where snapshot_id = :w and lifecycle_final = 'needs_review';
select freshness_band, validity, count(*) from doc_scores where snapshot_id = :w group by 1, 2;
select 'watches', count(*) from decision_watches where snapshot_id = :w;
select 'decisions with a watch hit', count(distinct subject_id) from findings
  where snapshot_id = :w and rule_id like 'decision.tripwire_hit%';
select 'idea titles with a status in them', count(*) from ideas
  where title like '%. Chosen' or title like '%. Rejected' or title like '%. Deferred' or title like '%. Accepted';
select key, status, json_extract(derivation, '$.reasons') from subsystems where snapshot_id = :w order by key;
select kind, json_extract(payload, '$.list'), count(*) from attention_items where snapshot_id = :w group by 1, 2;
```

The briefing text is in `"$S"/data/run/briefing/`.

### 6.3 Targets on the copy

The right-hand column of the table in section 1. Today's values are in `plumb-index-dump/readable/`.

---

## 7. What we tell people about structuring a repository

With the detection changes, a new project needs **no special structure**. fish-mfd's layout is the recommended
one. The page for WP11 says this, in this order:

1. **Plumb reads; it never writes to your project.** No Plumb files to add.
2. **Write the plan as documents.** `README.md` at the top; `docs/index.md` linking every document; folders
   `docs/decisions/`, `docs/specs/`, `docs/plans/`, `docs/proposals/`, `docs/research/`, `docs/notes/`,
   `docs/archive/`. Plumb reads the folder name to know what a document is for.
3. **Name the files and folders you plan to build, in backticks, as soon as you know them.** Plumb lists them as
   "not built yet" and notices when they appear. It only reports a named file as missing when it existed and was
   deleted.
4. **Put a layout block in the architecture document:** one line per top-level folder, the folder name with a
   trailing slash and a few words on what it is for. Plumb shows each as a planned part of the project until it
   has files.
5. **Decisions:** one file per decision, `docs/decisions/NNNN-short-title.md`, first line `# ADR-NNNN: Title`,
   sections Context, Considered Options, Decision, Consequences. Write each option as
   "Name. Chosen: why." / "Name. Rejected: why." / "Name. Deferred: until when." Name rejected things by their
   proper name (`Dagster`, `PostgreSQL`): Plumb watches for that name coming back.
6. **Frontmatter:** `title`, `type`, `status`, `date`. Types: `decision`, `specification`, `plan`,
   `design_proposal`, `architecture`, `investigation`, `session_notes`, `readme`. Statuses: `accepted`,
   `proposed`, `active`, `planned`, `draft`, `superseded`.
7. **One instruction file for agents** (`CLAUDE.md` or `AGENTS.md`) at the top, with real commands and paths,
   linking the documents it relies on.
8. **Keep the main branch current.** Commit to it, or merge to it at least daily. Plumb opens on the main branch;
   work that sits only on another branch shows as "Not yet in main". (Remove this line if WP7 lands.)
9. **Real history from the first commit.** Move files with `git mv`. Do not rewrite history.

What we do **not** ask for: a declaration file, a "this is a new project" switch, special comments, or a
particular way of writing "planned".

---

## 8. Not covered, not verified, and risks

**Deliberately left out**

- Tightening what counts as a path mention (`HTTP/2`, `ntfy.sh`, `sydney/20261127`). After WP2 a mention of
  something that never existed costs nothing, so these are harmless. Changing `pathCandidate` rewrites every
  parse golden.
- The freshness "related documents changed" signal for young repositories (see the note under WP4).
- Unevidenced claims (732 of 756). They raise no finding and move no score [A].
- Commands such as `make check` with no Makefile yet: 19 unresolved, 0 findings [V].
- The remaining readiness tasks T1, T5, T6, T8 and S1 to S6. T2 (frontmatter) and most of T7 (registration and
  agent wiring) landed on 2026-11-28 [A].

**Not verified; check before relying on it**

- The exact `Spec().Reads` column names for `commit_files` (WP2b).
- That `m3env.Open` plus `pipeline.New` indexes an arbitrary temporary git repository with no further setup
  (WP0). `m4env.open` does exactly this for a copied fixture [V].
- Every [A] in the packages above, in particular: the `judged.Resolve` order, the attention budget constants, the
  subsystems loader's file filter, the Swift strings, and the list of tests per engine.
- Why the briefing says 32 problems when the stored instruction findings number 29.
- How planned systems sort and filter on the Mac Systems page.

**Risks**

- **WP2 quietens real mistakes.** A wrong path typed in backticks no longer marks a document as broken. It shows
  in the "not built yet" card and in validity's `not_built` list. That is the trade D2 makes.
- **WP4 leaves some decisions with no automatic watch** (D3).
- **WP8 can claim a small top-level folder in a mature repository** when its README lists it in a layout block.
  That is the repository naming its own parts, and the existing tests guard the size rule; check fixture changes
  by hand.
- **Version bumps rebuild every index once.** Expected, and bounded by the repository's size. No timing assertion
  may fail on it.
