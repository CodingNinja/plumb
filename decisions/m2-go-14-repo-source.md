### m2-go-14-repo-source · 2026-11-25 · M2-go · choices in the local RepoSource
Context: `reposource.Open` composes the facts, object, history and topology packages behind `repo.Source` (S27).
Decision:
- `Open` returns `repo.Source`; the value also implements `io.Closer` (Close ends the cat-file sessions). The reader uses `context.WithoutCancel(ctx)` so a short Open context does not kill it; Close governs.
- Gate: `facts.PartialClone`, else (only when a promisor remote exists) `objects.GateRequired` from `discovery.RunLazyFetchProbe(Executable)`. The probe runs at Open, only for such repositories.
- `Commits`: no tips = `ColdWalk`; tips = `Incremental(tips, exclude)`. `FirstParent` is a streaming filter (one pending id per chain) because the walker has no first-parent mode; it is exact when git prints children before parents, which holds unless commit dates are skewed. `MaxCount` ends the walk early.
- `Diff` with a zero base uses the empty tree of the repository's hash.
- `ReadFile`: only worktrees of this repository (cached list, one `worktree list` on a miss, else `ErrUnknownWorktree`); order is offline volume, `os.OpenRoot`, `Lstat`, placeholder check (metadata), then open. Absent file: in a sparse repository one `ls-tree HEAD -- :(literal)path` decides `not_checked_out`; otherwise an error wrapping `fs.ErrNotExist`. Reads are capped at `MaxFileSize` (64 MiB, the runner's own output cap) with `ErrFileTooLarge`.
- `Refs` and `Worktrees` come from small slices (refs count); the iterator streams them to the caller.
Why: keeps S10 (no whole history or tree buffered) and S27 (one reader; no path opened outside an `os.Root`).
Revisit if: the walker gains a first-parent mode (drop the filter), or files over 64 MiB must be indexed.
