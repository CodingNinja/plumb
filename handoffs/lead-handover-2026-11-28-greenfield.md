# Lead handover 2026-11-28: greenfield detection (gf)

Lead session of 2026-11-28. PO's brief, in their words: fish-mfd is a new project and Plumb's result for it is
"shit"; back up its index and documents, find out whether to change detection or change what we tell people about
structuring a repository, write a report an Opus agent can implement, then run a swarm to implement it.

This file is the state of that work. A new session needs only this file and the report it points to.

## START HERE: state when the lead session closed

**Everything is on master and nothing is running.** No agent, no workflow, no job and no scratch daemon of this
work is alive. Nothing is uncommitted. Nothing was pushed (this repository is local only).

- All ten report tickets and both fix tickets have landed (section 2). The swarm's own reviews came back OK:
  senior review of gf-00, gf-04, gf-08 and gf-12 (the review of gf-02 filed t-01, since landed), and QA of the
  greenfield epic and of milestones GF and T.
- The result was measured on the frozen fish-mfd copy and meets every target the report set (section 3).
- The twelve task worktrees were removed. Their branches (`gf/*`, `t/01-*`) are kept; the work on master is the
  squash of each.
- `make fixtures` was run in the main checkout after gf-12 landed, and `TestM5EvalCoverage` and `TestM5Eval/small`
  pass there.
- Last check before closing: `go test ./tests/integration -run TestGreenfield` passes on master at `d1f2a082`.
- The lead read `docs/plumb-ready-repository.md` at close and corrected one sentence in its section 7 (a path that
  never existed is always "not built yet"; the page had said it must also be planned by a document).

**To continue, in this order:**
1. Ask the PO for a yes or no on WP7 (open on the checked-out branch). It is the only work package not built.
2. Open items 3 and 4 in section 4 are the next tickets worth writing: both showed up in the measurement.
3. fish-mfd sees none of this until the PO updates the installed app. Do not quit or reinstall it yourself.

## 1. What was decided

**Change detection, not the advice.** fish-mfd followed our day-one conventions, and its real Markdown links were
869 correct out of 869. The poor result came from nine defects in Plumb. The full reasoning, evidence and the
eleven work packages are in `design/plans/greenfield-detection-report.md`.

Decisions the report makes (section 3). They are the lead's recommendations; the PO has not vetoed any, and has
not explicitly approved them either:

| | Decision |
|---|---|
| D1 | No "greenfield mode". Every fix is right for one reference, document or decision at a time |
| D2 | A backticked mention counts as broken only when git history shows the thing was deleted. Otherwise it is "not built yet" |
| D3 | A decision watch is suggested only for a distinctive term. This narrows what dw-01 built |
| D4 | A document deleted on a branch is not written as a document of that branch |
| D5 | A folder the documents name as part of the project is a system, "planned" until it has files |
| D6 | Open on the checked-out branch, not the default branch. **Needs the PO's yes. Not built** (WP7) |
| D7 | One card per instruction file for agent-written lines; the briefing counts only rules that say the file is wrong |
| D8 | The quiet start is honoured; a document that was there when the repository was added is not "new" |

## 2. What landed

All on master, each with its own handoff `handoffs/<id>.md` and a test `backend/tests/integration/greenfield_*_test.go`.
`go test ./tests/integration -run TestGreenfield` runs them all; it needs no daemon.

| Ticket | Report | Commit | What it does |
|---|---|---|---|
| gf-00 | WP0 | 8f8c8b1b | The synthetic new-project fixture ("tidewatch") and `m4env.OpenDir`, used by every test below |
| gf-01 | WP1 | 74850544 | A document deleted on a branch is no longer listed, scored or flagged on that branch |
| gf-02 | WP2 | e549ec32 | "Not built yet" instead of broken: validity, freshness and the instruction-file rule use the integrity engine's history check. New rule `instructions.not_built_yet@1`. Bumped: `validity@2`, `freshness@4`, `staleness.freshness@4`, `instructions.dead_reference@2` |
| gf-04 | WP4 | 04e7dece | Decision watches only for distinctive terms; words the repository uses everywhere are dropped |
| gf-05 | WP5 | e5c2744d | Ideas read "Title. Chosen: reason" and "Title. Rejected: reason" |
| gf-06 | WP6 | b8313fe3 | Today files items the way the attention engine decided; existing documents are not "new" |
| gf-08 | WP8 | 2433d944 | Planned systems from the layout block in the documents; subsystems engine version 2 |
| gf-09 | WP9 | 45b8c4d3 | Agent briefing: no false problem count, a "Not built yet" line |
| gf-10 | WP10 | b48196f4 | One card per instruction file; `instructions.agent_written_unreviewed@2` |
| gf-11 | WP11 | 7fe88845 | `docs/plumb-ready-repository.md`: what Plumb reads, with a section for agents on reading its results |

Fix tickets the work produced:

| Ticket | Commit | What it does |
|---|---|---|
| t-01 | e05dcb27 | The M4 golden files and the M4 eval name the bumped rule ids. Ten golden files changed, rule ids only |
| gf-12 | d7204bf6 | The M5 eval and the fixture generator (`tools/entropy`) name the bumped rule ids |

gf-12 compared every M5 test at `8d79cf62` (the commit before the first greenfield ticket) with master
(`handoffs/gf-12.md` has the table):

- `TestM5Eval/small` and `TestM5EvalCoverage` failed because of gf-02 and gf-10: the generated expectations still
  named `instructions.dead_reference@1`, `instructions.agent_written_unreviewed@1` and `staleness.freshness@3`.
  Fixed in the generator and in `m5Rules`.
- `TestM5Eval/edge` does not hang. It takes about 1000 seconds, before and after this work.
- `TestM5Briefing` fails with 332 tokens against a budget of 300, identically at `8d79cf62`. It is older than this
  work and was not fixed (open item 10).
- `fixtures/` is git-ignored, so each checkout keeps its old expectations until `make fixtures` is run there
  (open item 12).

Not ticketed: **WP7** (open on the checked-out branch). It waits for the PO's yes.

## 3. Measured result on fish-mfd

Measured on 2026-11-28 on the frozen copy of fish-mfd, working copy, with a daemon built from master at `20924cda`
(all ten tickets). "Before" is the frozen index of the installed app. Section 5 says how to repeat it. The
measured "after" index and its briefing texts are kept beside the "before" in
`backups/fish-mfd-2026-11-28/after-master-20924cda/` (local only, git-ignored).

| What the user or an agent sees | Before | After | Report's target |
|---|---|---|---|
| Critical cards "CLAUDE.md points agents to a file that no longer exists" | 11 | 0 | 0 |
| Documents marked "Needs review" on the day they were written | 30 of 75 | 0 of 73 | 0 |
| Documents scored "drifting" at age 0 days | 17 | 0 | 0 |
| Suggested decision watches | 77 | 17 | about 15 |
| Watch hits | 93 | 1 | at most 2 |
| Decisions showing "Something this decision relies on has changed" | 17 of 22 | 1 | at most 2 |
| Idea titles ending in ". Chosen", ". Rejected" or ". Deferred" | 43 | 0 | 0 |
| Ideas listed as "proposed" | 84 | 39 | not set (about 21 were chosen options) |
| Systems | 1 (Tools) | 11: Tools, plus 10 "planned" | 11 |
| Deleted documents still listed | 2 | 0 | 0 |
| "New document" items | 75 | 1 (the one uncommitted file) | only changed documents |
| Cards about CLAUDE.md being agent-written | 15 | 1 | 1 |
| Today, "needs you" | 11 | 0 | not set |
| Today, "later" | 22 cards, 75 new documents | 5 cards, 4 conflicts, 1 new document | not set |
| Agent briefing | "CLAUDE.md (32 problems)", "Systems: tools" | "Agent files: CLAUDE.md", "Systems: tools", "Not built yet (planned in the documents; create these, do not search for them): api, boat, ..." | no false problems |

The six cards left on the working copy:

- `CLAUDE.md has 15 rules written by an AI agent that nobody has reviewed` (medium).
- `CLAUDE.md line 54 / 85 / 167 gives an always or never rule with no limits` (medium, three cards, unchanged).
- `CLAUDE.md names 11 files that are not in the repository yet` (low, the new rule).
- `reorganisation.md matches png, which decision adr:0003 rejected or deferred` (info).

The 17 watches: bias-corrected, clickhouse, dagster (2), duckdb (2), gfs, icechunk, png, postgis, quic, rust, tcp,
tiledb, timescaledb, wi-fi, and the package postgresql.

## 4. Open items

1. **PO decision: WP7.** Should Plumb open on the branch that is checked out? Report section 4, WP7. The report
   says to trace the scope code first. Nothing waits on it.
2. **The installed app is still the old build.** `/Applications/Plumb.app` was not touched (the PO's rule while
   fish-mfd is built on it). fish-mfd's agents see none of this until the PO updates the app.
3. **Briefing cuts the "Not built yet" list at 8 without saying so.** fish-mfd has 10 planned systems; the line
   lists api to process and drops publish and web. It should list all or end "and 2 more". In
   `backend/internal/engines/briefing`. Small.
4. **Four new "Competing sources of truth" items appeared in Today (later).** Titles like "Competing sources of
   truth: Subsystem topic around docs/specs/sst-scoring.md". They did not exist before; they appear now that
   there are 11 systems. Nobody has judged whether they are right. "Subsystem topic around" is not plain words
   (CLAUDE.md, "plain words first").
5. **One watch hit is left**, on the keyword "png". Within the target, not checked for being a true hit.
6. **Not verified by eye.** No one has looked at the Mac app with these changes: the "Planned, no code yet" row,
   the new low card, and the Checks list in Settings with the new and bumped rule ids. The Mac client takes card
   text from the daemon, so nothing should be raw, but it is unseen.
7. **Demo data still names the old rule ids.** `backend/internal/demo/**` and `fixtures-demo/world/*.json` are a
   canned world with `freshness@3`, `validity@1` and `instructions.dead_reference@1`. Left alone on purpose: it
   is consistent with itself. Change it only together with `make demo-data`.
8. **The 39 "proposed" ideas were not read one by one.** The count fell from 84; whether any chosen option is
   still listed as proposed is unchecked.
9. **The backup is local only.** `backups/fish-mfd-2026-11-28/` is git-ignored: the repository as indexed, Plumb's
   four databases, SQL dumps and CSV exports. Its `README.md` explains the layout. It is the "before" of the table
   above and is not in git.
10. **`TestM5Briefing` is over its token budget** (332 against 300) and was before this work. For whoever owns
    the briefing engine. Do not raise the budget to pass it without looking at what the briefing lists.
    Done, verified 2026-11-28 by the finish audit (C12): 721b55d4 (nd-01) briefing back within 300 tokens; TestM5Briefing passes.
11. **The whole test suite was not run after the landings.** Each ticket ran its own tests and
    `cd backend && go build ./...`. On master, the greenfield tests, the M4 goldens and the two repaired M5 tests
    were run and pass. `make test` as a whole, the Swift packages and the Mac app were not run by this work.
12. **Other checkouts still have old fixtures.** `fixtures/` is git-ignored. The main checkout was regenerated on
    2026-11-28; any other worktree that runs the M5 eval needs `make fixtures` first, or `TestM5Eval/small` and
    `TestM5EvalCoverage` fail there on rule ids that no longer exist.

## 5. How to measure again

The report's section 6.2 gives the queries. Two things it did not say, both hit on 2026-11-28:

- The daemon's socket path has a system limit of about 100 characters, and its folder must be private. With a long
  scratch path, pass a short relative `-socket` inside a folder with mode 700.
- Build the daemon into the scratch folder, not `.build/bin`, so another session's build cannot replace it.

```
S=<a scratch folder>/gf
rm -rf "$S" && mkdir -p "$S/s" && chmod 700 "$S/s"
cp -R backups/fish-mfd-2026-11-28/repo/fish-mfd "$S/repo"
(cd backend && go build -o "$S/plumbd" ./cmd/plumbd)
cd "$S"
tools/agents/job start gf-plumbd -- ./plumbd -mode standalone -data "$S/data" -repo "$S/repo" -socket s/p.sock
tools/agents/job wait gf-plumbd --until 'snapshot published.*snapshot=worktree' --for 9 --stall off
sqlite3 -readonly "$S"/data/Repos/*/index.sqlite     # the working copy is the snapshot with kind = 'worktree'
tools/agents/job stop gf-plumbd
```

The job tool keeps its state per folder: wait and stop from the folder you started in. Indexing the copy took
about 70 seconds on a busy machine. The briefing texts are in `"$S"/data/run/briefing/`. Never run without
`-data`: the default is the installed app's own data.

## 6. Running the swarm again: what went wrong and the fix for each

Three rounds of the swairm kit's `workflows/marathon.js`. Two builders at a time, Opus for the hard tickets,
Sonnet for the rest.

- **Round 1 landed nothing.** The workflow gave each builder a throwaway worktree (`isolation: 'worktree'`), but
  the kit keeps a ticket's work in `.worktrees/<id>`, which the builder then could not write to.
  **Fix: pass `isolate: false` in the run's args.**
- **Agents took the PO's latest chat message as their task.** A builder refused to start, and another rewrote a
  note the PO had asked the lead for. **Fix: one line at the top of every agent brief quoting the PO's request for
  this build, and saying any later message is the lead's to handle.**
- **The paused task `lead-84` blocks tickets.** The PO paused it on 2026-11-27 (research only, no code). Its
  `.worktrees/lead-84/.agent-scope` still claims `backend/internal/indexer/derive/**`, `backend/internal/engines/**`
  and `backend/tests/**`, so the commit guard refuses any ticket that needs a file there outside its own scope.
  gf-08 asked eleven times and never got through. **Fix: add the file to the ticket's own `scope` in
  `tickets/<id>.json`, run `swairm ticket sync tickets/<id>.json`, and append the same line to
  `.worktrees/<id>/.agent-scope`. Do not cancel or edit lead-84.** No agent role can do this; the lead must.
- **A scope entry without a glob matches nothing.** `backend/tests/integration/m4_golden/freshness` should be
  `backend/tests/integration/m4_golden/**`.
- **A follow-up ticket filed by an agent has no `gate`,** so landing would run the whole `make test`. Add
  `"gate": "cd backend && go build ./..."` before it starts.
- **A builder behind master can ask for a fix master already has.** t-01 waited a whole round for a test file
  whose expected wording had been corrected on master hours earlier. Rebase (`swairm sync`) before granting scope.
- **An uncommitted change to a tracked file in the main checkout stops every landing,** including one made by
  another session. Commit your own with `swairm ticket sync <paths>` at once.

**The round script and its cost.** Each round ran a copy of the kit's `workflows/marathon.js` with three changes:
`isolate: false` in the args, the PO line in every brief, and the model ladder capped at Opus (a bounced ticket
moves haiku to sonnet to opus and no further, the PO's standing preference). The copy lived in the session's
scratch folder and is not kept; the three changes are all there is to it. Round 2: 56 agents, 3.0 M tokens,
4 hours, 7 tickets landed. Round 3: 39 agents, 1.6 M tokens, 77 minutes, 4 tickets landed; t-01 was finished by
the lead by hand. Round 1's figures were not kept.

## 7. Where everything is

| What | Where |
|---|---|
| The report (plan, evidence, decisions, work packages) | `design/plans/greenfield-detection-report.md` |
| The page for users and agents | `docs/plumb-ready-repository.md`, linked from `README.md` |
| Tickets | `tickets/gf-00.json` to `tickets/gf-12.json`, `tickets/t-01.json` |
| Per-ticket handoffs | `handoffs/gf-NN.md`, `handoffs/t-01.md` |
| Tests | `backend/tests/integration/greenfield_*_test.go` |
| The frozen "before" (local only, git-ignored) | `backups/fish-mfd-2026-11-28/`, start with its `README.md` |
| The measured "after" (local only, git-ignored) | `backups/fish-mfd-2026-11-28/after-master-20924cda/` |

## Appendix: the note for fish-mfd's agents

The PO asked for this note to pass on themselves; the lead wrote nothing into fish-mfd. It was written before the
fixes landed. It still holds while the installed app is the old build. Once the app is updated, the "ignore these
results" list no longer applies and `docs/plumb-ready-repository.md` is the page to give them.

```
Plumb and fish-mfd: what to trust, what to ignore, what to write

Your reading of Systems is right for today's Plumb, but do not shape the documents around it. Plumb is meant to
list planned systems from documents: its spec and its Mac app already have a "Planned, no code yet" status. The
code that produces it is missing and is being built now.

We audited Plumb against this repository on 2026-11-28. Finding: fish-mfd's documents are laid out correctly, and
the poor results are Plumb defects. Do not restructure, rename or trim documents to make Plumb's output look
better.

Ignore these results until Plumb is fixed. All are false for a project with no code yet:
- "CLAUDE.md points agents to a file that no longer exists: core/units.py" (critical). Planned files are being
  reported as deleted. Keep planned paths in CLAUDE.md and the specs.
- "Needs review", "drifting" or "evidence broken" on documents written this week. Same cause.
- "X matches files, which decision adr:NNNN rejected or deferred", and "Something this decision relies on has
  changed" on a decision. The automatic watches are ordinary words.
- In the session briefing: "CLAUDE.md (N problems)", "Systems: tools", "Thin spots: tools".
- Ideas titled "... . Chosen" or "... . Rejected". Each decision's options are counted twice.
- "New document" on everything.

Trust these:
- The 22 decisions and their options (list_decision_docs, find_decisions).
- search and get_document.
- Checking of real Markdown links. All of yours resolve.
- before_create_doc, for duplicates.

Worth doing, because it is what the fixed Plumb reads:
1. Keep the "Repository layout" block in docs/architecture.md current: one line per top-level folder, the name
   with a trailing slash, then a few words on what it is for. That block is how planned systems get listed. It is
   the declaration; no other file or list is needed.
2. In each spec, name one or two planned files by full path in backticks (`ingest/himawari.py`), not only the
   folder (`ingest/`). A path with a folder in it is what attaches the spec to that system.
3. Keep writing decision options as "Name. Chosen: why." / "Name. Rejected: why." / "Name. Deferred: until when.",
   and name a rejected thing by its proper name (Dagster, PostgreSQL). Plumb watches for that name coming back.
4. Keep committing on master. The Plumb app opens on the default branch.
5. Add nothing for Plumb's sake: no Plumb files, no frontmatter keys beyond title, type, status and date, no
   second list of systems.

Reference: the full audit is in the Plumb repository at design/plans/greenfield-detection-report.md. Section 1
lists what was wrong. Section 7 is the conventions: read it before changing how documents are structured.
```
