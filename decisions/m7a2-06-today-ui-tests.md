# m7a2-06: how the Today UI tests find things

## Context
XCUITest runs in its own bundle, which does not link PlumbShell and cannot change project.yml (hot file). The PlumbShell views are outside this task's scope, so no new accessibility identifiers could be added; the tests use the identifiers that exist (`today.card`, `today.card.action.<kind>`, `today.doneLine`, `today.quietStart`, `today.empty`) and the English labels.

## Decisions
- `-PlumbDumpCommands <path>` (host, Features/Shell/ShellCommandDump.swift): the app writes `ShellCommandRegistry.all` (owner, menu, titles, chord) as JSON, so the menu test compares the menu bar with the registry itself instead of a second list. Unit-tested in Tests/Shell.
- Fixtures: the tests read `fixtures-demo/manifest.json` (as_of) and `world/repos.json` (repo ids, quiet-start held count, menu-bar needs_you) by `#filePath`. The held count is the world's `quiet_start.held`, which is what the demo daemon's today.get reports.
- Done line: `TriageController.isDone` is true only when NEEDS YOU is empty, so five judgments in a repo with 13 items show no done line. testTriageFiveByKeyboard checks the dots; the done line is asserted in TodayAudit's empty-queue run.
- Keyboard focus has no AX query on macOS (`hasFocus` is iOS/tvOS only), so the list gets its first responder by one click in the first row's left margin; every triage key after that is a keystroke.
- A card that does not offer the planned key (C V H E X) gets the first judgment key it does offer, so five items are judged whatever kinds the demo's first items are; the keys pressed are printed.
- DocumentOpening stays absent: m6b-27's DocumentRoute has not landed.

## Revisit if
The shell gets a keyboard-focus identifier, a done line for partial runs, or the UI test bundle links PlumbShell.
