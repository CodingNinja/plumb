# m3b-10: links pass choices the spec leaves open

## Context
APP_DESIGN §10.5 gives the resolution order; §10.2 says findings are full for the default snapshot and the active
worktree and incremental for other overlays; m3b-06 stores resolutions per (snapshot, content) and holds nothing
inherited from a base. The card lists `Deps{Overlays, Content, Docs, Resolutions writer, Ignore, Default, Logger}`.

## Decision
- **Scope** is a value: `Full()` (every effective document; the caller picks it for the default snapshot and the
  active worktree, so the pass needs no notion of "active"), `Overlay()` (the overlay's own documents plus documents
  linking to one of its own paths, tombstones included; on a non-overlay it is Full) and `Paths(p...)` (reverse
  invalidation: documents at those paths plus their inbound sources, nothing else).
- **Inbound sources** are looked up with `InboundSources` in the snapshot and in its base (an overlay stores only the
  resolutions it wrote, so the base's rows are where unchanged documents' links are), and kept only when the content is a
  document of the snapshot's effective files.
- **Resolutions is a writer and a reader** (`store.LinkResolutionWriter` + `LinkResolutionReader`): the pass skips
  contents whose rows are unchanged (a rerun writes no feed rows), and `Full`/`Overlay` remove rows of contents the
  snapshot no longer shows. `Paths` never sweeps.
- **A content without a stored row yet** (`ErrNotFound` from `Links`) is skipped; the content pass's next write brings it
  back here.
- **Tree oracle** = the effective files, in memory: path -> {availability, content, knowledge}, directory set, first path
  per content. Case-fold, base-name and stem indexes are built on first use. Documents, anchors, symbols, facts and
  rename successors are looked up lazily and cached; a failed lookup fails the batch before anything is written.
  Overlay documents come from the overlay's own `snapshot_documents` rows for its own paths and from the base's for the
  rest.
- **Anchored documents**: a target is checked for its anchor only when its content is stored and has at least one
  heading anchor; a document with no heading reads as not anchored (no `missing_anchor` guess).
- **ignored_target**: `snapshot_files.ignored_untracked` rows are the on-disk, git-ignored files; they are not tree
  files. For a worktree snapshot, `Deps.Ignore` (optional) re-asks git in batches of 500 whether they still are ignored;
  those that are not join the tree as present files. Nothing is read from the disk.
- **Symbol keys** are `contract.SymbolKey(path of the content in this snapshot, qualified name, hash, overloaded)`;
  a symbol of a content the snapshot does not show is ignored.
- **Facts**: `script:*`, `make:*`, `just:*` and `package_manager` (npm, pnpm, yarn, bun; several different ones give
  no verdict). An overlay without facts of its own uses its base's.
- **Wikilink destination** is cut from `Raw` (`[[Page#Heading|alias]]` is Page): the store keeps no destination.
- **One content, one path**: resolutions are per content, so a blob at several paths is resolved from its first
  (smallest) path; only a pure `#fragment` link depends on it, since `target_path` is already repo-relative.

## Why
Keeps the pass free of git and SQL (S27), bounded (units of 500 contents, S10) and exact about what a change touches.

## Revisit if
The reader should show an overlay's inherited resolutions (then the pass need not write unchanged base documents), or
the `InboundSources` scan of a large snapshot gets slow (m3b-06 lists the migration).
