# m3b-04: merge commits on the default chain

Context: the engine needs each chain commit's changes against its first parent, so a merge contributes exactly what it brought into the default branch.

Decision: no extra input. decisions/m2-go-09-history-port.md keeps `--diff-merges=first-parent`, so the history walker's file list for a merge already IS `Diff(parent1, merge)`. The engine treats a merge like any commit and checks only `Parents[0]` against the previous chain commit. A doc first added on a merged side branch is born at the merge commit (its first appearance on the first-parent chain), as §9.1.1 says.

Why: the walker already produces the right diff; asking the caller for a second diff would duplicate it.

Revisit if: the walker stops using first-parent diffs for merges; then the caller must supply `Diff(parent1, merge)` for merge commits.
