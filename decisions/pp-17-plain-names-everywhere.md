# pp-17: plain names everywhere (2026-11-27)

Follows pp-07 (decisions/pp-07-plain-names.md). One function names a page for the stored profile, wherever it is named.

## The one function
`PageNames` (PlumbShell/Commands/PageNames.swift): `title(of:register:lens:)`, `string(of:...)`, `current(_:)`. It is the same
choice `SidebarModel.title(of:)` makes (plain: `SidebarDestination.title(register: .plain)`; technical: the lens's
terminology), so the names live only in the pp-07 table (`ShellCore` catalog). `SidebarModel.title(of:)` should delegate to it
(it is outside this task's scope; two lines, owed with a grant).

`.followsProfileWording()` (same file) reads `@AppStorage(ProfileDefaults.key)` and sets `\.wordRegister` for everything inside, so
a screen re-words the instant the profile changes. Hosts apply it (Findings, Agents, Systems, Decisions, Ideas, Documents); the
Go menu reads the key itself. A menu or palette built when asked reads `PageNames.currentRegister`.

## Where it is applied
Screen headers (Findings, Agents, Systems, Decisions, Ideas, Documents), Findings lens names (Conflicts, Agent files come from
`FindingsFilter.title(register:)`, i.e. the table), the Systems back button and its VoiceOver/help text, Go menu and the
Keyboard Shortcuts list (⌘1-9), the palette (section headings, the kind chips, the "findings" read-back, empty text), Settings ›
General "Open new windows on", the reader inspector's tab, the About section and its button, the "appear when done" line, the
header seal hint, and the reader window subtitle (the folder in words for a reader; the full path stays in the header line's
tooltip and the About tab: a window subtitle has no tooltip of its own on macOS).

## Seam
PlumbRender cannot import PlumbShell, so `ReaderWording.findingsName` ("Things to check") repeats the table's plain Findings name.
A test must keep the two equal (owed). The reader's new strings carry English fallbacks in code
(`InspectorText.string(key, fallback)`); the PlumbRender catalogs are outside this task's scope, so the entries are owed
(see handoffs/pp-17.md).

## New reader-wording keys
Findings: `findings.plain.*`; SystemsGallery: `systems.nav.back.a11y.page`, `systems.plain.*`; Knowledge: `knowledge.plain.*`,
`word.plain.sort.open`; Palette: `palette.plain.*`.
