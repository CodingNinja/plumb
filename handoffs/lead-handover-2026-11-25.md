# Lead handover: 2026-11-25, swarm paused for a VS Code restart

For the next lead session (or a human taking over). It covers where the Plumb build stands, how to resume the
swarm exactly, what is waiting, and the rules in force. `PROGRESS.md` is the running record; this is the snapshot.

## Where things stand

Master is at `3ac1781`, and the working tree is clean. Tags so far: `m0`, `m1`, `m0b`, `m0c`, `m2-go`, `m6a`.

The design that holds: amendment AM1 (`design/amendments/AM1-go-core.md`, approved), which overrides APP_DESIGN.md.
- **Core:** a Go daemon `plumbd`, which is the only writer.
- **Protocol:** every client talks `plumb.v1`, which is JSON-RPC over WebSocket.
- **Apps:** the Swift Mac and iOS apps are clients.
- **Accounts:** the hosted service, accounts and payments are long-term only. Build the seams for them, but hardcode the
  "Personal" account with plan `unlimited`.
- **Repo layout:** `design/repo-layout.md`.

### Milestones

| Milestone | State |
| --- | --- |
| M0b Go bootstrap + spikes | done, tag `m0b` |
| M0c repo restructure (backend/ protocol/ clients/) | done, tag `m0c` |
| M2-go git, watch, store | done, tag `m2-go` |
| M6a plumb.v1 v1.1 contract + demo backend (`make demo`) | done, tag `m6a` |
| M3a content pipeline (`design/plans/M3a.json`) | 21/25 landed; paused |
| M3b snapshots + identity, part 1 (`.build/runs/M3b-part1.json` = tasks 01-23 of `design/plans/M3b.json`) | 8/23 landed; paused |
| M6b Mac design system + reader (`design/plans/M6b.json`) | 5/30 landed; paused |
| M7a Mac shell + Today logic (`design/plans/M7a.json`) | 9/16 landed; paused |

### Unlanded worktrees

All of these are committed and clean (`tools/agents/status`).

| Task | State |
| --- | --- |
| m7a-09, m7a-10, m3b-09, m6b-08 | work done and gates green; only `task-land` remains |
| m6b-04 | work done; its gate hung on the FakeServer bug (fixed on master since), so it needs a rebase and a gate re-run |
| m3a-22, m3a-23, m3b-11 | mid-work; they resume from their handoffs |

A branch backup was taken before the pause: `~/Backups/markdown-doc-app-git/20261125-120316.bundle`.

## How to resume (in order)

1. `tools/agents/tell --resume`. The pause marker `.git/agent-pause` is still set.
2. For each plan, regenerate the runner copy and launch it with the landed tasks marked done. Use maxParallel 2: this
   machine handles about 4-6 builders in total.
   ```
   tools/agents/embed-plan design/plans/M3a.json            # -> .build/runs/M3a.workflow.js
   tools/agents/resume-args design/plans/M3a.json 2         # -> the Workflow args
   ```
   Do the same for `.build/runs/M3b-part1.json`, `design/plans/M6b.json` and `design/plans/M7a.json`. Launch each with
   the Workflow tool: `scriptPath` = `.build/runs/<milestone>.workflow.js`, `args` = the resume-args output.

   Two notes:
   - The runner copies must be regenerated now: two runner fixes landed after the old copies were made (stop on
     PAUSED; task-land from inside the worktree).
   - Workflow `resumeFromRunId` is not usable here. The old runs (M3a `wf_40263920-56b`, M3b `wf_50695d0c-c7e`,
     M6b `wf_62fce59e-79e`, M7a `wf_ee2c5c3a-3cb`) cached the agents' PAUSED answers.
3. Restart the board (`tools/agents/board --no-open`, then http://127.0.0.1:8765). Restart the question watcher in the
   background (`~/plumb-scratch/watch-asks.sh`; it exits after each question, so restart it every time).

## Launches still to do

- **M3b part 2** (m3b-24..29): launch once m3a-24 has landed. Use the full `design/plans/M3b.json` with
  `resume-args` (tasks 01-23 then show as done). Its tasks check the fixture acceptance (invariant #7, the four
  history-rewrite scenarios at 20/20, "Not yet in main").
- **M7a2** (`design/plans/M7a2.json`, Today cards and screens): launch once m6b-17 and m6b-18 have landed.
- **The PO's first clickable app:** m6b-30 gives `make try-reader`, a Debug-only window over the demo backend.
  - Chain: m6b-04 → m6b-05 → m6b-30, plus m6b-06, which has landed.
  - Estimate: about 2-3 h after the resume.
  - Tell the PO when it lands.
- **Verifiers:** run them when each milestone finishes. Then tag the milestone and tick its boxes in PROGRESS.
- **Later:** M4/M5 engines and M7b/M7c are not planned yet. Write them with a planner (Opus) from
  `design/plans/PLANNING-BRIEF.md`, including its phase-3 addendum.

## Rules in force (PO decisions today)

- **Agent questions:** if my recommendation is "yes", answer at once (`tools/agents/tell --to <id>`) and mention it to
  the PO afterwards. Prompt the PO only for real choices: product trade-offs, cost or scope, cutting a feature, anything
  irreversible. When asking, send a terminal-notifier notification first. If there is no reply in 2 minutes, answer
  sensibly. Grant scope with `tools/agents/grant <id> '<glob>'`; never edit `.agent-scope`.
- **Notify** the PO (terminal-notifier, `-open http://127.0.0.1:8765`) when a milestone finishes, fails or stops, or
  when they need to act.
- **Status requests:** include the workflow-progress image.
- **Token thrift:** Haiku for chores, Sonnet by default, Opus for planners, wiring, hard tasks and escalation. Never
  Fable.
- **Architecture:** think in seams (`design/architecture-seams.md`). When editing a spec file, read every removed line in
  the diff.
- **Hard rules:** never edit APP_DESIGN.md or `design/amendments/` without PO approval. Never run
  `make approve-golden`. Never push or add remotes.

## Kit and build changes made today (all committed)

| Change | Why |
| --- | --- |
| `task-land` gates outside the landing lock and re-gates under it only when overlapping changes landed (`PLUMB_LAND_STRICT=1` restores always) | 5 parallel workflows were queueing behind one lock |
| `tools/agents/grant` (`.agent-scope-extra`) | grants written to `.agent-scope` were wiped by the next agent's task-start |
| `tools/agents/embed-plan`, `tools/agents/resume-args` | launch plans by path; relaunch after a stop |
| Runner: stops starting tasks after a PAUSED answer; prompts say run task-land from inside the worktree | wasted agents; repeated landing errors |
| Makefile `XCODE_LOCK` (lockf) around every xcodebuild | one Xcode build at a time across all plans |
| `SWIFT_TEST_TIMEOUT` (15 min) on every swift test; golangci-lint `--allow-parallel-runners` | backstops for hangs; parallel lint refusals |
| **FakeServer retain cycle fixed** (weak self in its pump task); deadlines in DemoDaemon and ShellDemoDaemon | the root cause of today's 15-90 min swift test hangs and orphaned test helpers |
| `.swiftformat` excludes generated plumb.v1 code | it kept flagging files nobody may edit |

## Known issues and follow-ups

The full list is in `PROGRESS.md` under "Known issues" and "Waiting on a human".

- **Spec values to carry into APP_DESIGN** (needs PO approval when folding them in):
  - m6b-02's contrast hex nudges (`decisions/m6b-02-contrast-hex-adjustments.md`);
  - the AM1 items in the m0b handoffs' Needs.
- **M3b to confirm:** the `b_` alias-reason heuristic (m3b-11), proven or disproven by part 2's acceptance.
- **Flaky but unconfirmed:** one Go race-detector test failed once in m6a-06's gate. The PlumbClient test "a gap in seq
  unsubscribes, resubscribes" failed once before the FakeServer fix.
- **Waiting on the PO:**
  - V58 Developer ID and Sparkle test;
  - V57 idle re-measure of the Go hook;
  - Spotlight exclusion of the repo, which is optional.
  - (The VS Code Developer Tools setting is done.)
- **Planned M3b follow-ups:**
  - replace M6a's demo render converter with m3a-23's builder;
  - merge contentfix into testsupport (m3b-28).
