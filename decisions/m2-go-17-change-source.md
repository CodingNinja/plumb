# m2-go-17: ChangeSource design choices

Context: S28 ChangeSource composes the m0b-04 backend, the m2-go-15 planner, the m2-go-13 polling source and the trigger table.

Decisions:
- Checkpoint() returns the last event id whose events have all become delivered jobs (planner idle), not the stream's raw last id. The raw id runs ahead of events the planner still debounces; persisting it could lose them on a crash. Cost: a restart may replay a few already-handled events (harmless, jobs are idempotent). Volumes come from the stream's Resume, in stream-root order (target roots after EvalSymlinks and dedupe, then the common dir if outside them), so a checkpoint round-trips only with the same target.
- Jobs name the EvalSymlinks-resolved roots (FSEvents reports real paths). A Worktree therefore may differ from Target.Roots when a root is symlinked.
- Polling fallback returns the volumes.PollingSource subscription itself (network volume, backend unavailable, backend Watch error). No retry of the native backend later.
- Offline volume (volumes.Availability, injectable): no stream, no jobs; a Mount trigger on a volume that is back starts the stream and answers with the mount fast reconcile. Other triggers are ignored while offline.
- Planner rename hints (Output.Renames) are dropped: change.Subscription has no channel for them. Revisit when lineage consumes them.
- Backpressure: the loop blocks on a full job buffer (64), which stalls reading the stream; the batcher then collapses to MustScanSubDirs (m0b-04) instead of growing.

Revisit if: the indexer wants rename hints, or checkpoint lag from long storms matters.
