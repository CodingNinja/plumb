# m8a-04: knowledge.search and the search projector

## Context
knowledge.search reads the content-addressed SearchIndex (m8a-02); which hits a snapshot may see is the caller's job (S2).

## Decision
- indexer/searchproj.CatchUp(ctx, *Deps, docs) returns Progress{Projected, Remaining, Skipped, Elapsed} (the card's
  (projected, remaining) plus skipped and elapsed, so the clock is used). Bounds per call: MaxContents=200,
  MaxBytes=8 MiB (the first content is always read). A per-repository single flight is a capacity-1 channel keyed by
  repo id; a waiter leaves when its context ends, and finds nothing left to project after the first call.
- Blobs: FromSource reads the object, else (worktree/folder snapshots) the worktree file; bytes whose length differs
  from the stored content's ByteSize are skipped (an edited file the next reconcile has not stored yet).
- The index handle (recindex.Index) does not implement store.SearchIndex, so searchIndexOf tries kit.As on Index()
  first, then falls back to recindex.NewSearch(IndexFile().DB()) via the runtime's IndexFile accessor. When a later
  task makes the index handle a SearchIndex, the fallback becomes dead code and can go.
- Visibility: key (oid, path) in the snapshot's documents; the projection holds one path per content oid, so a hit
  whose oid is in the snapshot at another path is kept and reported at the snapshot's path. Known limit: path_prefix
  filters on the projected path.
- Remaining > 0 after the bounded call: answered with what is projected and logged (KnowledgeIndexInfo has no field).

## Revisit if
The projector moves to the change feed (M8), or identical files at several paths need per-path search.
