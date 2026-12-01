# nav-04: systems-drill
Next step: lead merges into master
Status: ready

Spec: design/ideas.drill-in-navigation.md section 12, row nav-04.

## Done
- Systems Gallery and Map now run on `DrillContainer` (Knowledge/SystemsScreen.swift): the card becomes the page, the
  siblings are the named narrow column (native List, icon + name + health word), Back reverses, Esc is the container's.
  Where you are is `\.drillPlace`; without a window the screen keeps its own `DrillPlace.local`.
- Deleted: `SystemsRail.swift`, `SystemsOpenLayout.swift`, `SystemsPlace.swift` (with `SystemsMotion`,
  `SystemsReturnMemory`, `SystemHero`), the `systemsPlace` shim and its environment line in `ShellWindowRoot`, and the
  toolbar "‹ Systems" button (it was in SystemsScreen's toolbar, not WindowToolbar.swift; nothing touched there).
  Unused `systems.nav.*` strings removed from SystemsGallery.xcstrings.
- Icons wired (nav-03): `SystemsIcons.shared` store (Knowledge/SystemsIcons.swift), `assign` runs when the list loads.
  Cards (icon beside the name), rows and the page title show it. The page icon is a button with a tooltip and VoiceOver
  label ("Icon for Billing. Change icon."). "Change Icon…" is in the card, column-row and table-row context menus and in
  Edit (`ChangeIconMenuItem` in Knowledge/SystemsIcons.swift, one line in `Commands/ShellCommands.swift`), disabled when
  nothing is selected or open, and on the bare Map. Undo is the store's.
- Page: `SystemPage` takes `icon` and `loadKey` (sections load for the debounced key; the header is the row's at once)
  and marks its title with `.drillPageTitle()`.
- Card: `SystemCard(icon:)` also marks surface, icon and title as flight sources (only when an icon is given, so the
  folder/file pages are unchanged). `SystemRowContent` builds a column row from `SystemCardContent` + symbol.
- Gallery: reveals (scrolls, no animation, focuses) the card Back returns to; keeps its anchor in `DrillReturnMemory`.
- Navigation/ (nav-01 files, additive): `DrillContainer`/`DrillColumn` take optional `rowMenu` and `rowAnchor` hooks, so
  a page can give column rows a context menu and a popover anchor.
- States: loading/failed/still reading/filtered ("4 of 12 shown · Show All") feed the column's top line.
- Tests (lead's addition): `SystemsGalleryTests.swift` motion test now checks `DrillMotion`; also fixed nav-02's
  leftover `WindowSidebarAndHistoryTests.swift` (`step` -> `drill`) so `swift build --build-tests` compiles. Nothing deleted.
  `SystemsMapTests`, `DecisionIdeaCardTests` needed no change.

## Not done / follow-ups
- Not run on screen with motion; see Progress log for what was looked at. Flight timing, the sidebar slide, row targets
  vs the real List, keyboard and VoiceOver are unverified.
- "Offline" column state is not wired (the list model has no offline signal). "Still reading with rows" is not shown (the
  model only reports indexing while the list is empty).
- Map to page flight is nav-06; deeper drill inside the page is nav-05 (`context.nested` is ignored).
- Plain-register card summary etc. unchanged. Icon keywords English only (nav-03).
- Stale comments in SystemsViewMode.swift/m89-10 notes untouched.

## Tests owed (nav-12)
- SystemRowContent mapping (tone, healthSymbol); icon assign on load (stable across reloads); Change Icon from each
  anchor; Edit item enabled/disabled; entering from a card selects it; List mode never drills.

## Gotchas
- One icon store per app (`SystemsIcons.shared`); tests/renders that build SystemsScreen write the real icons file unless
  they inject `\.systemIconStore`.
- The popover points at a hidden `Color.clear` behind the card, row or page icon (`iconAnchor`).

## Needs
Nothing.

## How to verify
`swift build --build-tests` in clients/apple/packages/PlumbShell (via slot) and the Plumb scheme xcodebuild.

## Progress log
- 2026-11-27T15:18Z started
- built: PlumbShell + tests + full Plumb xcodebuild pass; app launched against a demo plumbd but screen capture was not permitted, so NOT looked at
- 2026-11-27T15:36Z built
- 2026-11-27T15:36Z built
