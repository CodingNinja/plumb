# fp-c5: plumb.v1 contract for index stats and dump, prioritise, what-if and the file page's last change

Date: 2026-11-29 · Ticket: fp-c5

1. **Four new ops, one extended result.** `index.stats`, `index.dump`, `index.prioritise` (area shell) and
   `knowledge.whatIf` (area knowledge). `FilesPageResult` gains optional `last_changed` (`FileLastChange`: commit,
   short, at, actor, subject) and `docs_about` (a count of all linking documents, not just the page).
2. **Permissions.** `index.stats`, `index.dump` and `knowledge.whatIf` only read: `repo:read`. `index.prioritise`
   is `repo:maintain` like `repos.reconcile`, **not human-only**: it only changes the order of the reading queue
   and never a file or a result, and an agent that has just edited a file is a fair caller. It is idempotent (asking
   for the file already first is not an error) and takes WriteMeta.
3. **`index.dump` is bounded**: at most 1000 rows a page (default 200), by table then key, rows keyed by natural
   keys. `json` is the row's values as one line of JSON text, so the contract does not change when a table gains a column.
4. **`knowledge.whatIf`** is `x-visibility app` (no MCP tool yet). `affected` rows carry the existing
   `RelationshipTier`, a plain sentence `why` and an optional `section`; `total` says how many in all when `limit`
   cut the list. `new_path` is required for a rename.
5. **Optional, not required, for the new file-page members**: an older service or a file with no history sends neither.
6. Protocol version stays 1.6.0 (additive; a bump rewrites conformance goldens).
