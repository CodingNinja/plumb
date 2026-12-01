# nav-03: system-icons
Next step: lead lands on master; nav-04 wires it
Status: ready

## Done
All in `clients/apple/packages/PlumbShell/Sources/PlumbShell/Navigation/Icons/` (spec: design/ideas.drill-in-navigation.md §7):
- `CuratedSymbols.swift`: 160 SF Symbols (all verified to exist on macOS 26 with NSImage(systemSymbolName:)), each with a
  plain name, keywords and folded match words. `CuratedSymbols.generic` = `square.stack.3d.up`.
- `SymbolMatcher.swift`: `KeywordSymbolMatcher` (name 3, folders 2, summary 1; ties by list order) and `SymbolWords`.
- `SystemIconPicking.swift`: the M9 seam (`SystemIconPicking`, `SystemIconInput`). Only the keyword version exists;
  the AI one is follow-up nav-ai-icon.
- `SystemIconStore.swift`: `SystemIconStore` (@MainActor @Observable), `SystemIconPersisting`, `FileSystemIconPersistence`
  (JSON at `<data dir>/shell/system-icons.json`, `$PLUMB_DATA_DIR` aware, atomic, background writes). No backend change.
- `ChangeIconPopover.swift`: the Reminders-style popover, `changeIconPopover(...)` modifier, `SystemIconImage`,
  `EnvironmentValues.systemIconStore`.
- `SystemIconText.swift` + `Resources/SystemIcons.xcstrings` (own table; nav-01 owns Navigation.xcstrings).
- decisions/nav-03-system-icons.md (spec deltas: stored origin, zero-score picks not stored, own string table).
Proof: `swift build` of PlumbShell (via slot) is clean, no warnings in Icons/.

## API (for nav-04)
- `let store = SystemIconStore()` once per window/app; inject with `.environment(\.systemIconStore, store)`.
- `await store.assign(inputs, in: repoID)` when the Systems list loads (inputs: `SystemIconInput(key:title:folders:summary:)`).
- `store.symbol(forSystem: key, in: repoID)` -> symbol name; draw with `SystemIconImage(symbol)` beside the name.
- `.changeIconPopover(isPresented:system:among:repoID:store:arrowEdge:)` on the anchor view; the context menu, row
  action menu and Edit menu item only toggle `isPresented`. Titles: `SystemIconText.changeIconTitle`, `.useAutomaticTitle`.
- `store.choose(...)` / `store.useAutomatic(...)` take an `UndoManager?`; both register undo/redo with action names.

## Not done / follow-ups
- Tests (owed under nav-12): every curated symbol exists, unique ids/plain names, matcher scores and de-dup, stability,
  store persistence round trip, undo/redo.
- No render/screenshot of the popover, no VoiceOver or keyboard run on the real screen (code-level labels only).
- **[DONE: nav-04 5ae37e69 (Systems, Edit menu item, context menu)]** Not wired into Systems (nav-04). Edit menu item and context menu are nav-04.
- Keyword quality is not measured on real systems; keywords are English only (not in the catalog).
- `nav-ai-icon`: an AI `SystemIconPicking` conformance (M9).

## Gotchas
- Plain `swift build` does not compile .xcstrings, so plain names fall back to the English name in the list.
- Keyboard: arrows move the highlight from the search field; left/right only when the field is empty.

## Needs
Nothing outside scope.

## How to verify
`cd clients/apple/packages/PlumbShell && swift build` (use tools/agents/slot run).

## Progress log
- 2026-11-27T13:24Z started
- built and compiled clean
- 2026-11-27T13:38Z built: curated list, matcher, store, seam, picker, strings
