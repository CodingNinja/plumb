# sys-nav: going into a system (Gallery and Map)

PO feedback: clicking a system should not just add a panel on the right; the systems should animate to icons on the
side, or the screen should "go into" the system with a way back. The lead combined both (Photos / Xcode style).

## What it does
- **Gallery and Map: going into a system.** Click, Return, VoiceOver's default action, a double-click or Return on the
  Map, "Open <system>" in the Map's panel, or the palette. The System page takes the whole window width. The other
  systems become a rail on the left: a small cube icon, the name and the health shape (the same shape, words and tooltip
  as the card). The open one is highlighted. Clicking another switches the page in place.
- **Back.** A toolbar button always visible while a system is open, named "Systems" with a chevron (as Photos' "Albums"),
  Esc (it is the button's cancel shortcut), and the window's history: ⌘[, Go > Back, the toolbar's back arrow and the
  two-finger swipe (needs the window patch below). Back returns to the gallery at the same scroll position
  (`SystemsReturnMemory`) or to the map at the same zoom and shift (`SystemsMapModel.savedViewport`; the map's model is
  owned by the screen so the picture and the pick survive).
- **List keeps Mail's table plus the page beside it.** That is deliberate: List is the developer's dense view, where
  you compare rows while reading one. Gallery and Map are for browsing, so they use the whole window. (Recorded as a
  difference between views, for the PO.)
- **No right-hand detail panel in Gallery or Map.** The Map's own panel for a picked line (its evidence) stays: it is
  about a connection, not the system page.
- **Switching view while inside a system** (View > as ...) leaves the system first, so the new view is what shows.

## Motion
- Gallery to page: the open card's surface (matched geometry) grows over the page area and fades to reveal the page
  (about 0.4 s, `.smooth`); every other card's surface slims down into its rail row and then the row's surface fades.
  Only surfaces travel; words cross-fade, so text never re-flows mid-move (no layout thrash).
- Back is the same change run backwards through the same animation (`.animation(value:)` on the container, so every back
  path animates, not only the button). Known asymmetry: the open card has no surface to come from on the way back (the
  grown surface is gone once settled), so it fades in while the others fly out of the rail.
- Map to page: the map's nodes are drawn in a Canvas, not views, so there is nothing to match. The page and rail
  cross-fade in. A node-to-page zoom would need the node's screen frame; later polish.
- **Reduce Motion**: no matched geometry, no surface; a 0.15 s cross-fade for both directions.

## Accessibility and keyboard
- The rail is a labelled group: VoiceOver reads "Systems, 7 items"; each row reads "Billing, Up to date" with the hint
  "Shows this system's page." The health shape is hidden from VoiceOver because the words say it (same words in the tooltip).
- Rows are focusable: Up and Down move, Return switches the page. Arrows do not switch by themselves, so holding an arrow
  never starts a page load per row.
- The rail is a fixed 220 pt wide; rows are one line (name truncates), so nothing moves when names or health change.
- Rows are built from `SystemCardContent`, worked out once when the list changes, never in `body`.

## Window history ("into Billing" is a history step)
`SystemsScreen` reads `\.systemsPlace` (`SystemsPlace`: the open key, `enter`, `leave`). The window supplies it so a
system is a step of `WindowModel`'s back/forward stacks. That needs two files outside this task's scope (Core and
Window): see `handoffs/sys-nav-window-history.patch` (adds `WindowRoute.step`, included in equality, and injects the
environment value in `ShellWindowRoot`). Until it is applied the screen keeps the open system itself: the toolbar button
and Esc work, and ⌘[ and the swipe go to the window's previous place instead.
- The "Systems" button leaves with the window's Back when the last step was the gallery or map (so Forward returns into
  the system); otherwise it opens the gallery as a step of its own.
- Switching systems in the rail is a step too, so Back from Accounts goes to Billing; the "Systems" button always goes up.

## Not measured
Frame cost of the grow animation on a big gallery, and the rail with hundreds of systems (rows are lazy). Timing only
warns, and the perf pass owns it.
