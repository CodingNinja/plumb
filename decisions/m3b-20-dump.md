# m3b-20: the L1 derived dump

## Context
Invariant #7 (incremental equals cold) and, from M4, #1 (rebuildable) compare derived data byte for byte. They need
one dump that is the same however the index was built (APP_DESIGN §15.3, §8.6; AM1 §4.4 determinism, S8).

## Decision
`store.IndexDumper.DumpDerived(ctx, w, DumpOptions{Layers})` is implemented by `records/index.Dumper` (`NewDumper(db)`).

- Output: a header line, then for each table in the fixed order of `dumpTables` the rows as one JSON line
  `{"row":{...},"table":"<name>"}` marshalled with `json.Deterministic(true)`, the table's lines sorted bytewise.
  The sha256 covers exactly the bytes written. It reads in one read transaction.
- Rowids become natural keys in SQL: commit oid, content oid, `(content oid, section ordinal)`, link
  `(content oid, ordinal)` (the ordinal is the rank in id order within the content, as `ContentReader.Links` defines it),
  burst `(branch, started_time, agent_kind)`, snapshot view id (`branch:<ref>`, `worktree:<path>`, `primary`).
- Only snapshots of kind branch, worktree and folder are dumped, and only reachable commits (`is_reachable = 1`);
  commit snapshots are an on-demand cache and unreachable commits an incremental artefact.
- Environment-bound paths are made relative to the repository root: worktree paths (main worktree is `.`), the
  `worktree:` part of a view id, and `repositories.git_common_dir` (the task card kept it as is, but it is an absolute
  path, so two checkouts of the same repository would differ; it stays absolute only if outside the root).
  `root_path` itself is excluded.
- **p_ uids.** A `p_` uid hashes the instant its path was first seen (`core.ProvisionalDocUID`), an input that differs
  between an incremental and a cold run. In both runs every `p_` uid that is a `documents.id` is replaced by
  `p_` + the first 20 hex characters of sha256(repo id, NUL, origin path) wherever a document uid appears
  (documents.id, document_paths/snapshot_documents/revisions.doc_id, link_resolutions.target_doc_id, relationships
  src_id/dst_id of kind doc). `d_` and `b_` uids are kept. A `p_` uid with no documents row stays as it is (it would
  be a dangling reference); two provisional documents with the same origin path would share a placeholder.
- Excluded columns: those listed on the task card, plus the `[L2]` columns of snapshot_documents (lifecycle_judged,
  lifecycle_final, lifecycle_final_basis, authority_label, authority_contested, is_session_artifact), doc_bursts.
  ledger_session_id, and L2 relationships (`layer = 'L2'`). `relationships.evidence_id` is a rowid of `evidence`
  (an M4 table); it is left out until the evidence dump gives it a natural key.
- Layers: empty or `l1` dumps L1; asking for `l2` returns `store.ErrDumpLayer` rather than a hash that silently lacks L2.
- Coverage: `dumpExcluded` lists every other table with a reason (meta, schema_migrations, change_feed,
  fs_observations, section_text, fts_*, L2 tables, M4+ tables by name). `TestDumpCoversSchema` fails for a table of
  the schema in neither list, for a name in a list that the schema lacks, and for a table in both. M4 moves a table
  from `dumpExcluded` to `dumpTables` when it fills it.

## Why
Natural keys and sorting remove insertion order; excluding only diagnostic and operational columns keeps every
derived value under test; the placeholder keeps the one input that legitimately differs from breaking the hash.

## Revisit if
The ledger's first-seen handling changes how `p_` uids are minted, or a dumped table grows a column that holds a rowid.

## Reachable content (review finding)
The content-addressed tables (contents, sections, simhash_bands, minhash_bands, links, source_parses, code_symbols) are
restricted to content a cold index holds: content referenced by a dumped snapshot's snapshot_files or
snapshot_documents, or by `content_oid` / `prev_content_oid` of a revision of a reachable commit. Content only a commit
snapshot (on-demand cache) or an unreachable commit refers to is left out. Nothing guarantees such content is
garbage-collected, so the dump filters instead. Revisions of unreachable commits are left out for the same reason.
