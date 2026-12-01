# m2-go-15: planner output shapes

Context: change.Job has no rename hint, and the card leaves job kinds for ordinary events and storm counting open.
Decision: (1) Debounced ordinary events emit `fast` (P1) per worktree with the changed paths (debounce 300 ms quiet, capped at 2 s from the first event). (2) Rename hints come beside jobs in `Output.Renames` (From = first event of the pair, To = second; both paths also stay in the fast job). (3) The storm counts events (the batcher already coalesces per path) in a sliding 2 s window; a storm job lists top-level directories, a file at the root is its own entry; one storm job per worktree. (4) EventIDsWrapped maps to replay_impossible; dropped events in the common dir map to a git_metadata job with no paths. (5) Trigger jobs are P2 and whole-repository. (6) The owner schedules: `Push`, `Poll`, `NextDeadline`; time comes from clock.Clock. (7) Ignore patterns support names, anchored prefixes and `**/name`; anything else is an error (git stays the oracle).
Why: matches the Swift m2-11 shapes, with change.Job as output.
Revisit if: the indexer wants rename hints as a job kind, or distinct-path counting for storms.
