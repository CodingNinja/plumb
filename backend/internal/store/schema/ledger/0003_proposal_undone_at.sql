-- Migration 0003 (fp-43a): Undo of Apply. When a person takes back a change Plumb applied, undone_at records when.
-- A stored status of 'applied' with undone_at set means undone (the wire status "undone"); the service maps it in
-- its one row scan. The status CHECK of v1 cannot gain 'undone' without rebuilding the table, which a
-- never-destructive ledger refuses (decisions/fp-43a-undone-is-a-column.md). Additive only: one column, the
-- schema version.
ALTER TABLE proposals ADD COLUMN undone_at INTEGER;  -- set: the applied change was undone (status stays 'applied')

UPDATE ledger_meta SET value = '3' WHERE key = 'schema_version';
