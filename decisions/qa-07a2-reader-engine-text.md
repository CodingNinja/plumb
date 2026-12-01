# qa-07a2: reader engine, text in tables and code (decisions)

Audit items: design/quality-audit.md ENG-02, 03, 07, 09, 11 (table part), 12, 14, 17, 19, 20, 22, 23, RDR-10.

## Big tables get a drawn body (ENG-02)
- Tables with more than 200 body rows (`TableLayout.drawnRowThreshold`) are drawn by `TableRowsView`, an AppKit
  view that draws only the rows AppKit asks for. Smaller tables keep the SwiftUI grid (so their text stays
  selectable and their snapshots are unchanged). Numbers and Notes virtualise long tables the same way; the audit's
  remedy named "a lazy or NSTableView body over about 200 rows". A SwiftUI `LazyVStack` would not virtualise here: the
  table is not in a vertical scroll view of its own, the reader is.
- The big table's layout (column widths, row heights, styled cells) is measured in `TableExtension.build`, which runs
  in the `RenderService` actor, off the main thread. Its size becomes the attachment's `sizeHint` and is what TextKit
  lays out at once, so nothing below the table moves when it appears (no jump) and nothing stalls the main thread. The
  provider picks the layout up from `TableLayoutStore` (bounded to 32 entries).
- Both bodies use the same rules (cell text up to 360 pt wide then wrapping, 8/12 padding, header rule, hairlines).
- Spec delta: in a table over 200 rows, cell text cannot be selected by dragging inside a cell. Copy still works:
  selecting across the table in the reader copies it as tab-separated text, and the context menu copies it as
  Markdown or tab-separated text. For PO approval.

## Copy writes what you see (ENG-07)
- A selection across a table copies the table as tab-separated rows (pastes as a table into Numbers and Excel, as
  Notes' plain-text flavour does). A diagram copies as its Mermaid source; a formula as its TeX (`$…$` inline,
  `$$…$$` on its own lines). The styled (RTF) flavour is dropped when the selection holds one of these, because it
  could only carry an empty attachment. Find already searched table cells (b2-34).

## Links and selection in table cells (ENG-09)
- Links in cells go through the reader's own link router (`ReaderTextView.activate`), so they behave exactly like a
  link in a paragraph (open, broken-link notice, modifiers). Small tables: SwiftUI `.textSelection(.enabled)` and an
  `openURL` action reading a private `plumb-table-link:` address. Big tables: hit-tested per cell, with the pointing
  hand over links.

## Tables for VoiceOver (ENG-19)
- The table's scroll view is an AXTable: rows of cells, the header cells as column headers, cells labelled with
  their column name. Elements are made when VoiceOver asks. The header row is row 1 (as in Numbers), so the first
  body row is row 2; this is consistent with the table structure VoiceOver now announces, so the "row 2" label
  stays.

## "Copy as Tab-Separated Text" (ENG-11, table part)
- "Copy as TSV" was jargon; Apple's own wording for the type is "tab-separated text".

## Find reads past wrap markers (ENG-20)
- Wrapped code carries zero-width spaces after `,` and `;`. Find now skips them (they are "hidden" pieces of the
  searched text), so "a,b" finds the wrapped `a,b`. A zero-width space a writer typed is skipped too; Safari's find
  ignores it the same way.

## Code blocks for keyboard and VoiceOver (ENG-12)
- Each code block on screen (and the one holding the selection) adds a VoiceOver action "Copy Swift code starting
  “…”" to the reader text. Copying announces "Copied". `ReaderNSTextView.copyCode(_:)` copies the block holding the
  selection; the app's Edit menu needs a "Copy Code" item that sends it (outside this task's scope: see handoff).

## Differentiate Without Colour (ENG-14)
- With the setting on, diff overlays add a shape as Xcode does: added = underline, changed = dashed underline,
  removed = strikethrough; the find bar's current match is also underlined. Tints now resolve in the appearance they
  are drawn in (dynamic colours), so a window whose appearance differs from the system's is right. The reader
  redraws overlays when the setting changes.

## Pin focus ring (ENG-23)
- The ring uses `keyboardFocusIndicatorColor`, like every Mac focus ring.

## RDR-10
- "Not checked yet" claims (`aiUnchecked`) are deterministic, so AI off no longer hides them; only the basis
  (`hypothesis`) says AI made something. The enum rename is in generated protocol code (out of scope).
