# Performance: how we measure

Every perf ticket measures before and after, records both numbers here, and proves the answers did not change.
Two instruments:

- **The read bench** (this page, ticket pf-02): how long the app's pages take to load from plumbd, idle and while
  an index run is going, and a hash of every answer.
- **Request timing and pprof** (pf-01, [pf-01-profiling.md](pf-01-profiling.md)): plumbd logs every request over
  100 ms as `slow request`, and serves a CPU profile on a Unix socket.

The rule for read-path fixes: one hotspot per ticket, measured with the read bench before and after on the same
snapshot, and `-compare` must say **every answer is identical**. Timing never fails anything (lessons rule 13): the
bench records numbers; a changed answer is what fails.

## The read bench

`tools/perf/readbench/` starts a plumbd on a **copy** of a real data directory and replays the calls the Mac app
makes to open each page, the way the app makes them (same ops, same page sizes, every page of a paged list):

| Op | Page | Calls |
|---|---|---|
| `today` | Today, with the sidebar | `repos.list`, `repos.summary`, `today.get`, `today.list` for needs_you / later / resolved (50 a page, every page) |
| `documents` | Documents | `documents.list` on the default branch (200 a page, every page) |
| `findings` | Findings | `findings.list`, the feed's first page (200) |
| `system` | a System page (fish-mfd: Weather) | `systems.list` (every page), `systems.get` |
| `document` | a document in the reader | `documents.get`, `documents.render` and `documents.overlays` (every page) |
| `search` | search from the palette | `knowledge.search`, exact mode, 20 hits |

A run is one cold round (recorded as `first_ms`), then `-n` idle rounds (default 20), then a forced reindex
(`repos.reconcile` kind deep, what Rebuild Index does) and up to `-loaded-n` rounds while it runs (the loaded
column). Each round runs every op once, in the order above, over one connection, as one window would.

For every op the result has p50 / p95 / max in ms (idle and loaded), the time of each call (`calls_idle`), and the
**hash of the canonical answer**: every call's result, with object members sorted, joined in call order. Errors are
part of the answer (an op that starts failing is a changed answer). One member is dropped before hashing
(`volatileKeys` in `canon.go`): `last_indexed_at`, the clock time plumbd's last job ended, which on a frozen snapshot
is the moment the bench's plumbd opened the repository. Every other member, `_meta` included, repeats exactly
between runs on one snapshot. If a future member changes on every run without the answer changing, add it there
with a comment saying why; never drop something only because a fix changed it.

The machine load (1-minute load average at the start, the end, and the peak of each phase, and the core count) is
recorded with every run: compare numbers only between runs on a similar load.

### Run it

```
tools/perf/readbench/readbench.sh snapshot                 # once: copy the real data dir and settle it (minutes)
tools/perf/readbench/readbench.sh run before               # plumbd built from this checkout
# ... make the fix ...
tools/perf/readbench/readbench.sh run after -compare .build/perf/results/before.json
tools/perf/readbench/readbench.sh compare .build/perf/results/before.json .build/perf/results/after.json
```

- `run <label> [flags]` builds `readbench` and plumbd from this checkout into `.build/perf/bin`, copies the snapshot
  to `.build/perf/run/<label>` (the loaded phase reindexes into it), and writes `.build/perf/results/<label>.json`
  plus the canonical answers, one file per op, in `.build/perf/results/<label>.responses/` (for diffs).
- `PLUMBD=<binary>` benches another plumbd instead, e.g. the base branch's for a clean before:
  `git worktree add /tmp/base <base> && go -C /tmp/base/backend build -o /tmp/plumbd-base ./cmd/plumbd`, then
  `PLUMBD=/tmp/plumbd-base readbench.sh run before`.
- `-compare <old.json>` (or `compare old new`) prints the times side by side and **exits 1 when any op's answer
  differs**, naming the first difference (for example `[3].items[14].severity: "high" before, "medium" now`) and the
  saved answer to diff. It also fails when an op answered differently between the idle rounds of one run (UNSTABLE),
  because then nothing can be proved; the result's `unstable_at` says where, and every variant is saved.
- `-record design/perf/read-bench.jsonl` appends the run as one line. Record the before and the after of every perf
  ticket there, with the ticket id in the label (`pf-04-before`, `pf-04-after`).
- Other flags: `-n 20`, `-loaded=false`, `-loaded-n`, `-loaded-max 15m`, `-repo fish-mfd`, `-doc <path>` (default
  the shortest README.md), `-system weather`, `-query weather`, `-call-timeout 2m` (a call with no answer by then is
  a hang and fails the run).
- A long run goes through a job: `swairm job start rb -- tools/perf/readbench/readbench.sh run after ...`, then
  `swairm job wait rb --for 9`. Nothing here waits in a loop.

### What the snapshot is, and why

`snapshot` makes `.build/perf/snapshot` (`READBENCH_HOME` moves `.build/perf`; `READBENCH_SOURCE` names another data
dir; `--fresh` replaces an existing one):

1. **A read-only copy.** Each `*.sqlite` is copied with `sqlite3 -readonly ... .backup`, SQLite's online backup:
   consistent while the installed plumbd keeps writing, and a read-only connection never checkpoints, truncates or
   writes the original. Other files are copied with rsync (no sockets, no logs). Each copy passes `quick_check`.
   The installed Plumb, its plumbd and `~/Library/Application Support/Plumb` are never written.
2. **Frozen.** In the copy's ledger every repository gets `watching_paused`, so a plumbd started on it never runs
   the launch reconcile or reacts to file changes: fish-mfd moves on all day, and two runs must read the same data.
3. **Found by path.** The app registers repositories with a security-scoped bookmark that only the signed app can
   resolve (a dev plumbd gets CoreFoundation error 259 and every document read fails with "the repository is not
   registered"). The copy uses the `path_only` locator, which resolves by the stored path.
4. **Settled.** A plumbd from this checkout opens the copy, finishes any half-done run, opens every page once, and
   waits until nothing has been indexing for a minute. Opening the document once matters: the first open of an
   unread document marks it seen, which refreshes Today, and on a plumbd that has not finished a run since it
   started that refresh is a full cold run (about 18 minutes on fish-mfd). On the settled snapshot the document is
   already seen, so a bench run writes nothing and reindexes nothing until its loaded phase asks for it.
   If you bench another document (`-doc`), pass the same flag to `snapshot` (`snapshot --fresh -doc <path>`).

Answers on one snapshot stay identical between runs, with three known exceptions that make `-compare` report a
difference that is not the fix's fault: the snapshot was retaken (the result's `snapshot.id` differs: compare prints
a NOTE), a different target (`-doc`, `-system`, `-query`), or a local midnight passed between the runs (time-based
findings use the start of the local day as their as-of). Rerun both sides on one snapshot on the same day.

Loaded answers are recorded (`loaded_hashes`) but not compared: while the reindex runs, the index is legitimately
between two states.

## Results

`read-bench.jsonl` holds one line per recorded run. The baseline (pf-02, 2026-11-29, before any perf fix):

| Op | first | idle p50 | idle p95 | idle max | loaded p50 | loaded p95 | loaded max | slowest call (idle p50) |
|---|---|---|---|---|---|---|---|---|
| `today` | 6121 | 5884 | 6558 | 7309 | 5329 | 9129 | 10373 | `today.list later` 4711 |
| `documents` | 309 | 308 | 388 | 399 | 326 | 787 | 818 | `documents.list` 308 |
| `findings` | 23 | 23 | 58 | 84 | 18 | 41 | 42 | `findings.list` 23 |
| `system` | 1470 | 18 | 26 | 39 | 16 | 32 | 577 | `systems.get` 13 |
| `document` | 137 | 92 | 131 | 188 | 81 | 122 | 131 | `documents.get` 78 |
| `search` | 688 | 312 | 471 | 540 | 289 | 774 | 1272 | `knowledge.search` 312 |

Times in ms. Run `pf-02-baseline`, plumbd from 133514f5, snapshot 20261129T013832Z of the
real data dir, repository fish-mfd, document `README.md`, system `web-src-weather`, search "weather".
20 idle rounds; 20 rounds while the reindex ran (9m42s). Machine: 10 cores, 1-minute load
17.76 at the start, 22.72 at the end, peak 38.03 idle and 29.39 loaded (a busy
machine: other agents were building). The repeat run (`pf-02-repeat`, idle only) on the same snapshot answered
identically for every op (`-compare`: every answer is identical).

### What the baseline already shows

These are leads for the perf tickets, not fixes (pf-02 changes no plumbd code). Each needs its own profile.

1. **Today is the slow page, and one call is why.** `today.list section=later` takes about 4.7 s idle (p50); every
   other Today call takes about 210 ms. The lead's sample points at `findings.needsYou -> counter.CountRow ->
   todayItem -> index.Findings.Finding` (one query per finding).
2. **Even small answers cost about 200 ms.** `repos.list`, `repos.summary`, `today.get` and the short Today sections
   each take about 210 ms for a few KB, so there is a fixed cost per request worth a pprof look (pf-01).
3. **Opening an unread document right after plumbd starts reindexes the whole repository.** The first open marks the
   document seen (`service/docs/seen.go`), which asks for a Today refresh (`RefreshL2`). On a plumbd that has not
   finished a run since it started, `Pipeline.DeriveL2` turns that into a full cold run
   (`indexer/pipeline/derive.go`, "L2 trigger before a complete run; running a cold job instead"): about 18 minutes
   on fish-mfd. This is a likely source of the "job did not complete" then deep rerun storms in plumbd.log.
4. **Under a reindex, the tail grows more than the middle.** Loaded p50 is close to idle, but loaded p95 is 1.4x
   (Today), 1.6x (Search) and 2x (Documents) the idle p95, and the slowest loaded round of a System page took 577 ms
   against 39 ms idle. On this copy, reads were not blocked outright by the reindex the way the lead saw on the
   live app (seconds per call); the live app's extra load (watch events, a queue of jobs, the app's own
   subscriptions) is not reproduced here.
5. **First opens are slower than later ones** (System page 1.5 s first, 18 ms after; Search 0.7 s first, 0.3 s
   after): the first call after launch fills caches.
6. `repos.list`'s `last_indexed_at` is the time plumbd's last job ended, so it moves on every launch even when
   nothing was indexed.
