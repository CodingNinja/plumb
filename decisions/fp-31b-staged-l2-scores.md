# fp-31b: staged L2 scores, one engine at a time (audit B17, b2-36)

Follows decisions/b2-46-settled.md, which staged the findings family but left a gap: "Per-document scores
(doc_scores, lifecycle and authority columns) are still reset by BeginL2 and rewritten by their engines in
committed chunks". This closes it.

## Decisions
1. **The runner starts an L2 pass with `ScoreTx.PrepareL2`, not `BeginL2`.** PrepareL2 deletes the doc_scores rows of
   documents the snapshot lost, adds default rows for new ones, moves `as_of` on every row and writes the meta rows
   and the `scores/l2` feed row. It resets nothing. `BeginL2` keeps its contract (reset everything) for callers that
   want a clean slate; the runner no longer uses it.
2. **Each L2 engine's score writes are staged in memory (`scoreStage`, derive/runner.go) and swapped in one
   transaction when the engine returns nil** (`store.AtomicScoreWriter.UpdateAtomic`; the SQLite store reuses the
   atomic batcher of b2-46). The swap first calls `ScoreTx.ResetL2Columns` with the engine's spec `Writes` that are
   among `store.L2ScoreColumns`, then replays the engine's writes in order. On success the end state is the same as
   before (reset, then write); a reader never sees a half-written engine. Reads during the engine go to the store
   (previous values); no engine reads back its own score writes.
3. **A failed or cancelled engine swaps nothing**: its columns keep the previous pass's values, and what it put in
   the finding stage is dropped (`findingStage.mark/restore`), so the findings swap at the end of the pass keeps
   that engine's previous findings too. The failure is reported as before (`Report.Failed` with Isolate, the run's
   error without) and reaches the activity record through the pipeline's existing engine-failure path.
4. **Per engine, not per pass.** Later L2 engines read earlier engines' scores (authority reads freshness and
   validity), so holding a whole pass in memory would need the stage to serve every score read. Per engine, the
   store already has every earlier engine's output, and memory is bounded by one engine's output (no table copy).
5. **Columns no L2 engine of the catalogue writes** (`Runner.l2Unowned`) are reset in the PrepareL2 Update, so a
   check that is turned off or removed does not leave a value nobody computes any more.
6. **An engine that finished is swapped even if the run is cancelled meanwhile** (`context.WithoutCancel` for the
   swap): before, its writes were already committed when it returned; the next engine sees the cancel.

## Spec deltas / limits
- L2 graph rows (Graph.ReplaceRuleRows of L2 rules) are not staged: each is already one atomic replace per rule.
- An engine that calls BeginL2, PrepareL2 or ResetL2Columns from inside the pass gets an error (they are the
  runner's).
