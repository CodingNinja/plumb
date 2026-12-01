# lead-76: index every foreign-key child column (migration 0005, no epoch bump)

## Context
Indexing a real repository (196 Markdown docs, ~2k files, 152 branch snapshots) ran 30+ minutes of CPU. A `sample` of
plumbd showed the busy thread in SQLite under `index.deleteRuleRows`. index.sqlite opens with `foreign_keys(ON)`, and
the foreign-key child columns had no index, so every `DELETE FROM evidence` scanned `finding_evidence` (185k rows) and
`relationships` (371k rows) for the FK check, and the explicit `NOT EXISTS (SELECT 1 FROM finding_evidence ...)` in
`deleteRuleRows` scanned it again. Measured on a copy: 2,000 such checks 11.5 s without the index, about 0 s with it.
Same class of bug as decisions/lead-20-generated-docs-hang.md (migration 0004 fixed only the content cascades).

## Decision
- New migration `0005_fk_child_indexes` (`CREATE INDEX IF NOT EXISTS <table>_<col>`), 22 indexes: the 21 columns the
  lead listed plus `snapshots(repo_id)`, which the new guard test found (the only index on it is the partial
  `snapshots_one_default`, which cannot serve an FK check). All child tables are indexed, including small ones: the
  cost is one B-tree per table and the rule is then simply "every FK child is indexed".
- `index.sql` (0001_init) is not edited and `Epoch` is not bumped. The package's own rule is "0001_init never changes;
  later steps are small forward-only additions", and section 9.1 allows small additive migrations within an epoch.
  An existing index (including the one being indexed now) gets the indexes at its next open in seconds, whereas an
  epoch bump would throw it away and cost a full re-index (the 30 minutes we are removing). No data meaning changes,
  so a rebuild has no value. `SchemaVersion` goes 4 to 5.
- `schema/sql/index.sql` is a stale, hand-kept copy used only by the migrate package's tests (`schemaDir`); the
  embedded `schema/index/index.sql` is the source of truth. They already differed; not touched.
- design/APP_DESIGN.md 9.2 gets the same `CREATE INDEX` lines in one block at the end of the schema block (the tables
  they reference are all defined above it), marked migration 0005. `TestSpecObjectsExist` checks they exist.
- Guard `TestEveryForeignKeyChildIsIndexed` (schema/index/fk_index_test.go): every FK's child columns must lead some
  full index or be the rowid primary key. `TestDeleteEvidenceDoesNotScanChildren` checks the query plans of the
  evidence child probes show no `SCAN`.

## Why
Cheapest fix with no engine change; matches the 0002-0004 pattern; the guard stops the next table repeating it.

## Revisit if
A future schema change replaces the migration chain with a fresh 0001 (fold these into index.sql then), or write
volume shows the extra indexes cost noticeable insert time (not measured; timing only informs).
