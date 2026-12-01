# lead-23: ⌘1-⌘9 follow the sidebar

PO decision (2026-11-25, after trying the app): ⌘N opens the Nth row the user can see in the sidebar, in the order
it is shown. The spec's fixed map (Today, Systems, Decisions, Ideas, Documents, Agent Context, Timeline, Agents,
Findings) was wrong for every lens that reorders the sidebar: ⌘8 opened what the user saw as row 9.

**Spec update for the PO: APP_DESIGN §4.4 (nine rows mapped to ⌘1–⌘9) and §4.7 (⌘1…⌘9 table) become "the Nth visible row in the current lens's order" (PO decision 2026-11-25).** This task does not edit APP_DESIGN.md.

## What "the Nth row" means

- Display order, not `sidebarOrder`: the sidebar draws Today first (when the lens shows it), then Knowledge, Sources,
  Activity, each section holding the lens's rows in the lens's relative order. `LensDefinition.visibleSidebarOrder`
  is that order, and `SidebarModel` draws from the same property, so the numbers cannot drift from the screen.
  Under Build: Today, Systems, Decisions, Ideas, Agent Context, Documents, Findings, Timeline, Agents.
- Rows the lens hides take no number. Saved Findings filters (child rows) take no number. At most nine rows are
  numbered (`numberedSidebarRows`). With fewer than N visible rows ⌘N is disabled and does nothing.
- A row that is visible but unavailable (everything but Today in "All repositories") keeps its number; ⌘N is disabled.
- ⌘0 is not navigation (unchanged: it is Actual Size in the Reader).
- A lens switch renumbers at once: the window's `lens` is derived from `lensID`.

## Design

- Registry: the nine fixed `go.today ... go.findings` entries become positional `go.row1 ... go.row9` (⌘1-⌘9, Go menu,
  group Global). Their handler resolves the Nth row of `context.controlling.lens.numberedSidebarRows`.
- Go menu: item N is titled with the row's name under the lens (Findings uses the lens's own word) and shows ⌘N. Only
  the visible rows are listed.
- Keyboard Shortcuts window: lists ⌘N with the row name under the device's current lens (the one new windows open
  with); numbers beyond the visible rows are left out. It cannot see a single window's lens, so a window whose lens
  differs from the device default can show different names there; the Go menu always follows the key window.
- Sidebar rows: tooltip "⌘N" and the VoiceOver hint "Shortcut: Command N" for numbered rows (`SidebarRow.shortcutNumber`).
- `SidebarDestination.shortcutNumber` and `forShortcut(_:)` are removed (they encoded the fixed map). `rows` stays as
  the set of nine rows, with no ordering promise.
- `WindowModel` takes an injectable `lensFor` (default `LensCatalog.lens(id:)`, which is Build until Learn ships in
  M13), so tests can stand a second lens in.

## Tests changed because they encoded the old fixed table

- `SidebarDestinationTests.nineRowsMapToCommandOneToNine` -> `nineRows`; the `shortcutNumber == 9` check on saved
  filters became "saved filters have no number in any lens".
- `CommandHandlerTests.goNavigation` and `allRepositories`: ids `go.rowN`, expected destination from the lens's
  display order.
- `CommandRegistryTests.menuRows`: Go menu ids are `go.row1 ... go.row9`. The §4.7 key table (⌘1-⌘9) is unchanged.
- `ShellWindowRootTests.breadcrumb`: its title closure used `shortcutNumber`; it uses the symbol name now.
- New: `ShortcutsFollowSidebarTests` (Build, a Learn-like lens, hidden rows, lens switch, registry, Shortcuts list) and
  `SidebarModelTests.shortcutNumbersFollowTheDrawnOrder`.
