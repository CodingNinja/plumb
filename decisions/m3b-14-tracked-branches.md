# m3b-14: tracked-branch selection rules

Context: §10.2 says branches with knowledge-touching commits in 14 days are auto-tracked (cap 8), pins are manual, merged branches stay "recently merged" 7 days. The entropy-small fixture's feature/can-decoder tip is 45 days before as_of, yet expectations name a branch snapshot for it; it is checked out in a linked worktree.

Decision:
- A branch checked out in a linked worktree is always tracked (reason worktree), outside the 14-day window and the cap. Pinned always tracked (reason pinned, wins over worktree and merged).
- Both windows are inclusive: a commit exactly 14 days before as_of is auto-tracked; a merge exactly 7 days before as_of is still recently merged. One second older is out.
- The cap of 8 applies to auto branches only (newest first, ties by ref); pins, worktree and recently merged do not count against it.
- Merged branches are never auto; they are tracked only as recently_merged inside 7 days, then retire unless pinned or in a worktree.
- Output order: pinned, worktree, recently_merged, auto; newest first inside each, ties by ref.

Why: the snapshot a user is actively working in must never vanish by age; deterministic order keeps the plan stable.

Revisit if: the spec changes the cap to include pins, or a worktree should only count when it has uncommitted changes.
