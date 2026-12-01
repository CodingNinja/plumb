# b2-23: General settings that need no daemon

Date: 2026-11-27. Task: b2-23 (settings-general). Builds on b2-14 (decisions/b2-14-settings.md). Quality bar: design/quality-bar.md.

## Decisions

1. **Reader style and text size are two user defaults** (`reader.style`, `reader.textSize`, `ReaderPreferences` in PlumbShell).
   Every reader window starts from them (`ReaderAppModel.makeSession` passes `ReaderPreferences.context()`), and re-reads them
   whenever preferences change (`ReaderWindowModel.followSettingsChanges`), so a change in Settings shows in open documents
   at once. Both styles already existed in PlumbRender (`RenderContext.Style`, `DSReaderTypography`), so nothing new was
   drawn. The steps are the reader's own, 13 to 21 pt, one point apart, default 15.
2. **The View menu writes the setting.** Zoom In, Zoom Out, Actual Size and Reader > Style now write `reader.textSize` /
   `reader.style` instead of changing one window's session. So ⌘+ in one document changes every window and the Settings
   slider, and Settings changes show in the menu's checkmark. Before, size and style were per window and forgotten on close.
   This is a behaviour change (Safari's zoom is per site; Pages and Mail keep one size), taken because the PO asked that the
   menu stay in step with the setting.
3. **Appearance** is `NSApp.appearance` (System = nil), set at launch (`applicationWillFinishLaunching`) and on each change,
   so it reaches every window, the menu bar panel and Settings itself.
4. **Spec delta (APP_DESIGN §4.5.21 "Default lens"), for PO approval:** the setting is **New windows open on** with the nine
   sidebar screens (default Today), like Finder's "New Finder windows show". Reason: the lens (Build / Learn) has one shipped
   value (Learn is M13), so a lens picker would have one choice. It applies to File > New Window, New Tab and a launch with
   no saved window; the new window keeps the current repository and branch. "All repositories" has Today only. The lens
   picker comes back when Learn ships (`LensCatalog`).
5. **Keep running in menu bar** answers `applicationShouldTerminateAfterLastWindowClosed`: quit only when Show in menu bar is
   on and Keep running is off. With the icon hidden the setting is dimmed with the reason ("Needs Show in menu bar…") and
   Plumb behaves like Mail: closing the last window leaves it open in the Dock. Default on, as the spec says.
   Closing Settings as the very last window also counts as closing the last window.
6. **One explanation per setting, under its name, inside the row** (how System Settings lays out rows), not a block under the
   section. A section footer can only speak for the section, which is how two notes ended up merged under Startup. The
   sentence is hidden from VoiceOver as text and read as the control's hint, so it is spoken once. The sentence changes with
   the state: Launch at login says why it cannot be used; Keep running says it needs the menu bar icon.
7. **Launch at login** keeps `SMAppService.mainApp`. When the system cannot register this copy (an unsigned debug build) the
   switch is off and dimmed, and its own sentence says "Not available in this copy of Plumb." No enabled-looking switch that
   does nothing. (Hiding the row would also be right; a dimmed row keeps the setting discoverable, as System Settings does.)
8. **Preferred editor** now lists Automatic, the installed ones of Cursor, VS Code, Zed, Xcode, Sublime Text and BBEdit (found
   by bundle id through NSWorkspace; this was already so), and **Choose…** (NSOpenPanel, any .app, as a sheet; Cancel changes
   nothing). A chosen app is stored by bundle id if it is one of the six, else as `path:<app path>`, and shows in the menu
   with its icon. A chosen app that was deleted reads as Automatic. The spec's "most recently used wins" is still not built.
9. **A sample line** under the size slider draws "Documents read like this." in the chosen style and size, at a fixed height so
   the window does not resize while the slider moves.
10. "Coming in a later version" no longer appears on General: all five options are real. Other panes keep it.

## Revisit if
Learn ships (add the lens picker back beside New windows open on), the reader moves into the shell window, or the pane
grows beyond about 800 pt (then split Look and Opening into a sidebar layout).
