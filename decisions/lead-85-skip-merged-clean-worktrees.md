# lead-85: skip merged, clean worktrees

Context: on the PO's repo ~/www/telltale (73 worktrees, 127 branches) the index held 152 snapshots (79 branch, 73 worktree). m3b-14 always tracks a branch checked out in a linked worktree, so 72 branches had a branch snapshot only because of a worktree, and 69 of those are merged into the default with a clean worktree (finished agent worktrees): two snapshots each that only show old copies of master.

Decision (PO, 2026-11-27, "Skip merged, clean worktrees"):
- A worktree is skipped when it is not the main worktree, not the opened worktree (facts.WorktreeRoot), its HEAD is an ancestor of the default tip (`merge-base --is-ancestor`, cached per sync, one per worktree) and it is clean. The default branch and the default snapshot are never touched.
- Clean means: no `status` entry that is tracked or unmerged (modified, staged, deleted, mode change, conflict), and no untracked file that classifies as knowledge. Untracked files that are not knowledge (build output, logs) do not count: they show in no scope and finished agent worktrees are full of them. An untracked knowledge file means "not clean".
- A skipped worktree keeps a lightweight snapshot row: state `evicted`, tip = HEAD, merged_into_default true, ahead 0, merge base = HEAD, no overlay rows, documents or facts. Evicted rows are already ignored by the pipeline, findings and scope readers. A worktree that had a snapshot is retired through the existing eviction (rows, documents, facts cascade) before the row is written. `NotYetInMain` ignores evicted rows.
- The branch of a skipped worktree gets no snapshot either (engines/snapshots `Branch.WorktreeSkipped`), not even as "recently merged"; a pinned branch is still tracked.
- Re-evaluated on every full sync (refs, HEAD and `worktrees/*/HEAD` changes are already watched) and on every scoped file job of that worktree: a new commit not in the default, or an uncommitted change that counts, turns the worktree back into a ready snapshot (rows rebuilt) and, in the same sync, its branch snapshot back.
- Other branch rules stay: knowledge commits in 14 days, cap 8, pins, recently merged 7 days.

Why: those snapshots cost index work and menu noise for no information. Measured on telltale after the change: 13 branch + 7 ready worktree snapshots (was 79 + 73), 66 lightweight rows.

Revisit if: the app needs a distinct protocol state on `scopes.list` rows (see handoff Needs), or finished worktrees should come back for a short while after they merge.
