# m3b-06: overlay reads, eviction and link resolutions

## Context
The links pass needs the effective file list of an overlay snapshot (to build its in-memory tree oracle), a way to
evict snapshots, and a place to store per-snapshot link resolutions with reverse-invalidation lookups. The card forbids
a schema change and `IndexTx` is outside this task's scope.

## Decision
- New interfaces in `store/overlays.go`: `OverlayWriter/OverlayTx` (`DeleteSnapshot`, `TouchSnapshot`) are a separate
  writer on the same lane, not methods added to `IndexTx`. `Overlays.Update` and `LinkResolutions.Update` are two types
  because Go has one `Update` per type.
- `EffectiveFiles` is one `SELECT ... UNION ALL SELECT ... NOT EXISTS ... ORDER BY path` over depth 1; tombstones are
  excluded from both arms (a tombstone still hides the base row through the NOT EXISTS). A base that has its own base
  fails with `ErrOverlayDepth`.
- `DeleteSnapshot` relies on the foreign-key cascades (files, documents, resolutions, facts). It refuses a snapshot
  that another snapshot overlays (`ErrSnapshotInUse`), emits `snapshot` delete, and a `facts` delete if facts existed.
  `TouchSnapshot` writes no feed row (LRU bookkeeping, not a change a view shows).
- A link's `link_id` is found from its ordinal as the rank in id order (m3b-03). `ReplaceResolutions` reads the content's
  link ids once per step, so a content costs one scan, not one per link.
- Feed: `link_resolutions`, entity id the content oid, view the snapshot's view, hash of the ordinal-ordered rows;
  an empty replace and `DeleteResolutions` emit a delete.
- `InboundSources` = contents with resolutions in the snapshot whose link `target_path` is the path (links_target), or
  whose resolution `target_file_path` is the path (a scan of the snapshot's resolutions: no index exists and none may be
  added). It matches the raw target; relative targets are found through the resolution's target file.
- `Resolutions` seeks by (oid, link id) with the cursor link found once, and counts ordinals only for the page's rows.
- List methods all take a Page (S10), including `ResolutionsFor` and `InboundSources`, which the card listed without one.
- An overlay holds only the resolutions written for it; nothing is inherited from its base in the reader.

## Why
Seams first: callers see domain types and one interface per concern; no SQL leaves the package.

## Revisit if
The links pass needs resolutions inherited from the base for unchanged contents (then add an effective view), or
`InboundSources` scans become slow on a large snapshot (then a forward migration adding an index on
`link_resolutions(target_file_path)`).
