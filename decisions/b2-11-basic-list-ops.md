# b2-11: basic list ops and screens

## Context
After M5 the index holds subsystems, decisions, ideas and findings, but the Mac sidebar rows Systems, Decisions, Ideas and
Findings showed only a count (mp-15, `ScaffoldDestinationView`). PO: every row whose data exists gets a plain, hacky
screen now so nothing with data is a dead end; the designed screens (APP_DESIGN 4.5.x) come later.

## Decision
- Three new paged read ops in area `knowledge`: `systems.list`, `decisions.list`, `ideas.list` (scope, cursor, limit; the
  last two take `statuses`). Names follow `<area>.<verb>` and the existing `documents.list` / `timeline.list` shape. They
  live in `backend/internal/service/lists`, read the readers on the repository's index handle and map one page to wire
  rows; the status, kind and coverage fields are open strings (S53). The rows carry the extracted text as written.
- Area `knowledge`, visibility `app`: not served by the demo daemon (its coverage test covers shell, reader and demo).
- Mac: one generic `KnowledgeListModel` (first page, Load more, refresh when an index run ends) and four plain `Table`
  screens (Systems, Decisions, Ideas, Findings) with the selected row's text under the table. Findings reads one page of
  the existing `findings.list` through a new `ShellBackend.findingsPage` (the old `findingsList` walks every page, which
  is wrong for a repository with tens of thousands of findings). Findings' saved filters stay "not built yet".
- Reuse by the designed screens: keep the three ops; add detail ops (`systems.get`, `decisions.get` with options) beside
  them rather than widening the rows.

## Not decided here (known gaps)
- `decisions_visible` / `ideas_visible` (schema index.sql ~500) join `snapshot_documents` only, so decisions and ideas
  found in source comments never appear in `decisions.list` / `ideas.list` (lead-87). Not fixed: a view change needs a
  schema epoch bump (every user's index rebuilds) and, for overlay snapshots, a join over `snapshot_files` plus the base
  snapshot. The op descriptions say so. Revisit with the designed Decisions screen.
- Agent Context (directives, stacks) has data (88 directives, 30 stacks in the PO's try-real repo) but the daemon does not
  put a `DirectiveReader` on the repository's index handle (`daemon/runtime_repo.go`, outside this task's scope).
- Agents: `agents.activity` is served only by the demo daemon; the real daemon has no sessions to list.

## Revisit if
The designed screens need options, members or capsules per row: add detail ops, keep these lists as they are.
