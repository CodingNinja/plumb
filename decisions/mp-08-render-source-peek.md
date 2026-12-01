# mp-08: reader content ops (documents.render, documents.source, code.peek)

## Context
mp-08 serves the reader's content from the index and the repository source. The protocol limits (400/2000 blocks,
2000/10000 lines) are above the store's page cap (kit.Limits.Max <= 1000), and several facts the card leaves open
had to be settled.

## Decisions
- **Paging is the op's own.** The ops carry zero `kit.Limits` and clamp `limit` themselves (render 400/2000, source
  2000/10000). A page also stops at 768 KiB encoded (at least one block or line). The cursor is `oid/index` wrapped
  by `kit.EncodeCursor` for the op: a cursor from another op is `cursor.invalid`; one for older content is
  `stale_snapshot` (store.ErrCursorExpired); a `content_oid` that no longer matches is `stale_snapshot` too.
- **Cache.** Whole built trees in an LRU (32 entries, 96 MiB of encoded size) keyed by repo, content oid, renderer
  version, snapshot view id, snapshot generation and path. The generation is in the key because link resolutions
  change without the content changing; the path because relative links resolve against it. A tree over the byte
  bound is served but not kept. Meta is set per answer, never cached. Nothing is persisted.
- **Resolve.** The i-th parser link takes the stored resolution with ordinal i (the index stores a content's links
  in the parser's order; mermaid-derived links are appended after, and are ignored here). An overlay snapshot that
  stores no resolutions for the content falls back to its base. `missing_file` with a known `renamed_to` is
  `renamed`; `external_ok/broken/unchecked` all answer `external_unchecked` (the protocol has no other external
  status). A link with no stored resolution (not resolved yet) answers `external_unchecked`, which draws no
  underline, rather than a false "broken".
- **Bytes.** `ReadBlob`, else for a worktree snapshot `ReadFile`, which must hash to the indexed oid (a file edited
  since indexing answers `stale_snapshot`). A dataless, offline or blob-unavailable file is never read: it answers
  `blob_unavailable`, as does a document with no content record or an LFS pointer.
- **Refusals.** A deleted document (tombstone) is `not_found`. A source-only or over-2-MiB document is
  `invalid_params` on documents.render (read it with documents.source), as in the demo.
- **Untracked documents.** `documents.Document(uid).Paths` is empty for a document no commit touched, so the uid is
  located by scanning the snapshot's document list when the path walk finds nothing.
- **code.peek.** A symbol is looked up with `SymbolsNamed` on the last segment of the request and must live in a file
  the snapshot shows with that very content (the content's home file). The window is the requested range, else the
  symbol's own lines, else the first 40 lines, never more than 400 lines. `lines.language` is the file's language;
  the protocol has no token spans, so the client highlights. `changed_hunks` is always empty: no verification
  baseline exists yet (the lock ledger is a later milestone).

## Revisit if
- A client needs resolutions for links the index has not stored (then resolve on demand from the tree).
- Identical content at two paths makes a symbol peek pick the home file only (then walk the snapshot's files).
- The lock ledger lands: fill `changed_hunks` from the document's verified commit.
