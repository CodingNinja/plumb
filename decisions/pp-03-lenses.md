# pp-03: one lens bar on Findings, Decisions, Ideas and Systems

Status: built (compiles; not tested, not rendered: token limit mode). For PO approval: the sidebar change, the Systems
lens set, the Held by Quiet Start handling and the Category menu.

## Context
design/product-pages.md section 3 ("One lens bar") and lead-139 answers 1 and 2 (PO may overrule): Findings' four
sidebar children become lenses, the Systems coverage treemap is retired, Decisions and Ideas stay as two sidebar rows.
The lens bar is Mail's CategoryBar (b2-27), reused unchanged except for an optional `help` on each capsule (tooltip and
VoiceOver hint say what the lens holds). `LensHeader` (title, count subtitle, trailing filter and "more" buttons, capsules)
is the one shared header.

## Sidebar change
13 rows to 9: Today, Systems, Decisions, Ideas, Documents, Agent Context, Timeline, Agents, Findings. The four children of
Findings (Safe to Archive, Conflicts, Agent Files; Held by Quiet Start never had a row) are gone from the sidebar.
`SidebarModel.findingsChildren` is removed. (The 8 in the lead's answer counts Agents folded into Agent Context, which is
pp-12.)

## Findings lenses and the old routes
`SidebarDestination.findings(FindingsFilter?)` is unchanged in Core, so every saved link, window restoration state,
Go menu item and banner keeps working. `ShellWindowRoot` maps the route to the lens the page opens on, and keeps the
person's own lens choice until the route itself changes:

| Old route | Lands on |
|---|---|
| `findings(nil)` (Findings row, "Show Findings" links) | All |
| `findings(.safeToArchive)` (Go > Safe to Archive, old links) | Safe to archive lens |
| `findings(.conflicts)` | Conflicts lens |
| `findings(.agentFiles)` | Agent files lens |
| `findings(.heldByQuietStart(repoID))` (Today's quiet-start banner, Review now) | All, with one line saying why they are here |

The sidebar highlights Findings for every one of them (`SidebarDestination.findings(.some)` already maps to
`findings(nil)` as its sidebar row).

What each lens holds (client side, from the loaded findings):
- All: every finding in the chosen state (Open by default; the filter menu still offers the other states).
- Safe to archive: findings whose rule makes a document safe to archive (the five groups it always had, with its action bar).
- Conflicts: category consistency or authority, or a rule id naming a conflict.
- Agent files: categories instructions and agent (the same set Agent Context's problems list uses).

**Deviation, for approval:** Held by Quiet Start has no lens capsule. The daemon marks no finding as "held" (only a
per-repository `held_count`), so a client lens would show the same list as All. It opens All with the note. If the daemon
ever marks held findings, add `case held` to `FindingsLens`.
**Count caveat:** the sidebar's `conflicts` count is Today items, so the Conflicts lens count (findings) can differ from
what Today says. The lens count is what the list holds.

The Filter button replaces `FindingsFilterBar`: the same state, urgency, basis and type choices in one menu, "Clear
Filters" at the foot, filled icon when on. The state, severity and basis behaviour is unchanged.

## Decisions and Ideas lenses (by status)
- Decisions: All, Accepted, Under discussion (proposed), Possible (found by AI, not written as a decision; the page never
  mixes these in with records), Replaced (superseded). Rejected, deferred, reversed and "status not stated" stay under All.
- Ideas: All, Open questions (open question, proposed, exploring), Deferred, Rejected (rejected, abandoned), Done (implemented).
The existing Status filter stays in the Filter menu to narrow inside a lens. Group By and Sort By moved from the window
toolbar into the header's "more" button, as on Documents. The count moved from the window subtitle into the header.
Clear Filters keeps the lens (the lens has its own empty state with "Show All").

## Systems
- The view switcher is Gallery / Map / List, View > as ⌥⌘1 to ⌥⌘3 (Coverage Map was ⌥⌘4). `SystemsViewMode.coverage` and
  `SystemsCoverageMap.swift` are deleted. A stored window choice of "coverage" no longer decodes and falls back to the
  profile default. The profile setting ("Systems opens as", developer: List; others: Gallery) lists three values.
- Coverage lives on as: the "Thinly documented" lens, a "Least documented first" sort (no documents, then few), the
  Documentation column in List (hidden by default), and the words on each card (b2-52).
- Systems lenses (my choice, not in the spec): All, Needs a look (open findings, competing sources of truth, or
  freshness stale/drifting), Thinly documented, Changed this week.
- Sort By is in the header's "more" button; the segmented switcher stays in the window toolbar (with the profile seal).
- The Map placeholder is untouched.
- Health words: the freshness words in Systems now come from HealthWords ("Up to date", "May be out of date", "Needs a
  look", "Not checked yet"); the Attention sort is "Needs a Look First".

## Keyboard
Lenses use Documents' keys: View > Category > ⌃⌥1 to ⌃⌥6, one item per lens, a checkmark on the current one. The menu
(`LensViewMenuItems`) is part of `SystemsViewMenuItems`, which is already in the View menu (so no change in Commands/),
and steps aside on Documents, whose own "Category" menu uses the same keys. Left and Right Arrow move between capsules
(CategoryBar). **Follow-up:** Documents' menu should adopt `LensTarget`/`LensViewMenuItems` so there is one Category menu.

## Revisit if
The PO wants Held by Quiet Start as a real lens; the Systems lens set is wrong; or Findings gets its own sidebar children
back (then `FindingsLens` still works; only the sidebar returns).
