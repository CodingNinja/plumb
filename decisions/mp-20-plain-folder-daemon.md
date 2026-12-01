# mp-20: plain folders end to end in the daemon

## Context

mp-19 made a folder that is not a git repository readable through `repo.Full`. The registry already accepts such a
folder (no common dir), but nothing downstream could index one: there is no default snapshot without a ref, the
documents pass needs a commit chain, readers find a document through its path rows (which need a commit), and every
reader asks `ReadBlob`, which a folder cannot answer.

## Decisions

1. **One snapshot: kind `folder`, default, no tip, no base.** Its rows are the folder's files as on disk, every one
   `untracked` (so the content pass reads and hashes the bytes: there is no object store). `snapshots.Builder.Sync`
   branches on `Facts.CommonDir == ""` and writes only this snapshot; the git path is unchanged. The store already had
   the kind (empty name, view id `primary`).
2. **Document identity is provisional (p_).** `docs.Pass.runFolder` builds the docid input with an empty chain and the
   folder's knowledge files as uncommitted additions, so ids come from `core.ProvisionalDocUID(repo, path,
   first_seen)`: stable across runs and restarts (the first sighting is stored), a new id when a file is moved (no
   history says it was moved; with git history the old document would be followed). Only what differs from the last
   run is written.
3. **`ReadBlob` for a folder is answered in the daemon, not in `reposource/plain`.** `folderSource` finds the file
   holding the content oid (`IndexReader.HomeFiles`), reads it, and returns the bytes only if they still hash to the
   oid. Every reader (render, source, findings, links diff, derive) then works unchanged; a file edited since it was
   indexed is `blob_unavailable` until the next job, as a blob a repository lost would be. An empty worktree name (the
   folder snapshot's key) means the folder.
4. **Path rows for provisional documents are supplied by the reader.** The store gives a path row only to a path a
   commit added, so a p_ document had none and every service that finds a document through `rec.Paths` answered
   not_found (also for an untracked file of a git worktree scope, a latent bug). `withProvisionalPaths` wraps the
   document reader the services get: a p_ document with no rows has one path, where it began.
5. **History answers empty.** `timeline.list` has no working-tree entry for a folder snapshot, no commits;
   `documents.history` has no revisions; `documents.sectionDiff` answers an empty diff (head commit `worktree`).
   None is an error. The reason is `timeline.ReasonNeedsGit` ("needs_git"): the result schemas have no field for a
   reason, so adding one (for example `history_unavailable` on `_meta`) is a spec change for the PO; until then a
   client reads it from the repository's snapshot kind. The onboarding notice stays with M7c.
6. **Case folding** for the folder's ignore rules is detected from the volume (the folder under its name with the
   case swapped is the same file), since a folder has no `core.ignorecase`.
7. **Plain folder ids in links:** `links.baseOf` treats a folder snapshot as a full one (its empty name also sorts below
   every list cursor, so the by-kind listing cannot find it).

## Why

Smallest change that makes the existing indexer, services and live watcher work on a folder through the interfaces
that exist: one new snapshot shape, one new identity path, two small adapters in the daemon, no migration
(`git_common_dir` is already nullable) and no second read path.

## Revisit if

- Moved files in a folder should keep their document: add a content-hash pairing against the previous run's rows.
- A folder is large enough that `HomeFiles` per `ReadBlob` shows up in a profile (M12): cache oid to path.
- The PO adds a reason field to the history results (decision 5).
- Users without git installed need plain folders: `Register` and `openSource` read git facts first.
