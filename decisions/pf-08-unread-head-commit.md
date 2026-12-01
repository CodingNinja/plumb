# pf-08: why index runs failed and restarted as full reruns

## Cause (from plumbd.log, 2026-11-28..29)

All 46 `daemon: job did not complete` lines in `~/Library/Logs/Plumb/plumbd.log` have one cause (`grep 'job did not
complete' | grep -vc 'not found: tip commit'` = 0):

    pipeline: snapshots: snapshots: worktree /Users/davidmann/www/fish-mfd: worktree snapshot: snapshots: snapshot
    worktree:/Users/davidmann/www/fish-mfd: store: not found: tip commit d6165aa97e...

Every one names fish-mfd's main working copy (a few also name linked worktrees), and each names a different HEAD:
the swarm lands commits on master every few minutes. Each is followed by `pipeline: the last run did not complete;
running a scoped job as a deep job` (46 of 46: 33 fast, 13 subtree).

Mechanism: a snapshot row points at its HEAD commit's row (`commits`), which only the git ingest writes
(`records/index/snapshot.go` `commitID`). The snapshots sync lists the worktrees live from git
(`snapshots/builder.go` `Sync`). A commit made after the run's ingest has no row yet, so `UpsertSnapshot` fails with
ErrNotFound and the whole sync fails. Two ways in:

- Scoped jobs (fast, subtree, storm, and the periodic check) never ingest. The commit's own git-metadata job waits
  behind them in the queue, so they see the new HEAD first. Example: 18:55:52 failure, the next job's
  `history ingested` at 18:55:54.
- Long runs ingest first and sync later, and a commit lands in between. Example: 21:25:45 `history ingested`
  (29.5 s walk), then 21:25:51 failure with HEAD d6165aa97e.

A failure sets `needFull`, so the next scoped job runs as a deep job (a full rerun). A deep run is slow on fish-mfd,
so more commits land during it, and the cycle repeats.

## Fix

- `snapshots/history_behind.go`, `worktree.go`: a worktree whose HEAD commit has no row is left as it was (no
  snapshot for a new one), logged (`its snapshot waits for the next history read`) and listed in
  `Builder.UnreadHeads`. The sync, and the run, complete. The git-metadata job the commit queues ingests the commit
  and syncs the worktree. That is the same capture, ingest, sync order a git-metadata job always runs, so
  incremental still equals cold.
- `pipeline/history_behind.go`: `Pipeline.UnreadHeads` exposes the list.
- `daemon/jobs_history.go`: after a job that completed with unread HEADs, the daemon queues one git-metadata job.
  This covers changes no watcher event brings, such as a volume mount. Each set of unread HEADs queues at most one
  read, so a HEAD that no ref reaches cannot loop.
- Queue full (`runtime_repo.go` `enqueue`): live jobs wait for room and held all 16 slots, so internal follow-ups
  were dropped (352 symbol tiers, 18 background derives, about 45 L2 refreshes). Jobs from outside now stop at
  QueueSize-6. The last 6 slots belong to the runtime's own follow-ups, each coalesced to at most one waiting job.

## Not changed

The SQLite driver and the database. The scoped plan still does not ingest: ingesting in a job named for one
worktree would rewrite the default snapshot without deriving it.
