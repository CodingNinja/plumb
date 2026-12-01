### m2-go-06-feed-cursors · 2026-11-25 · M2-go · Change-feed epochs, cursors, compaction watermark, OpenDB extras
Context: AM1 §5.5 and §12 S4/S9/S31/S41; the card asks for cursors of (feed epoch, seq) and ErrCursorExpired for another epoch or a compacted position. Compaction (§7.3.4) is per repository, so deleted seqs are not a prefix of the feed.
Decision:
- Cursor = `cf1.<epoch>.<seq>`. Index epoch = `meta.index_epoch`; ledger epoch = `ledger_meta.feed_epoch` (new key, no schema change). NewChangeFeed inserts a UUIDv7 epoch only if the key is missing (a rebuild writes a new file, so a new epoch); it never overwrites one.
- Compact records the highest dropped seq in the meta key `change_feed_compacted_through`; a cursor below it, or past the head (`sqlite_sequence`), is ErrCursorExpired; the empty cursor starts after it. A malformed cursor is ErrInvalidCursor.
- Compact runs as one unit on the lane; maxRows <= 0 means store.FeedMaxRowsPerRepo.
- Lane: FIFO, window counted from the oldest unit's enqueue time (injected clock), savepoint per unit, panics become ErrUnitPanicked, queue capacity 2000 (as decisions/m2-09-writer-batching.md). Transactions run under the open context without cancellation.
- OpenOptions gained, beyond the card: Clock (required for a writable DB), Migrator (so ledger.Migrate stamps created_at), Lane, Readers, Memory (shared-cache in-memory DB for synctest tests). Migrations run on the writer with 2 connections allowed (migrate.Apply holds one while BeforePending may use the pool), then the writer is limited to 1.
- ChangeFeed needs a writable DB: Wait wakes on its lane's commits (no polling) and Compact writes.
Why: a watermark is the only cheap way to detect a gap when compaction drops rows of one repository but keeps older rows of another; reusing the meta tables keeps the pinned ledger v1 checksum.
Revisit if: a read-only process needs Wait (it would need polling or a cross-process signal), or the ledger gains a restore that must expire cursors (a restored file keeps its epoch; only the past-head check catches it).
