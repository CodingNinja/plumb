# m3b-25: reposource Facts are read fresh on every call

Context: `reposource.Open` read the repository facts once and `Facts` returned that copy. After `git fetch --unshallow`
the pipeline's ingest still saw `Shallow: true`, so the index row, the docs pass (which recomputes document uids only
when the shallow flag flips) and the re-attachment pass never noticed the unshallow. TestM3bHistoryRewrites/
shallowThenUnshallow showed it: the live uid of docs/field-test-log.md stayed the boundary id and no alias was written.

Decision: `Facts` re-reads the facts with the facts reader on every call. If a later read fails (not a cancelled
context) the last facts seen are returned and a warning is logged. The walker, lister and differ keep the facts read
by Open (they use only the worktree root, partial-clone flag and default ref).

Why: the Source is long-lived; the facts that can change under it (shallow, default ref) are exactly what the ingest
compares between runs. One `git` read per ingest is negligible.

Revisit if: the walker or lister must follow a changed default ref or partial-clone state; then rebuild them in Facts.
