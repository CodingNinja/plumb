# Lead state: 2026-11-27 afternoon (read this first; supersedes -27b for batch 2)

PO direction at reset: let the running agents finish and land, then STOP and reset (fresh lead session).
Live queue/log: ~/plumb-scratch/lead-backlog.md (bottom). Shared builder brief: ~/plumb-scratch/b2-common.md.

## Standing rules learned today (also in memory)
- Award bar on everything (design/quality-bar.md). Merge READY work at once, no render reviews (memory
  merge-without-review). Ask the PO only real product choices; notify first.
- Token thrift: agents hand over at ~150K context (CONTEXT BUDGET in b2-common.md; memory
  agent-handover-on-big-context). New follow-up = new agent with a tight brief, never SendMessage-pile onto a
  finished agent. Max 6 builders. Sonnet default, Opus for hard/backend-architecture work.
- Builds: `tools/agents/slot run -- <xcodebuild|swift build|swift test>`, NO xcode lock (lead-113); the lock is
  only for XCUITest. try-real skips the lock (lead-108).
- Re-arm the ask watcher after every alert: `bash ~/plumb-scratch/watch-asks2.sh` with run_in_background (it exits on
  each alert; if not re-armed, agents' questions only reach the PO and the board nags every 60 s).
- Lead grants count as PO-approved; quote "Yes, and future lead grants too" (PO 2026-11-27) in the SendMessage.
- Landing: `~/plumb-scratch/b2-merge.sh <id>` (squash → batch2/integration → merge master → go build → app build
  in slot → ff master). Conflict: reset the integration worktree to master and send the agent back to rebase.

## Landed today (this lead session, after -27b)
b2-13 follow-up (link hover/cursor), b2-14 Settings/tabs/history, b2-19 provisional→real doc, b2-20 Thread whole doc,
b2-21 Verify-mode design (design/verify-mode.md; build plan VM-1..4 queued), b2-22 indexing activity popover,
b2-23 General settings, b2-24 Systems list/page/capsule, b2-25 offline state + Reconnect Now, b2-26 Findings + Safe
to archive + Agent Context, b2-27 Documents views + CategoryBar lenses, b2-28 ⌘K palette, b2-29 Decisions + Ideas,
b2-32 activity log, ag-00 dogfood check. Lead: lead-106 agents plan, lead-107 service settings plan, lead-108 try-real
no lock, lead-109 launch-hang hotfix (menu bar extra one-way binding), lead-110 Settings 780 pt, lead-111/112
directory links concept + answers, lead-113 builds without lock, lead-114/115 indexing limits (saved for later),
lead-116 branch search note, lead-117/118 palette understanding (PO accepted all five).

## Landed at reset (all agents finished; none running). Master a4c94719 compiles (go build + app build in b2-merge)
| Task | Master | What | Owed / follow-up |
|---|---|---|---|
| b2-31 P1 | ecb9af19 | Service settings schema/store/ops + snapshot policy; try-real default branch only (ALL_SNAPSHOTS=1 for all) | Part 2 UI from handoffs/b2-31.md |
| b2-30 | 8e0d6cfb | "Why did it say no?" refusals.analyse + sheet (⇧⌘R, Repository menu) | Not built list in decisions/b2-30-refusal-report.md; spec delta: Repository menu |
| ag-03 | 897125d8 | plumb-hook (SessionStart/PostToolUse/Stop/SessionEnd), spool ingest, agents.sessions, briefing index.json | plumb-hook built into ~/.plumb-dogfood/bin; daemon NOT restarted; never run end to end |
| b2-36 | 654522c1 | 0-findings fix (pending content = unchanged; notComputed per snapshot) + Today "checks incomplete" | Keep previous L2 rows on failure (staged BeginL2 write) |
| b2-34 | a731635e | ⌘F: reader NSTextFinder bar + shared list search + Edit › Find | PO: Use Selection for Find chord (⌘E taken); renders owed |
| ix-02 | b1df73c2 | Default + active worktree first; others background, read prioritises | Wire b2-31 on-demand scopes.index → PrioritiseSnapshot |
| b2-33 | a4c94719 | Alfred-style search: prefix, initials, fuzzy, typos, picks (cache.sqlite), highlights, why.match | knowledgesearch tests need re-run/new expectations; PaletteModelTests; mcp test stub lacks DecisionsGet + KnowledgeRecordPick |

## Tests owed (PO: no tests while near token limits; do them after the reset)
**Audit 2026-11-28 04:40 (next lead):** re-checked against master 02417b79. Done items carry **[DONE …]** with the commit; an item without a mark was still open then. Newer open lists: lead-handover-2026-11-28-ea.md, -c4.md, -m89.md and lead-6a-handover-2026-11-28.md.
**[DONE: tq-01..tq-06 wrote and ran these (lead-handover-2026-11-28-ea.md).]**
Each agent landed late 2026-11-27 lists untested work under "Remaining" in handoffs/<id>.md. First job after the reset: run the suites, write the owed tests.

## Bugs the PO saw after the reset point (fix first, with the tests owed)
- BUG layout jump (PO 2026-11-27, ~/plumb-scratch/bug-activity-log-shift.png): opening the Activity log popover from the
  indexing bar shifts the whole window content up: the sidebar slides under the title bar (traffic lights over
  "Systems"), the toolbar scrolls off the top. Suspect b2-22/b2-32 popover or inline-growth panel changing the
  window/safe-area height or a scrollTo. The popover must never move the window's content.
- lead-123 (649d2b5c) STOPGAP: the sidebar's inline indexing panel (b2-32) is switched off (SidebarFooterView
  `inlinePanelEnabled = false`). Cause found by sampling a 100% CPU beachball: the panel is in the list's bottom
  safe-area inset and changes height every second, re-laying out the whole window; Today then rebuilt ~800 rows each
  pass. Likely also the layout jump above. Fix: a fixed-height panel that never changes the inset (or an overlay), and
  make Today's row data cached, not rebuilt in body. Then turn it back on. NOTE: quitting the app (pkill) also stops a
  try-real daemon; ask the PO before restarting their app.
  **[DONE: f1139eb7 (lead-126), the panel is an overlay and the `inlinePanelEnabled` switch is gone. The layout jump
  above has the same suspected cause; nobody has confirmed it on screen.]**
- BUG Today says "Nothing needs your judgment" while indexing is still at "Checked 8 of 39 checks in master". While
  checks of the default snapshot are still running, Today must say it is still checking (b2-36 honest-Today covers
  failed checks only, not in-progress ones).
  **[DONE: bdecd1d2 (b2-39), Today says "Still checking…" (TodayChecking.xcstrings).]**

## Next, in order (after the reset)
1. b2-35: indexing bar stays when done with green ✓ "Index up to date" (PO) + b2-32 Remaining (handoffs/b2-32.md).
2. b2-31 part 2 UI (fresh agent). Then restart dogfood with the policy and do ag-06 (lead: CLAUDE.md/brief snippet).
   **[DONE: 34f5bfd5 (b2-31b), except the Advanced pane items and the Scope menu's "Not indexed / Index now"
   (handoffs/b2-31b.md). Dogfood NO LONGER APPLIES: the PO turned it off on 2026-11-27.]**
3. Agents stage 1 rest: ag-01 always-on daemon (LaunchAgent), ag-02 core read tools, ag-04 receipts + Agents list,
   ag-05 CLI (design/plans/agents-m8.md + ag-00 findings in handoffs/ag-00.md).
   **[DONE in M89: read tools d01b165e (m89-05), receipts da19699c + a871b3ec (m89-08, m89-11), CLI 0ea9af25 +
   237d7f03 (m89-07, m89-13). ag-01 was not checked in this audit.]**
4. Palette understanding first slice (design/ideas.palette-understanding.md) after b2-33.
5. qa-lenses: CategoryBar on Findings/Decisions/Ideas/Systems. Verify mode VM-1..4 (design/verify-mode.md).
6. lead-84 incremental overlays; per-snapshot briefing/factcheck cost (ix-02 numbers).
7. Directory links (design/ideas.directory-links.md; Q1 awaits PO: Repository page = root folder + Briefing).
8. Later: indexing limits (design/plans/indexing-limits.md), branch search, Timeline + Change Report (deprioritised).
Fix pass: CommandHandlerTests "New Window opens current route" (b2-23 start screen), lint, demo reader transcript
`browse` failing on master, progressive_first_scan count, stale snapshot PNGs, M4 eval misses.

## PO decisions pending
Directory links Q1 (repository home). Spec deltas recorded in decisions/b2-2x-*.md files (Settings global zoom,
"New windows open on", Copy Agent Context naming, palette in Go menu, ⌥⌘1-3 / ⌃⌥1-6 shortcuts, Thread whole doc).

## Evening update (after the reset point; PO kept going)
Landed: b2-37/lead-126 inline panel as overlay, b2-38 profiles, b2-39 + b2-44 Today speed, b2-40 folder page + jump bar,
b2-41 + b2-45 probable links + link-click fix, b2-46 settled backend. Ideas/plans: ideas.many-ai-accounts,
ideas.user-profiles (+ seal), ideas.file-page, ideas.today-redesign, plans/settled-updates. CLAUDE.md (award philosophy).
Also landed later: b2-42 sweep, b2-43 file page, b2-47 Today redesign, b2-48 folder gaps. Nothing running.
Then (PO): b2-49 performance bench (Opus; worktree made; ~/plumb-scratch/perf-hang2.sample shows an AppKit
layout/constraints loop in a table view) → b2-47 Today redesign + settled client half (+ Later/Resolved empty lines)
→ b2-48 folder gaps (code-only folders via a folders op, docs/decisions/findings sections, folder links).
Gaps owed from b2-46: doc_scores outside the swap; a "viewing repo" op so SetViewing is wired; battery check;
storetest/derivetest BeginL2 expectations; searchproj fakeIndex lacks Names **[DONE: it has Names; the package vets on 02417b79]**. Full detail: ~/plumb-scratch/lead-backlog.md.

## Final state at reset (evening, 2026-11-27)
Nothing is running. Master is current; everything landed is compile-checked only (PO: token-limit mode).
- **Performance, the PO's way (cheap):** the PO runs `make perf-record` (tools/perf/record.sh: Instruments Time Profiler +
  Hangs, then a ~20-line summary) while using the slow path, and pastes the summary. The lead groups root causes and
  sends ONE Sonnet agent per cause with just that summary. First finding (8 s test): a 268 ms hang in the Documents
  cards view; DocumentCardPresenter.model/meta and DocumentIntents.title run per card per draw (precompute, like
  b2-44 did for Today). The b2-49 worktree and its old brief are spare; don't run a broad performance agent.
- **Awaiting the PO:**
  - Systems redesign: the lead proposed a gallery of system cards (default for readers), a map view showing how the
    parts connect with zoom into a system page, and the list for the developer profile with the seal. Not written
    up or queued yet; ask the PO.
  - ⌘E chord for Use Selection for Find (b2-34). "Why did it say no" menu placement (b2-30).
- **Next, in order:** (1) the tests owed, from each handoffs/b2-*.md "Remaining" (failing ones first: storetest and
  derivetest BeginL2 expectations, searchproj fakeIndex.Names, mcp stub, CommandHandlerTests New Window, Folder test
  callers); (2) the bug where a failed Today judgment hides items until reload (b2-47); (3) the PO's perf summaries;
  (4) the Systems redesign if the PO says yes; (5) the rest of the "Next, in order" list above.
- **Rules learned today:** CLAUDE.md (the user can't ask us anything: every mark explains itself); profiles set
  defaults and never hide; one agent per task with a tight brief, Sonnet by default; answer agent asks with
  `tools/agents/tell --to <id>` (SendMessage alone leaves the board blocked); free disk by deleting finished
  worktrees' .build when the board pauses.
