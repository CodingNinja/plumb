# m3b-16: snapshot overlays, tracked branches, commit snapshots

## Context
`gitingest` writes the default snapshot (full rows) and, on request, a full commit snapshot. §10.2 wants a worktree
snapshot per worktree, tracked-branch snapshots and commit snapshots as overlays of the default one, plus the facts
the "Not yet in main" panel needs. The store has no column for the panel's counts and this task may not change the
schema.

## Decision
- **Package** `indexer/snapshots`: `New(Deps{Source repo.Full, Index, Overlays, Clock, Pins, Logger})` gives a
  `Builder` with `Sync(ctx, *change.Job)`, `CommitSnapshot`, `Evict`, `NotYetInMain`. `Sync(nil)` is a full sync. A
  job that names a worktree and is about files (Fast, Subtree, Storm) re-reads only that worktree's status, since
  a file edit moves no ref. Precondition: `Ingest` ran, so the default snapshot, the worktrees and the commits exist.
- **Overlay rows.** Worktree: Diff(default tip, HEAD) as `clean` rows (a delete is a tombstone, a rename a tombstone
  plus a row) with the worktree's status over it: `modified` (also a staged change), `untracked` (also a staged new
  file), a file gone from the disk a tombstone (or no row at all when HEAD added it against the default). The content
  oid of a changed file is `core.HashBlob` over `ReadFile` bytes; a row whose bytes equal HEAD's blob (mode change
  only) is skipped. Branch and commit snapshots: Diff(default tip, tip) as `clean` rows only. Overlay depth is 1
  because the base is always the default (full) snapshot.
- **Idempotence without a stamp.** Each Sync computes the wanted snapshot and compares it with the stored one (the
  snapshot fields and the overlay's own rows); it writes only the rows that differ and only then bumps `generation`.
  Equal state writes nothing. Git answers (diffs, merged flags, merge times, last knowledge commit) are cached by
  (default tip, tip) for one Sync round, so an unchanged tip costs no diff after the first run. A moved default tip
  makes every overlay differ, so every overlay is recomputed; commit snapshots are refreshed for the same reason.
- **Availability** is gitingest's rule: `ReadFile` is asked only for sparse repositories and cloud volumes (reports
  `not_checked_out`, `dataless`, `offline_volume` without opening the file), `ReadBlob` only in a partial clone
  (`blob_unavailable`; it never fetches). A worktree snapshot asks its own folder, the others the main worktree.
  A status row that cannot be read keeps HEAD's blob and the reported availability.
- **Nested repositories** are never entered. A status entry that is a directory (`ReadFile` says "not a regular
  file") is probed once for `<dir>/.git` (file or directory); if there is one it is skipped and logged as
  "nested repository skipped, offered as a separate repository". Symlinks and submodules in status are skipped.
- **Tracked branches.** Inputs for `engines/snapshots.TrackedBranches`: local branches except the default; pinned
  (from `Deps.Pins`, optional); checked out in any worktree; merged (`IsAncestor(tip, default tip)`); merge time (the
  commit on the default's first-parent line that has the tip as a parent, else the oldest first-parent commit past
  the tip, else the tip's own time; a walk of the commits since the branch, never of the whole history); last
  knowledge commit (newest commit on the branch alone that the index says touches knowledge). Branch snapshots that
  are no longer selected are deleted (retired). `as_of` is `Deps.Clock`.
- **Relation fields** (`merge_base`, `ahead`, `behind`, `is_merged_into_default`) come from `repo.Ancestry` for
  worktree and branch snapshots. A question git cannot answer (shallow boundary) leaves the field unknown and is
  logged; it does not fail the snapshot. `AheadBehind(default, tip)`: ahead = commits only on the tip.
- **"Not yet in main".** `Diff(merge base, tip)` is NOT the overlay (the overlay is against the default tip, so it
  also lists what main changed since the merge base). The counts have no stored home: `snapshots` rows have no
  column for them and this task has no schema scope. They are therefore derived from what IS stored (the snapshot's
  `merge_base` and `tip` columns, its ahead/behind and merged flag, its overlay's status rows) and cached in the
  builder by (merge base, tip); `Sync` does not compute them, `NotYetInMain` does, once per tip. Only knowledge
  files count. A worktree row adds its uncommitted changes, read live from its status. Rows with no difference are
  left out, except a recently merged branch. Docs read the overlay rows (`OverlayReader.OverlayRows`) as before.
- **Commit snapshots.** Overlay of the default unless `OverlayOrFull(changed, files in the tree)`, then the full
  tree with gitingest's rows. Asking again for a commit built against the current default tip only touches its
  last-use time (no feed row). `Evict` applies `EvictCommitSnapshots` at the clock's now (idle > 1 h, LRU 5).
- The extension classifier is a copy of gitingest's, because that one is private to its package and out of scope.

## Why
Compare-and-write keeps the builder stateless across restarts (S26) and makes "no change, no write" testable. Keeping
the counts out of the store avoids a schema change that belongs to a task with that scope.

## Revisit if
The panel needs the counts without a git call (add columns or a facts row in a store task), M3 adapters replace
`classify`, or a worktree status gets slow enough that Sync should skip unchanged worktrees by their index stat.
