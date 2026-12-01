# an-03: ledger export / import as JSON Lines

Date: 2026-11-28 · Ticket: an-03

1. **Format.** Line 1 is the header `{"format":"plumb.ledger","version":1,"generated_by":"plumbd","exported_at":RFC3339}`
   (an-00's `{version, generated_by, exported_at}` plus `format`, so any other JSON Lines file is refused). Every
   later line is `{"kind":<ledger table>,"repo":{"root_path","locator"},"row":{...}}` with the row's columns in table
   order (byte-stable output), integers as numbers, BLOBs as base64, NULL as null. A newer `version` is refused with
   "update Plumb"; an unknown kind is refused (never silently skipped).
2. **What travels.** Only human judgments and what re-attaches them: the card's tables plus `doc_aliases` made by a
   person (`method='user'`) and `directive_confirmations`. Machine aliases, proposals, receipts, gate results,
   devices, tokens and consents stay on the Mac. The ledger's private judgment records (ledger_meta `judgment:<id>`,
   for Undo) do not travel: an imported judgment is not undoable on the new Mac.
3. **Repository matching.** Locator bytes first (same bookmark: a restore on the same Mac), then root path. Repos
   not registered here are listed by root path and none of their rows are written ("add the repository, then
   import again"). Rows keep their actor ids; repo_id and org_id become this Mac's.
4. **Conflicts.** Same key, different row: the later change wins (max of the table's time columns: `at`, plus
   `revoked_at` for refutations and alignment marks, `confirmed_at` for directive confirmations). At the same time the
   row with more columns filled in wins (a verification since superseded, a refutation since revoked), else this
   Mac's. Every conflict is listed, whichever side won. Rows that never change (anchors, dependencies) keep this
   Mac's copy.
5. **One transaction, dry run = rollback.** The whole file is parsed and validated before anything is written; the
   import is one ledger unit, and a dry run runs the same unit and rolls it back, so its counts are exactly what a
   real import does.
6. **Documents not in the index** are imported anyway and counted `waiting`; the reattach engine (reattach@1) attaches
   them via their anchors on the L2 pass the daemon queues after the import. No re-attachment logic here.
7. **Atomic write.** Temp file in the target folder, fsync, then `rename` (overwrite) or `link` (no overwrite, so a
   file created meanwhile is not replaced). Mode 0600: judgments are personal.
