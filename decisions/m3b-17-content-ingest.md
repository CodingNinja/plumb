# m3b-17: content pass decisions

## Context
The content pass reads effective files, selects an adapter, extracts and writes contents. Several points in the card
left room.

## Decisions
1. **Facts are rebuilt by extracting again.** Facts are stored per snapshot (`ReplaceFacts`), not per content, so a
   rerun that extracted nothing would wipe them. Files of adapters that produce facts are therefore extracted again
   on every run (content row not written), and the snapshot's facts are replaced only when they differ from what is
   stored. `FactSelector.ProducesFacts(id)` (optional, on the Selector) says which adapters those are; without it
   every adapter counts, which is correct but slow. m3b-24 must implement it on the registry selector.
2. **Pre-read dedupe (S2).** A clean file is not read when its oid is stored at the current version by the adapter
   the index classified it with, or, for an unclassified file, by any adapter, unless that adapter produces facts.
   One NeedsExtraction call per adapter per 500-file batch. After reading, the selected adapter is asked again.
3. **Historical blobs have no path.** EnsureContents selects with the path `historical.md` (a lineage candidate is a
   knowledge document). A blob already stored by any adapter is never read again.
4. **Adapter failure** (error, panic, invalid enum or minhash length, per-content timeout of 500 ms) writes a
   `source_only` row (size, sha256 of the bytes) at the adapter's version, so it is not retried until the version
   changes; it is logged (slog) and counted (`Result.SourceOnly`, `Pass.AdapterErrors`). The 500 ms parse timeout is
   different: it writes a `partial_timeout` row (own log line, counted in `Result.Timeouts`, not an adapter error).
   Deviation from §10.17: the adapter contract returns an error on cancellation, not partial output, so the row
   has no sections. A timeout is wall-clock bound, hence machine-load dependent; the size cap below is the
   deterministic bound. The row is keyed to the adapter version, so it is retried when the version bumps.
5. **Symbols without a source parse** (non-source adapters) get a synthesized source parse
   (`<adapter>@<version>`, the file's classified language) because the store keys symbols on one.
6. **Uncommitted files** (status modified or untracked) are always read with ReadFile and their oid is
   `core.HashBlob` of the bytes; the recorded oid is ignored. The worktree root is the worktree snapshot's name,
   else the repository's.
7. **No adapter Context** is passed (Files nil): adapters get bytes, path and sniff only (S33).

8. **Huge files (§10.17).** The pass, not the adapter, caps reads: a file whose recorded size is over `HugeBytes`
   (2 MB) is never read. A committed one gets a `source_only` row (size only, sha256 of the blob id as a stand-in because the store requires one, no adapter call),
   counted in `Result.Huge` and `SourceOnly`. An uncommitted one is skipped (its oid needs the bytes) and counted in
   `Result.Huge`. If the size was unknown or stale and the bytes turn out over 2 MB, the bytes are dropped after the
   read (the repo.Source API has no capped read) and the row is source_only with the hash. LFS pointers are small
   and left to the adapter's `IsLFSPointer` detection.

## Revisit if
The registry selector needs the snapshot file list in `Input.Context`, or facts move into the content row.
