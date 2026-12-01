# qa-07a: tables and code blocks never stop the page scrolling

PO bug: fast-scrolling the reader, the page stopped the moment the pointer crossed a table (audit ENG-01).

## Choice: an AppKit scroll view for the table, one routing rule for every sideways block

- **Table scroller**: `TableScrollView`, an `NSScrollView` subclass (documentView = the SwiftUI grid in an
  `NSHostingView`), replaces SwiftUI `ScrollView(.horizontal)`. SwiftUI's scroll view takes every wheel event that
  reaches it and offers no way to pass the vertical part up, so an event-routing wrapper around it was not possible.
  The grid, its context menu (Copy as Markdown / TSV) and its cell accessibility labels are unchanged; the scroll
  view carries the "Table, N columns, M rows" label.
- **The rule** (`TextKit/SidewaysScroll.swift`, pure and unit tested, as Safari and Notes behave):
  1. The page scrolls vertically whatever is under the pointer.
  2. A block takes a gesture only when it is clearly horizontal (|dx| > 1.5 x |dy| at the gesture's first movement)
     and the block really overflows. Diagonal strokes are the page's.
  3. Whoever a gesture starts with keeps it, momentum included: no hand-off when the pointer drifts over a table
     mid-flick, in either direction. A sideways gesture stays sideways even if it later drifts down.
  4. A mouse wheel has no phases, so each click is decided alone; Shift turns a click sideways over an overflowing block.
  5. Rubber-banding is the page's (vertical); the table keeps AppKit's own sideways bounce.
- **Wiring**: every scroll event of the reader goes through `ReaderNSTextView.routeScroll`. A table's scroll view
  forwards its events there (candidate = itself); code blocks (drawn, not views) are the candidate for events the
  text view receives itself (`ReaderTextView.sidewaysScrollTarget`, replacing `sidewaysScrollHandler`). The coordinator
  hands the event to the page (`super.scrollWheel`) or to the owning block, which for a table calls
  `NSScrollView.scrollWheel`, so tracking, momentum and the edge bounce are AppKit's.
- **ENG-02**: `TableModel` works out each column's numeric flag and alignment once per table (and again only if the
  rows or alignments change), instead of scanning every row for every cell.

## Not done (ENG-02 remedy parts left)
Lazy rows / `NSTableView` body over about 200 rows, and caching the model per attachment: not needed for the
O(rows^2) cost, which was the cell-view scan; see handoff for the measurement.
