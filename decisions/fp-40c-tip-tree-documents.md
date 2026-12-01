# fp-40c: documents and findings come from the tip tree first; the history is a backfill

Date: 2026-11-30. Ticket fp-40c (ix-04, design/plans/indexing-scale.md step 4; the b2-08 gap).

## Decision

A cold progressive index no longer waits for the history walk before it shows real documents and findings.

1. **Tip stage.** The git ingest writes only the default tip's commit and snapshot (`IngestTip`). The default
   snapshot's knowledge contents are read, then `docs.Pass.RunTip` writes the documents from the tip tree, treating
   the tip commit as a shallow boundary (indexing-limits.md §7: "before the outline lands, the edge acts as a shallow
   boundary"). Every document is a `d_` document whose origin is the tip, exactly what a shallow clone at that commit
   would get. The other files, links, L1 and L2 of the default snapshot then publish. Nothing here reads history.
2. **History backfill.** The history walk and everything that needs it (the snapshots sync and other snapshots,
   the documents' real origins, lineage, the timeline, and the plan of the symbol tiers) is the first tier of the
   plan (`tier.history`), so the daemon runs it as its own background job (P3, like the symbol tiers) through
   `IndexSymbols`. It can be cancelled; a cancelled or failed backfill leaves the history tier pending and every
   run until it lands is a full one (`run.go`: `historyPending` forces `needFull`), which starts it again.
3. **An index that has read history before** walks only what is new, inline, as before.

## Ids are provisional until the backfill lands, then re-attached, never lost

A tip-time `d_` id names the tip commit as the origin. After the backfill the documents pass recomputes from the
whole history and a document's id becomes the commit that really added it (a document the tip itself added keeps its
id). Rows are swapped in place (same path, same place in the list). Anything the ledger recorded against a
tip-time id (an anchor captured by a judgment writer) is re-attached to the real id by the re-attachment pass in
the backfill's L2 step: the content is the same, so the **exact** step matches it, and `Ledger.Resolve(tipID)`
returns the real id. `TestProgressiveTipTreePublishesBeforeHistory` (2,000 synthetic commits) proves both halves.

**Reason recorded today:** `history_rewrite`. `engines/reattach.reason()` returns `unshallow` only when the
repository's facts say it was shallow, and a normal clone indexed tip-first is not. The honest reason is "the
history was read later" (`history_deepened`), which needs a fact and a reason in `engines/reattach` and
`indexer/reattach`; that is outside this ticket and was asked of the conductor.

## What the user sees

The activity record reports the stages in the order they now run: files, documents, checking, then history (after
the first findings, as the backfill). The words are the daemon's (`daemon/activity_copy.go`); the copy for the
history stage when it runs after checking should read "Reading earlier history…" (asked of the conductor: out of
scope here).

## Not in scope

The walker's stop condition and edge (fp-40d), the knowledge outline (fp-40e), Swift.
