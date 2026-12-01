# m3b-03: content store layout (contents, sections, bands, links, symbols, facts)

## Context
M3b's content pass persists what an adapter extracts. The §9.2 tables exist (no new columns, S42); this records the
choices the card left open.

## Decision
- **Interfaces:** `store.ContentWriter/ContentTx/ContentReader` in store/content.go use store and core types only.
  SQLite implementation: `records/index.Contents` (`NewContents(db, repoID)`), on the per-repo index lane (S31).
- **MinHash BLOB:** 128 values, each a uint32 in 4 little-endian bytes, in signature order (512 bytes). NULL when none.
- **Anchor prefix:** stored values are already the HIGH 32 bits of the 64-bit mixer outputs (the contract's
  `[]uint32`, decisions/m1-01-minhash-mixers.md). The ledger anchor's 16 values are therefore the FIRST 16 stored
  values (`store.AnchorPrefix`), which equals "the high 32 bits of the first 16 64-bit values". No mismatch. The
  fingerprint pass (markdown/fingerprint, not yet landed) must store the high halves; nothing else may be stored.
- **SimHash:** INTEGER holding the uint64 bit pattern (`int64(v)`); 0 means none and is stored as NULL (same for sections).
- **Bands, written with the content:** MinHash 32 bands x 4 rows (§10.5): `bucket` = 64-bit FNV-1a over the band's 4
  values as little-endian bytes (bit pattern as INTEGER), one row per band when a signature exists. SimHash 4 bands x
  16 bits: band b = bits [16b, 16b+16) of the section's SimHash, rows only for sections with a SimHash (the
  fingerprint pass sets it only for sections of 40+ words).
- **Feed (S4):** one row per `PutContent` or `SetGenerated`: entity `content`, id = content oid, view `primary`,
  content hash = sha256(adapter id, version, normalized_sha256, generated reason). One row per `ReplaceFacts`:
  entity `facts`, id = `kind:name` of the snapshot, view `primary` for the default snapshot else the snapshot's
  `ViewID()`, hash over the facts in (key, source path) order; an empty set emits a delete. Child rows get none.
- **Units:** recorded then applied like IndexWriter; at most `store.ContentUnitRows` = 500 contents per unit (a facts
  step weighs its row count); a larger write can stop between units, each unit is atomic with its feed rows.
- **Re-extraction:** `PutContent` upserts by oid (the contents row keeps its id) and deletes then rewrites sections
  (bands cascade), links, minhash bands, the source parse (symbols cascade). A stored generated reason survives a
  re-put whose record has none; `SetGenerated` sets or clears it.
- **LinkKey.Ordinal:** links has no ordinal column (lead decision: no new column). Ordinal = rank by row order
  within the content (rows are inserted in the adapter's order in one unit). Symbol positions in cursors work the same.
- **Migration 0002_links_content (lead-approved, outside the card's scope):** `CREATE INDEX IF NOT EXISTS
  links_content ON links(content_id)`. §9.2 indexes only links(target_path), so per-content reads and the delete on
  re-extraction would scan the whole table. SchemaVersion 1 -> 2; 0001_init is byte-identical.
- **Not written here:** section_text and fts_* (S2/S3 projections).

## Why
Keeps the blob and bands deterministic for any later backend, keeps re-extraction idempotent, and keeps rowids private (S8).

## Revisit if
The fingerprint pass stores something other than the high 32 bits, or a `links.ordinal` column is approved (then
LinkKey stops depending on row order).

## Review follow-ups

- **Paging cost (S9/S10).** Cursor predicates now sit in the inner, limited select (seek by `id` past the row of rank
  `after`; `Links` by offset), and a link's or symbol's ordinal is computed only for the page's rows. Cost per page is
  the page size times the owning content's row count (an indexed count), no longer every matching row. `LinksTargeting`
  and `SymbolsNamed` still sort their matches by (oid, id) per page; that is O(hits log hits) with no per-row content
  scan, accepted until a hot target shows up in a profile.
- **Generated reason on re-put.** Kept as decided (a re-put never clears it; `SetGenerated` does). Pinned by the
  contract case ReputKeepsGeneratedReason. The m3b-17 owner should expect that: clear via `SetGenerated(oid, "")`.
- **Band rows** are checked against `MinHashBucket` / `SimHashBand` by `TestContentBandRows` (32 and 4 per section,
  stale rows gone after a re-put, none left for a content without hashes).
