# pf-07: capsule entry points count inbound edges in one batched read

## What the profile showed

The capsules engine (derive L2) builds each subsystem's capsule from `query.CapsuleCorpus.Inputs`. Its
`entryPoints` step listed up to 24 symbols for each of the subsystem's first 40 source files, then called
`Graph.Inbound` once per symbol, only to use `len(edges)`. That is up to 960 queries per subsystem.

The profile found a second cause the brief didn't name, and it explains why each query was slow rather than merely
numerous. `queryEdges` sorts by `src_kind, src_id, …`, so SQLite's planner chose the `rel_src` index (to satisfy the
ORDER BY) over `rel_dst`. The index has no `ANALYZE` statistics:

```
SEARCH r USING INDEX rel_src (snapshot_id=?)
USE TEMP B-TREE FOR LAST TERM OF ORDER BY
```

So every `Inbound` call read **every edge of the snapshot** (5,192 on fish-mfd's master), joined each one to its
evidence and sorted the result, to find the few that arrive at one symbol. N+1 queries, each one a full scan.

## The fix

- `index.Graph.InboundCounts(ctx, key, kind, ids)` runs `SELECT dst_id, COUNT(*) … WHERE snapshot_id = ? AND dst_kind = ?
  AND dst_id IN (…) GROUP BY dst_id`, 500 ids a query. The plan is `SEARCH r USING COVERING INDEX rel_dst
  (snapshot_id=? AND dst_kind=? AND dst_id=?)`: no table rows, no evidence join and no sort.
- `entryPoints` first gathers the candidates (same files, same symbols, same order), then makes one `InboundCounts`
  call. Each count is capped at `capInbound` (200), which is what `len(Inbound(…, Limit: 200))` returned. A
  `GraphReader` without `InboundCounts` (a test fake) keeps the one-by-one path. If the batched read fails, every
  candidate is dropped, as a failing `Inbound` dropped its own symbol, so the error behaviour hasn't changed.
- `Graph.Inbound`, `queryEdges` and every other caller are unchanged. One hotspot per ticket.

## Before and after

Measured with `BenchmarkCapsuleEntryPoints` and `BenchmarkCapsuleInputs` (`backend/internal/indexer/query/
capsule_corpus_bench_test.go`). They run on a read-only copy of the fish-mfd index from the pf-02 snapshot
20261129T013832Z, taken with `sqlite3 -readonly .backup` into `.build/pf07/`, never the installed plumbd's data.
The engine runs on the master snapshot: 21 subsystems. One iteration covers every subsystem, as the capsules engine
does per L2 run. CPU profiles were taken with `-cpuprofile`. Command:

```
PLUMB_CAPSULE_DB=<copy>/<repo id>.sqlite go test ./internal/indexer/query/ -run '^$' \
  -bench BenchmarkCapsule -benchtime 5x -count 3 -cpuprofile cpu.pb.gz
```

| per run of the capsules engine (21 subsystems) | before (70405503) | after |
|---|---|---|
| entry points, 3 runs of 5 iterations | 18.48 s, 13.10 s, 6.72 s | 0.108 s, 0.146 s, 0.110 s |
| all capsule inputs (what derive L2 reads), 3 x 5 iterations | 9.09 s, 8.73 s, 9.37 s | 3.23 s, 3.01 s, 5.83 s |
| all capsule inputs, 1 iteration (cold caches) | 14.64 s | 9.02 s |
| pprof: `entryPoints` cumulative CPU over 30 passes | 249.1 s of 286.8 s sampled (86.9 %) | 3.89 s of 46.3 s (8.4 %); `InboundCounts` 0.49 s |
| pprof: `Graph.queryEdges` | 246.4 s (85.9 %) | 15.4 s, all from `mentioners` (below) |

Machine: M1 Max, 10 cores, busy with other agents' builds. The 1-minute load was 12.2 at the start of the before run
and 12.4 at its end. It was 15.6 at the start of the after run and 20.9 at its end, so the after numbers were taken
on a busier machine. Timing is a warning-only measure (lessons rule 13). Per pass, entry points went from about 8.3 s
to 0.13 s of CPU: 60 to 120 times faster. A capsules engine run reads about 3 s instead of about 9 s.

## Results are identical

- **Entry points:** every subsystem's `[]capsule.EntryPoint`, written as JSON by the benchmark
  (`PLUMB_CAPSULE_OUT`), is byte-identical before and after: 21 subsystems, 12 entry points. The before side was run
  twice; both runs gave the same bytes.
- **The capsules themselves:** every subsystem's capsule at the default budget (`capsule.Build`, the Markdown and
  hash the engine stores), written by the benchmark (`PLUMB_CAPSULE_MD`), is byte-identical between a worktree of the
  base 70405503 and this branch: 21 capsules, 87,572 bytes.
- **Unit test:** `TestInboundCountsEqualsInbound` checks that `InboundCounts` equals `len(Inbound)` for every id on
  two snapshots. The cases are a node with 250 edges, a node kind with the same id, missing ids, an empty id, a
  repeated id, and more ids than one query names.
- **Reference tests:** the card asks for "the incremental-equals-cold reference test for the capsule engine". No such
  test exists. Invariant 7 compares L1 dumps only, and `dump.go` leaves capsules out ("own golden tests (m5-27)"). So
  these were run instead: `TestM5CapsuleEngineTrim`, `TestCapsuleConstraintsAreTheRulesThatNameThePath`,
  `TestInvariant16SanitisedAgentContext` (stored capsules) and `TestM3bInvariant7IncrementalEqualsCold`. All pass. Invariant 7 took 717 s on the loaded machine, so it needs `-timeout 40m`: go test's 10-minute default stops it first.

## Next hotspot (not this ticket)

After the fix, capsule inputs spend their time in `constraints`: 50 % of the after profile. Inside it:

- `mentioners` calls `Graph.Inbound` once per file of the area (`capsule_area.go`). It is the same N+1 with the
  same full-scan plan: 15.9 s.
- `Claims.Evidence` / `ClaimsOfDoc`, once per member doc: 10 s.

The query-plan cause also slows every other `Inbound` or `Edges` call that filters by destination. Telling the
planner to use `rel_dst` there would fix them all, and that change needs its own ticket with the read bench's
equality check.
