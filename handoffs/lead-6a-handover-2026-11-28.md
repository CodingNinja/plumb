# Lead -6a handover: drill-in navigation, UI sweep, index rebuild (2026-11-28)

Written for the next agent or lead who continues this work. The session that wrote it (markdown-doc-app-6a) is closed, and nothing of
it is running. All its work is on master; its worktrees and branches are removed, except `.worktrees/tryreal` (see §5).

Read first: CLAUDE.md, design/quality-bar.md, design/ideas.drill-in-navigation.md (the spec; §12 is the build plan),
~/plumb-scratch/b2-common.md (agent rules), and the bottom of ~/plumb-scratch/lead-backlog.md.

## 1. What landed (master)

| Task | What | Handoff (Done / Not done / Tests owed) | Decisions |
|---|---|---|---|
| ui-01 | One breadcrumb, content clipped under the header, controls carry words | handoffs/ui-01.md | decisions/ui-01-one-place-for-where-you-are.md |
| ui-02 | Mark key ("what the marks mean"), first 10 h of active use, View/Help > Show Mark Key ⌥⌘K | handoffs/ui-02.md | decisions/ui-02-mark-legend.md |
| ui-03 | A plain description under each Documents group; intent classifier fixes | handoffs/ui-03.md | decisions/ui-03-document-groups.md |
| ix-01 | Index version check; invalid index → "Rebuild Now" (backup, fresh cold index, restore on failure); newer index never touched; intent engine v2 | handoffs/ix-01.md | decisions/ix-01-index-version.md |
| nav-00 | Drill-in navigation spec (Opus) | handoffs/nav-00.md | design/ideas.drill-in-navigation.md §11 |
| nav-01 | Generic drill-in core (PlumbShell `Navigation/`) | handoffs/nav-01.md | decisions/nav-01-flight-geometry.md |
| nav-02 | Window side: drill route, sidebar auto-hide, history, breadcrumb drill segments, View > Show List ⌃⌘L | handoffs/nav-02.md | — |
| nav-03 | System icons (`Navigation/Icons/`): curated SF Symbols, matcher, store, Change Icon… | handoffs/nav-03.md | decisions/nav-03-system-icons.md |
| nav-04 | Systems on the drill-in (reference implementation) | handoffs/nav-04.md | — |
| nav-07 | Decisions on the drill-in (Cards/List switch) | handoffs/nav-07.md | decisions/nav-07-decisions-drill.md |
| nav-08 | Ideas on the drill-in | handoffs/nav-08.md | — |

Lead approved every recommendation in spec §11 (sidebar auto-hide with "stop when re-shown", arrows show at once, column
pick replaces the history step, List keeps its table, Documents opens in the reader, Findings full-width overview).

## 2. NOT built yet: the remaining drill-in tasks (spec §12)

**Audit 2026-11-28 04:35 (next lead):** open items re-checked against master 02417b79. Done ones carry **[DONE …]** with the commit; an item without a mark was still open then.
Checked: nav-05, nav-06, nav-09, nav-10, nav-11 and nav-12 have no commit on master, so all of section 2 is still open.

All are Sonnet builder tasks. Each must read the spec, handoffs/nav-01.md (API), handoffs/nav-02.md ("What nav-04 must
call") and use nav-04's `Knowledge/SystemsScreen.swift` as the pattern. Brief template: the nav-07 / nav-08 briefs
(PlumbShell scope only, `swift build --build-tests`, full app xcodebuild, merge master before READY, never touch the PO's
try-real app or /tmp/plumb-try-real-*).

- **nav-05: deeper drill.** A card on a page (a decision listed on a System page, a related decision on an Idea page)
  flies into the right side and replaces it (spec §1, "three columns at most"). Today `context.nested` is ignored
  (handoffs/nav-04.md) and Idea "Related" still goes through `actions.showDecision` (handoffs/nav-08.md). Call
  `place.describeNested(ref, title)` as the deeper page appears so the breadcrumb names it (handoffs/nav-02.md).
  - Open question from nav-07: Decisions' "Replaced by" selects the sibling instead of drilling deeper. That was a
    deliberate departure; decisions/nav-07-decisions-drill.md says how to switch. Ask the PO.
  - Only nav-07 may edit `Knowledge/KnowledgeScreens.swift` (spec §12), so nav-05 reads it but does not edit it.
- **nav-06: Map node → page flight.** Systems Map view: a node becomes the system page with the same motion. Files are
  the Map views in Knowledge/ (m89-10 added a Map legend view there; keep it, see handoffs/m89-10.md).
- **nav-09: Documents.** The detail is the reader. The breadcrumb reads Documents › Title, and the folder stays one
  command away (§11 #5). The files are Library/** (qa-04's row commands live there, keep them). ui-03's group headers
  and descriptions are in Library/DocumentCardsView.swift and DocumentsTable.swift.
- **nav-10: Findings.** Drop the empty right pane, add a full-width overview, and use pp-04's item view as the detail
  (§11 #7). m89-10 changed the Findings lens definitions (Quiet Start lens); keep them.
- **nav-11: Agents.** Agents page on the drill-in (pp-12 built the page; see handoffs/pp-12.md).
- **nav-12: tests, renders, keyboard and VoiceOver pass.** It comes after the token reset. The full owed list is the
  "Tests owed" / "Not done" sections of handoffs/nav-01.md, nav-02.md, nav-03.md, nav-04.md, nav-07.md and nav-08.md.
  Most important:
  - Look at the flight on screen. Nobody has seen it.
    - Row landing targets are computed, not measured (`DrillMetrics`, decisions/nav-01-flight-geometry.md), so a small
      settle at the end of the flight would show here.
    - Check the sidebar slide sharing the spring (handoffs/nav-02.md).
  - Spec §2 says a resize mid-flight jumps to the end state. That is NOT implemented: targets follow the live size
    (decisions/nav-01-flight-geometry.md).
  - Frame cost of the stand-ins (handoffs/nav-01.md): not measured.
- **nav-ai-icon: the on-device AI picks each system's icon.** It is only a note, not scheduled. The seam is
  `SystemIconPicking` in Navigation/Icons/SystemIconPicking.swift (handoffs/nav-03.md). It needs M9 on-device AI, which
  session -dd is building: design/plans/M89.json.
  **[UNBLOCKED 2026-11-28: M9 on-device AI is on master (m89-01..04, m89-15). The icon picker itself is still not built.]**

### Gaps shared by every drill-in page
- **No offline state in the narrow column.** `KnowledgeListModel` has no offline signal (handoffs/nav-04.md,
  nav-08.md). The fix is a model signal, then mapping it to `DrillListState.offline`.
- **"Still reading" shows only while the list is empty.** The model reports indexing only then (handoffs/nav-04.md).
- **Relaunch straight into a drill shows "Opening…" or a loading page** until the list arrives (handoffs/nav-02.md,
  nav-07.md).
- **One app-wide icon store.** Tests and renders that build SystemsScreen write the real icons file unless they inject
  `\.systemIconStore` (handoffs/nav-04.md).
- **Menu bar:** View > as Cards / List for Decisions is not there. The toolbar switch exists (handoffs/nav-07.md).

### Departures the PO should confirm (each is recorded in its handoff or decision file)
- **Decisions "Replaced by":** it selects the sibling and does not drill deeper (nav-07).
- **Decisions Space:** it stays Quick Look, as in Finder and qa-04 (nav-07).
- **Ideas:** there is no List view, because none ever existed. Double-click opens the idea page; Open Source is in the
  context menu and on ⌘Return (nav-08).
- **Intent classifier:** `notes/` is a weak directory (+1.5). ANALYSIS under docs/ counts as a guide, and the head word
  breaks ties. These are spec deltas against APP_DESIGN §10.7 (decisions/ui-03-document-groups.md).

## 3. Other open items from this session's tasks

- **Mark key (ui-02):** the page sets are static. Documents lists "Evidence broken" even when nothing has it. ⌥⌘K is
  not in ShellCommandRegistry, so it is missing from the Keyboard Shortcuts window and the ⌘K palette. Details are in
  handoffs/ui-02.md.
- **Classifier (ui-03):**
  - `*-brief`, `-handoff`, `-status`, `-review` and `-report` files in notes/ stay Session notes.
  - The Research intent has no token.
  - README_A and README_B fall to Other.
  - About 71 telltale site/docs pages are Other, because path-only evidence can't tell what they are.
  - Next step: use headings and front matter as evidence. List in handoffs/ui-03.md.
- **Index rebuild (ix-01):**
  - There is no voluntary "rebuild anyway" for a healthy project.
  - An index that opens but is corrupt deeper inside is not detected.
  - Backups cannot be removed from the UI.
  - It needs daemon tests. List in handoffs/ix-01.md.
- **Toolbar (ui-01):** the big page title still repeats the breadcrumb's page name (revisit-if is in its decision file).
  The Systems gallery zoom may clip at the scroll edge; check this in nav-12.

## 4. How landing works (for whoever lands nav-05+)

- Script: `~/plumb-scratch/land-6a-task.sh <branch> <task-id> "<subject>"`, run as `tools/agents/job start land-<id> -- ...`.
  1. It squashes the branch onto a fresh lead worktree cut from master.
  2. It runs `swift build` for PlumbShell.
  3. It waits for `.git/agent-land.lock`, re-merges master if master moved, and fast-forwards master. It retries if
     someone commits to master without the lock.
- `RESUME=1` resumes a failed fast-forward.
- Do not merge master INTO a task branch from the lead. The task's scope hook blocks it, and bypassing the hook is
  refused. Land through the lead worktree instead.
- Other sessions land with ~/plumb-scratch/tq-merge.sh under the same lock.

## 5. State left running

- **The PO's try-real:** job `tryreal` in `.worktrees/tryreal` (detached master 570851a4), telltale, data
  /tmp/plumb-try-real-b219bae9.
  - Restart it on a new master:
    1. `tools/agents/job stop tryreal` (run from that worktree).
    2. Kill the Debug Plumb.app from that worktree.
    3. `git checkout --detach master`.
    4. `tools/agents/job start tryreal -- make try-real REPO=/Users/davidmann/www/telltale TRY_REAL_DATA=/tmp/plumb-try-real-b219bae9`.
  - Ask the PO before restarting.
  - **[NO LONGER RUNNING, checked 2026-11-28 04:30: there is no tryreal process. The PO now runs the installed
    /Applications/Plumb.app (`make install`). The `.worktrees/tryreal` checkout is still on disk.]**
- **Other sessions own:** qa-*/tq-* (session -83), M8/M9 m89-* (session -dd/-18), the Checks pane and instrules
  (session -c4) and the site (site-*). Before editing Knowledge/, Library/, Findings/ or the Window/ files, message them
  and check `git worktree list`.
  **[All of these sessions are closed as of 2026-11-28 04:30; nothing of theirs is running.]**
