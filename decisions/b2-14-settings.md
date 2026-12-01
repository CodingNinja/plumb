# b2-14: Settings window, native tabs, window history

Date: 2026-11-27. Task: b2-14 (settings-tabs-history). Related: b2-13 (link opener), design/quality-bar.md.

## Context
The Mac app had no Settings scene, New Tab / New Window re-focused an existing window, the reader window had no real
history and gestures, and shell lists could only open a document in a separate reader window.

## Decisions

1. **Settings scene** (`Settings { SettingsView() }`, PlumbShell/Settings). ⌘, and "Settings…" come from SwiftUI. Toolbar-tab
   `TabView`, panes in §4.5.21 order (Companion is deferred, so no pane). Fixed width, height follows the pane
   (`fixedSize(vertical:)`), reopens on the last pane (`@AppStorage("settings.lastPane")`), Esc closes.
   `SettingsPane.show(opening: openSettings)` takes other code to a pane.
2. **Spec delta (APP_DESIGN §4.5.21), for PO approval:** General gains **Open links in: Same tab / New tab / New window**
   (`@AppStorage("reader.openLinksIn")`, `LinkOpenPreference`, default Same tab, like Safari). It applies to links in
   documents and, through `DocumentOpening`, to every list and card that opens a document.
   Also General is split into Reading / Editing / Startup sections.
3. **Built in General (the app already supports them):** Open links in; Preferred editor (Automatic or an installed one of
   Cursor, VS Code, Zed, Xcode, Sublime Text, BBEdit, with real names and icons from NSWorkspace; `ShellEditor.open` honours it);
   Launch at login (`SMAppService.mainApp`, status re-read whenever the window or app becomes active, "needs approval"
   with an Open System Settings button); Show in menu bar (`MenuBarExtra(isInserted:)`, key `shell.showInMenuBar`).
   Delta: the spec's "choose" editor (any app) and "most recently used wins" auto-detect are not built; Automatic is the
   system's choice per file type.
4. **Not built (text only, "Coming in a later version"; the task id is in the tooltip):** Keep running in menu bar, Reader style,
   Reader text size, Appearance, Default lens, and every section of Repositories, Intelligence, Notifications, Agents & API,
   Annotations, Privacy, Advanced. Builder: Settings panes (M7c). No disabled or fake controls. When Reset Plumb and Remove
   integrations are built they use the destructive role plus a confirmation that names what is deleted.
5. **Copy:** plain words; the spec's "ledger", "snapshot" and "router" are not in user text ("Your judgments", "Models").
   Delta: the Repositories list says "location, status, last check, size" (no snapshot count).
6. **Native tabs.** Main and reader windows share one tabbing identifier (`WindowTabbing.identifier`), so Merge All Windows
   joins a screen and a document. Tab mode stays automatic (⌘N is a window; the system "Prefer tabs" setting still applies); tabs
   the app opens are added with `addTabbedWindow` (`WindowTabbing.open(asTabOf:inBackground:)`). `WindowRoute` gained
   `instance: UUID?`: `WindowGroup(for:)` focuses a window with an equal value, so File > New Tab / New Window now open
   `route.inNewInstance()`; `WindowModel` drops the instance, so history never sees it. Every tab owns its WindowModel (shell)
   or ReaderWindowModel (reader) and so its own history.
7. **One history per reader window.** b2-13's stack was replaced by `NavigationHistory<DocumentRoute>` (PlumbShell, pure, 100
   steps). `followInSameTab` (b2-13's seam) now calls `navigate(to:)`. Back/Forward reload the document without repeating
   the route's anchor, Verify sheet or evidence mark; the reading position is saved per document at every scroll stop, so
   Back lands where the reader was. ⌘[ ⌘] (Go menu) and toolbar Back/Forward in both kinds of window.
8. **Where documents open from a shell screen.** A shell window has no reader inside it (the reader is its own window kind),
   so from a list or card "Same tab" and "New window" both open the document's reader window (focusing an equal one); "New
   tab" adds it to the current window's tab group. `DocumentOpening` resolves the placement exactly as `LinkOpener` does
   (`Placement(modifiers:preference:)`): ⌘ = new tab behind (Safari), ⌘⇧ = new tab in front, ⌥ = window. Documents and
   Timeline tables also get ⌘↩ (tab), ⌥↩ (window) and context menu Open / Open in New Tab / Open in New Window.
   Embedding the reader in the shell window (so "Same tab" replaces the screen) is a larger change and is not done.
9. **Gestures** (`historyGestures`, both window kinds): two-finger swipe through `NSEvent.trackSwipeEvent` (follows the
   system "Swipe between pages" setting; dampened when there is nothing to go to; horizontally scrollable content keeps
   the gesture), three-finger / Magic Mouse `.swipe` events, mouse buttons 4 and 5. The page does not follow the finger.
10. **Titles:** shell windows are titled with the screen and subtitled with the repository (or "All repositories"); reader
    windows keep the document title with its path as subtitle. Proxy icon not done.

## Revisit if
The reader moves into the shell window (then one history per window replaces the two), or a Settings pane needs more than a
page of controls (then use a sidebar layout like System Settings).
