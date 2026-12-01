# Briefs and scripts for the uit / nd run (companion to lead-handover-2026-11-28-nd.md)

The next lead can paste these as they are. Each agent is started with the Agent tool (general-purpose, in the
background): UI agents on Opus at high effort, the other track on Sonnet at medium effort. At most two agents at
once, one per track. Sections 3 and 4 are copies of files in `~/plumb-scratch/` (not in git) as they were when
the lead session closed; if the scratch copies are gone, recreate them from here.

## 1. Brief for the next UI agent (uit-06)

```
You are task uit-06: the Mac UI tests (XCUITest) of the Plumb app. You take over from agents uit-02 to uit-05.
Their work is on master; the branch you continue is level with master.

FIRST read `/Users/davidmann/plumb-scratch/nd-common.md` (the rules for every agent in this run; they bind you).
Then read, in the worktree named below: `handoffs/uit-02.md` (the newest "Remaining" list, the "uit-04" and
"uit-05" parts, "Results table" and "Gotchas"), the Gotchas of `handoffs/uit-01.md`,
`design/plans/ui-tests-audit.md` (rows and "Bugs found"), and the repo's `CLAUDE.md`.

## Where you work
- Worktree `/Users/davidmann/www/markdown-doc-app/.worktrees/ui-tests`, branch `uit/02-ui-tests-run`. Do NOT create
  another worktree. Run every command from that folder (`tools/agents/job` keeps its state per worktree; from
  anywhere else it says "no job"). The Xcode build there is warm.
- The folder has no number in its name on purpose: a reaper (`~/plumb-scratch/reap-zombies.sh`, PO-authorised,
  never touch it) kills every process of a worktree folder named like a task id that has landed on master, and
  orphaned processes of a worktree after 20 minutes unless they are a `tools/agents/job` supervisor. Start
  everything long through `tools/agents/job start`, never with `nohup` or `&`.
- Keep `handoffs/uit-02.md` true as you go (it is yours now; add a "uit-06" part, keep the history). The lead
  lands this worktree. Never run task-land or merge yourself. No sub-agents.

## The PO works at this Mac: hard rules
- A UI run drives the real screen. Start runs only through `scripts/ui-batch.sh` (as a `tools/agents/job`) or
  `make ui` / `make ui-today` / `make ui-reader`; they call `scripts/ui-may-run.sh` first (refuses while the lead's
  hold is on or the keyboard/mouse was used in the last 120 s). Never set `UI_FORCE`. Never work around a refusal:
  let the batch wait.
- Every key, click and typed text goes through `safeKey` / `safeType` / `safeShortcut` / `safeClick`. Launch only
  through `UITestApp.make`. Never press Install or Remove in Settings › AI assistants & API: in the Debug app that
  pane sees the PO's installed `~/.local/bin/plumb`.
- The PO's installed `/Applications/Plumb.app` and its `plumbd -mode standalone` serve another project. Never quit,
  kill, restart, reinstall or reconfigure them; when you kill a process, match on your own worktree path only. No
  `make install`. Nothing written under `~/Library/Application Support/Plumb`, `~/.local/bin`, `~/.claude`,
  `~/.codex`.
- Never end your turn with a UI job running, and leave no `PlumbMacUITests-Runner`, xcodebuild or worktree Debug
  `Plumb.app` of yours behind (check with pgrep on your worktree path).

## Spend tokens carefully: UI runs are long
One batch takes one to three hours on this loaded machine. Start the batch as a job, then wait with ONE background
command per step (`tools/agents/job wait <name> --until 'STEP make' --stall off`), so you are told once when a
step ends. While it runs, do the work that needs no Xcode lock: read the logs of finished steps, look at exported
PNGs, fix test lookups and check them with `xcrun swiftc -typecheck` (see Gotchas). Never sleep or poll in a loop.

## What to do, in this order
1. Rerun everything with the current code, split so no step passes the 90-minute limit:
   `tools/agents/job start b6 -- scripts/ui-batch.sh "ui SUITE='ShellPagesTests'" "ui SUITE='ShellFlowTests
   SettingsRepositoriesTests'" "ui SUITE='ShellSmokeTests'" ui-today ui-reader`
   Nothing fixed since 09:12 on 2026-11-28 has been seen on screen: the sidebar-row lookup, the rename field and its
   put-back, offline, Systems drill-in, the Today stage keys (Esc is Back, ↓/↑ step between cards), the Briefing
   pop-up label, the profile cards, the 10-minute allowance for audit walks, and uit-04's work (Settings rows no
   longer say a pop-up's name twice; palette and search result rows carry their click action and the list is named
   "Results"; Folder page and Thread pane names; reader inspector "Show links / history / findings" read as
   buttons; reader lookups: inspector tabs, opening a note with Document › Next Note + Return, `choose` waiting for
   a dimmed menu item). If the Agents › Sessions list is wired by then (task nd-02), the strict expected failure in
   ShellSmokeTests.testAgentsSessionsList turns red as "unexpectedly passed": remove the expectation and assert the
   list (audit row 30).
2. For each failure decide: test lookup (fix it, never weaken an assertion), or product bug.
   - Fix yourself only accessibility-only bugs (labels, traits, element grouping, identifiers: no pixel and no
     visible word changes), and repair any fix listed in step 1 that does not hold on screen.
   - Everything else (visible words, layout, behaviour, numbers that disagree) goes into the audit's "Bugs found"
     with the screen, the exact words seen and the file to look in; the other track fixes those (task nd-03). For a
     test that fails only because of such a bug, use a strict `XCTExpectFailure` with the bug's sentence.
   - Offline (audit row 41): if the window stops answering accessibility queries while offline, find out why and
     record it precisely. uit-05's note: the offline views redraw once a second (`TimelineView(.periodic(by: 1))`
     in ConnectionViews.swift and IndexActivityView.swift).
3. Look at every PNG the reruns export to `design/Renders/ui/` (`sips -Z 1000` to a scratch copy, then Read it),
   light and dark, with CLAUDE.md's cold-user test. Record what fails in "Bugs found".
4. Mark each audit row with the date and the real result. A row is "green" only when its tests passed in a run you
   saw.
- Leave for a later task, and say so: proposals rows 9 and 11 and the proposal-shortcut clash check (after nd-04),
  onboarding row 4, Reduce Motion row 44 (the audit rows say what each needs).

## Finishing
- Commit small and often (`tools/agents/checkpoint` at least every 15 min of work). Worktree clean at the end.
- Aim to end READY: every suite has been run with the code as committed, and `handoffs/uit-02.md` has a table of
  suite → passed / failed / expected failures with the date and the command.
- At about 150K tokens of context, stop starting new work: finish the run in hand, commit, write Remaining, and
  report HANDOVER.
- Final message (the lead reads only this): Status READY / HANDOVER / BLOCKED; commits; each UI command run with
  passed/failed/expected-failure counts; Bugs found (new ones marked, and which you fixed); which audit rows are
  green now; items of other handoffs your passing tests close (handoffs/b2-31b.md "try the Repositories pane by
  hand" incl. rename; the M89 handover §3 item 1 screens, named one by one); what is NOT done and why; and confirm
  no UI job, xcodebuild or test app of yours is still running.
```

## 2. Brief for the Swift test gate (nd-02, continued by a fresh agent)

```
You are task nd-02: the Swift test gate of the Plumb Mac app, continuing from an agent that was stopped when the
lead session closed. Goal: the Swift half of `make test` is honest and green on master: every Swift package's test
target compiles and passes, stale tests follow the product, owed tests are written, and every red that is a real
product bug is named.

FIRST read `/Users/davidmann/plumb-scratch/nd-common.md` (the rules for every agent in this run; they bind you,
including the part about the reaper). Then the repo's `CLAUDE.md`, then `handoffs/nd-02.md` in the worktree below:
its "Done" and "Remaining" are where you start.

## Where you work
- Worktree `/Users/davidmann/www/markdown-doc-app/.worktrees/swift-gate`, branch `nd/02-swift-gate`. Run every
  command from that folder. Keep `handoffs/nd-02.md` true as you go. Never run task-land or merge; the lead lands.
  No sub-agents.
- Do NOT edit anything under `clients/apple/uitests/` (another agent owns the Mac UI tests) and never run
  `make ui*` or anything that drives the screen. Package tests and off-screen snapshot renders are fine.
- The PO works at this Mac and their installed /Applications/Plumb.app + plumbd serve another project: the "do no
  harm" rules of nd-common.md apply in full.
- Heavy commands go through `tools/agents/slot run --`. Per package: `swift build --build-tests --build-system
  swiftbuild`, then `swift test --skip-build --build-system swiftbuild [--filter X]`. Anything over ~9 minutes runs
  as `tools/agents/job start <name> -- <cmd>`; wait with ONE background `tools/agents/job wait <name> --stall off`.
  Never sleep or poll in a loop. A cold build of PlumbShell takes more than 10 minutes on this loaded machine.
- Timing checks only warn: a test that fails only on time under load is not a product failure; make it warn with
  the measured value, the budget and the load, never delete a hang deadline.

## The task list (skip what handoffs/nd-02.md says is done)
1. Agents › Sessions list wiring (decisions/m89-11-host-wiring.patch + the model test moved into
   Tests/PlumbShellTests/Agents/): done in the first commit; check the app really builds the model where the Agents
   page is composed.
2. Compile every test target: PlumbShell, PlumbKit, PlumbClient, PlumbDesign, PlumbIntelligence and any other
   package under `clients/apple/packages/` that has tests.
3. Run each package's tests and sort every failure: stale test (update it to what the product now does, never
   weaken what it proves), product bug (fix it if small and local, otherwise mark the test `withKnownIssue` with
   the bug's sentence, and list it), or timing (warn). Known reds from earlier handoffs:
   - FindingsLensTests expects 4 lenses at lines 25, 72, 73; there are 5 now (Quiet Start lens).
   - ChecksDemoTests:87.
   - CommandRegistryTests: `view.drillList` and ⌃⌘L are not in the spec lists.
   - ScopeModelTests and ScopeSnapshotTests after qa-08.
   - Warnings that fail `make test-shell`'s no-warnings check on a clean build (seen by stk-01, 2026-11-28):
     CommandRegistryTests.swift:257 and Qa08ScopeTests.swift:79 ("mutated after capture by sendable closure"),
     RepositoriesModelTests.swift:75 (redundant `#require`). An incremental rebuild hides them.
   - "Remaining" of handoffs/tq-01.md (about 313 snapshot mismatches, sidebar structure tests, the Today model,
     demo-daemon suites, others), handoffs/tq-05.md (two IdeaCard bugs under withKnownIssue at
     DecisionIdeaCardTests.swift:170 and :195: fix the bugs if small), handoffs/tq-06.md (snapshot re-records,
     PlumbKit logic reds, the SidebarModel resubscribe known issue at SidebarModelTests:126 and :220).
   - The Settings merge of b2-31b with the Intelligence pane (handoffs/b2-31b.md "Landing"): RepositoriesModelTests,
     SettingsTests and the AddRepository tests must pass.
4. Write the owed tests: IntelligenceModel (m89-04 has none), AgentsCommandLineModel (m89-12), and a
   command-registry test that no two commands that can be active on the same screen share a shortcut, including
   the proposal review shortcuts (M89 handover §3 item 13). The UI run already saw two clashes (⌘1-⌘3 on a card's
   page versus the sidebar rows; ⇧⌘L Decide Later versus the reader's previous pin): do not fix them; mark the
   test's known issues by name and list them (task nd-03 fixes them).
5. Snapshots: never re-record blind. Group the mismatches by cause. For each group, LOOK at a light and a dark
   image before and after, and at every image the group's cause does not explain; re-record only what is right by
   CLAUDE.md's cold-user test, and list any image that shows a real fault as a bug instead of re-recording it.
   Write the groups, what you looked at and the counts into the handoff.

## Finishing
- Commit small and often (`tools/agents/checkpoint` at least every 15 minutes of work). Worktree clean at the end
  (logs under `~/plumb-scratch/nd02-logs/`).
- Budget: at about 150K tokens of context, stop starting new work. Commit, write "Remaining" in handoffs/nd-02.md
  and report HANDOVER. A fresh agent continues.
- Final message (the lead reads only this): Status READY / HANDOVER / BLOCKED; commits; per package the exact test
  command with passed / failed / known-issue counts and whether it was a full run after your last commit; product
  fixes you made; bugs found (each with file and the sentence a user would see); snapshot groups re-recorded and
  how many images you looked at; items of other handoffs you finished; what is NOT done and why.
```

For the later nd tasks (nd-03 onwards) write a brief of the same shape: "FIRST read nd-common.md", the worktree
(`tools/agents/task-start nd-NN <slug>`), the item list from lead-handover-2026-11-28-nd.md, the do-no-harm rules,
the 150K budget and the final-message format.

## 3. Agent rules: copy of ~/plumb-scratch/nd-common.md

````
# UI tests + not-done run: rules for every agent (lead, 2026-11-28 04:30)

You are one agent launched by the Plumb lead for exactly the job in your prompt. Repo:
/Users/davidmann/www/markdown-doc-app (macOS app "Plumb": Go core `plumbd` in backend/, Swift clients in
clients/apple/). The PO's chat messages go to the lead, not to you. This file replaces b2-common.md and tq-common.md.

Read once before you start: tools/agents/README.md and CLAUDE.md. For anything a user sees, also
design/quality-bar.md (the bar is an Apple Design Award).

## Where you work
- Your worktree already exists: /Users/davidmann/www/markdown-doc-app/.worktrees/<id>, on its own branch cut from
  master. Work only there, with absolute paths. Never edit the main checkout: its `.mcp.json` and
  `.claude/settings.json` carry deliberate edits (Plumb dogfood on this repo stays OFF).
- Small commits as you go. Do NOT run tools/agents/task-land, do NOT merge, do NOT touch master: the lead squashes
  your branch and lands it.
- Keep handoffs/<id>.md in your worktree true (Done, Not done, Bugs found, Gotchas, How to verify) and run
  `tools/agents/checkpoint "<what>" "<next>"` at least every 15 minutes.
- Do not edit other tasks' handoff files or the lead handovers: the lead is auditing those right now. If you finish
  something another handoff lists as not done, say so in your final message (file + item) and the lead marks it.
- Do not spawn sub-agents. Only two agents run on this machine at a time, by the PO's choice.

## The PO's Mac is in use: do no harm
- /Applications/Plumb.app and its daemon (`plumbd -mode standalone`) are the PO's installed copy. Other agents are
  building a new project on them right now. Never quit, kill, restart, reinstall or reconfigure them. That means: no
  `make install` / `make uninstall`; no `pkill`/`killall` by the name Plumb or plumbd (match only on your own worktree
  path); no launchctl change to `app.plumb.plumbd`; nothing written under ~/Library/Application Support/Plumb,
  ~/.local/bin, ~/.claude, ~/.codex; no `defaults write app.plumb.mac`.
- Daemons and apps you start yourself use your worktree's own data folder and socket, and you stop them when done.
- The machine is shared and busy. Every heavy command (go test over many packages, swift build/test, xcodebuild)
  runs as `tools/agents/slot run -- <cmd>`.

## Running and waiting
- Never wait in a loop: no sleep/until/while polling, no `until grep`, no `tail -f`, no pgrep loops, no Monitor on a
  file. Under about 9 minutes: run the command in the foreground (Bash timeout 600000). Longer:
  `tools/agents/job start <name> -- <cmd>`, then `tools/agents/job wait <name> --for 9`, and call it again on RUNNING.
  A word in its output: `job wait <name> --until '<regex>'`. Act on the first line (DONE <exit> / MATCHED / DIED /
  HUNG / EXITED / TIMEOUT / RUNNING). One watcher per job.
- Go: `export GOCACHE=$HOME/plumb-scratch/gocache-m89` (a private, warm cache; the shared one gets wiped mid-build).
  Daemon tests under load need `PLUMB_TEST_DEADLINE_FACTOR=10`.
- Swift packages (PlumbShell, PlumbKit): plain `swift test` is wrong (it can't compile the asset and string
  catalogs). Use `swift build --build-tests --build-system swiftbuild`, then
  `swift test --skip-build --build-system swiftbuild [--filter X]`, with PLUMB_DEMO_PLUMBD / PLUMB_DEMO_DATA set where
  tests need the demo daemon (handoffs/tq-01.md has the full commands; `make test-shell` is the reference).
- XCUITest drives the real screen, one run at a time: `tools/agents/slot run -- lockf -k /tmp/plumb-xcode.lock <cmd>`
  (slot first, then the lock; the Makefile's ui targets already do this).
- Timing only warns. A test or check about how long something takes never fails a run: print a warning with the
  measured value, the budget and the machine load, and move on. Deadlines that catch hangs stay. Don't investigate
  slowness now.

## Quality
- Tests cover behaviour a user would notice. When a test finds a real product bug: fix it if the fix is small;
  otherwise mark the test with XCTExpectFailure / t.Skip naming the bug and list it under "Bugs found" in your
  handoff (file:line, symptom). Never weaken an assertion to go green, and never delete a failing test to pass.
- UI rule: before READY, do CLAUDE.md's cold-user test on every screen you touch (each mark, state and number
  explains itself with text, a tooltip and a VoiceOver label; plain words; nothing jumps silently).
- No hiding unbuilt features: an unbuilt page keeps its "not built yet: <task>" note.
- Users decide: any check can be turned off by the user. Scale: repositories with millions of commits and hundreds
  of branches; no per-commit processes and no whole-history work on the user's path.
- Keep cheap seams (no lock-in to one provider or platform); v1 is lean, so don't over-engineer.
- Questions: check best practice first (Apple's Human Interface Guidelines, how Mail / Finder / Xcode / Safari /
  Notes do it, recognised standards). If that settles it, do it and record it in decisions/<id>-<slug>.md. Where the
  spec disagrees with the platform, follow the platform and record the difference. Never edit design/APP_DESIGN.md.
  Only a real product choice (cutting scope, cost) goes to the lead, as a question in your final message, while you
  carry on with everything that doesn't depend on it.

## Finishing
- Context budget: about 150K tokens. Read slices and grep; don't cat big files or logs. When you reach the budget,
  or the job turns out much bigger than briefed, stop at a clean point: commit what builds, write a precise
  "Remaining" list in handoffs/<id>.md, and report HANDOVER. A fresh agent continues. Never take on work beyond
  your brief.
- When done: `tools/agents/checkpoint --status ready "built" "lead merges"`.
- Your final message is all the lead sees. Give: Status (READY / HANDOVER / BLOCKED), commits, each test command
  run with pass/fail counts, Bugs found, items you finished from other handoffs (file + item), what is NOT done and
  why, and anything that contradicts your brief. Report partial work as partial.

## The reaper (added 2026-11-28 10:15)
`~/plumb-scratch/reap-zombies.sh` sweeps every 20 minutes (PO-authorised; never touch it). It kills (a) orphaned
processes of a task worktree older than 20 minutes unless they are a `tools/agents/job` supervisor, and (b) every
process of a worktree folder named like a task id that has landed on master. So: start anything long through
`tools/agents/job start`, never with `nohup` or `&`; and if your run dies with no error of its own, look in
`~/plumb-scratch/reaper.log` before anything else and tell the lead.
````

## 4. Landing script: copy of ~/plumb-scratch/nd-merge.sh

It calls `~/plumb-scratch/lead-land.sh <id> <branch>` (the squash step, shared with earlier leads).

````bash
#!/bin/bash
# ND/UIT merge flow (lead 2026-11-28; copy of m89-merge.sh plus the engine catalogue check; reuses the
# m89/integration worktree, whose lead session is closed): for ONE ready task:
#   (1) squash it into m89/integration, (2) merge master in, (3) go build (+ Mac app build when Swift changed),
#   (4) fast-forward master onto m89/integration under the landing lock.
#   ~/plumb-scratch/nd-merge.sh <task-id>        (worktree .worktrees/<id>; WT=<folder> when the folder has another name,
#   e.g. WT=ui-tests: the reaper kills processes of a folder named like a landed task id)
# Exit 2 = squash conflict (resolve in .worktrees/m89-integration, commit, re-run with SKIP_SQUASH=1).
set -eu
# Private Go build cache: something else keeps wiping the shared one mid-build (m89-12 lander, 2026-11-28).
export GOCACHE="${GOCACHE:-$HOME/plumb-scratch/gocache-m89}"
R=/Users/davidmann/www/markdown-doc-app; id="$1"; wt="$R/.worktrees/${WT:-$id}"; I="$R/.worktrees/m89-integration"
br="${BR:-$(git -C "$wt" branch --show-current)}"   # BR=<branch> lands another branch (e.g. only the verified commits)
[ -z "$(git -C "$wt" status --porcelain)" ] || { echo "$id worktree is dirty: commit or ask the agent"; exit 3; }
cd "$I"
# One lander at a time in the m89 integration worktree (two M89 workflows may land at once).
IL=/Users/davidmann/www/markdown-doc-app/.git/m89-int.lock; mkdir "$IL" 2>/dev/null || { echo "landing lock held by $(cat $IL/task 2>/dev/null) (m89 integration): retry"; exit 7; }; echo "$id" > "$IL/task"; echo $$ > "$IL/pid"; trap 'rm -rf "$IL"' EXIT
[ -z "$(git status --porcelain --untracked-files=no)" ] || { echo "integration worktree dirty"; exit 6; }
if [ "${SKIP_SQUASH:-0}" != 1 ]; then ~/plumb-scratch/lead-land.sh "$id" "$br" || exit $?; fi
# App build only when this landing changes something the Mac app is built from. Three-dot diff = only what the
# integration branch adds since it last met master (the old two-dot diff also counted master's own changes, and the
# default APP=1 then built every time). Anything under clients/apple or protocol (regenerates the Swift client) counts.
swift=$(git diff --name-only master...HEAD | grep -c -E '^(clients/apple/|protocol/)|\.swift$|\.xcstrings$|project\.yml$' || true)
echo "app-relevant files in this landing: $swift (APP=${APP:-0} forces a build)"
git merge -q --no-edit master || { echo "CONFLICT merging master:"; git diff --name-only --diff-filter=U; exit 2; }
(cd backend && go build ./... 2>&1 | grep -v -E 'duplicate -rpath|^# ' ; exit ${PIPESTATUS[0]}) || { echo "go build failed"; exit 4; }
# Engine catalogue + schema check (handover -27e item 5d): a bad catalogue makes every index run fail.
mkdir -p .build/logs
(cd backend && go test -count=1 -run 'TestFullCatalogueValidates|TestColumnTablesMatchTheSchema' ./internal/indexer/derive/ ./internal/engines/engine/ > ../.build/logs/nd-cat-$id.log 2>&1) || { tail -20 .build/logs/nd-cat-$id.log; echo "engine catalogue check failed"; exit 7; }
if [ "$swift" -gt 0 ] || [ "${APP:-0}" = 1 ]; then
  mkdir -p .build/logs
  (xcodegen generate --spec clients/apple/project.yml >/dev/null 2>&1 && /Users/davidmann/www/markdown-doc-app/tools/agents/slot run -- xcodebuild -project clients/apple/Plumb.xcodeproj -scheme Plumb -configuration Debug -destination 'platform=macOS,arch=arm64' -derivedDataPath .build/dd CODE_SIGN_IDENTITY=- build > .build/logs/build-check.log 2>&1) || { grep -E 'error:' .build/logs/build-check.log | head; echo "app build failed"; exit 5; }
fi
cd "$R"; L=.git/agent-land.lock; mkdir "$L" 2>/dev/null || { echo "landing lock held by $(cat $L/task 2>/dev/null): retry"; exit 7; }; echo $$ > "$L/pid"; echo "$id" > "$L/task"; trap 'rm -rf "$L" "$IL"' EXIT
# Main checkout carries deliberate uncommitted edits (PO dogfood off, peer -0b fix); ff-only refuses safely if they'd be overwritten.
[ "$(git branch --show-current)" = master ] || { echo "main checkout not on master"; exit 6; }
# Master moves during the long build (many leads land). Under the lock: catch up with master again (go build only;
# the app build already passed on our side and the incoming master commits passed their own lead's build), then ff.
if ! git merge-base --is-ancestor master m89/integration; then
  ( cd "$I" && git merge -q --no-edit master ) || { echo "CONFLICT catching up with master under lock:"; git -C "$I" diff --name-only --diff-filter=U; exit 2; }
  ( cd "$I/backend" && go build ./... 2>&1 | grep -v -E 'duplicate -rpath|^# '; exit ${PIPESTATUS[0]} ) || { echo "go build failed after catch-up"; exit 4; }
fi
git merge -q --ff-only m89/integration && echo "MASTER $(git log -1 --format='%h %s')"
````

## 5. UI hold: copy of ~/plumb-scratch/ui-hold.sh

Usage: `tools/agents/job start uihold-N -- bash ~/plumb-scratch/ui-hold.sh <epoch seconds to hold until>`.

````bash
#!/usr/bin/env bash
# Until the given epoch, kills any Mac UI test runner the swarm starts (the PO is using the screen). PO-authorised.
until_ts="$1"; log=/Users/davidmann/plumb-scratch/reaper.log
while [ "$(date +%s)" -lt "$until_ts" ]; do
  # the xcodebuild that drives a UI suite (scheme PlumbMacUITests, action test / test-without-building; never a
  # build-for-testing) and any runner it already launched
  for pid in $(pgrep -f 'xcodebuild .*-scheme PlumbMacUITests.* test( |$)'; pgrep -f 'xcodebuild .*-scheme PlumbMacUITests.* test-without-building'; pgrep -f 'PlumbMacUITests-Runner.app/Contents/MacOS/PlumbMacUITests-Runner'); do
    echo "$(date '+%F %T') UI-HOLD kill pid=$pid: $(ps -o command= -p $pid | cut -c1-140)" >> "$log"; kill "$pid" 2>/dev/null
  done
  sleep 3
done
echo "UI hold lifted"
````
