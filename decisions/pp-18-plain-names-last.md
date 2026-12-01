# pp-18: plain names, the last pass (2026-11-27)

Follows pp-07 and pp-17. In the reader profile Findings, Systems, Timeline, Agent Context and "AI agent" are not shown as a page
name, label or chip in the areas below. The developer profile is unchanged (its strings are untouched).

## Rules used
- Page names come only from `PageNames` (`PageNames.title/string(of:register:)`), never a typed copy: Today's Findings and
  Conflicts chips, the "SYSTEMS" overview header (now the Systems page's name, upper-cased by `textCase`), the Today inspector
  section (`InspectorSectionKind.title(findingsPageName:)` takes the name from the caller, so PlumbDesign keeps no copy),
  File/Folder "Open <page> to see this" / "Show N more in <page>" (the page name is an argument), the "<page> open as" setting
  title (`ProfileSetting.plainTitle`), `SidebarModel.title(of:)` (now delegates to `PageNames.title`).
- A concept noun inside a sentence ("system", "finding", "AI agent") has a `...plain...` catalog key, chosen by
  `register == .plain` at the call site (keys insert `.plain` after the first segment: `knowledge.plain.*`, `word.plain.*`,
  `systems.plain.*`, `file.plain.*`, `folder.plain.*`, `window.count.plain.*`, `card.plain.*`, `todaycomp.plain.*`).
  Words: "system" becomes "project area", "finding" becomes "thing to check", "AI agent" becomes "AI assistant".
- Views read `@Environment(\.wordRegister)` (set by `followsProfileWording()`, now also on `TodayScreen`) or `@AppStorage(profile)`.
  Code that builds a string when asked (Knowledge words and lenses, system card health lines, Today row spoken text, receipt group)
  reads `PageNames.currentRegister`; those are not re-built the instant the profile changes (see handoff).
- `KnowledgeText.wp(key, english, plain:, plainEnglish)` is the one helper for `w(...)` words with a plain variant.

## Deliberately kept (developer names a reader may still see)
- Settings > General page-names picker "Technical terms (Findings)", and the developer card summary "Repositories, branches and
  findings": they describe the developer choice to a person choosing a profile.
- `brief.system` ("System: x") and the other lines of the copied Markdown brief: that text is pasted into an AI tool, not shown.
- "Edit > Copy Agent Context does the same" in the plain brief tooltips: the menu item's real name until Commands is re-worded.
- Unused catalog entries (no code references them): `knowledge.detail.system`, `knowledge.group.system`, `knowledge.detail.why`,
  `knowledge.systems.table`, `knowledge.systems.mode.help`, `knowledge.systems.title`, `knowledge.directives.empty`,
  `knowledge.stacks.empty`, `knowledge.agentContext.stacks`, `knowledge.column.agents`, `knowledge.column.agent`,
  `systems.gallery.a11y`, `systems.health.drifting/stale/notChecked.help`, `card.agent_says`. Removed the dead
  `sidebar.a11y.agent_context`.
- The developer-register values themselves (ShellCore `sidebar.*`, `Lenses`, the developer branch of every pair above).

## Spec deltas
None. Needs a decision later: the plain chip "Documents that disagree" is long for a chip (truncation not measured).
