# mp-23: progressive first scan

## Context
On a large repository (telltale, 2,069 commits) the app showed nothing until the whole cold index, including every
source file's symbols, had finished: the pipeline published once at the end. §16 asks for first useful UI <= 3 s, cold
documents <= 20 s and symbols lazy.

## Decision
- `pipeline.Deps.Progressive` (the daemon sets it; every other caller keeps the single-publish cold run, so m3env,
  m4env and their golden/dump tests are untouched) makes a full, whole-repository run publish in stages
  (`indexer/pipeline/stages.go`). Each publish is an ordinary `BumpGeneration`; the app's topics already send deltas.
  1. Knowledge files' contents (`content.IngestScope` with a kind filter), a publish whenever 500 rows or 1 s have
     passed since the last, then the documents pass, then a publish ("first_useful"). The documents list and title
     search are complete at that publish.
  2. Other non-source files (config, manifest, assets), generated detection, links, drop unreferenced, L1, reattach,
     L2, publish ("cold_documents").
  3. Source tiers: files that documents link to (link resolutions' target files) first, in the same run; then the other
     source files in batches of `SymbolBatch` (default 3000), then a last tier for whatever other snapshots hold that the
     default does not. Each tier is `IndexSymbols`: content of its files in every snapshot, links again (symbol
     mentions resolve against symbols), L1 and L2 in full, publish.
- Refuse-to-publish (§8.6) holds per stage: a stage that fails derive publishes nothing more, the earlier stages stay
  (they are complete), the plan is dropped and the next run is a full one (`needFull`).
- The daemon runs the tiers lazily: after a job that leaves tiers pending it queues one `symbols` job; that job runs one
  tier and queues the next, so a scoped job waits behind at most one tier. An ordinary incremental job that runs while tiers are pending gets its content pass scoped (`symbolPlan.indexedMatch`): it extracts everything except the source files no tier has indexed yet, which the tiers take later, so it never runs the remaining symbol extraction in one go. `Wait` covers them (pending is raised
  before the cold job's is released). The index versions are recorded after the last tier only; a restart before then
  cold-indexes again and finds the finished tiers current.
- Stage times are logged ("pipeline: stage published", with a `PERF-WARN pipeline.<stage>` line over budget); the
  integration test `progressive_first_scan_test.go` reports them through perfwarn. No timing assertion anywhere.

- Status: while tiers are pending the repository status stays Indexing (phase `symbols`) and no idle event is published
  between tiers; idle is announced once, after the last tier (`TestIdleIsAnnouncedOnlyAfterTheLastSymbolTier`).

## Known deviations (need the PO's approval; reported by review 2026-11-27)
- Stage 1 is not the card's streamed-list-plus-4 KB-titles stage. Document rows are written by one documents pass after
  every knowledge file is extracted, so the Documents list fills in only when that pass ends (the content batches before
  it publish content rows the list does not show). On telltale the first useful publish is bounded by full markdown
  extraction; not measured there. Options for the PO: accept; or build a provisional-title row replaced by the full
  extraction; or run the documents pass in batches (needs a change in the documents pass).
- Stage 2 publishes link resolutions to symbols as `missing_symbol` (no source symbol exists yet), and freshness
  dependencies with `Missing` follow; they flip to ok as the tiers arrive. Neutralising them needs a change in
  `indexer/links`/`indexer/derive` (lead-77 territory), so it is documented here, not hidden. The tests compare counts
  and the final dump only.
- The "files documents reference first" tier uses link resolutions' target files, which exist only for path links:
  documents that merely mention a symbol do not seed it; those source files fall into the sorted batches.

## Why
- Documents run after the knowledge contents, not before: a first try ran the documents pass on the bare file list (the
  card's "streamed file list" stage) and the final dump differed from a cold run (lineage signals read contents; on-demand
  extraction wrote content rows the cold run does not). The test `TestProgressiveColdPublishesInStagesAndEndsLikeACold`
  pins the invariant: after every tier the index dumps like a single-publish cold run.
- Titles from "the first 4 KB of each file" were not built: a truncated extraction would write a content row at the
  adapter's current version that contradicts the full one, and nothing re-extracts it. Knowledge files are small and
  parse in batches that publish live, so the list is useful as soon as the documents pass ends.
- Tier L1/L2 run in full, not dirty: symbol arrival changes link resolutions of documents the dirty set (files) does not
  name. Correct over fast; the batch size keeps the tier count small.

## Revisit if
- A tier's full L1/L2 dominates on big repositories (measured about 7 s per tier on the small fixture under load): derive
  the changed documents only, once engines declare symbol reads.
- The first stage misses 3 s on telltale: the documents pass needs the contents first; split lineage from titles.
