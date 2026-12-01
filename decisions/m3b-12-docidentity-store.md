# m3b-12: doc identity ledger store

Context: §9.1.2 needs anchors and one-hop aliases in ledger.sqlite, written through the ledger lane (S31) with ledger feed rows (S4).

Decisions:
- `store.DocIdentityLedger` is a separate interface (file store/docidentity.go), implemented by the same SQLite `Ledger` type. Automatic rows go through `UpdateAliases(ctx, repo, org, fn(AliasTx))`; `UserAlias` takes a human actor. Org always comes from `repositories.org_id`; a mismatch with the passed org or actor org is an error, an unknown repository is `ErrNotFound`.
- MinHash anchor BLOB: 16 little-endian uint32 (same as m3b-03), 64 bytes.
- Chains stay one hop. Writing a -> b stores a -> canonical(b); writing b -> c repoints every x -> b to c in the same unit, each changed row with its own feed row (entity `doc_alias`, entity id the alias doc id, actor NULL for automatic). A cycle (target resolves to the alias itself) is `ErrAliasCycle`. Rewriting an alias replaces the row, so a user decision overrides an automatic one; the reverse never happens: an automatic write over a method=user row is a silent no-op (no change, no feed row), so re-attachment cannot erase a person's decision or its actor; rewriting identical values is a no-op with no feed row.
- Anchors are append-only per (doc, captured_at). Identical re-capture is a no-op; different values at the same key are `ErrAnchorConflict`. Feed entity `doc_anchor`, entity id the doc id.
- "Referenced" doc ids = doc ids in doc_anchors union doc_overrides (anchors are refreshed whenever a judgment is written, so they cover the other judgment tables). Orphans = referenced, not in the live set, not an alias. Callers must write an anchor with every judgment (not enforced here).
- Lists order by (captured_at | at, doc id) with prefixed cursors (`da1.`, `dl1.`); LatestAnchors and Referenced order by doc id.

Revisit if: judgments referencing a doc id with no anchor and no override must be listed as orphans (then Referenced needs the other tables).
