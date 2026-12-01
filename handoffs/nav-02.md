# nav-02: window-drill
Next step: lead lands on master
Status: ready

Spec: design/ideas.drill-in-navigation.md sections 3-5 and 9 (menus). Lead approvals as recommended in section 11.

## Done
- `Core/WindowRoute.swift`: `step: String?` is now `drill: DrillPath?` (internal; `withDrill(_:)` builds a drilled route).
  Custom Codable: an old saved `step` string decodes as `DrillPath(item: step)`; a saved `drill` decodes as is; only `drill`
  is written. The public init lost its `step:` parameter (nothing outside the shell used it).
- `Window/Model/WindowModel.swift`:
  - `drillHidesSidebar` (set on every route change, true while drilled unless the window stopped auto-hiding) and
    `drillAutoHideStopped` (set when the person shows the sidebar during a drill; saved). `sidebarVisibility` folds the first
    in without touching `preferredSidebarVisibility`. `toggleSidebar()` shows/hides what is on screen; showing during a drill
    sets the stop flag.
  - History: `enterDrill(_:)` pushes; `selectDrill(_:)` REPLACES the step (and drops a nested step on the same item);
    `enterNestedDrill(_:)` pushes; `leaveDrill(to:)` takes Back when the last step is that place (so Forward returns), else
    pushes. `show(sameDestination)` while drilled = leave to the overview (breadcrumb "Systems", the sidebar row).
    `goUp()` climbs one drill level before the destination's parent; `canGoUp` is true while drilled.
  - The sidebar slide shares the drill spring: `apply` wraps the route change in `DrillMotion.perform` whenever the route
    enters or leaves a drill (every path: toolbar, ⌘[, swipe, breadcrumb, Esc). Restoration and `settle` apply with no motion.
  - `showsDrillColumn` (⌃⌘L preference, saved), `drillColumnFits` (measured), `drillColumnIsShowing`,
    `toggleDrillColumn()` (when the list can't fit beside the sidebar, showing it slides the sidebar away for this drill).
  - `drillDescription` / `drillNestedTitle`: the names the breadcrumb needs, told by the page.
  - `Restoration` gained optional `drillAutoHideStopped` and `drillColumnHidden` (old saves still decode).
- `Window/Views/ShellWindowRoot.swift`: injects `\.drillPlace` for systems, decisions, ideas, findings, documents, agents and
  agent context; column visibility compares with what is on screen; measures whether the column fits
  (`DrillMetrics.minDetailWidth + minColumnWidth`). `\.systemsPlace` stays as a shim over the same drill until nav-04 deletes it.
- `Window/Chrome/Breadcrumb.swift` + `WindowToolbar.swift` (small edit; the view is there): `Repo › Systems › Billing`, then
  `› <nested card>`. The collection segment leaves the drill; the item segment goes up from a nested card. While the list is
  hidden (⌃⌘L or no room) the collection segment becomes a split menu: click = overview, arrow = siblings + "Show Systems List".
- Commands: `view.drillList` (View › Show/Hide *Systems* List, ⌃⌘L), `Commands/DrillListCommand.swift` (the `DrillListHosting`
  protocol, titles named for the page), one line in `ShellCommands.swift`, one case in `PaletteCommands.swift`.
- `Navigation/DrillPlace.swift`, `DrillContainer.swift` (nav-01's, small additive edits): `DrillPlace.showsColumn`,
  `.describe`, `.describeNested`; the container reads the window's `showsColumn` when it has a place, and calls `describe` itself.
- Lead's addition: `ShellWindowRoot` sets `.environment(\.repositoryLocalRoot, sidebar.currentRepo?.localRoot)` on the destination content (key from Library/RowCommands.swift, already in this branch) for qa-04's row commands.
- Strings: `Window.xcstrings`, `Commands.xcstrings`.

## API for nav-04 (and nav-05, 07-11)
- Nothing to wire for the list: inside `DrillContainer`, read `\.drillPlace` is automatic; do not pass `showsColumn` (the window's
  wins), and do not call `describe` (the container does, with `rows` titles).
- Replace `\.systemsPlace` with `\.drillPlace` (`place.item`, `place.nested`, `enter(key)`, `select(key)`, `enterNested(ref)`,
  `leave()`); then delete `SystemsPlace`, the shim in `ShellWindowRoot.systemsPlace` and its `.environment(\.systemsPlace, ...)`.
- nav-05: a deeper page calls `place.describeNested(ref, title)` as it appears so the breadcrumb's last segment shows its title
  (until then it says the page kind, e.g. "Decisions").
- Row titles must be the names the breadcrumb should show (it takes them from `rows`).

## Not done / follow-ups
- Not run on screen (token-limit mode): the sidebar slide sharing the spring, the Menu with primaryAction in the breadcrumb, and
  `onGeometryChange` fit measurement are untested in the real window. The sidebar animates only if `NavigationSplitView` honours
  `columnVisibility` changes inside `withAnimation` (expected on macOS 26; not seen).
- The item name in the breadcrumb comes from the container's `describe`, which runs on appear, when the list size changes and
  when the open item changes; a rename of an existing row does not refresh it until one of those.
- Until the page has described its rows (a relaunch into a drill, before the list arrives) the breadcrumb says "Opening…".
- "Picking another item replaces the step" is done in the model; the container already calls `place.select`.
- The detail width threshold ignores the `@ScaledMetric` growth of the column's minimum at big text sizes.
- **[DONE for Change Icon…: nav-04 5ae37e69]** Edit › Change Icon… and the Go menu items were not part of this task.

## Tests owed (nav-12)
- WindowRoute: old `step` JSON decodes to `drill`; round trip; hash/equality include `drill`.
- WindowModel: enter pushes, select replaces (and drops nested step), enterNested pushes, leave takes Back when it matches,
  `goUp` order, `show(same)` leaves, `drillHidesSidebar` set/cleared by goBack/goForward/open, stop-auto-hide after toggling
  during a drill, `preferredSidebarVisibility` never touched by auto-hide, restoration round trip incl. old saves with neither
  new field, `toggleDrillColumn` with `drillColumnFits == false`.
- Breadcrumb segments with drill, nested, folded, siblings only while the list is hidden.
- Commands: registry list now has `view.drillList` (CommandRegistryTests' expected ids, the shortcut table: ⌃⌘L unique);
  handler enabled only while drilled; palette title.

## Gotchas
- `WindowRoute.init` no longer takes `step:`.
- Commands.xcstrings: entries were inserted after `cmd.view.sidebar.alt`, not at the end, to keep clear of qa-01.

## How to verify
`tools/agents/slot run -- swift build` in clients/apple/packages/PlumbShell, and the full app xcodebuild line in b2-common.md.

## Progress log
- 2026-11-27T14:46Z started
- 2026-11-27T15:07Z built; swift build + xcodebuild pass after merging master
