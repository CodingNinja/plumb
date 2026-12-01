# fp-67: ideas of a shared content are the default snapshot's

Status: done (fp-67, 2026-11-30). Follow-up of decisions/fp-27a-incremental-equals-cold.md ("Known and not fixed").

Ideas are stored per content but derived in a snapshot's context (lifecycle, last changed commit, tip, links,
milestones). The last snapshot to write a shared content won, so a removed worktree's view stayed (a completed plan's
unchecked-task idea went missing after `telltale-wt-can` was removed).

Rule (backend/internal/indexer/derive/eng_ideas.go, engine version 6):
- A content the default snapshot shows is derived, and attributed to a system, by the default only. Other
  snapshots skip it.
- A non-default snapshot re-derives the contents only it (not the default) shows on every run, and writes only when
  the rows differ from what is stored. So a content that leaves the default gets the snapshot's own version.
- Known limit: a content two non-default snapshots show (a branch and a worktree on it) but the default does not
  still follows the last writer when their contexts differ. Rare; not hit by either invariant-7 test.

TestFP27aDroppedViewsEqualCold now compares every table, ideas included.
