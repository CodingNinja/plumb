# m3b-23: how the indexer pipeline plans and runs a job

## Context

The pipeline (`backend/internal/indexer/pipeline`) chains the M3b passes for one repository and maps each
`change.JobKind` to steps (§8.6, §10.1, §10.2; AM1 S26, S28, S31). Several choices were left to the task.

## Decisions

1. **Steps per kind.** fast/subtree/storm: scoped `snapshots.Sync` of the named worktree, content of that worktree's
   snapshot (only new oids are extracted; the pass dedupes before reading), docs, links of that snapshot. No
   gitingest, no generated detection, no reattach (they read only the default snapshot, which a status job cannot
   change). git_metadata/snapshot_switch and deep/relocate/replay_impossible: every step; `Cold` is a deep job.
   git_metadata and snapshot_switch therefore also rerun generated detection and reattach, because a rewrite or a
   moved default branch is exactly when the default snapshot changes.
2. **Links scopes.** `links.Full()` for the default snapshot, the active worktree and any full (base-less) snapshot;
   `links.Overlay()` for every other overlay. A fast job's paths are *not* used as `links.Paths(...)`: that scope
   does not sweep the resolutions of contents the snapshot no longer shows (an edited README kept its old
   content's rows), so the result differed from a cold run. Overlay and Full sweep.
3. **Worktree matching.** Jobs name symlink-resolved roots (changesource); snapshots are keyed by the path
   `git worktree list` reports, which for a linked worktree is whatever git recorded (on macOS `/var/...` against
   `/private/var/...`). The pipeline maps a job's root to the source's worktree entry by comparing resolved paths
   before the scoped sync. A root that names no worktree widens the job to every worktree (logged).
4. **Versions (S26).** `Job.Versions = {Engine: EngineVersion, Adapters: Selector.Versions()}`. No pass declares
   its own version yet, so `EngineVersion` (1) stands for the whole derived output of the pipeline's passes. A job
   planned under other versions runs as a deep job: a version change can alter rows of every snapshot.
   `core.RepoPath` marshals as text, so `Job` round-trips through `encoding/json/v2` directly.
5. **Serialised runs per repository.** One mutex per `Pipeline` (that is, per repository) keeps one run's steps
   from interleaving with another's. It is not process-wide: different repositories run in parallel and the
   store lanes still serialise the writes (S31).
6. **Reattach skip rule.** L2 is skipped, logged and counted (`ReattachSkipped`) when the repository has no ledger
   row (its org is needed for the alias unit) or the ledger holds no anchor for it.
7. **`documents.adapter_id`.** `docs.Deps.AdapterFor` uses `Selector.Select(path, nil)`; a knowledge path no adapter
   claims by path alone is recorded as `markdown`, the adapter all knowledge extensions fall back to.
8. **Index swap.** The stores and passes are built over `IndexFile.DB()` on the first run and rebuilt when a rebuild
   swapped the database (the docs pass then recomputes once); a stale (other-epoch) index fails with
   `ErrStaleIndex` instead of writing.
9. **m3env `WithLedger`.** With it the repository is registered through `registry.Add` (fresh UUIDv7, local owner);
   without it the repository lives only in its index and `Options.RepoID` may pin the id so that two environments
   over the same folder dump identically (the "equals a cold run" checks).

## Revisit if

- links.Paths learns to sweep (then a fast job could use it on non-active worktrees to save work).
- A pass gets its own version (then `Versions.Engine` becomes a map, and only the affected passes rerun).
- reposource or snapshots normalise worktree paths themselves (then decision 3 can go).
- The daemon's WorkQueue needs cross-repository ordering beyond the per-repository mutex.
