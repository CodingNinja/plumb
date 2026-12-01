# pf-03: reads while the indexer runs

Ticket pf-03, 2026-11-29. Decision: [decisions/pf-03-indexing-qos.md](../../decisions/pf-03-indexing-qos.md).
Raw runs: the five `pf-03-*` lines in [read-bench.jsonl](read-bench.jsonl).

## What a read waits on (profile)

Measured on the read-bench snapshot (a copy of the real data dir, 20261129T013832Z, fish-mfd) with pf-01's pprof
socket: goroutine dumps every 30 s, CPU profiles and 10 s execution traces while the bench's loaded phase ran.

| Suspect from the brief | What the profile showed |
|---|---|
| Reader pool too small for GOMAXPROCS | No. Request goroutines never blocked on the `database/sql` pool (trace sync-block time 0 in every window). The indexer is one goroutine per repository and holds at most one of the four reader connections. |
| Long write transactions holding the WAL | No. No read blocked on the writer lane or a Go lock; WAL readers do not wait for the writer. |
| Checkpoint stalls | No. The WAL stayed at 7.6 MB through the whole reindex: auto-checkpoint keeps up, readers never walk a growing WAL. |
| CPU starvation by indexing goroutines | **Yes.** In the slowest loaded windows request goroutines waited 0.9 s per 10 s to get a CPU, against 0.33 s in a quiet loaded window, and their `fcntl` lock syscalls slowed. The indexer used one core (derive) or eight (the content parse pool) at the same OS priority as the reads. The worst rounds (repos.list 1.2 s, today.list 1.8 s, search 2.1 s against 0.2 / 0.2 / 0.3 s idle) all fell in the parse-pool phase. |

Fix: indexing threads (the per-repository job loop and each parse-pool worker) run in the utility QoS class; the
threads serving requests stay in the default class (`internal/core/qos`).

## Before and after (read bench, n=20 idle rounds, loaded rounds until the reindex finished)

Each cell: idle p95 / loaded p95 in ms (loaded ÷ idle). The acceptance line is loaded p95 within 2x of idle p95.
Before = plumbd from 27e0e661 (base), after = 65a73022 (this ticket). Same snapshot, same day, run interleaved
(before, after, after2, before2, after3) so a change in machine load shows up on both sides.

| Op | before | before2 | after | after2 | after3 |
|---|---|---|---|---|---|
| `today` | 1454 / 2614 (1.8x) | 605 / 2758 (4.6x) | 657 / 698 (1.1x) | 791 / 727 (0.9x) | 1295 / 1748 (1.3x) |
| `documents` | 203 / 502 (2.5x) | 81 / 402 (5.0x) | 85 / 136 (1.6x) | 99 / 155 (1.6x) | 288 / 218 (0.8x) |
| `findings` | 5 / 15 (3.0x) | 3 / 10 (2.9x) | 4 / 4 (1.0x) | 5 / 4 (0.7x) | 8 / 9 (1.1x) |
| `system` | 10 / 38 (3.8x) | 8 / 108 (12.9x) | 7 / 11 (1.5x) | 8 / 11 (1.3x) | 33 / 54 (1.6x) |
| `document` | 78 / 164 (2.1x) | 68 / 190 (2.8x) | 69 / 73 (1.1x) | 69 / 71 (1.0x) | 86 / 88 (1.0x) |
| `search` | 434 / 1120 (2.6x) | 254 / 1529 (6.0x) | 303 / 313 (1.0x) | 276 / 848 (3.1x) | 1407 / 1019 (0.7x) |

Machine (10 cores, 1-minute load start / peak idle / peak loaded / end): before 35.5 / 54.8 / 37.2 / 12.1;
before2 7.7 / 6.8 / 26.9 / 34.9; after 15.5 / 14.8 / 13.1 / 6.2; after2 8.6 / 8.6 / 10.9 / 7.7;
after3 8.3 / 11.9 / 19.2 / 9.3. Loaded rounds: before 20, before2 18, after 15, after2 15, after3 18.

**Answers: identical.** Every op's hash is the same in all five runs (`today` f4fe7324…, `documents` d5a4852b…,
`findings` 21b6f93a…, `system` 1e2979ba…, `document` 36a6752f…, `search` 2ccbd37e…); `-compare` of after3 against
before: "every answer is identical".

### Reading the numbers

- **Before, every op misses 2x in at least one run** (both runs for every op but Today), and
  the loaded tail is up to 13x the idle one (System page in before2, on a quiet machine).
- **After, 17 of 18 op-runs are within 2x.** The one miss is search in after2: one loaded round took 848 ms against
  an idle p95 of 276 ms. The same run's idle phase had a 719 ms search round too (idle max), so search has a spike of
  its own that does not depend on the indexer; with 15 loaded rounds the loaded p95 is the slowest round, so one spike
  decides it. after3 shows the same spike idle (search idle p95 1407 ms, loaded 1019 ms). Search's own cost (about
  250-300 ms per call, FTS) is a separate hotspot.
- The loaded p95 of the slow pages drops in absolute terms too: Today 2.6-2.8 s → 0.7-1.7 s, Documents 0.4-0.5 s →
  0.14-0.22 s, a document 164-190 ms → 71-88 ms.
- The reindex finished within 7m30s-9m with the fix and took 9m to more than 9m31s without it (the bench starts a
  round every 30 s, so these are rounded up): lowering the indexer did not make it slower on this machine.

## Left for other tickets (sent to the conductor)

- About 45% of a read's CPU, idle or loaded, is the `fcntl` lock syscall SQLite makes at the start of every read
  transaction: each query is its own transaction, and today.list makes one query per finding. One read transaction
  per request, or batching those queries, is its own hotspot.
- Search's 250-300 ms per call and its occasional 0.7-1.4 s spike, idle as well as loaded.
- The LaunchAgent's `ProcessType` is `Adaptive`; launchd raises it only on XPC activity, and the app talks to
  plumbd over a socket. Worth checking on the installed app whether plumbd as a whole is treated as background.
