# b2-34: find everywhere

## Context
PO 2026-11-27: ⌘F works everywhere it makes sense, as in Safari, Mail and Finder.

## Decisions
- Reader: the reader owns an NSTextFinder (native find bar, match highlight, Esc closes, no Replace) over a client
  (`ReaderFindClient`) whose searched text is the installed text with each table's attachment character replaced by the
  table's cells (`ReaderFindText`). Code blocks and headings are plain text already, so they were findable. A match in a
  table maps to the table's attachment character (select and scroll to it). `NSTextView.usesFindBar` is now off; the text
  view's `performTextFinderAction`/`performFindPanelAction` route to the reader's finder.
- Folded parts: the reader has no collapse state (details bodies are always shown, decisions/m6b-15), so nothing needs
  expanding. Wide code and table cells that scroll sideways are not scrolled to a match (not done).
- Lists: one pattern, `View.listSearch(text:prompt:resultCount:)` (PlumbShell/Find): toolbar `.searchable`, ⌘F focuses
  it (published as the window's `FindCommandTarget`), Esc clears, VoiceOver announces the result count, and an empty result
  shows `SearchEmptyView` (what was searched, Clear Search). Decisions and Ideas moved onto it; Findings' in-bar field was
  removed. Applied to Documents, Findings, Safe to archive, Systems, Decisions, Ideas, Agent Context and Today.
- Matching: `SearchQuery` (every word, any field, case and accent blind). Documents, Findings/Safe to archive and
  Decisions/Ideas filter through `SearchRebuilder` or the existing layout task: at once up to 1,500 rows, otherwise off the
  main thread with stale answers dropped. Systems, Agent Context and Today filter in cached/computed model properties
  (small lists, not off main).
- Edit > Find submenu replaces SwiftUI's `.textEditing` group: Find…, Find Next, Find Previous, Use Selection for Find, all
  routed by `FindCommandTarget` (reader window publishes `ReaderFindCommands`, a list publishes `ListFindTarget`), disabled
  when none is on screen.

## Spec conflict for approval
⌘E is the Mac chord for Use Selection for Find, but Open in Editor already uses ⌘E (reader, evidence card, tooltips, mac
tests). I left Use Selection for Find without a chord (it is in the menu). Suggest moving Open in Editor to another chord
and giving ⌘E to Use Selection for Find.

## Revisit if
Tokens (facets) in the search fields; a table's sideways scroll to a match; Today/Systems/Agent Context get big enough to
need the background path.
