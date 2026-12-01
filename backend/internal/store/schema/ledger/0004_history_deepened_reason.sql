-- Migration 0004 (t-7): doc_aliases.reason gains 'history_deepened' (a tip-time document id was replaced by the real
-- one once the history was read). A CHECK cannot be widened in place and a never-destructive ledger refuses DROP, so
-- the v1 table is renamed (kept, never read again) and a table with the wider CHECK takes its rows.
ALTER TABLE doc_aliases RENAME TO doc_aliases_v1;

CREATE TABLE doc_aliases (
  repo_id TEXT NOT NULL, alias_doc_id TEXT NOT NULL, canonical_doc_id TEXT NOT NULL,
  reason TEXT NOT NULL CHECK (reason IN ('provisional_committed','squash_merge','rebase','unshallow','history_rewrite',
        'history_deepened','user_merge_lineage','user_split_lineage','user_reattach')),
  method TEXT NOT NULL CHECK (method IN ('exact','path','lineage','user')),
  at INTEGER NOT NULL,
  org_id TEXT NOT NULL, actor_id TEXT,
  CHECK ((method = 'user') = (actor_id IS NOT NULL)),
  PRIMARY KEY (repo_id, alias_doc_id)
) STRICT;

INSERT INTO doc_aliases (repo_id, alias_doc_id, canonical_doc_id, reason, method, at, org_id, actor_id)
  SELECT repo_id, alias_doc_id, canonical_doc_id, reason, method, at, org_id, actor_id FROM doc_aliases_v1;

UPDATE ledger_meta SET value = '4' WHERE key = 'schema_version';
