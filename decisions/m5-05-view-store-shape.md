# m5-05: view store shape

Context: change_reports and cochange_stats have no snapshot; capsules, briefings and health_reports do.
Decision: one ViewStore (store/views.go). Change reports are stored by (old, new) with the rule version as data: a read for another version is ErrNotFound and a newer put replaces. Co-change rows are replaced per document (repo is the store's). Snapshot tables are replaced whole per snapshot; times are the record's as_of (unix ms). One feed row per call: entity "views", id = table ("cochange/<doc>"), primary view for non-snapshot tables, an empty replace is a delete row.
Why: matches the schema keys (no new column, S42) and the graph store's unit-of-work shape.
Revisit if: engines need partial capsule replace (per subsystem).
