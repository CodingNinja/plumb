# b2-08: the default tip and snapshot before the history walk

## Context
A progressive cold run published its first stage (provisional documents) only after `gitingest.Ingest` had walked the
whole history: 14.1 s of the 14.4 s to the first publish on telltale (2,171 commits, load 17). The scale rule (repos
with millions of commits) and the spec's scheduling lanes (P3 "backfill (history walk ...)", APP_DESIGN line ~2873) say the walk must not hold the first useful UI.

## Decision
- `gitingest.Ingester.IngestTip` (new): on a cold index only (no stored refs, a git repository, a default ref or
  main-worktree branch), writes the repository row, the worktrees, the default tip's commit (one `git log` record,
  `MaxCount: 1`, with its files and line counts) and the default snapshot. No refs and no history.
- `Ingest` is unchanged for every other caller; `IngestBatched(ctx, onCommits)` is Ingest with a callback after each
  committed unit of commits (cumulative count). After `IngestTip`, the cold walk skips the tip commit (CommitsWritten
  stays equal to the stored commits) and the final default-snapshot write is skipped when the tip has not moved.
- Pipeline, progressive full runs only (`stagedRun`): `IngestTip` -> stage 1a (provisional documents, first publish)
  -> `IngestBatched` with the stage publisher (a publish about every 500 commits or 1 s, so the timeline fills newest
  first) -> snapshots sync and the rest, as before. Non-progressive runs still ingest once and publish once.
- `knowledge.search` leaves out p_ documents whose content is still the preview row (`content.PreviewAdapter`, size 0):
  their blobs were read on every search only to be skipped by the projection. Untracked files' p_ documents stay.

## Why
The snapshot table's `tip_commit_id` references `commits`, so the tip commit must exist before the snapshot; one
commit is cheap at any history size. The snapshots sync (worktree tips, merge bases) and the documents pass (a d_ id
is the commit that added the file) need the history whole, so they stay after the walk.

## Not done (spec gap, for the lead)
The history walk still blocks the real documents (stage 1b), findings and links: on a million-commit repository the
provisional list appears at once but the real documents wait for the full walk. Fixing that means running the
documents pass and snapshots sync on partial history and redoing them when the backfill ends (identity of documents
added before the walked window), which touches docs and derive.

## Measured (information only)
- `git log -z --raw -M50%` over all refs on telltale: about 1 s, with or without `-c core.bigFileThreshold=2097152`
  (no measurable difference: 0.77-1.04 s vs 0.90-0.94 s, load 25). The walk no longer runs `--numstat` (lead-80); the
  line counter already passes `core.bigFileThreshold` (history.BigFileBytes). An upper bound for the line counts,
  `git log --numstat` over all refs without the skip list, took 6.4 s at load 25; the rest of the ingest is index writes
  (not split out, not measured).

## Revisit if
The documents pass can identify documents from a partial history, or a first publish needs refs (branch list) before
the walk ends.
