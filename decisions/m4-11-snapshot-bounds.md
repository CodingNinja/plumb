# m4-11: snapshot bounds and reading rules

Context: S10 bounds every store method; the snapshot is one value (ledgerview.Snapshot), not a stream.

Decision:
- store.MaxSnapshotRowsPerKind = 200,000 rows per kind. A kind over it fails the whole read with
  store.ErrSnapshotTooLarge naming the kind; no partial snapshot. The reader asks SQLite for limit+1 rows.
- One read-only transaction covers all 16 kinds (consistent state for one L2 pass).
- NULL columns read as "" or 0, matching ledgerview's row types. doc_anchors: the latest anchor per doc
  (max captured_at). verification_dependencies are joined to their verification's repo.
- No time filter and no ledgerview.AsOf call (PO 2026-11-26, audit A5): the store returns the whole ledger.

Why: the ledger holds judgments, not documents; the large profile has a few thousand rows of its biggest kind,
so 200,000 is a guard against runaway data, not a working limit.

Revisit if: a real repository approaches the limit (then page by kind or raise it).
