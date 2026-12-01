# m7a2-02: Today components (decisions)

## Context
TodayItemRow, SessionReceiptGroup, TodaySectionHeader, KeycapHint, ProgressDots and UndoToastView take only m7a2-01's view data. Some inputs the card names are not on `TodayRowData`.

## Decisions
- **Extra inputs are parameters, not new fields.** `TodayItemRow(row:actor:suggestion:hypothesis:actions:now:isCardFocused:onAction:)`: the actor, suggestion line, AI facts and quick actions come from `TodayCardData` (or the receipt's agent), so the view-data structs stay as m7a2-01 landed them. `now` is the injected clock's time (as DocumentRow does).
- **Swipes and quick actions share one list.** `done` becomes the leading swipe, `snooze` the trailing one, and only when offered; the visible buttons are the first three other actions in key order. Every action is also a VoiceOver custom action.
- **Kind glyph = DS symbol sets.** No DS symbol set exists per `TodayItemKind`, so `TodayItemKindPresentation.symbol` picks from existing DS.Symbol sets (Provenance, Finding, Sidebar, Authority); the tile geometry copies `DSGlyphTile` because that tile only takes `DS.Symbol.Intent`.
- **Local words.** DocumentAge and the intent/lifecycle words are internal to PlumbDesign, so `TodayAge`, `DS.Symbol.Intent.title` and `DSLifecycle.word` live here (TodayComponents.xcstrings). The intent -> tile family map is local, as receipt entries carry the symbol, not the family.
- **Receipt "Keep" menu and "Mark session reviewed"** exist only when `actionsByItem` offers them (the receipt's own item for the button, never while live; the entry's item for the menu). Time range is formatted 24-hour in the environment time zone.
- **Section header** draws the catalog's text as is (no `.textCase`): NEEDS YOU is a catalog string.
- **Differentiate Without Color** snapshots use `dsOverrides` inside the view under the light appearance only (the shared modes do not switch it).

## Revisit if
The daemon puts the suggestion and actions on the row itself (then `TodayRowData` grows and the parameters go), or PlumbDesign exports its age and intent words.
