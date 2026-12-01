### m2-04-migration-clock · 2026-11-13 · M2 · LedgerSchema.registerMigrations takes the clock
Context: m2-01's contract was `registerMigrations(_ migrator: inout DatabaseMigrator)`; migration v1 must write `ledger_meta.created_at` from an injected PlumbClock (task brief), and nothing calls the ledger's registerMigrations yet.
Decision: The signature is `registerMigrations(_ migrator: inout DatabaseMigrator, clock: any PlumbClock)`. v1 writes `schema_version` = "1" and `created_at` = `clock.nowMilliseconds()` as TEXT (ledger_meta.value is TEXT in a STRICT table). `LedgerSchema.schemaVersion` (1) and `LedgerSchema.MetaKey` are public for m2-09.
Why: No hidden `Date()`; tests pin created_at with FixedClock. Only the ledger stamps a creation time, so index/cache/activity keep the m2-01 signature.
Revisit if: m2-09 wants one uniform migrator entry point across all four databases.
