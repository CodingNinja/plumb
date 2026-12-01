# Lead state: 2026-11-27 ~12:05 (written before compaction; read this first)

Supersedes the "batch 2" parts of lead-handover-2026-11-27.md. Live queue: ~/plumb-scratch/lead-backlog.md (bottom).
Standing rules added today: design/quality-bar.md (Apple Design Award level, README rule 14, memory
award-quality-bar); design/plans/indexing-scale.md (PO-approved indexing plan).

## How batch 2 runs
- Integration branch `batch2/integration`, worktree .worktrees/batch2-integration. Each task: own worktree from
  `tools/agents/task-start <id> <slug>`, then OVERWRITE .worktrees/<id>/.agent-scope with literal globs (printf, quoted:
  unquoted globs expand!). Shared brief for every builder: ~/plumb-scratch/b2-common.md (includes quality bar).
- Land each READY task: `~/plumb-scratch/b2-merge.sh <id>` (squash into batch2/integration, merge master, go build,
  app build when Swift changed, ff master under .git/agent-land.lock). Conflicts: send the agent back to merge
  batch2/integration into its branch, then re-run. After protocol changes: `cd backend && go generate
  ./internal/protocol/gen/` and commit clients/web/generated/plumb.v1.ts if stale.
- Agents are Agent-tool background subagents (not a Workflow). Resume one with SendMessage to its agent id.
  Scope-guard blocks: `tools/agents/grant <id> '<glob>'` then SendMessage quoting the PO rule ("Yes, and future lead
  grants too", PO 2026-11-27). Never make the edit for the agent.
- design/Renders/ is git-ignored: renders stay local in each worktree (list paths to the PO).

## Running agents (agent ids for SendMessage)
| Task | Agent id | What | Notes |
|---|---|---|---|
| ix-02 | aa4fdaf683d5f15ae | MEASURE ONLY (PO: "wait, test default-branch-first first"): baseline cold telltale on master, then one more run on 4bcf1be3 (b2-15), side by side, then `paused` | Then PO decides which snapshots to index (plan's Open choice A/B/C; lead leans B) and whether to resume lead-84 |
| b2-14 | ab195a6695c3eb101 | Settings window (award bar, renders design/Renders/settings/ for PO review BEFORE merge), native tabs incl. reader windows, swipe back/forward, ⌘-click/⌘↩ new tab everywhere via b2-13's LinkOpener, window titles | Told to merge master and unify with b2-13's ReaderWindowModel stack |
| b2-13 (follow-up) | a36b004524eff4cd5 | Link hover: no fill (underline change only), per-fragment focus ring; pointer does not change to hand (fix via mouseMoved/cursorUpdate) | Told to `git reset --hard master` first; merge again with b2-merge.sh |
| b2-19 | a65085634c2fd11ff | Reader follows p_ provisional doc to its real d_ doc after the swap (no not_found); kit.DocumentIn fallback in scores/graph.go, knowledge/document.go | |
| b2-20 | a665a03ec3d7de414 | Thread / Implementation pane: whole document grouped by section, current section highlighted, filter "This section" | Spec delta for PO |
| b2-21 | a20263ef2853ff648 | DESIGN ONLY: Verify mode (walk claims, tooling, verdicts) + Quick verify; design/verify-mode.md + mockup renders; build plan; ≤5 PO questions | Show PO before building |
| b2-22 | ae6147e3edb8af834 | Indexing activity popover from the sidebar indexing bar (stages checklist + last 5-8 events), index.activity op, Window › Indexing Activity | |

## Landed today in this session (master)
b2-03 cards copy, b2-09 claim popover, b2-06 per-snapshot publish, b2-11 basic screens, b2-08 tip-first (first
screen 2.1 s), b2-10 reader popover/scroll, b2-12 Agent Context, b2-07 knowledge screens (SCHEMA EPOCH 3: try-real
index rebuilds), b2-02 scope merged rows, b2-05 symbol history, b2-04 lane probe (no lane priority needed),
b2-18 design/quality-audit.md, b2-13 link clicks, b2-15 claim-evidence O(snapshots²) fix (4bcf1be3), b2-16
indexing-aware states, ix-05 bench (make bench-index; no real baseline yet), b2-17 sidebar badges/width/footer,
qa-07a table scroll (ed61cdd0; PO to try on a trackpad: apps/helm/firmware.md). Lead commits: lead-100 quality bar,
lead-101/102 indexing plan.

## Waiting / next
- IN PROGRESS when compacted: PO asked why `make try-real` is slow. Measured: not a from-scratch build (DerivedData
  .build/dd kept); it QUEUES on the machine-wide /tmp/plumb-xcode.lock behind agents' swift test/build (try-real.log
  stayed empty 1.5 min). Agents also take lockf BEFORE `slot run`, holding the lock while waiting for a slot.
  To do: (1) Makefile try-real: don't take $(XCODE_LOCK) (its DerivedData is the main checkout's own; the lock only
  serialises agents), or give the PO's build priority; (2) `gen`: `xcodegen generate --use-cache` (skip regenerate when
  project.yml is unchanged); (3) b2-common.md + tools/agents/README: take the slot first, then the xcode lock, and
  only around the build/test command. Tell the PO: Ctrl-C and re-run after the change to skip the queue.
- Quality wave 1 (design/quality-audit.md, proposed qa-NN tasks): HELD until ix-02's measurement is done (load).
  qa-01 menus, qa-03 Today, qa-04 lists (+ b2-16 list indexing states), qa-05 design system (Opus; system accent
  colour by HIG), qa-06 reader/inspector/sheets (+ missing_anchor opens doc top, "Never verified Never verified",
  Freshness "Unknown" glyph, pin stack over table edge), qa-07b diagrams/math. Wave 2 after b2-14: qa-02 windows,
  qa-08 sidebar/scope, qa-09 menu bar extra, qa-10 search, qa-11 icon+URL scheme (PO icon art), qa-12 repos.add.
- Indexing plan next steps: ix-06 stream findings into Today (PO: "I'll wait", decide after ix-02 numbers); lead-84
  resume (step 3) after the PO decision; ix-04 docs from tip, history as backfill; real `make bench-index` baseline on
  a quiet machine (and `make bench-index-dry` once: sqlite3 path untested).
- PO decisions pending: Today headline >100 items (recommend "Many things need your judgment. Start with the most
  urgent."); app icon art; spec deltas to approve (b2-09 "Not checked yet" §5.7.6, b2-10 pins beside blocks, b2-14
  "Open links in" setting, b2-20 Thread whole document, accent colour, 150 ms reader spinner).
- Fix pass (end of batch): lint red on master; tests/integration/progressive_first_scan_test.go generation count;
  M4 eval small-profile misses (doc_divergence, provenance x3); daemontest 5-min IndexDeadline flaky under load;
  96+ stale snapshot PNGs (decisions/b2-10-stale-snapshots.txt) need the reference machine (UI pass, PO away).
- PO preferences seen today: wants things fast ("asap"), tests by hand with make try-real, wants agent efficiency
  (no duplicate measurements: one telltale index at a time), status asks get a short summary (no workflow image:
  batch 2 uses Agent subagents, no Workflow run).

## Update ~12:10: b2-14 READY, NOT merged yet
- b2-14 (3da4c0ee + 5df207f8, rebased on master incl. b2-13): Settings (General real: Open links in, Preferred
  editor, Launch at login via SMAppService, Show in menu bar; other panes "Coming in a later version"), native tabs
  shared by main + reader windows, New Tab/New Window really open new instances, NavigationHistory replaces b2-13's
  stack (⌘[ ⌘], Back restores scroll), swipe via trackSwipeEvent + mouse buttons 4/5, ⌘-click background tab /
  ⌘⇧-click front, Documents + Timeline ⌘↩/⌥↩ + context menus, window titles.
- NEXT: show the PO the Settings renders (.worktrees/b2-14/design/Renders/settings/<pane>-{light,dark}.png) as
  promised, then `~/plumb-scratch/b2-merge.sh b2-14`. Note: b2-13's follow-up (a36b004524eff4cd5) also edits
  reader link code: merge whichever finishes first, send the other back to rebase.
- Gaps: unproven in the app (Mac tests hung: "test runner hung before establishing connection"); no finger-following
  swipe; reader is a separate window kind (Same tab from a shell list opens the reader window); Open in New Tab menus
  only on Documents/Timeline (not Systems/Decisions/Ideas/Today); no proxy icon; editor has no "Choose…"/MRU.
