# m2-go-11: how IndexWriter.Update splits large writes into units

## Context
The task card says large inputs are split into units of at most 500 rows, upserts go in lane batches, and an interrupted
multi-unit write leaves no partial unit. The store.go contract says a failing unit function undoes everything.

## Decision
`IndexWriter.Update(ctx, fn)` runs fn against a recorder: fn's calls are checked and queued, not executed. If fn
returns an error nothing is written. Afterwards the queue is applied in order, packed into lane units of at most
`store.IndexUnitRows` (500) rows (a commit counts as 1 plus its file changes and is never split). Each unit is atomic with
its change-feed rows. A write of up to 500 rows is therefore one unit and fully atomic; a larger one can stop between
units (ctx ending, a database or validation error) with the earlier units kept. Iterators are read while Update runs,
after fn returns. Every write is an idempotent upsert, so a re-run completes an interrupted one.

## Why
One transaction for a 100k-commit backfill would hold the repository's lane for seconds; units let other callers'
units interleave and bound memory. Recording keeps the "fn fails, nothing written" promise for the common case.

## Other choices
- Snapshots are identified by `SnapshotKey{Kind, Name}` (ref name, worktree path, commit oid, or empty), never by row id (S8).
  Feed entity id is `kind:name`; view id is `primary` for the default snapshot, else `branch:<ref>`, `worktree:<path>`, `commit:<oid>`.
- Worktree feed entity id is the path; ref is its full name; commit is the oid (also its content hash).
- RecordCheckpoint and UpdateRootPath emit a repository upsert (and a worktree upsert for the latter): "a feed row per mutation".
- Commit times are Unix seconds; snapshot last_used_at/indexed_at Unix milliseconds. parent_oids is space-separated, trailers JSON (json v2, deterministic).
- Commits lists reachable commits only; Commit(oid) returns any with `Reachable`.
- A bare worktree entry is stored with no head and reads back as non-bare (the schema has no bare column).

## Revisit if
Callers need all-or-nothing writes larger than 500 rows (add an explicit single-unit option), or the schema gains bare/agent_hint columns for worktrees.
