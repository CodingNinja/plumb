# Lead handover 2026-11-28 (session -ea: tests swarm + award audit fixes)

Read after lead-handover-2026-11-27e.md. Plan: design/plans/TQ.json. Running log with every follow-up:
~/plumb-scratch/lead-backlog.md (entries tagged "-ea").

## Done (all on master, worktrees and branches removed)
- Tests owed from the 27 Nov handoffs: tq-01..tq-06 (tq-03 = Go service tests, 990a0506).
- Award-audit fixes: qa-01..qa-10, qa-07a2/b.
- App icon "True Axis" (qa-11). Source: design/brand/app-icon/. Five other concepts are in
  design/brand/icon-concepts/ (untracked, not committed; make_icons.py regenerates them).
- PO pre-submission priorities: qa-04 Findings "N need a look · M possible", qa-13 sidebar Findings total
  (protocol field findings_possible), qa-12 Add Repository (⌘O, sidebar item via lead-164), qa-12b folder drag and drop
  on windows/Dock + which-window rule (drop target line added as lead-165).
- qa-14 Today bugs + old Today list screen deleted; qa-15 Edit > Search Repository ⇧⌘F, Find > Focus Search Field ⌥⌘F.

## Open: needs someone
**Audit 2026-11-28 04:35 (next lead):** open items re-checked against master 02417b79. Done ones carry **[DONE …]** with the commit; an item without a mark was still open then.

- PlumbShell test target does not compile on master: Tests/PlumbShellTests/Window/Model/WindowSidebarAndHistoryTests.swift
  uses WindowRoute.step (nav-02 renamed it drill). Asked session -6a to fix.
  **[DONE for this cause: no test uses WindowRoute.step since a3d01b40 (tq-06) and 5ae37e69 (nav-04). A compile of the
  whole test target on today's master is task nd-02.]**
- Not tried by hand: qa-12b window drop, Dock drop with no window open, Open With > Plumb.
- Snapshot re-record pass on a quiet machine (PlumbDesign, PlumbRender reader, Sidebar/Today/Scope/etc.).
- ScaffoldDestination window.count.findings still the open total (may differ from sidebar split).
- uitests/MacUITests/Today*.swift drive the deleted list ids; rewrite for the briefing. (Open; now in the uit-NN tasks.)
- FindingsLensTests expects 4 lenses (now 5); ChecksDemoTests:87 high/critical go to 0 after settings.update.
- go vet fails to compile tests in internal/mcp (stub lacks DecisionsGet) and indexer/searchproj (fakeIndex lacks Names).
  **[DONE: `go vet` passes for both packages on 02417b79 (checked 2026-11-28); internal/mcp was fixed by m89-05, d01b165e.]**
- **[DONE: transcripts set to protocol plumb.v1.6 and the demo shell transcripts re-recorded; coverage table has repos.add, repos.update, rules.catalog, the ai.* ops and topic ai.jobs (nd-01, 721b55d4)]** Re-record conformance demo transcripts after session -0b's new op lands (commands in handoffs/tq-03.md).
- Full list of smaller follow-ups (catalog keys, IdeaCard, Print, a11y Needs from qa-05/07b, etc.): lead-backlog.md.

## PO open items
- Help URL and feedback email are placeholders (HelpLinks.help, feedbackAddress).
- A key for Use Selection for Find (⌘E is taken).
- Spec deltas recorded in decisions/ for approval: system accent, 150 ms spinner, no details chevron, Scope pill
  "main · 3 uncommitted", AGT-01 "Coming in a later version.", menu bar spec 4.10, Add Repository on ⌘O.

## How I landed (reuse)
~/plumb-scratch/tq-merge.sh <id> via `tools/agents/job start land-<id> -- bash ~/plumb-scratch/tq-merge.sh <id>`.
Squashes into .worktrees/batch2-integration, builds Go + app, fast-forwards master under .git/agent-land.lock.
On conflict: resolve in integration, commit, rerun with SKIP_SQUASH=1. Machine load is very high; daemon tests need
PLUMB_TEST_DEADLINE_FACTOR=10. Disk is 91% full; another session ran go clean -cache mid-build once.
