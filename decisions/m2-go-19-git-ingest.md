# m2-go-19: git ingest design choices

## Context
Ingest fills the index through repo.Source and store.IndexWriter only. The card names `Ingest(ctx, repoID, source, writer, deps)`; the writer has no read side, but an incremental walk needs the old tips.

## Decision
- `gitingest.New(repoID, source, writer, Deps)` returns an `*Ingester` with `Ingest`, `SnapshotAtCommit`, `RecordCheckpoint`, `UpdateRootPath` and `Counters` (HistoryWalks, CommitsWritten). Methods are serialised by a mutex.
- Old tips come from the Ingester's memory of its last successful run, else from the optional `Deps.Reader` (stored refs). Refs are written AFTER the history they point to, so a stored ref is always a "last walked oid"; an interrupted run re-walks from the older refs (idempotent).
- Unchanged tips start no walk. Changed tips: `Commits(new ^old)`, then `Commits(old ^new)` flags unreachable commits. If the old tips can no longer be walked (objects collected) a warning is logged and nothing is flagged; the periodic sweep decides.
- Cold walk: default ref first-parent, then all tips, skipping oids already written (a seen set).
- Availability: ReadFile (disk) is asked only for sparse repos and iCloud/cloud-files volumes; ReadBlob only in partial clones (it is presence-gated, so no fetch). Other repositories cost no per-file reads. A missing disk file (ErrNotExist) falls back to the tree.
- Gitlinks and directories get no snapshot row. Language and adapter stay empty (M3). The classifier is SCAFFOLD(M3).
- Default snapshot: the repository's DefaultRef (full ref name), else the main worktree's branch; none if neither.

## Why
Keeps the writer interface unchanged, makes restarts cheap, and keeps "no re-index" assertable.

## Revisit if
M3 adapters arrive (classifier), the WorkQueue (S26) takes over serialisation, or per-commit Diff is too slow on huge repos (424 commits take about 9 s here; a batched diff-tree --stdin in Source would fix it).
