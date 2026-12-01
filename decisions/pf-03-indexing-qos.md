# pf-03: indexing runs below the app's reads (utility QoS)

Ticket pf-03, 2026-11-29. Profile and numbers: design/perf/pf-03-reads-vs-indexer.md.

## What the profile showed (not what the brief guessed)

The brief listed four suspects for "reads wait behind the indexer". Measured on a copy of the real index with pprof
traces taken while the read bench's loaded phase ran:

- **Reader pool size, long write transactions, checkpoint stalls: not the cause.** A read goroutine never blocked on
  a Go lock, a channel, the `database/sql` pool or the writer lane (trace sync-block time of request goroutines: 0 in
  every window). The indexer is one goroutine per repository and holds at most one reader connection of the four. The
  WAL stayed at a constant 7.6 MB for the whole reindex (auto-checkpoint keeps up), so readers never walk a growing
  WAL.
- **CPU starvation: the cause.** In the slowest loaded windows the request goroutines waited 2-3x longer to be put on
  a CPU (scheduler latency 0.9 s per 10 s window against 0.33 s in a quiet loaded window) and their `fcntl` lock
  syscalls slowed, while plumbd's own indexer used one core (derive) or eight (the content parse pool) at the same
  priority as the reads. The worst rounds (repos.list 1.2 s, today.list 1.8 s, search 2.1 s against 0.2 / 0.2 / 0.3 s
  idle) all fell in the parse-pool phase.

## Decisions

1. **Indexing threads run in the utility QoS class; request threads stay in the default class.** New package
   `internal/core/qos`: `RunLowered(fn)` runs fn on a fresh goroutine locked to its OS thread, lowered with
   `pthread_set_qos_class_self_np(QOS_CLASS_UTILITY)`; `LowerThread()` does the same for a goroutine that already
   exists. The daemon's per-repository job loop runs every job through it (`atIndexPriority`, daemon/scheduler.go),
   and each worker of the content parse pool (indexer/content/pool.go) lowers its own thread.
2. **Utility, not background.** Apple's energy guide gives background to work the user does not see (backups,
   Spotlight's own indexing) and utility to long work the user waits on with a progress indicator. Plumb shows its
   index run (Activity, "indexing"), and a first index is what a new user waits for. Background would also keep the
   threads off the performance cores on Apple silicon and throttle their disk access hard.
3. **A lowered thread never goes back to the Go runtime.** The goroutine that lowered its thread ends without
   `runtime.UnlockOSThread`, so Go destroys the thread. Unlocking would hand a utility thread to whatever goroutine
   runs next, including a read. The cost is one thread created per job and per parse-pool call, far cheaper than
   the work they run.
4. **Goroutines a job starts run at the default class** unless they lower themselves. Only the parse pool does today,
   because only the parse pool showed up. The writer lane stays at the default class on purpose: it holds the write
   lock, and slowing it would delay every write the app makes (settings, seen marks) behind the indexer's.
5. **No cgo, other OS: no change.** `qos` falls back to `errors.ErrUnsupported` and the work runs at the default
   priority. A failure to lower on macOS is logged once (WARN) and the job runs anyway.

## Not done here (sent to the conductor)

- About 45% of a read's CPU, idle or loaded, is the `fcntl` lock syscall SQLite makes at the start of every read
  transaction. Every query is its own transaction, and today.list makes one query per finding. One read
  transaction per request, or batching those queries, is a separate hotspot and a separate ticket.
- The LaunchAgent's `ProcessType` is `Adaptive`, which launchd raises only on XPC activity. The app talks to plumbd
  over a socket, so plumbd may be treated as Background as a whole. Worth checking on the installed app.
