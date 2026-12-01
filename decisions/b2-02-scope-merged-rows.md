# b2-02: merged worktrees stay in the Scope menu, greyed

## Context
lead-85: the indexer skips merged + clean linked worktrees and keeps only an `evicted` row. `snapshots()` dropped
every evicted row, so the Scope menu lost those worktrees without a word.

## Decision
- Protocol: `ScopeRow.state`, optional, enum `ScopeRowState` = `merged` (new schema ScopeRowState.json). Absent on a
  normal row. A merged row has no `not_in_main`.
- Backend (`scopes.list`): evicted worktree rows with `MergedIntoDefault` are listed with `state: "merged"`, sorted by
  label and placed after every normal row (so paging, which is by offset, keeps live rows first). Other evicted
  rows (not worktrees) stay hidden. The query filter applies to them. `repos.list` / summaries still ignore evicted rows.
- Mac menu: the rows are greyed (disabled) and NOT selectable. Reason: the worktree has nothing of its own (its
  documents are the default branch's), and no snapshot to read; choosing it would show an empty or duplicate scope.
  HIG: an unavailable item stays visible and dimmed rather than vanishing (as Finder and Mail menus do). Copy:
  "<name> · merged, nothing new"; section "Merged, nothing new".
- Scale: up to 5 merged rows show inline in the "Merged, nothing new" section; more fold into one submenu
  "N merged worktrees, nothing new" listing at most 25, then "and N more (search with Pick a commit or tag...)".
  The picker (search + paging) lists all of them, greyed.
- Left alone: pipeline `targets()` still includes the evicted worktree in scoped jobs (harmless, zero rows).

## Revisit if
- Someone wants to open a merged worktree as a scope (then it needs a view onto the default branch, not a snapshot).
- The menu needs the merged count before the first page holds them (the menu shows the loaded page only, as for all rows).
