-- Migration 0002 (an-05): a removed repository leaves a tombstone, so adding the same folder again gives it back its
-- id and with it every judgment the ledger keeps under that id (verifications, refutations, finding states and the
-- rest are keyed by repo_id). Additive only: one new table, one index, the schema version.
-- The row is a copy of the repositories row's identity (not its settings: Remove resets those). It goes away when
-- the id is registered again.
CREATE TABLE removed_repositories (
  id TEXT PRIMARY KEY, display_name TEXT NOT NULL, root_path TEXT NOT NULL,
  org_id TEXT NOT NULL,
  locator BLOB,
  locator_kind TEXT,                                -- = internal/core/repo.LocatorKind, validated in Go
  added_at INTEGER NOT NULL                         -- when it was first registered
) STRICT;
CREATE INDEX removed_repositories_org ON removed_repositories(org_id);

UPDATE ledger_meta SET value = '2' WHERE key = 'schema_version';
