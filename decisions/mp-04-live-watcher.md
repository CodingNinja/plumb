# mp-04: live updates in the daemon (daemon/live.go)

## Context

mp-03 left the `Config.Watch` seam (decisions/mp-03-watch-seam.md). mp-04 hooks changesource into each RepoRuntime,
stores the watcher checkpoint, and keeps watching paused/resumed per repository across restarts. Its scope is
`backend/internal/daemon/live*` only, so the runtime files stay as mp-03 left them.

## Decision

- `daemon.Live(LiveOptions{Source, Clock})` returns the `Config.Watch` function; plumbd sets
  `Config.Watch = daemon.Live(daemon.LiveOptions{})`. Nil Source means `changesource.Source` on Clock (nil: the
  daemon's clock). Tests pass `clock.System{}` because daemontest's stores use a fixed clock, under which the
  planner's debounce never comes due.
- Target: the index's worktrees (not bare, not prunable; the main root when none is stored), the stored common dir
  and volume kind, and `Since` = the stored checkpoint when its event id is non-zero. The subscription lives on the
  runtime's context, never on the context of the request that resumed it. Every start sends the `launch` trigger
  (§10.1: replay since the checkpoint, else a fast reconcile).
- Checkpoint: a job carries `sub.Checkpoint()` only if the jobs channel is empty right after reading it (so the
  checkpoint covers no job still buffered); the job's `done` stores it with `IndexTx.RecordCheckpoint` after the job
  succeeded (the queue is FIFO, so every earlier job was applied). Unchanged checkpoints are not rewritten.
- A failed live job stops checkpoint storage and triggers one `periodic` (fast whole-repository) reconcile; storage
  resumes after a whole-repository job (fast with no paths, deep, replay_impossible) succeeds. So a restart never
  skips the events of a failed job.
- A full runtime queue (ErrQueueFull) makes the pump wait for the runtime's next status change (event-driven, no
  polling); the subscription's buffer then fills and the stream waits (S10).
- Paused state: stored first through `JudgmentStore.UpdateJudgments(... SetRepositoryWatching)` as
  `actor.LocalOwner()` (the store allows humans only; v1's daemon serves the local owner), then the subscription is
  stopped or started. The store is `kit.As[store.JudgmentStore](Runtime.Ledger())`, else
  `recledger.NewJudgments(ledger, clock, ids)` (mp-03's Ledger() is still the plain ledger; Judgments is stateless).
- Progress: the runtime already publishes `index.progress` (identify, at each job start) and `index.idle` (after each
  successful job) for watcher jobs too; the catalogue's IndexProgress has no counter or generation fields, so live
  adds no event of its own.
- Not built: the 10-minute periodic and daily timers, and wake/mount triggers (OS notifications). They are inputs to
  `Subscription.Trigger`; a scheduler task adds them (v1 lean rule).

## Why

Smallest correct hookup through the existing seam; the checkpoint rule guarantees a restart replays every event not
yet applied (at-least-once, jobs are idempotent, S28).

## Revisit if

The pipeline grows per-pass progress (then publish phase/done/total), or the runtime hands out the Judgments store
as Ledger() (then the fallback goes).
