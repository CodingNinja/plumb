# m4-09: new snapshot_documents rows are "unclassified" by contract

## Context
snapshot_documents.intent, intent_confidence, intent_basis, stance, lifecycle_base and lifecycle_base_basis are NOT NULL.
The document pass (records/index/documents.go, m3b-05) inserts rows before the M4 intent engine has run, and carried a
SCAFFOLD(M4) marker saying M4 would remove the defaults.

## Decision
The defaults stay and become a documented contract: a row the docs pass inserts holds the neutral values (intent
`other`, confidence 0, basis `structure`, stance `current`, lifecycle `active` with basis `unclassified`) until the L1
derive step of the same pipeline run calls ScoreStore.SetL1Classification for it. The l1_generation is bumped only after
derive, so no reader treats the neutral values as a classification. The COALESCE behaviour is unchanged: an existing row
keeps its stored classification when a record leaves a group empty. SetL1Classification updates existing rows only and
fails with ErrNotFound for a missing one; it never inserts.

## Why
The columns cannot be NULL without a schema migration, and a migration for a state that never outlives a pipeline run is
not worth it. The `unclassified` lifecycle basis lets a check find rows a derive step missed.

## Revisit if
A reader can observe a snapshot between the docs pass and derive (for example a partial run on crash): then add a
generation check to that reader, or make the columns nullable.
