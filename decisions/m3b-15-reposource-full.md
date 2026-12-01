### m3b-15-reposource-full · 2026-11-25 · M3b · choices in reposource.OpenFull
Context: `repo.Full` (core/repo full.go) needs ancestry and ignore answers from the local RepoSource (S27).
Decision:
- `OpenFull` wraps `Open`: the result is a `full` value that embeds the local source and adds MergeBase, IsAncestor, AheadBehind (through `topology.MergeChecker`) and Ignored. `Open` and the existing files are unchanged.
- `Close` on `full` closes every ignore oracle, then the local source. It is idempotent. Later calls fail with `ErrClosed`.
- One `topology.IgnoreOracle` per worktree, created on first use. Ignored refuses a path that is not a worktree of this repository (`ErrUnknownWorktree`). Invalidate stays the caller's job.
- AheadBehind(base, tip): `LeftRight(tip, base)` gives ahead on the left and behind on the right, so the counts are swapped to match `rev-list --left-right base...tip`.
- `--is-ancestor` exit 1 is a false answer, not an error (handled in topology).
Why: keeps the S27 single reader and leaves `Open` untouched, so the wrapper is the only new surface.
Revisit if: a caller needs `Invalidate` through the Full interface, or oracles must be shared across worktrees.
