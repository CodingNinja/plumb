# mp-03: how live updates (mp-04) plug into the runtime

## Context

kit.Repo needs SetWatching, Reconcile and progress events now, but watching is mp-04's job and its scope is
`backend/internal/daemon/live*` only, so it cannot edit the runtime files.

## Decision

- `daemon.Config.Watch func(ctx, *RepoRuntime) (Watcher, error)` (nil = no live updates). The runtime calls it once,
  after its start job succeeded; `Watcher{SetPaused, Paused, Close}`. Close stops the watcher before cancelling the
  running job.
- Jobs enter through `RepoRuntime.Enqueue(ctx, change.Job, done func(error)) (jobID, error)`: bounded queue
  (`QueueSize` 16, `ErrQueueFull` when full, S10), one goroutine, `done` called on that goroutine after the job (the
  place to store a watcher checkpoint). Reconcile enqueues a deep P2 job.
- `SetWatching` delegates to the watcher; without `Config.Watch` it fails with `ErrNoWatcher`. Status reports
  `paused` when idle and the watcher says paused.
- Events: `index.progress` (phase identify, at job start) and `index.idle` (after a successful job) on topic
  `index.progress`, key = repo id. The pipeline exposes no per-pass hook, so `Status.Phase` is `open`, `cold` or the
  job kind, with Done/Total 0.

## Why

A function in Config is the smallest seam that lets mp-04 add files without touching these, and lets plumbd
(mp-05) choose whether live updates run. No placeholder: without a watcher the error says what is missing.

## Revisit if

The pipeline grows a progress callback (then fill Phase/Done/Total from it), or mp-04 needs a hook this does not give.
