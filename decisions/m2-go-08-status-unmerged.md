### m2-go-08-status-unmerged · 2026-11-25 · M2-go · unmerged status entries keep only the path and worktree mode
Context: `repo.StatusEntry` has one HEAD side and one index side; a `u` record has three stages and an XY like UU, which `repo.ChangeStatus` cannot express.
Decision: `u` records become `Kind: StatusUnmerged` with Path and FileMode only; Staged, Unstaged, HeadBlob and IndexBlob stay zero. Callers that need the sides read IndexLister, which lists stages 1 to 3 of the path. A `?` record for a nested repository or directory loses its trailing slash.
Why: inventing a mapping from three stages to two sides would mislead; the index listing is the exact source.
Revisit if: a consumer needs the conflict kind (UU, AA, DU...) in the status entry.
