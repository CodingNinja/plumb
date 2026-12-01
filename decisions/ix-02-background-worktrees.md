# ix-02: background worktrees (derive order and priority)

## Context
Measured on telltale (handoffs/ix-02.md, run B = master 4bcf1be3): 20 snapshots to derive, about 100 s each whatever
their diff; the default branch's findings at 196 s, the active worktree at 329 s, the last snapshot at 2105 s
(cold_documents), and then each of the three symbol tiers re-derived all 20 snapshots again (~2 h in total). The
spec's lanes (APP_DESIGN §8.5): P0 interactive, P1 live, P2 bulk, P3 backfill.

## Decision
- **Who is priority (P1):** the default snapshot, the active worktree, and the user's 4 most recent picks. Every other
  selected snapshot is P3 background. *Which* snapshots are selected is b2-31's policy at the snapshots sync choke
  point; ix-02 only orders what that selection gives (no selection flags here).
- **Split of a run (pipeline `Deps.Background`, set by the daemon only):** a full run (cold, deep, and every symbol
  tier, which all call deriveAndPublish with full) derives and publishes the P1 snapshots and puts the rest in the
  background queue (replacing it: they all need a full derive now). Any other run (incremental, L2 trigger, scoped)
  skips queued snapshots, whose later full derive covers whatever it changed, and derives the rest as before. Content,
  documents and links still run over every target (they are not the cost).
- **Background jobs (daemon/background.go):** the queueSymbols pattern: one `DeriveBackground` job per snapshot, queued
  after the source tiers, re-queued after each one. One snapshot (~100 s on telltale) is the bounded batch: file-change
  jobs and L2 refreshes enqueued meanwhile run before the next one (FIFO queue), and the background always gets the
  next turn after them, so neither side starves. Cancellable: the runtime context stops it at shutdown; resumable: the
  waiting list is saved in the index meta table (`background_derive`) after each job and handed back on open when the
  cold versions match. A failure clears the queue and sets needFull, so the next run is full and queues them again.
- **"Done enough":** when only background work remains the repository stays `indexing` (phase `derive`) but
  `IndexedAt` is set, so b2-16's IndexPending no longer marks the default branch's answers as "still indexing"; Today
  and findings for the default branch read as done. index.idle is sent only when the queue is empty.
- **"Derived yet?" marker:** the pipeline's queue itself (`BackgroundPending(key)`), served through an optional
  `kit.SnapshotDeriver` on the repo (no change to kit.Repo, so fakes are untouched). `snapshots.state` was not usable:
  the sync writes `ready` before any derive, and a non-ready state makes the next sync rewrite the snapshot.
  - `Call.Scope` on a waiting snapshot: not_found answers become `indexing` (b2-16's error) and `MetaOf` adds
    `_meta.indexing`, so lists show "Still indexing" instead of empty.
  - `scopes.list` rows of waiting snapshots carry the new `ScopeRowState` `indexing`; the Scope menu appends
    "Indexing…" to the row and keeps it selectable.
- **Picking a scope = P0 at once:** no new op. A read through `Call.Scope` of a waiting snapshot (what the app does as
  soon as the user picks it in the Scope menu, and what an agent's request does) calls `PrioritiseSnapshot`: it moves
  to the front of the queue and a background job is queued if none is. It then runs after the job that is running
  now (at most one snapshot or one tier). The spec counts a waiting API request as P0, so the same rule serves the app
  and agents. b2-16 assessed but did not build `index.prioritise`; if one is added later it should call the same
  `PrioritiseSnapshot`.
- **Progress bar:** the background reports phase `derive` with no count (the client's count copy says "files"); a
  "3 of 18 branches" count is not built.

## Why
Measured: the symbol tiers were the 3x multiplier, and every snapshot after the first two costs ~100 s that no user
waits on. Ordering and queueing reuse the existing job loop (no new scheduler, no per-snapshot process).

## Revisit if
- lead-84 (incremental overlays) makes a snapshot's derive proportional to its diff: the queue can then take several
  snapshots per job.
- A user job waiting behind one background snapshot (~100 s on telltale) is noticeable: split DeriveBackground into
  L1 and L2 jobs, or cancel the running background job when a P0 job arrives.
