# m8a-02: SearchIndex (S2/S3 projection over the index)

## Context
M8a needs exact search over a repository's index. AM1 S2 says search is a projection, separate from the data
interfaces, never joined to them in SQL and never in their transaction; S3 says it is rebuildable.

## Decision
- `store.SearchIndex` (backend/internal/store/search.go): `Projected`, `ProjectContent`, `Search`, `Rebuild`; plain
  domain types, hits carry (content oid, ordinal, path) only. SQLite type `index.Search` (`NewSearch(db)`), a type of
  its own that callers reach with kit.As on the index handle.
- `ProjectContent` replaces a content's `section_text` + `fts_sections` rows and its `fts_paths` row in one unit on the
  writer lane (never a data unit). It reads `contents`/`sections` only to find the ids it keys rows by.
- Search: FTS query first, with its LIMIT (and path-prefix filter, which reads only the projection); only then a
  second and third statement translate ids to (oid, ordinal, line, path). Words become quoted FTS terms (all
  required), text in double quotes is a phrase, a query with no word returns no hits. Section ranking is
  `bm25(fts_sections, 10, 5, 1, 3)`: the table's column order is (title, heading, body, path), so this is title 10,
  heading 5, path 3, body 1 as the spec says. Doc hits use the trigram `fts_paths` (substring of path or title,
  needs 3 characters), `bm25(fts_paths, 3, 10)`. Score is the negated bm25 (higher is better).
- The title is a column of every section row, so every section of a title-matching content hits (the content ranks
  above heading or body-only matches); callers that want one hit per document group by oid.
- Limit default 10, max 100. `Projected` takes at most `MaxLimit` oids.

## Why content-addressed catch-up, not a feed cursor
Content rows never change (keyed by blob oid), so "project the snapshot's contents that are not yet projected" is an
idempotent replay: call `Projected`, project the rest. `Rebuild` clears everything and the same catch-up refills it.
A feed-driven background projector is M8's, when the daemon grows one; the interface does not change for it.

## Known limit
FTS rows are keyed by the data rows' ids. A content that is deleted or re-extracted (new section ids) behind the
projection leaves stale FTS entries; their hits find no projection row and are dropped, and re-projecting the
content or `Rebuild` replaces them. Re-projection after re-extraction is the caller's catch-up (`Projected` reports it
as unprojected only if its fts_paths row is gone, so a caller that re-extracts should re-project explicitly).

## Revisit if
The projector moves to the change feed (then it also drops rows on content delete), or search needs per-snapshot
visibility inside the FTS query.
