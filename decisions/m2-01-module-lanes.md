### m2-01-module-lanes · 2026-11-13 · M2 · Lanes are typed per module (GitLane, ReconcileLane)
Context: §8.5 defines lanes P0-P4, but PlumbCore has no lane type and m2-01 may not edit PlumbCore; PlumbWatch does not depend on PlumbGit.
Decision: PlumbGit/Core has `GitLane` (p0-p3) for `GitRunOptions.lane`; PlumbWatch/Core has `ReconcileLane` (p1, p2) for `ReconcileJob.lane`. Raw values are the lane numbers, so mapping to a future shared type is `init(rawValue:)`.
Why: Keeps the wiring task inside its scope and the two modules independent; distinct names avoid ambiguity where both are imported.
Revisit if: WorkScheduler (a later milestone) adds a shared lane type to PlumbCore; replace both with it.
