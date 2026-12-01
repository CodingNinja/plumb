# Indexing benchmark (`make bench-index`)

The standing, warn-only benchmark for indexing at scale (design/plans/indexing-scale.md, step 5). The lead runs it after
each batch and compares the line it appends to `design/perf/index-bench.jsonl` with the previous ones. It never fails
on timing: a number over the plan's Targets table prints a `PERF-WARN` line and is recorded. Only a hang (the index is
not done after 90 min per run) is reported, as status `hung`.

## Run it

```
make bench-index                                  # cold + warm over ~/www/telltale (read only)
make bench-index-wait                             # on "still running": waits up to 9 more minutes
BENCH_LARGE=~/bench/linux make bench-index        # also one large repository
make bench-index-dry                              # plumbing check on fixtures/entropy-small/telltale (not recorded)
swairm wait job:bench-index                       # the result and the end of its log (swairm run --stop bench-index stops it)
```

It is a background job (name `bench-index`) inside a heavy slot, so it waits its turn behind other heavy commands,
and `swairm wait --for 9 job:bench-index` is how to wait on it (the make target does that). It builds `plumbd`,
`writeprobe` and the driver (`backend/tests/bench`) from the current checkout into `.build/bench/bin`, and gives every
run a fresh data dir under `/tmp/pbench-<hash>/` (a short path: plumbd's Unix socket path is limited to 104 bytes). The
plumbd logs stay there; the data dirs are removed unless `BENCH_KEEP=1`.

Knobs (environment, see the top of `tools/bench/index-bench.sh`): `BENCH_TELLTALE`, `BENCH_LARGE`, `BENCH_RUNS`
(default `cold,warm`, plus `large` when `BENCH_LARGE` is set), `BENCH_TOUCH=1`, `BENCH_MAX_MIN` (90), `BENCH_PROBE_SEC`
(60), `BENCH_KEEP`, `BENCH_SCRATCH`.

## What a run is

| Run | What |
|---|---|
| `cold` | A fresh data dir over `~/www/telltale`. Nothing is written into the repository. |
| `warm` | plumbd restarted on the cold run's data dir. With `BENCH_TOUCH=1` it also creates one markdown file (a link to nowhere) in the repository's main checkout, times how long until its document and a finding that names it appear in the working-tree scope, and removes the file. Off by default for real repositories because it writes into them; on in dry mode (the fixture is copied). |
| `large` | A fresh data dir over `BENCH_LARGE` (opt-in; this tool never clones anything). |

Each run records, in one JSON line: `first_useful_ms` (first screen), `documents_ms`, `default_first_finding_ms`,
`cold_documents_ms`, `all_snapshots_derived_ms`, `total_ms`, every stage plumbd published (`stages`), `peak_rss_mb`
(plumbd itself, sampled every 2 s; its git children are not counted), `index_db_bytes` and `data_dir_bytes`,
`snapshots`, `commits`, `findings_rows`, the load average at start, end and peak, the checkout's `git_sha`
(`git_dirty` when tracked files differ), the repository's size, and the user-write probe.
A stage that was not reached is `null`, never 0.

- `first_useful_ms`, `documents_ms` and `cold_documents_ms` are plumbd's own (`pipeline: stage published ... ms=`),
  counted from the start of the run (as b2-04 measured). `stages` has every stage plumbd published as an offset from
  the start of the run by its log timestamp, in `stage_order` (the `ms` plumbd prints for the symbols tiers is that
  tier's own duration, so the offset is the number to compare). `startup_ms` is the process start to the start of the
  run. A warm restart publishes no stages: its `first_useful_ms` is `documents_listed_ms`, the first time
  `documents.list` on the default scope returns a row (seen through the protocol, 1 s resolution, in every run).
- `default_first_finding_ms` is seen through the protocol: the first time `findings.list` on the default scope
  returns a row (1 s resolution).
- `all_snapshots_derived_ms` is the first instant from which the repository stays `ready` in `repos.list` for 5 s with
  no snapshot `pending` or `indexing` in `index.sqlite`, after `cold_documents` was published. When ix-02 makes other
  worktrees derive in the background, this is the number that includes them.
- The user-write probe (`backend/tests/writeprobe`, one round every 2 s for 60 s) starts at the `documents` stage, the
  start of the busiest phase, and the line records p50/p95/max of `annotate` and `setstate` (and `ping`, the
  dispatcher baseline).

## Targets it warns on

From the plan's Targets table: first screen at most 3 s (5 s large); default branch first finding at most 2 min
(10 min large; the active worktree is not separate yet); a user write p95 at most 200 ms while the index runs (b2-04's
threshold). Other worktrees "proportional to their diff, in the background" has no number yet: read
`all_snapshots_derived_ms` against `default_first_finding_ms`. plumbd's own PERF-WARN lines are counted in
`plumbd_perf_warns` and are in its log.

## A large repository

Clone it yourself, in full: the shallow and partial clones (`--depth`, `--filter=blob:none`) hide exactly the cost
being measured (history, and every blob read on demand over the network). Suggested, outside any worktree of this
project:

```
git clone https://github.com/torvalds/linux ~/bench/linux            # about 1.4 M commits, 5 GB: the scale target
git clone https://github.com/kubernetes/kubernetes ~/bench/kubernetes  # about 140 k commits, 1.5 GB: a lighter large repo
BENCH_LARGE=~/bench/linux make bench-index
```

The same clone is re-used from run to run; do not `git pull` between batches or the numbers stop being comparable
(the line records the repository's head). Expect the Linux run to need the full 90 minute deadline until the P3
history backfill (ix-04) lands.

## Reading the results

`design/perf/index-bench.jsonl` has one line per run. A quick table of the last lines:

```
tail -n 4 design/perf/index-bench.jsonl | python3 -c 'import sys,json
for l in sys.stdin:
    r=json.loads(l); print(r["time"][:16], r["run"], r["status"], r["git_sha"], r["first_useful_ms"], r["default_first_finding_ms"], r["all_snapshots_derived_ms"], r["peak_rss_mb"])'
```

Timing here is only meaningful against the load recorded on the line: a busy swarm machine makes everything slow.
Compare lines with similar `load_start`, and do one deliberate pass on a quiet machine.
