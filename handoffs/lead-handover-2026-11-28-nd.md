# Lead handover 2026-11-28: Mac UI tests (uit) and the not-done lists (nd)

Lead session started 2026-11-28 04:24. PO's brief: (1) audit which Mac UI tests are missing, write them, run them,
fix what they find; (2) finish every "not done" item of handoffs/b2-31b.md and
handoffs/lead-handover-2026-11-28-m89.md §3; (3) audit the handoff documents and mark what is done.
This file is the state of that run. Update it when a task lands.

## START HERE: state when the lead session closed (2026-11-28, about 10:35)
The PO closed the lead session mid-run. **No agent is running and no UI job is running.** Everything the agents
did is on master. A new lead session needs only this file and its companion
`handoffs/lead-handover-2026-11-28-nd-briefs.md` (ready-to-paste agent briefs, the agent rules, the landing and
hold scripts).

**To resume, do this:**
1. Read this file. Check nothing of the run is alive: `pgrep -fl 'ui-batch.sh|PlumbMacUITests|ui-hold.sh'`.
2. UI track: start one Opus (high effort) agent with brief 1 of the companion file. It works in
   `.worktrees/ui-tests` (branch uit/02-ui-tests-run, level with master, Xcode build warm) and starts with the full
   rerun (job `b6`); no suite has run with the code as it is now. Land it with
   `tools/agents/job start land-ui -- env WT=ui-tests bash ~/plumb-scratch/nd-merge.sh uit-02`.
3. Other track: start one Sonnet (medium effort) agent with brief 2 of the companion file. It continues the
   Swift gate in `.worktrees/swift-gate` from `handoffs/nd-02.md`. That branch is ahead of master by the two
   uncompiled test files (see nd-02 in the queue). Land it with
   `tools/agents/job start land-nd-02 -- env WT=swift-gate bash ~/plumb-scratch/nd-merge.sh nd-02`.
   Then the queue below from nd-03, one agent at a time (`tools/agents/task-start nd-NN <slug>`).
4. Wait for a landing with `tools/agents/job wait <name> --stall 60` in the background. After each landing: mark
   the items it closed in the handoffs it names, and update this file.
5. UI runs take the PO's screen. `scripts/ui-may-run.sh` keeps a run from starting while the keyboard or mouse was
   used in the last 120 s, but a run already going is not stopped by the PO coming back: start a hold
   (`tools/agents/job start uihold-N -- bash ~/plumb-scratch/ui-hold.sh $(( $(date +%s) + 180 ))`) and the batch
   goes back to waiting. The PO asked for holds every time they were at the Mac.

**Decided by the PO at close:** `plumb check --base / --headless / --index-dir` (nd-11) is deferred to v2 (the
PO took the lead's suggestion, 10:40). Do not build it; the flags keep their plain "not built yet" refusal.

**Open questions for the PO (none blocks the run):**
- Settings › AI assistants & API in a Debug app shows a Remove button beside the installed Plumb's
  `~/.local/bin/plumb` ("Something else"). Nobody pressed it. nd-03 must check Remove can only take away what that
  copy of Plumb installed.

**Go gate, last open point closed:** the lead's rerun of `go test ./tests/mcp/` on master passed at 10:32
(`ok plumb.app/backend/tests/mcp 1017 s`, two golden tests skipped until nd-08; log
`~/plumb-scratch/nd01-logs/lead-mcp-rerun.log`). What is left of the Go gate is the clean full run at the end.

**The PO's installed service was down 10:26-10:39 and is FIXED** (the PO asked the lead to fix it): see
"Incidents" at the bottom, 10:26.

**UI test to update:** ShellSmokeTests.testAgentsSessionsList carries a strict expected failure for the missing
Sessions list. The list is wired now (8002cb66), so that test will report "unexpectedly passed" on the next run:
the UI agent removes the expectation and asserts the list (audit row 30; it is in brief 1).

**Worktrees of this run:** `.worktrees/ui-tests` and `.worktrees/swift-gate` (keep both: warm builds);
`.worktrees/m89-integration` (the landing worktree: keep). The landed uit-01 and nd-01 folders were removed
(branches uit/01-ui-tests-audit and nd/01-go-gate kept).

## Rules for this run (PO)
- At most two agents at once: one UI-test agent (Opus) and one "other" agent (Sonnet). One after another in each
  track; never two of the same track.
- The PO's installed /Applications/Plumb.app and its plumbd serve a new project being built by other agents right
  now. Never quit, restart, reinstall or reconfigure them. Since uit-01 the Debug app the UI tests launch has its
  own bundle id (app.plumb.mac.dev) and tests launch only through UITestApp.make, so a UI run cannot quit it.
- Agent rules: ~/plumb-scratch/nd-common.md (every brief starts by reading it).
- Landing: `~/plumb-scratch/nd-merge.sh <id>` (squash into m89/integration, go build, engine catalogue check, app
  build when Swift changed, fast-forward master under .git/agent-land.lock). Run it through `tools/agents/job`.
- UI holds: `~/plumb-scratch/ui-hold.sh <epoch>` as a job kills a running UI step every 3 s until that time; the
  batch script then waits and retries the step. No hold is on at close.

### Lesson: never keep working in a folder named like a landed task
`~/plumb-scratch/reap-zombies.sh` (PO-authorised, another session runs it with `--loop 1200`; do not touch it)
kills every process whose command line names `.worktrees/<id>` once a master commit subject starts with `<id>:`
and is 10 minutes old. Landing the UI branch as uit-02 while the next agent kept running in `.worktrees/uit-02`
got that agent's whole UI batch killed (10:03). So: a task that lands gets no more runs in its folder. The
long-lived UI worktree is `.worktrees/ui-tests` (no number at the end, so it can never match); nd-merge.sh takes
`WT=<folder>` when the folder name is not the task id. Renaming a worktree costs one cold Xcode build.

## Tracks and queue
An item moves to "Landed" with its commit when it is on master.

### UI tests (Opus), handoffs/uit-NN.md
1. uit-01: LANDED 6a7181fa (05:42). The Debug app has its own bundle id (app.plumb.mac.dev) and tests launch only
   through UITestApp.make, so UI runs cannot quit or reconfigure the PO's installed app. `make ui` starts a demo
   daemon. Audit written: design/plans/ui-tests-audit.md (46 rows). New suites ShellSmokeTests, TodayBriefingTests,
   SettingsRepositoriesTests compile; only LaunchTests has passed (2/2), the PO's holds killed the other runs.
2. uit-02: HANDOVER 06:50 (context budget), NOT landed; branch uit/02-ui-tests-run, 4 commits. Built: every key
   and click goes through safeKey / safeType / safeShortcut / safeClick (nothing is sent unless Plumb is in front
   and uncovered); scripts/ui-may-run.sh (refuses a run while a hold is on or the keyboard/mouse was used in the
   last 120 s; UI_FORCE=1 is for the lead only and was never used); scripts/ui-batch.sh (several make steps as one
   job, each waits for the guard); Today suites rewritten for the Briefing; new ShellFlowTests (palette, search
   fields, offline, Systems drill-in), never compiled. First batch: 3 passed, 8 failed (lookups fixed, not rerun).
   Green so far: audit row 3 (every Settings pane, light and dark).
3. uit-03: HANDOVER 09:42 (context budget). uit-02 + uit-03 LANDED together as 19780e78 (09:44; the id is
   uit-02). New ShellPagesTests (14 tests: Folder page, Findings lenses + AI panel, Project areas map, Decision and
   Idea pages, Recent changes, indexing, window restoration); ShellFlowTests compiles. App fixes: on a Today card's
   stage Esc is Back and ↓/↑ step between cards; the Briefing pop-up no longer reads "Repository, Repository";
   VoiceOver can press the profile cards. Last runs: five shell suites 11 passed / 21 failed, Today 7 / 6, reader
   11 / 8; most failures were a sidebar lookup, fixed but not rerun. Green in a run: audit rows 2, 3, 6, 8, 20, 42.
4. uit-04: BLOCKED 10:08, LANDED f01e90d2 (10:12). No UI suite ran: the reaper killed its batch (see "Lesson"
   below). Landed without a screen run (compiled, app build passed): accessibility-only fixes (Settings rows no
   longer say a pop-up's name twice; palette and search result rows carry their click action, list named "Results";
   Folder page and reader Thread pane names; reader "Show links / history / findings" read as buttons) and reader
   test lookups (inspector tabs; notes opened by Document › Next Note + Return; menu `choose` waits for a dimmed
   item). Its correction: the "cards VoiceOver can't press" finding was wrong (the hit came from palette rows).
5. uit-05: HANDOVER 10:27 (stopped by the lead because the session was closing), LANDED 680a3fdc (notes only).
   The build passed in 2 minutes after the folder rename (`.build/dd` did not need deleting). Batch `b5` started
   10:16; the PO came back at 10:21, a hold killed step 1 after 5 minutes, then the lead stopped the batch. No test
   finished: 0 passed, 0 failed. Its notes: the offline views redraw once a second (TimelineView periodic, in
   ConnectionViews.swift and IndexActivityView.swift); one background `job wait <name> --until 'STEP make'
   --stall off` per step is the cheap way to wait.
6. uit-06 (NOT STARTED: brief 1 in the companion file) and later: work down the audit file until every row is covered and passing. Must include: every M89
   screen in light and dark with an accessibility check (m89 handover §3 item 1), the Repositories pane by hand-like
   flow including the real Remove alert's words (handoffs/b2-31b.md), Today for the briefing (the old Today*.swift
   drive deleted ids), proposal review shortcuts not clashing (m89 §3 item 13).

### Not-done items (Sonnet), handoffs/nd-NN.md
1. nd-01: Go gate. LANDED 721b55d4 (10:13), status HANDOVER-nearly-READY after 5.7 hours. `go build` and
   `go vet` clean. One full `go test ./...` run (200 min: 183 ok, 5 FAIL, 16 without tests); the five were fixed
   and rerun except tests/mcp (two stale goldens skipped; the lead's rerun of that package: job `go-mcp-rerun`,
   log ~/plumb-scratch/nd01-logs/lead-mcp-rerun.log). No single clean full run after the last commits: that is
   the final step of this queue. Owed tests written: TestGetContextEndToEnd, TestReadCommandsPrintPopulatedResults,
   TestM89TripwiresKeywordWatchReadsCodeSymbols, TestM89IdeaDateFromItsCommit. Product fixes: get_context falls
   back to the default snapshot; the briefing is back within 300 tokens; plumb-hook no longer links protocol/gen.
   Run Go tests with PLUMB_TEST_DEADLINE_FACTOR=10 and `-timeout 150m` (a cold index of the telltale fixture
   takes ~190 s wall, 27 s CPU, idle in store/infra Lane.collect's 50 ms window: note for the performance pass).
2. nd-02: Swift gate. HANDOVER 10:30 after 15 minutes (stopped by the lead because the session was closing).
   Worktree `.worktrees/swift-gate` (branch nd/02-swift-gate; the folder has no number so it can land more than
   once: `WT=swift-gate bash ~/plumb-scratch/nd-merge.sh nd-02`). handoffs/nd-02.md has Done / State of the
   packages / Remaining.
   - LANDED 8002cb66 (10:31, app build passed): the Agents › Sessions list is wired into the running app
     (AgentContextHost builds AgentSessionsModel, the screen shows AgentSessionsView, the patch file is gone,
     AgentSessionsModelTests moved into Tests/PlumbShellTests/Agents/, not run yet). Not seen on screen yet.
   - ON THE BRANCH ONLY, on purpose (commit 116b494f): Tests/PlumbShellTests/Settings/IntelligenceModelTests.swift
     (12 tests) and AgentsCommandLineModelTests.swift (11 tests). They have never been compiled; landing them could
     break master's PlumbShell test target, which compiles today. The next agent compiles them first, then lands.
   - Seen so far: PlumbClient 50 of 50 pass (needs a plumbd at clients/apple/.build/bin/plumbd); PlumbKit's test
     targets compile, a partial run showed about 350 failing tests, mostly snapshot suites, nothing sorted yet
     (~/plumb-scratch/nd02-logs/test-PlumbKit.log); PlumbShell's test target compiles, no test run yet.
   The full task: PlumbShell / PlumbKit / PlumbClient test targets compile and pass on master. Known work:
   apply decisions/m89-11-host-wiring.patch and move decisions/m89-11-AgentSessionsModelTests.swift.txt into Tests/
   (the Agents page Sessions list was never wired); tests for IntelligenceModel and AgentsCommandLineModel;
   FindingsLensTests (5 lenses now); ChecksDemoTests:87; CommandRegistryTests (view.drillList, ⌃⌘L); ScopeModelTests
   and ScopeSnapshotTests after qa-08; "Remaining" of handoffs/tq-01.md, tq-05.md (two IdeaCard bugs), tq-06.md;
   a registry test that the proposal review shortcuts clash with nothing; snapshot re-records, each image looked at.
3. nd-03: the four product bugs uit-01 found (design/plans/ui-tests-audit.md "Bugs found": sidebar "Checking main
   849h 21m"; Today badge 12 versus the Briefing's "Seven things"; raw codes like "(missing_file)" on cards;
   shortcut clashes ⌘1-⌘3 on a card page versus sidebar rows, and ⇧⌘L Decide Later versus the reader's previous
   pin), then strings and small items (m89 §3 items 10, 11, 12). Added by uit-02 (same file, "Bugs found"): raw
   code "(other)" in "Plumb is guessing what overview.md is for (other)"; the sidebar activity footer says "Other
   worktrees" (jargon); Briefing card marks (triangle, diamond, dot, circle) have no text beside them and their
   tooltips / VoiceOver words are unchecked; menu items missing from the command registry (Edit › Copy for an AI
   Assistant, Change Icon…; View › Show Today List, Show Mark Key, As Cards / As List / As Fold…).
   Added by uit-03: Project areas: sidebar says 5, the page says "6 project areas"; Settings › Intelligence says
   "No model is connected yet" just above "On-device AI is ready"; the Remove… alert says "index", "cache",
   "judgments"; a Briefing card is titled "Refutation re-derived"; Document › Verify… sometimes opens no sheet;
   Settings › AI assistants & API in a Debug app calls the installed Plumb's ~/.local/bin/plumb "Something else"
   with a Remove button beside it: CHECK that Remove can only take away what this copy of Plumb installed (it must
   never delete another install's link). Accessibility-only bugs are uit-04's.
4. nd-04: proposals, part 1: Undo of Apply, live updates (a proposals topic), Today cards incl. All repositories.
5. nd-05: session receipts on Today (a new Today card kind; m89 §3 item 6).
6. nd-06: on-device AI: re-read availability on wake, narrative in All repositories, one-liner inside the card,
   count the jobs each screen starts and throttle (items 3 and 7); then pre-emption and streaming in the router.
7. nd-07: CLI: `plumb impl-for`, links on first launch, Connect pane writes config after confirmation (item 9).
8. nd-08: MCP spec deltas (item 8).
9. nd-09: Repositories follow-ups: Advanced pane items, Scope menu "Not indexed / Index now" (handoffs/b2-31b.md).
10. nd-10: proposals, part 2: 3-way merge, rejected proposals feed prior_matches, register_idea and verify tools.
11. nd-11: `plumb check --base / --headless / --index-dir` (item 4): CUT from this run, deferred to v2 (PO,
    2026-11-28 10:40). Nothing to build; keep the flags' plain "not built yet" refusal.
12. nd-12: Go bugs the gate found, each a test skipped with the bug named (schedule after nd-03):
    tests/invariant TestM3bInvariant7IncrementalEqualsCold (an incremental index keeps imports@1 edges and
    claims.evidence@1 rows of deleted worktree and branch views that a cold index does not have);
    TestInvariant17RefutationsStick "code span" (the refutation of "Our binnacle is S12X" is not recorded, so no
    "Known non-facts" section); authority.go (get_authoritative) has the worktree-snapshot subsystem lookup fault
    that get_context had. For nd-08 (MCP): TestInvariant16SanitisedAgentContext "capsule headers" (get_context adds
    open findings the stored capsule lacks, 273 vs 231 tokens) and the stale goldens TestMCPGoldenCore /
    TestMCPGoldenKnowledge (write tools are in the tool list now).
13. Last: one full gate run on master (Go, Swift, UI) after everything above.

## Landed
- nd-01: 721b55d4 (2026-11-28 10:13).
- nd-02 (first commit only: Agents › Sessions list wiring): 8002cb66 (2026-11-28 10:31), app build passed.
- uit-01: 6a7181fa (2026-11-28 05:42).
- uit-02 + uit-03 (one branch): 19780e78 (2026-11-28 09:44), app build passed.
- uit-04 (same branch): f01e90d2 (2026-11-28 10:12), app build passed; nothing in it seen on screen yet.
- uit-05 (same branch): 680a3fdc (2026-11-28 10:27), handoff notes only.

## Incidents with the PO's installed app (checked, neither was a UI test)
- 05:19:55 it quit: Dock icon's Quit (a person); no UI run was active.
- 05:33:09 it was stopped by SIGTERM from a `make install` run (.build/logs/install.log has that timestamp); not
  run by this lead or its agents.
- 10:26 a `make install` run by another session (its commit b8c4f0b7 "Makefile: note that make install…" has the
  same minute; .build/logs/install.log too) replaced /Applications/Plumb.app. Since then launchd cannot start the
  installed plumbd: `launchctl list` shows `app.plumb.plumbd` with no pid and exit 78 on every respawn (41 tries by
  10:33), and ~/Library/Logs/Plumb/plumbd.log stops at 10:24:51. The system log gives the reason at 10:26:33:
  `AMFI: Launch Constraint Violation (enforcing) … (Constraint not matched)` for
  /Applications/Plumb.app/Contents/Helpers/plumbd (ad hoc signed), right after the app re-registered the agent
  (Background Task Management found the existing item, disposition "disabled, allowed"). Checked: the installed app
  is app.plumb.mac and its agent plist names app.plumb.mac; uit-01's bundle-id change touches only the Debug
  configuration. The 05:33 install, before uit-01 landed, did start the service, so whoever fixes this should still
  rule out a Debug copy (app.plumb.mac.dev) having registered the same launchd label `app.plumb.plumbd`. Still down
  at 10:35.
  **FIXED 10:39 (the PO asked this lead to fix it). Cause: the known macOS behaviour in decisions/verify/V58.md:**
  on the first launch after an update macOS refuses the new helper, and it starts only once every process of the
  new build has quit and the app is opened again. scripts/install.sh step 2 does exactly that (quit, reopen, up to
  twice), but that install never got there: the app was still the first launch of 10:26:29, so the install was
  most likely cut off when its session's window was closed. Remedy applied: SIGTERM to the installed app, `open -g
  /Applications/Plumb.app`, wait; the helper answered 22 s later (pid 35462, `plumb doctor`: "the Plumb app is
  running and answering", plumbd.log "plumbd serving" 10:39:42). Nothing else was changed. The Debug-copy theory
  above is not needed to explain it. **If it happens again:** quit Plumb and open it again (twice if needed), or
  rerun `make install` and let it finish. The gap itself is the open V58 item ("Waiting on a human": have the old
  app unregister before an update, or let the app run plumbd itself for that one session).
- UI holds asked by the PO: 04:28-04:58, 05:06-05:16, 05:26-05:31, 05:34-05:38 (`~/plumb-scratch/ui-hold.sh <epoch>`
  as a job kills UI runs; agents check `pgrep -f ui-hold.sh` before a run).

## Handoff audit (done by the lead while agents ran)
- Marked in place: **[DONE …]**, **[PARTLY DONE …]**, **[NO LONGER APPLIES …]** with the commit, in the lead
  handovers of 27 and 28 Nov, b2-31b, and the task handoffs m89-*, nav-*, dg-*, dw-*, tq-*, qa-*, pp-*, sys-*, b2-*
  (about 150 marks, commits 0daf586e..bb5f42d1).
- One false "done" found: the Agents page Sessions list (m89-11) was never wired on master (now in nd-02).
- Not re-checked item by item: the "Tests owed" lists of the 27 Nov handoffs (they carry a note pointing at the
  tq-01..06 swarm), and the not-done lists of m5-*, mp-*, ix-*, ui-*, site-* handoffs. Items that say "not seen on
  screen", "not measured" or "no renders" were left open on purpose: the UI track and the later performance pass
  close those.
