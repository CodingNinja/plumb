# m6b-27: the Mac reader window (decisions)

## One reader connection, separate from the shell's
Context: `ShellScenes` keeps its `ShellAppModel` (and its one PlumbClient) private, and M7a is changing that file's neighbours at the same time. The reader needs a client that says hello with `local_files`, `open_in_editor` and `render_mermaid`; the shell's says `local_files`, `open_in_editor`, `native_notifications`, `quick_look`.
Decision: `ReaderAppModel` (Features/Reader) owns its own `PlumbClient` (client name `plumb-mac-reader`), shared by all reader windows, with the shell's launch options (`-PlumbSocket`, `-PlumbFixedClock`) plus `-PlumbOpenDoc`. Two connections per app instead of one.
Why: no edit to M7a's files; AM1 §3 only needs the app to be a client of plumbd, and the daemon serves several clients.
Revisit if: M7a's wiring hands the shared client (or a `ReaderEnvironment`) to the scenes; then `ReaderAppModel.client` becomes that one and the second hello goes away.

## Reader menus: the registry's chords and titles; the shell's Inspector and Hypotheses items
Decision: the reader draws the entries `ShellCommandRegistry` already lists for `.m6b` (key chords and titles from PlumbShell's Commands catalog, one source with the shortcut window). Show/Hide Inspector (⌥⌘I) and Show/Hide Hypotheses (⇧⌘H) are the shell's own View items; a reader window answers them by publishing `ReaderWindowCommandTarget` (a `ShellWindowControlling`) as the focused `windowCommandTarget`, so there is no second item with the same key. The Sidebar item stays enabled in a reader window and does nothing (the shell's item has no way to say "not here"); the Go items stay disabled (no back/forward/up).
Why: duplicate menu items with one key equivalent are ambiguous; one registry is the rule (M7a2's menu test enumerates against it).
Revisit if: `ShellWindowControlling` gains `canToggleSidebar`; then the reader says false.

## Reader strings live in Resources/Reader.xcstrings; the Document menu
Decision: strings of the chrome (toolbar, Reader submenu title, sheet close) are in `Reader.xcstrings` (table "Reader", the scope narrowing of 2026-11-25), looked up through `ReaderText`. Menu titles of registry commands come from PlumbShell's `Commands` table. The "Document" menu (Verify, Show Implementation, Open in Editor, Go to Successor, pins) is a `CommandMenu` titled with the registry's `menu.document`.
Revisit if: M7b adds History and Compare to the same menu; then the two tasks must agree on one `CommandMenu(.document)` (two scenes each declaring a menu of that name would show two).

## Finding the text view
The screen (m6b-20) builds its `ReaderTextView` privately. The window hooks the pins (gutter), the evidence card, the hover peeks and the Thread to it through `ReaderViewLocator`: an NSView behind the screen that finds the `ReaderTextView` in the window's views (the gutter comes from the `GutterDecoration` in the view's extensions). No change to PlumbRender's screen. It re-reports whenever the document, its block count or the layout generation changes.
Revisit if: `ReaderScreen` takes a `onTextView:` hook.

## Source and Changes modes
`ReaderScreen` draws Rendered only (and the over-2-MB source list). Source and Changes use `SourceModeModel` / `ChangesModeModel` (m6b-19) in a `ReaderTextView` of their own (`ReaderModeContent`), with the same paper. Text size and style changes rebuild them; Source loads the next page at each scroll stop while the file has more lines.

## -PlumbOpenDoc and anchors
`-PlumbOpenDoc <value>`: a `plumb://repo/<id>/doc/<uid>#anchor` link, a `d_` document uid (first repository) or a repository-relative path. A launch-only window (a `WindowGroup(for:)` presented with no route) resolves it and sets its own route, so it also restores. An anchor sets the session's reading position to the heading's source offset once the first page is in; the screen then opens there (it restores that position as it installs).

## Wrap Code Lines
`ReaderSession.setWrapCode(_:)` (PlumbRender; the lead granted this one method and its test) next to `setStyle`: a changed choice rebuilds from the pages in hand.
