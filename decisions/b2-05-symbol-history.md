# b2-05: symbol history for integrity.missing_reference

Status: done (adapter + engine helper + memo; M4 eval rows restored).

## Context
lead-82 made `integrity.missing_reference@1` fire only for things history says were deleted. Paths had history
(commit_files), symbols did not: the index keeps code symbols for live blobs only, so a function deleted from a file
that still exists (`parse_packet_v1()`, fixture `deletedReferences`, docs/architecture-new.md:8 and
docs/can-gateway.md) gave no finding, and two M4 eval rows were deferred. The spec's fix prompt (APP_DESIGN §10.5,
"which was deleted in {commit} ({date})") needs the deleting commit. Scale rule: millions of commits, no per-commit
processes, no whole-history work on the user's path.

## Decision
- No new table, no gitingest change. The integrity adapter (indexer/derive/eng_integrity.go) already walks the
  snapshot tip's first-parent chain from the index (commits + commit_files, newest first, 10,000-commit bound) for
  deleted paths; the same walk now also searches for symbols (eng_integrity_symbols.go). commit_files already carry
  OldBlob/Blob and LinesDeleted from the `git log --raw` walk, so no git command is added.
- Wanted names: only the definite missing-symbol mentions documents make (`integrity.WantedSymbols`, the same names
  the engine looks up: the written name without backticks and parentheses, then the last part of `Type.method`),
  valid identifiers only, at most 256 per run.
- A commit deleted symbol N when one of its source/test changes (M, D or R, with lines deleted) has N as an
  identifier in the old blob, and the adapter output of the old blob defines N, and the new blob (if any) does not
  define it (a plain identifier check first, the adapter parse only on a hit). A name only in a comment, or removed
  from a call site, is not a deletion. The newest such commit is the Deletion (Commit, At, Date; no RenamedTo: symbol
  renames are not detected).
- Blobs come through env.Extractor (the run's reExtractor: one `git cat-file --batch` session, no process per commit
  or blob). Bounds per run: 64 MiB of blob bytes, 512 adapter parses, the shared 10,000-commit chain. Past a bound,
  or on a read/parse error (logged), the open names get no deletion (precision over recall, as lead-82).
- `derive.SymbolHistory` (Env.SymbolHistory, one per index database in the pipeline's passes) remembers the answer of
  every asked name per tip commit (16 tips). A run at the same tip reads no blob; a run at a newer tip adopts the
  remembered answers when its walk reaches the old tip, so only new commits are read. A commit id fixes its whole
  history, so the answers cannot go stale. Tests and callers without one (nil) search every run.

## Measured (telltale, ~/www/telltale, read-only; laptop load 21-31 on 10 cores)
- 1,173 first-parent commits, 4,998 source-file M/D changes, 240 MiB of old blobs. Reading them through one
  `cat-file --batch` and scanning for 200 never-existed names: 2.1-3.0 s wall (scan 1.2-1.3 s). That is the worst case
  (no name found, whole chain). The 64 MiB budget caps it near 0.7 s on any repository, once per tip thanks to the
  memo. Measured with a standalone program using the same scan function, not through the full pipeline.
- Alternative measured: `git log --first-parent -S<name> -n1` costs 1.8 s per never-existed name on telltale (a full
  scan per name, unbounded on a kernel-size history); rejected.

## Revisit if
- Real deletions are missed because they sit past 64 MiB of newest source changes (raise the budget, or move the
  search to a P3 backfill that persists `symbol_deletions(name, commit)` as history streams in).
- The reExtractor cache churn shows up in derive timings (history blobs evict live contents).
- Symbol renames should give `renamed_to` (compare the deleting commit's new-side definitions by signature/body hash).
