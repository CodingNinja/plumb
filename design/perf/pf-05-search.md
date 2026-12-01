# pf-05: search was running the whole full-text match once per section

## Cause (from the profile, not the brief's guess)

The brief guessed per-row section lookups after the full-text search, or an unbounded fts5 scan before the limit.
Neither. The CPU profile (pf-01, 120 search rounds on a copy of fish-mfd, 60 s) put 9.3 of 9.6 s of `knowledge.search`
inside `index.Search.sectionHits -> ftsRows`, and 7.6 s of that in fts5's prefix setup (`fts5SetupPrefixIter`,
`fts5SegIterSeekInit`): the match itself, run again and again.

`sectionHits` kept only hits that still have a `section_text` row with `rowid IN (SELECT section_id FROM
section_text WHERE true ...)`. On an fts5 table SQLite turns an `IN` on the rowid into one equality lookup per value,
so the whole `MATCH` ran once for each of fish-mfd's 3,116 `section_text` rows. In the SQLite shell on the same
copy: the match alone 11 ms, with the `IN` 230-650 ms, with a correlated `EXISTS` 20-35 ms.

## Fix

`backend/internal/store/records/index/search.go`, `sectionHits`: `AND EXISTS (SELECT 1 FROM section_text st WHERE
st.section_id = fts_sections.rowid [AND substr(st.path, ...) = prefix])`. Same rows kept (a hit still needs its
`section_text` row, decisions/search-fts-orphans.md), same order, same path-prefix filter; no schema change, same
SQLite driver.

## Numbers (read bench, same snapshot, `knowledge.search` "weather", exact, 20 hits)

Runs `pf-05-before` (plumbd from 70405503) and `pf-05-after` (5cb38dc2) in `read-bench.jsonl`; 20 idle rounds, then
10 rounds while a forced reindex ran. Machine very busy for both (1-minute load 19-32 on 10 cores: other agents were
building), so compare the two against each other, not against the pf-02 baseline.

| Search | before | after |
|---|---|---|
| idle p50 | 1132 ms | 163 ms |
| idle p95 | 1704 ms | 338 ms |
| loaded p50 | 505 ms | 171 ms |
| loaded p95 | 2211 ms | 832 ms |
| first call after launch | 2056 ms | 1446 ms |

CPU per search (pprof, 120 rounds, one plumbd): `searchOp` 9.56 s before, 0.92 s after (about 80 ms to 8 ms a
search). `readbench compare`: **every answer is identical** (the other ops' times are load noise: this change touches
only search).

## Left over (not done here: one hotspot per ticket)

- Wall time is still far above the 8 ms of CPU on a loaded machine: the rest is waiting for a core. On a quiet machine
  the idle p50 should land near the CPU figure; re-measure in the performance pass.
- The first search after launch still takes about 1.4 s: `viewOf` reads every snapshot document, system, decision and
  idea, and `catchUp` checks the projection (`knowledgesearch/view.go`). A candidate for its own ticket.
- Old FTS results were never wrong, only slow; nothing needs re-indexing.
