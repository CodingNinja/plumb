# b2-20: The Thread lists the whole document and tracks the reading position

## Context
PO (2026-11-27, testing telltale): "as I scroll the reader, the Implementation sidebar seems to only show things for the
active part of the page; it is a very bad experience." APP_DESIGN 4.5.9 says the Thread "lists the implementation for
the current section", so rows appeared and disappeared as the reader scrolled.

## Decision (spec delta for PO approval)
APP_DESIGN 4.5.9, "the implementation for the current section", becomes: **the implementation for the whole document,
grouped by section heading in document order, with the current section highlighted and kept in view.**
- Every Mac sidebar that mirrors a document (Xcode navigators and minimap, Preview thumbnails, Pages table of
  contents) lists everything and tracks your position; none filters itself away.
- Groups: one per heading that names something (title and count in a pinned header), then "Related code" (rows no
  paragraph names, such as the subsystem row) and, only until the document's later pages arrive, "Further down".
  A file or symbol that several sections discuss is a row in each, with that section's paragraph count.
- Tracking: the group of the section at the reading position (debounced 300 ms, as before) gets a bar, a tint and a
  VoiceOver note, and is scrolled to the top of the pane smoothly (no motion under Reduce Motion). The pane never
  moves while the user scrolls it or for 3 s after they last scrolled or clicked in it (`onScrollPhaseChange`).
  If the reader's section names nothing, the nearest group above it is kept in view and nothing is highlighted.
- Filter: a segmented control in the header, "All sections" (default) / "This section"; persisted in UserDefaults
  (`plumb.reader.thread.scope`). "This section" with nothing to show says so and offers "Show all sections".
- Selection no longer clears when the reader crosses a heading (stepping through paragraphs crosses headings on
  purpose, and the rows no longer disappear). Clicking a row in a section starts at that section's first paragraph.
- Data: one `documents.implementation` call without an anchor (the wire form of find_implementation `{doc}`), paged by
  cursor. The pane reads the pages itself (up to 20, 50 rows each) so grouping is complete, then stops; scrolling
  and section changes never call the daemon (tested). Rows are lazy (LazyVStack with pinned section headers).
- `ReaderPanels.implementation(anchor:)` now passes `_meta.indexing` through (one line) so an empty whole-document
  answer during the first index shows b2-16's indexing view, not "No implementation found".

## Why
A navigator that rewrites itself as you read cannot be scanned, compared or trusted, and loses the user's place.

## Revisit if
- Documents with thousands of implementation rows: grouping is O(rows x blocks); not measured beyond the demo
  documents. The 20-page cap then leaves a "Show more" footer.
- The backend adds a per-row section so the client need not map block ids to headings.
