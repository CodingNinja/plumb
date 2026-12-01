# b2-52: Systems Gallery and the View-as switcher

- **Four views, not three.** The brief says Gallery / Map / List (⌥⌘1-3). The coverage treemap already existed, so it stays as a
  fourth entry, Coverage Map (⌥⌘4), rather than being lost. A later task can fold it into List or drop it.
- **Gallery sits in the same split as the list.** Cards fill the left pane; the System page shows on the right when a
  card is clicked or Return is pressed. Same behaviour as the table and the coverage map, so the page, Back and the
  inspector need no new wiring. A full-width grid with a push to the page would be a later polish.
- **Profile default.** `SystemsPage.viewSetting` (id `systems.view`): reader opens on Gallery, developer on List. The
  window's choice is `@SceneStorage("systems.view")` as a `ProfileChoice`, like the folder page, with the profile seal on
  the switcher.
- **Card words come from the list's facts only.** The list has no summary text, so the "one plain line" is built from the
  system's folders and status ("Code in Sources/Billing"). A real summary (SystemSummary lives on systems.get) needs a
  `summary` field on systems.list: a backend change, not done here.
- **Decisions count.** `systems.list` carries no decision count. `SystemsScreen` takes `decisionCounts: [String: Int64]?`
  (by system key); with nil the cards show documents only. The host must supply it (see handoff, Needs).
- **Health line** is worded in one place, `SystemHealthWords.line(for:)`, so it can move to the shared health words.
- **Unbuilt note.** The Map view shows "Not built yet: sys-map-backend" in its message (the brief asks for the task id there).
  quality-bar section 7 prefers the id only in help text; the lead may want to move it.
