# nav-01: drill-in-core
Next step: lead lands it; nav-02 and nav-04 wire it in
Status: ready

Spec: design/ideas.drill-in-navigation.md (sections 1-5, 8, 9). All six section 11 decisions approved by the lead as recommended.

## Done
New folder `clients/apple/packages/PlumbShell/Sources/PlumbShell/Navigation/` (no other source file touched) and
`Resources/Navigation.xcstrings`:
- `DrillMotion.swift`: `DrillMotion.spring` (the one curve), `.reduced`, `.switchFade`, `.loadDebounce`, `.animation(reduceMotion:)`,
  `.perform(reduceMotion:_:)`; `DrillTimeline` (fade windows as fractions of the spring); `DrillFade` / `.drillFadeIn/Out`.
- `DrillPlace.swift`: `DrillItemRef`, `DrillPath` (Codable; a bare string decodes as the item), `DrillPlace`
  (`path/item/nested`, `enter`, `select`, `enterNested`, `leave`; `.local(binding)`), `\.drillPlace` environment, `DrillReturnMemory`.
- `DrillRowContent.swift`: protocol `DrillRowContent` (id, key, symbol, title, healthText, healthHelp, tone, healthSymbol default),
  `DrillTone`, `DrillCollection` (id, title, plural, singular), `DrillListState` (section 8 states).
- `DrillFlightLayer.swift`: anchor preferences `.drillSource(key)`, `.drillSourceIcon(key)`, `.drillSourceTitle(key)`, `.drillPageTitle()`;
  `DrillFlightStyle`, `DrillMetrics`, `DrillFlightGeometry` (computed row targets), `DrillStandIn`, `DrillFlightLayer`.
- `DrillRow.swift` (icon is a parameter), `DrillColumn.swift` (native List, state line, type-select, Home/End, resizable divider),
  `DrillContainer.swift` (phases, Esc, focus hand-off, announcements, restoration, item-gone, emptied collection),
  `DrillText.swift`, `DrillDemo.swift` (fake-data host and #Previews).

## Public API (all module-internal, like the rest of PlumbShell)
```swift
DrillContainer(collection: DrillCollection, rows: [Row], state: DrillListState = .ready,
               showsColumn: Binding<Bool> = .constant(true), style: DrillFlightStyle = .init()) {
    context in  /* DrillOverviewContext: isDrilledIn, phase, reveal (scroll+focus card), enter(key) */
} detail: { context in /* DrillDetailContext: key, row, loadKey (debounced), nested, enterNested, leave */ }
```
- Where you are comes from `\.drillPlace` (window). Without one the container keeps its own path.
- Cards: put `.drillSource(key)` on the card surface, `.drillSourceIcon(key)` / `.drillSourceTitle(key)` on its icon and title.
  Pages: `.drillPageTitle()` on the title. Pages build `Row: DrillRowContent` once when their list changes.
- Window side (nav-02): wrap drill route changes in `DrillMotion.perform(reduceMotion:)` so the sidebar slide shares the spring;
  set `drillHidesSidebar`; supply `\.drillPlace`; ⌃⌘L toggles `showsColumn`; breadcrumb and Go menu read `DrillPath`.

## Not done / follow-ups
- Never run on screen: the #Previews in DrillDemo.swift compile but I did not render or look at them (token-limit mode, no renders). Light/dark, flight timing, keyboard and VoiceOver passes are owed (nav-12).
- **[DONE: nav-02 323b9f8a (window, breadcrumb, menu), nav-04 5ae37e69 (Systems), nav-03 eb4b09c0 + nav-04 (Change Icon)]** Not wired into any page, the window, the breadcrumb or the menus (nav-02, nav-04). No Change Icon (nav-03).
- Spec items only partly there: new rows inserting without moving the selected row; column width remembered per page uses SceneStorage inside the container (works once a window hosts it).
- Deeper-drill flight inside the detail (nav-05) is not built; the container only passes `nested` through.
- Map node to page flight (nav-06) not built.

## Gotchas (for whoever touches this next)
- Not run: no test suites (token-limit mode). Owed under nav-12: DrillPath migration, place.local, geometry maths, state line copy.
- Row targets assume `List` rows land at `listInset + index * rowHeight` with the given insets. Not measured against the real List;
  a few points of error shows as a small settle at the end of the flight (then adjust `DrillMetrics`).
- Stand-ins stay mounted (hidden) so a change of progress animates them; their bodies re-run when the overview scrolls. Cost not measured.
- The sidebar collapsing changes the container width mid-flight; targets follow the live size, so I did NOT implement
  "a window resize mid-flight jumps to the end state" (it would cancel the sidebar slide). Decision in decisions/nav-01-flight-geometry.md.
- Back from a different item: the overview scrolls via `reveal`, then the flight starts one main-actor turn later (`Task.yield`).
- → into the detail uses `selectNextKeyView`; not exercised on screen.
- New rows inserting without moving the selected row is whatever `List` does; not specially anchored.

## Needs (files outside my scope, questions for the lead)
nav-02/nav-04 as in the spec.

## How to verify
`tools/agents/slot run -- swift build` in clients/apple/packages/PlumbShell; open the previews in DrillDemo.swift.
- 2026-11-27T14:11Z built; PlumbShell swift build passes
