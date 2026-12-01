# pp-08: one card language

Context: Documents drew its own `DocumentCard` (a copy of the design system's `KnowledgeCard` with 0 to 2 summary lines and a health
line), the Systems gallery drew `SystemCard`, and the folder and file pages drew a third kind of box. design/product-pages.md section 3
asks for one card anatomy.

## Decisions

- **`KnowledgeCard` (PlumbDesign) is the one document card; `DocumentCard` is deleted.** The model gains `summaryLines` (0 to 3, default
  3, so the reader's hover peek is unchanged), `compactMeta` (the meta line without the length, for a narrow card), and the card gains
  `isSelected`. Documents' grid, the hover peek and the catalog all draw it.
- **Health line replaces the freshness dot.** The card shows the phrase as a mark plus words ("May be out of date", tooltip says what it
  means and what to do, VoiceOver says the same) through the new `DSHealthLabel`. The dot was a colour-only mark beside the seal and said
  nothing in words; the seal stays (it adds the claim-level detail). The hover peek therefore also loses its dot and gains the line.
- **Card text is precomputed.** `KnowledgeCardModel` fields are now `let`, and the health title, tooltip and the VoiceOver sentence are
  worked out in `init`. Documents builds a card's model when it first scrolls into view and keeps it while the row is unchanged
  (`DocumentCardModels`, capped at 2,000), and `DocumentCardPresenter` makes one `RelativeDateTimeFormatter` instead of one per card.
  Systems cards were already precomputed (`SystemCardContent`); the folder and file models build theirs when the systems load.
- **One surface.** `dsCardSurface` (PlumbDesign, `DSCardSurface.swift`) holds padding 16, radius 14 (continuous), raised background,
  optional 2 pt top rule, e0 resting and e1 on hover, the 2 pt accent selection ring and a 0.12 s hover ease that Reduce Motion turns
  off. `KnowledgeCard` uses it. `SystemCard` is owned by another agent and still has its own copy of the same values (they match
  today); it should switch to `dsCardSurface` so they cannot drift.
- **Systems on the folder and file pages use `SystemCard`** through `SystemCardLink` (Folder/): click, Return or Space opens the
  system's folder page, tooltip lists its folders, VoiceOver gets the same default action. Folder Overview: the "Main areas" are system
  cards (subfolders, when there are no systems, stay as the plain folder cards, because a folder is not a system), plus a card for the
  system the folder is or sits in ("This folder is a system" / "Part of this system"). File page: every system whose folder holds the file,
  innermost first ("System" or "Systems").
- Grid: adaptive 240 to 340 with 16 pt gaps on every page (Documents' own widths).

## Choices to approve / spec deltas

- `DSHealthPhrase` gained `symbol`, `tint` and `tooltip`, copies of what PlumbShell's `HealthPhrase` has (`HealthPhrase` should read them
  from `DSHealthPhrase` in a later task; `HealthWords.swift` was outside this scope). Same shapes and colours today.
- `health.card_spoken` in Health.xcstrings is now unused (the design system's sentence already says one health phrase); not removed (outside scope).
- A planned system with no folder shows its card but it is not pressable (nothing to open).

## Revisit if

`SystemCard` moves onto `dsCardSurface`; decisions and ideas cards (product-pages section 3) are built on it too.
