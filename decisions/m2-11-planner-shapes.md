# m2-11: planner output shapes

Context: `ReconcileJob.Kind` (m2-01) has no deep reconcile and no rename hint; ordinary file events need a job kind.
Decision: (1) Debounced ordinary events emit `.subtree(paths:)` (P1) with the changed paths; dropped flags emit it immediately. (2) Rename hints are returned beside jobs in `PlannerOutput.renameHints`. (3) The daily trigger maps to `ReconcilePlan.deep(lane: .p2)`, a plan type local to Planner/; fast/launch-impossible/periodic/wake/mount map to `.job(fast, p2)`. (4) A debounce window is capped at `maxDebounce` (2 s) so continuous activity still flushes. (5) Time is a `now` argument plus `nextDeadline`; the owner schedules.
Why: no Core change allowed in this task; a pure value-type state machine is testable with a manual clock.
Revisit if: the indexer wants `Kind.deep`/`Kind.rename` in Core (then m2-01 contract changes).
