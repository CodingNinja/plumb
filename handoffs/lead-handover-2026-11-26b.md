# Lead handover: 2026-11-26 (evening): focus on tester readiness

For the next lead session. Read this first, then `PROGRESS.md`. It supersedes `handoffs/lead-handover-2026-11-26.md`
for priorities; that file's kit and rules sections still apply.

## The PO's direction (2026-11-26 22:35): one goal only

**Get the app to where the PO and testers can use it on the PO's own telltale repo (`~/www/telltale`), using only
what is already built or in progress. Pause all new work until testers have given feedback.**

- Finish what is in flight (below). Do not start new plan tasks, new milestones or new plans.
- Do not write M7b, M7c, M8, M9 or the M13 plans.
- Bugs the PO or testers report against built features: fix them (small lead tasks with a Sonnet agent).
- Features that fail because they are not built yet: do not hide, disable or dress them up. Tell whoever asks which
  planned task builds it (memory: no-hiding-unbuilt). Example: the reader's "Show the code behind this section" fails
  until mp-15 (after M5).

## How the PO tries it

From the main checkout: `make try-real` opens the live `~/www/telltale` read-only (lead-61). `REPO=<path>` picks
another (`~/www/carseatctrl`). `FIXTURE=1` uses the small fixture. `DOC=<path>` opens a document in the reader. Each
repository gets its own data dir under `/tmp/plumb-try-real-*/r-<hash>`. The first index of telltale (2,069 commits)
takes minutes and the screens show Loading until it finishes (mp-23 would fix this; see "Decide with the PO").

What works on telltale now: Documents (mp-17), Timeline (mp-17), Today with real findings (mp-13, lead-66), scores and
graph (mp-14), the reader with rendering, the inspector, the Verify and Refute sheets (lead-72), live updates (mp-04).

## In flight when this was written (finish these, then stop)

| Task | What | State at 22:36 |
| --- | --- | --- |
| m4-33, m4-34 | M4 acceptance | M4 run `wf_9961b608-9e7` running m4-33; let it finish m4-34 too |
| m6b-29 | M6b acceptance (PO approved the 60 s Mermaid hang guard) | lead agent running `make test` |
| m5-01 | M5 wiring | M5 run `wf_f200bd1b-db7` finishing it. **After m5-01 lands, stop that run (TaskStop) before it starts m5-02+** (PO pause) |
| mp-20 | plain folders end to end (PO asked for plain folders) | MP run `wf_14c3f518-052` running it. **After mp-20 lands, stop the MP run before it starts mp-23 / mp-21** unless the PO says yes to mp-23 (below) |
| lead-70 | reader code blocks: horizontal scroll, wrap only at token boundaries, JSON pretty-print with "As written / Formatted" (PO request) | agent running |
| lead-71 | opening a finding scrolls to and highlights its evidence span (PO request) | agent running |
| lead-73 | reader layout: the reading column collapsing when the implementation pane opens; inspector values clipping (part 1 dropped by the PO) | agent running |

If this lead session is new, the old session's workflows and agents may still be running in an orphaned `claude`
process (it happened after a VS Code crash): `pgrep -fl claude` and the process tree. Never run two runs of the same
plan at once (it happened today and two m4-33 agents collided): check before any relaunch.

## Decide with the PO (ask once, early)

1. **mp-23 progressive first scan** (planned, not started): the cold index publishes in live batches, so telltale
   shows documents within seconds instead of after minutes. Directly about testing on telltale; recommend YES.
2. **The UI pass** (deferred all day): run the Mac UI suites once (Reader, Today, the new screens), fix what they
   find, then M6b/M7a2 screenshots and acceptance. Testers will hit UI bugs these would catch; recommend before
   handing to testers, when the PO is away from the Mac (UI tests take the screen).
3. **Pending PO approvals** (spec changes made under "convention first"): APP_DESIGN 10.5 orphan exemptions
   (`decisions/m4-32-orphan-exemptions.md`); "opening a finding highlights its evidence" (lead-71's decision file).
4. **Copy review**: lead-50's new error sentences (repo_not_registered, ambiguous_repo, anchor_not_found) in
   ShellCore.xcstrings.

## State of the machine and kit (all changed today)

- **UI hold**: `~/plumb-scratch/ui-hold.sh <epoch>` is running (kills XCUITest runs; PO deferred UI runs). Lift only
  when the PO says. `ui-focus-keeper.sh` exists for UI runs (keeps the app under test frontmost and reopens a missing
  window); not running.
- **Plan runner args**: always add `"deferUI": true`. Light gates are on by default (lead-69): non-acceptance tasks
  gate with `make test-changed` (only the Go packages they changed); acceptance keeps full suites; `"fullGates": true`
  restores the old gates. On an M5 relaunch add `"m5-24": "done"` (decay deferred to v1.1); on an MP relaunch add
  `"m7a2-08": "done"` (ordering only).
- **Load control**: heavy slots are a live file, `/tmp/plumb-heavy-slots` (lead-58; 2 by default, 3 only when the
  15-min load is under 30). Go test parallelism capped (`GO_P=3`, lead-65). Gates skip `-race` except concurrency
  packages (lead-63). The in-lock re-gate never waits for a slot (lead-64). `test-ios` is out of `make test` (lead-67;
  a gate booted a simulator, 230 processes). Watch for duplicate gate runs per task (kill the older; backlog item).
- **Disk**: hit 1% free at 17:50 and the board paused agents. Removed 86 landed clean worktrees (`git worktree remove`
  refuses dirty ones). Go build cache is 49 GB (`go clean -cache` when idle). Prune landed worktrees regularly.
- **Dogfood daemon**: stopped (it re-indexed every agent worktree, 81% CPU for 7.5 h). Before `make dogfood-up` again,
  make it skip linked worktrees.
- **Answering agents**: `tools/agents/tell --to <id> "..."` (plain `tell <id>` broadcasts to everyone and does NOT
  unblock an agent waiting in `ask`). Grants: `tools/agents/grant <id> <full repo paths>` (use paths from git ls-files;
  `packages/...` vs `clients/apple/packages/...` cost an hour today).
- **Permission-blocked agent edits**: when an agent says the session refused an edit, ask the PO (AskUserQuestion +
  terminal-notifier); never do it for the agent.
- The 30-minute health sweep (CronCreate) is session-only and died with the old session: recreate it, scoped to the
  goal above (no relaunching M5/MP beyond the in-flight tasks).

## Lead backlog

`~/plumb-scratch/lead-backlog.md` (54 lines). Only these matter for tester readiness:
- the reader shows a blank page when a document is not found or still indexing (should say so); a path-only DOC picks
  the first repo;
- `make try-real` on a big repo looks idle until the index finishes (mp-23 / mp-21);
- L2 read consistency: readers can see a half-rewritten findings/attention table during a refresh (lead-66 note).
Everything else on the backlog waits for tester feedback.

## Resume (in this order)

1. `cd /Users/davidmann/www/markdown-doc-app && tools/agents/status`; check for an orphaned old `claude` process
   still driving workflows (kill it only if the PO's session is gone; it owns the in-flight runs above).
2. Helpers (run_in_background): `tools/agents/board --no-open`, `caffeinate -is`,
   `~/plumb-scratch/reap-zombies.sh --loop 1200`, `~/plumb-scratch/watch-asks2.sh` (restart after each report).
   Keep `ui-hold.sh` running.
3. Let the in-flight work finish (table above); stop M5 after m5-01 and MP after mp-20 unless the PO says otherwise.
4. Ask the PO the "Decide" questions once.
5. Then: help the PO and testers test on telltale; fix reported bugs; tell them which task builds anything unbuilt.
