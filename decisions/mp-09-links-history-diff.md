# mp-09: choices in the links, history and sectionDiff ops

## Context
documents.connections, documents.history and documents.sectionDiff move from the demo reader to the index
(backend/internal/service/links). The protocol schemas leave a few things open.

## Decisions
- **Connections**: every `kit.ConnectionProvider` is asked in key order; the page cursor is `<provider index>:<provider
  cursor>`. The direction filter is applied after the provider answers, so a page may use several provider calls to
  fill. `core/links` reads link records and `link_resolutions` directly: outbound from the content's links, inbound
  from `InboundSources` (by the document's snapshot path) plus the resolutions that name this document or path. It
  pages by offset over the computed list (a document's links are few).
- **Status words**: `missing_file` with a `renamed_to` is reported as `renamed`; `external_ok` is `ok`;
  `external_broken` is `missing_file` (the protocol has no broken-external word, and v1 never checks externals).
- **History** needs no path field: the schema has `from_path` only, set for renames. Change kind `restored` is shown
  as `added`. Actor: the commit author; kind `agent` with `agent` = L1 attribution when the commit has one, else `human`.
  A document the index knows but the snapshot no longer holds still has its history.
- **sectionDiff bases**: the protocol has `verified` and `previous_commit` only (no named commit), so previous_commit
  is built in and every other base comes from a `DiffBaseProvider`; an unregistered one answers `invalid_params`
  with `message_key diff.base_unavailable`. A provider without a base for the document falls back to
  previous_commit with `fell_back` true.
- **previous_commit** is the newest revision's `prev_content` when the snapshot shows the newest revision's content,
  and the newest revision's own content when the snapshot has an uncommitted edit.
- **Section identity**: heading path plus the ordinal among sections with the same path. "Changed" is a different
  `body_sha256`. The schema's SectionChange has no hunk field, so line hunks are not produced (text and old_text are
  the section source of each side).
- **Historical contents**: the index drops contents no snapshot references, so a base revision usually has no stored
  sections. They are parsed from the blob with `markdown/parse`, the same parser the indexer uses.

## Revisit if
- The schema grows hunks in SectionChange, or a `commit` base: add both here.
- Documents get thousands of links: page the provider over the store cursors instead of by offset.
