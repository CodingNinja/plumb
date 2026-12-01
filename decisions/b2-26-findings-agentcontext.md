# b2-26: Findings, Safe to archive and Agent Context (UI over data the daemon already serves)

PO-approved 2026-11-27. UI only: no protocol or backend change. Demo data only (backend/internal/demo/reader/agentcontext.go).

## Choices

- **One model for three screens.** `FindingsModel` (Findings/) holds the rows of a `FindingsFeed` (paged `findings.list`), the
  filters, the groups, the selection, the detail and every judgment. It has three modes: `.all` (Findings), `.safeToArchive`
  and `.agentContext` (the Problems list). It is the screen's `TriageTarget`, so the existing Judge menu, Edit > Copy Fix
  Prompt, `?`, and the context menus all end in one `perform`. Filtering and grouping run when rows or filters change, never
  in a view body; the feed reads pages of 200 up to 5,000 rows without a tap and the first page shows at once.
- **Filters.** The daemon filters state and urgency (`findings.list` has no category or basis parameter, so those two and the
  search text narrow the loaded rows on the client). Changing state or urgency reads the first page again and keeps the old
  rows on screen until it lands.
- **Undo.** Every judgment becomes one `TriageRecord`; the screens reuse `JudgmentUndoController` on the window's undo manager
  (Edit > Undo "Dismiss", Redo, the batch toast). One additive hook: `JudgmentUndoController.didSettle`, so the list reads
  again after an undo or redo. Mark Historical writes one `documents.annotate` per document, so it is one undo step per
  document, not one step for the batch (the controller holds one judgment per entry).
- **Detail pane.** The design system's `FindingCard` plus Today's parts (evidence lines with Why? popovers, the AI line, the
  excerpt wells (stacked, not side by side), the next-states actions) and a "Why?" disclosure for how Plumb knows. The card's
  own snippet is left out because the excerpt well shows the same lines.
- **Layout.** `HSplitView` with minimum widths, as Decisions, Ideas and Systems already do (b2-07), not the window inspector:
  the inspector is closed for every destination but Today and is 260-480 pt wide, too narrow for a finding's evidence.
  Spec/HIG delta: none against the quality bar (native split view, no fixed widths); the window inspector stays Today's.
- **Safe to archive** is a mode of the same list: five groups by rule (`lifecycle.temporary_never_finalised` = session
  artifacts, `lifecycle.plan_probably_completed`, `lifecycle.superseded*`, `duplication.exact`, `orphan.island`), native
  multi-selection instead of checkboxes (⌘A, ⇧-click, "Select all" per group), root-clutter header counted from
  `documents.list` (shown from 8 root `.md` files; "Counting…" until it lands). "Copy archive commands" writes `mkdir -p` and
  `git mv` lines into `docs/_archive/` plus a `git commit`; paths are shell-quoted; nothing is moved.
- **Agent Context** is one native list with three sections (What each agent loads, Problems, Rules) and the selected thing's
  page on the right. The "For folder" picker appears only when `stacks.list` has more than the root; an agent without files in
  the chosen folder shows its nearest parent's ("Read from Repository root"). Must holds `should`, Must not holds `avoid`.

## Spec deltas (for PO approval; APP_DESIGN is not edited)

1. Two commands added to the registry and menus: Edit > Copy Archive Commands (⌥⌘C, only in Safe to archive) and Judge >
   Mark Document as History (⌥H). APP_DESIGN 4.8 does not list them; `CommandRegistryTests` (typed from 4.8) is updated.
2. "Last confirmed" (4.5.10) and the dates of a directive are not served: left out, no placeholder column.
3. 4.5.15 filter "System" is not built: `FindingRow` carries no system. "Saved ▾" is not built either (Safe to archive is
   reached from the sidebar child row and Go > Safe to Archive, which already exist).
4. 4.5.15 empty state lists the checks that ran; the daemon does not serve that list, so the empty state says when Plumb last
   checked (`_meta.indexed_at`). "A check that couldn't run" is likewise not served.
5. Superseded group of Safe to archive: no finding rule or list field says "superseded" today (`lifecycle.supersedes` is an edge,
   not a finding). The group is built (rule prefix `lifecycle.superseded`) and stays empty until a rule exists.
6. The Safe to archive header count is the number of rows loaded; the sidebar's `repos.summary` `safe_to_archive` is what it is
   and may differ (the demo daemon counts only the session-artifact rule).
