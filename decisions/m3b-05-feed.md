# m3b-05: change-feed records of the document store

## Context
S4: every authoritative write appends feed rows in its unit. The card names three kinds.

## Decision
- `document`: entity id the uid, view `primary`, hash = sha256 over the document row, its paths and its revisions (not
  its burst). Upserted by ReplaceDocuments (one per document) and by PutRevisions (one per document touched in a unit,
  because revisions have no feed rows of their own); deleted when ReplaceDocuments drops a document.
- `snapshot_document`: entity id the uid, view the snapshot's feed view (`primary` for the default snapshot and the
  folder snapshot, else `branch:<ref>`, `worktree:<path>`, `commit:<oid>`). Hash over the stored row (path, content, status,
  last changed commit, intent and lifecycle columns, divergence). Deleted for each membership that disappears, including
  when its document is deleted.
- `burst`: entity id the BurstID, view `primary`, hash over the burst row and its member keys. ReplaceBursts emits a
  delete for each stored burst whose id is not in the new set and an upsert for each new one; deleting a document
  re-emits the bursts it was in (a changed id is a delete plus an upsert, an empty burst a delete).
- No feed rows for first-seen times (a path git does not track is not an entity) or lineage edges (derived, rebuilt
  whole each run; consumers read them through `LineageEdges`).

## BurstID
`doc_bursts` has no stable natural key, and S8 keeps row ids out of the API. A burst is named by its smallest member
key, `<doc uid>@<commit oid>` (byte order). It is computed in SQL from the member revisions, so no column is added; it
changes only if that member leaves the burst.

## Other choices
- A DocumentPath needs a From commit: `document_paths` is STRICT and keys paths by `from_commit_id`, so a provisional
  document has no stored paths (its path is `origin_path` and its snapshot rows).
- The "delete what the set no longer has" step of ReplaceDocuments, ReplaceSnapshotDocuments and ReplaceLineageEdges
  runs in the unit of the last chunk, so a write of up to 500 rows stays all-or-nothing; a very large deletion is
  therefore one big unit.
- RevisionsWithContent scans `revisions` (no index on content_oid, and the schema is not in this task's scope).
- DivergenceCounts lists only non-default, non-evicted snapshots that have at least one added, modified or missing
  document.
- RenameSuccessor: the current (open-ended) path of the document that had the path closed by a rename, newest closing
  commit first; none if some document holds the path now.
- ReplaceBursts is not atomic across units for more than 500 members (the clearing step and the burst chunks are separate
  units then); a re-run completes it.

## Revisit if
Subscribers need revision-level feed rows, or the schema gains an index on revisions.content_oid.
