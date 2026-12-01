# Search failed with "the service could not answer" (fts_sections orphans)

**Symptom (2026-11-28, fish-mfd):** `plumb search` and MCP `search` failed for any query that matched a section.
plumbd logged `database disk image is malformed (267)` (SQLITE_CORRUPT_VTAB) for `knowledge.search`.

**Cause:** `fts_sections` is an external-content FTS5 table over `section_text`. Re-extracting or dropping a content
deletes its `sections`; that cascades to `section_text`, but nothing told FTS5. Its entries stayed, and `snippet()` on
one whose text was gone fails the whole query. A repo whose docs change often collects them fast (491 in fish-mfd).

**Fix:**
- Index migration `0010_section_text_fts_sync`: an `AFTER DELETE ON section_text` trigger removes the FTS entry with
  the row's values (cascade or not), then `rebuild` repairs existing indexes and stale `fts_paths` rows go.
  `clearContent` no longer deletes FTS entries itself; `Rebuild` deletes `section_text` before `delete-all`.
- `sectionHits` keeps only FTS hits that still have a `section_text` row, as a safety net.
- Contract test `ReextractForgetsOldText` (fails on the old code with the same error).

**Also:** plumbd now writes its log to a file (`~/Library/Logs/Plumb/plumbd.log` for the app; `<data>/logs/plumbd.log`
otherwise; `-log-file` / `PLUMB_LOG_FILE`). Under launchd, stdout and stderr point at that file, so panics land there
too. Before this, the app's plumbd logged to /dev/null and this failure left no trace.
