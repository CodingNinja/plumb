# Lead handover: 2026-11-27 (morning): PO testing on telltale, batch 2 next

For the next lead session. Supersedes `handoffs/lead-handover-2026-11-26b.md` for priorities (its kit and machine
sections still apply). Read this, then `~/plumb-scratch/lead-backlog.md` (the live queue: newest entries at the bottom),
then your memory index (it loads automatically: the PO's standing rules live there).

## Where things are

- master has: everything up to 2026-11-27 09:05, including ALL of M5 (m5-02..m5-36, built fast with no test runs, merged
  through `m5/integration`), mp-15 (M5 in the reader), mp-23 (live index, partial), lead-70..lead-85 except lead-84,
  the card copy pass (lead-83, `design/copy/finding-cards.md`), lead-89/90 idea docs.
- The PO tests by hand with `make try-real` (telltale at `~/www/telltale`, data dir
  `/tmp/plumb-try-real-b219bae9/r-9c210f460d07/data`; the index is derived: delete `Repos/*/index.sqlite*` for a fresh
  cold index; judgments live in the ledger and survive).
- No full test suite has run on master since M5 landed (PO: "run the tests later"). The fix list for that pass is in
  the backlog ("Fix pass" and "M5 fix pass" entries).

## Update 2026-11-27 ~10:40 (read this first)

Landed since the first version of this handover: lead-87 (decisions crash on tiered sources; per-engine isolation),
lead-88 (verification ops were already served; added a round-trip test), lead-92 (docs pass skips evicted snapshots:
the 66 skipped telltale worktrees were still getting documents), lead-86 (provisional documents with 4 KB titles at
~12 s on telltale, swapped in place to real ones at ~72 s; symbol links not shown broken while tiers load).

Still running when the old session ended: **mp-21** (indexing progress bar), started early in parallel with lead-86 at
the PO's request, worktree `.worktrees/mp-21`. If its handoff says `ready`, land it with
`~/plumb-scratch/lead-land-master.sh mp-21` (APP=1: it changes the Mac sidebar). If it is not ready and has no
recent commits, resume it with a fresh agent from its handoff.

Not yet measured: a full cold telltale index with all fixes in. Ask the PO for the plumbd log of their next fresh
`make try-real` (or run one read-only into a scratch data dir) and report the stage times (`first_useful`,
`documents`, `cold_documents`, findings). That number decides lead-84 (paused).

## Next: batch 2 (PO-approved; start now)

Items, merge flow and notes are at the bottom of `~/plumb-scratch/lead-backlog.md` ("NEXT … batch 2", "Batch 2 MERGE
FLOW", "Batch 2 ADDITIONS", item 8). Branch `batch2/integration` off master in `.worktrees/batch2-integration`; one
agent per item in its own worktree started from that branch; as EACH finishes: squash it into batch2/integration,
merge master in, build-check, fast-forward master onto it. Items:
1. (mp-21 progress bar: already running, see above; merge it into batch2 or master when ready.)
2. Scope menu "merged, nothing new" rows (lead-85's Needs).
3. Card copy for the 17 M5 rules.
4. The PO's actions jumping the indexer's queue: CONFIRM FIRST by timing an ack during a big index.
5. Symbol history for deleted functions.
6. Findings: default branch first, then each other snapshot as it finishes (today: one publish after all snapshots).
7. Systems / Decisions / Ideas list screens: daemon list ops + Mac screens (sidebar shows counts only today).
8. gitingest: publish the tip commit's documents before the history walk (scale rule).
9. Claim popover fixes (PO screenshot): "AI-extracted, not checked" is wrong (no AI exists; say "Not checked yet"), "No evidence found" before claims are checked, jargon "(Agents are told not to re-derive this)", and the pin/"+4" stack overlapping table rows. Details in the backlog.
10. Reader scroll/layout sweep (PO: "this page doesn't scroll right"; expect a bunch of UI scroll bugs): popovers and evidence cards opening inline under table rows, scroll position jumping, pins over tables; and claims extraction picking up glossary/definition table cells as claims. Details in the backlog.
11. DO EARLY (PO): a basic "hacky" screen for every page that has data (Systems, Decisions, Ideas, and any other destination whose data exists after M5): plain lists/tables that load, no polish, plus the simple daemon list ops they need. Item 7 then becomes the proper design later. Pages without data keep the "not built yet" note.
Pipeline-area items (1, 6, 8) touch the same code: run them so merges stay small (6 and 8 after mp-21 lands).
Builders: basic tests, compile, no suites (PO). Use Sonnet; Opus only for hard ones.

## Paused / waiting on the PO

- lead-84 (incremental overlay derive): PAUSED by the PO; plan in `.worktrees/lead-84/handoffs/lead-84.md`. Decide
  with the PO after the telltale measurement.
- UI pass (Mac UI suites, m7a2-07 Today goldens, m7a2-08 M7a acceptance): when the PO says they are away from the Mac.
  `ui-hold.sh` is running as a job (kills XCUITest); lift it only then. m7a2-08's status is `paused` on purpose.
  **[DONE 2026-11-28 04:27: the PO asked for the UI tests to run, so the lead stopped the `uihold` job. The UI pass is
  now the uit-NN tasks; their audit decides what becomes of m7a2-07/08 and m6b-28/29.]**
- The PO's review of 329 re-recorded snapshot PNGs (lead-83's handoff lists them).
- Not written: M7b, M7c, M8, M9 (on-device Apple AI: Foundation Models provider, summaries, Ask; nothing built yet), M13.
  **[DONE for M8 core and M9: design/plans/M89.json, m89-01..15 on master (lead-handover-2026-11-28-m89.md).]** The Systems/Decisions/Ideas screens moved into batch 2.
- m4-34 M4 acceptance and mp-18 MP acceptance: after the test pass.
- Old Swift M2 tasks m2-05/12/13/14/15: likely obsolete since the Go core (AM1); confirm and close.

## How the PO wants to work (also in memory; these were set or confirmed today)

- Build now, test later: one combined test run at the end of a batch and one fix pass, not per-task gates.
- "Merge it now so I can test": land as soon as it compiles (Go build; Mac app build when Swift changed).
- Files the lead grants an agent (`tools/agents/grant`) count as PO-approved. Claude's permission classifier still
  blocks agents on a grant alone: relay the PO's standing approval in a direct SendMessage to the agent (quote
  "Yes, and future lead grants too", 2026-11-27). `tools/agents/tell` text was NOT enough. Never make a blocked edit
  for the agent yourself.
- Scale target: repos with millions of commits and hundreds of branches/worktrees. Put it in every git/index brief.
- Before building on a hunch, measure (the PO pushes back on unmeasured claims; say "not measured" when it is not).
- Plain-language copy for anything a user sees (`design/copy/finding-cards.md`).
- Answers to the PO: short, lead with what they asked, no padding. Status asks get the workflow-progress image.
- Questions to the PO: terminal-notifier first, then AskUserQuestion, one decision per question with a recommendation.

## Machine and kit (changed today)

- Heavy slots: 4 everywhere (`/tmp/plumb-heavy-slots`, the swairm kit default, `tools/agents/slot`).
- Helper jobs running (tools/agents/job): `board`, `reaper` (reap-zombies every 20 min), `uihold`, `asks`
  (`~/plumb-scratch/watch-asks2.sh`; after each report: `tools/agents/job start asks -- ~/plumb-scratch/watch-asks2.sh`
  then `tools/agents/job wait asks --stall 100000` in the background; without `--stall 100000` it reports HUNG after 15
  quiet minutes; `job wait` has no `--max`).
- The board notifies the PO for every task whose own handoff Status starts with `blocked`. Stale ones (an agent that
  ended blocked) must be set to `paused: …` or `ready: …` with `tools/agents/checkpoint --status` in that worktree.
- Disk: hit 1% once today (board paused all agents). Removing landed worktrees (`git worktree remove`, refuses dirty
  ones) and trimming the Go cache (`find $(go env GOCACHE) -type f -amin +360 -delete`) brought it to 84 GB free.
- Workflows: `~/plumb-scratch/hybrid-batch.workflow.js` is the M5 hybrid runner (Sonnet builders without test runs,
  serial Opus merger into an integration branch, test writers when idle, PO notification, then test tasks). Pass
  `args = {done: [...landed ids], tasks: [{id, slug, deps, hard}]}`; agents read their own card from the plan file
  (inline plans over ~15 KB are too big to pass). The classic `design/plans/milestone.workflow.js` needs deps inside
  the plan; use `externalDeps` for tasks of other plans when launching a one-task plan.

## Lessons from today worth keeping

- Telltale's slowness was measured, not guessed: missing FK child indexes (quadratic deletes, fixed lead-76), 152
  snapshots of which ~138 were finished agent worktrees (lead-85), full derive per snapshot (lead-77 storage, lead-84
  CPU paused), a per-commit `git diff-tree` pass (lead-80). Sample a busy process with `sample <pid> 5` before
  theorising.
- The Today beachball was SwiftUI measuring every row (lead-79); find hangs by sampling the app's main thread.
- Fast no-test builds let integration bugs through (m5-17 vs mp-23 tiers crashed the cold index; a refutation column
  mismatch refused every cold run). Expect a real fix pass after a no-test batch, and run one real cold index of
  telltale before telling the PO "try it".
- "Partial handovers": agents report ready with parts missing (mp-14 never bound documents.verification; mp-23 left
  out stage 1 as a "known deviation"). Before landing, check the task card's promises against what landed, and read
  "Not done"/"Known deviations" first. The product idea is in `design/ideas.swarm-product.md`.
