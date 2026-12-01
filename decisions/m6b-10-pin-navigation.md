# m6b-10: pin navigation, focus and activation

**Context.** §4.5.9: ⌘L / ⇧⌘L next/previous pin; clicking a pin unfolds its evidence card inline. Menu wiring is m6b-27's; the card is m6b-22's, through m6b-05's inline accessory host.

**Decision.**
- `nextPin()` / `previousPin()` step through every pinned overlay the view shows, in source order (pins behind "+n" included), and wrap. With no focused pin they start from the top of the visible text. Each step scrolls the pin's start into view (`scrollRangeToVisible`), draws an accent focus ring around its marker (or its "+n"), and posts a VoiceOver announcement with the marker's spoken label. The text selection is not changed.
- `activateFocusedPin()` (Return) and a click both call `onPinActivated(overlay, GutterBlockRange)`; the block range has the block id (for `insertAccessory(below:)`), its source range and its installed range. A click also moves the focus to that pin.
- Clicks: a transparent `GutterHitView` covers the text view and answers `hitTest` only over a pin (a marker's slot in its row, 20pt tall; the leftmost marker and "+n" reach to the gutter's left edge), so everything else goes to the text view. Pins get a pointing-hand cursor rect.

**Why.** Keeps the gutter usable from the keyboard and VoiceOver without moving the reader's selection, and keeps click handling out of the text view's own event code (m6b-05's file).

**Revisit if** m6b-25's rotors or m6b-27's menus want a different order (for example claims before findings) or selection-based focus.
