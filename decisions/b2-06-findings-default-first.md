# b2-06: findings, default snapshot first

Spec delta (design/APP_DESIGN.md §8.6 S7 says one publish after every step; not edited, PO asked for this).

- The pipeline derives one snapshot at a time (L1, then L2) and publishes (generation bump) as each finishes
  (`deriveAndPublish`, indexer/pipeline/derive.go). Order: the default snapshot, the active worktree, then the rest.
  Before: L1 over all snapshots, reattach, L2 over all, one publish.
- Scale: the default and the active worktree publish at once; the others publish at most once per
  `batchPublishEvery` (1 s), the last always. 150 worktrees cost a handful of publishes, not 150; a publish is one
  generation bump, nothing is re-published.
- Read consistency (lead-backlog "L2 read consistency"): a publish happens only after a snapshot's whole L2 unit
  committed, and the next snapshot's rewrite touches only its own rows (rows are keyed by snapshot), so a reader who
  refetches on a bump never sees a half-rewritten snapshot the publish announces. Readers that poll a snapshot
  that is being re-derived still can; true swap-on-publish needs store support and is NOT built.
- Failure: a failure part-way leaves the earlier snapshots published (each is complete), the run fails and
  `needFull` is set, so the next run derives everything in full (incremental = cold holds). Before, a failed run
  published nothing.
- `notComputed` (columns a failed engine did not compute) now accumulates as snapshots are derived: a snapshot's L2
  skips the engines that read columns missing in it or in an earlier snapshot (before: in any snapshot).
- Reattach and the ledger snapshot now run once, after the first snapshot's L1 (before: after all L1). Reattach
  reads documents and contents only, not derive output.
- Counter `Publishes` and the generation now count one per published snapshot: tests that assumed one publish per
  cold run were changed to "at least N, equal to the generation".
