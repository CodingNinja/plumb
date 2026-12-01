# b2-04: no lane priority for user writes

## Context
The brief suspected that the PO's writes (finding setState / ack, judgments) wait behind indexer batches because the
writer lane is FIFO with up to 500 units per transaction, while §8 lists P0 interactive above P2 bulk. Part B (lane
priority) was to be built only if user writes waited noticeably (> ~200 ms over idle).

## Decision
Lane priority not built. `infra.Lane` unchanged.

## Why
- One lane per database file. All user writes go to ledger.sqlite (`JudgmentStore.UpdateJudgments`); the indexer's
  bulk writes go to index.sqlite and cache.sqlite. The ledger lane carries no bulk batches, so a P0 write is never
  queued behind P2 work there. §8's P0-P4 lanes are scheduling classes for indexer work (WorkScheduler), and keeping
  user writes in their own database already gives them the P0 behaviour.
- Measured through the protocol (handoffs/b2-04.md): annotate p50 70 ms / max 248 ms while the telltale index lane
  was saturated, against 63-65 ms on an idle-ish fixture; setState 59-65 ms p50. Extra wait under load is about 5-10 ms.
- The fixed ~50 ms per write is the lane's batching window, which a priority queue would not remove.

## Revisit if
- A user write path starts writing index.sqlite or cache.sqlite (then it shares a lane with bulk batches).
- The ledger gains bulk writers (for example an import or a large backfill of judgments).
- The ~50 ms window matters for feel: shorten the ledger lane's window (1-2 ms) or commit at once when the lane is
  idle; the §8.5 "50 ms" is an upper bound, so this needs no spec change.
