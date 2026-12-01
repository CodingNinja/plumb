# qa-08: sidebar and scope decisions

- **Selection opens at once in "All repositories" (SB-03).** Each repository is a tagged list row. A click, an arrow key
  or Return on it opens that repository, the way Finder's and Mail's sidebars act on selection. Spec delta: none (the
  spec says the rows open the repository); the difference is that arrow keys now land on them.
- **Section headers are the system's (SB-05).** `Section("Knowledge")`, no custom font or colour. Collapsing is whatever
  the system sidebar gives (hover chevron). Not stored across launches.
- **Saved Findings filters (SB-04) were already gone** (pp-03 removed sidebar children), so nothing to disclose.
- **Counts explain themselves.** The spoken label keeps "Documents, 152" (tests and VoiceOver users rely on it); a new
  `SidebarRow.explanation` ("152 documents Plumb is keeping track of") is the VoiceOver hint and the tooltip's second line.
- **Scope pill (SCP-01..06).** The pill reads "main · 3 uncommitted" (the repository is named in the sidebar and the
  window title, so it is not repeated). VoiceOver: label "Scope", value "main, 3 uncommitted changes", hint "Choose a
  branch, worktree or tag to look at", all set on the Menu itself. Spec delta: APP_DESIGN 4.2's "Telltale ▸ main · working
  tree ● 3 uncommitted" is shortened as the audit asks; needs PO approval.
- **Menu pages.** The menu follows up to 8 pages (`ScopeModel.menuPageCap`); beyond that a dimmed line says "Showing the
  first N. Search to find the rest." The picker is its own `ScopeModel` (`makePickerModel()`), so its filter never touches
  the menu and closing it reloads nothing.
- **Add a Repository… (SB-06).** `SidebarModel.addRepositoryAction` is the hook. qa-12 sets it where the model is built
  (`ShellWindowRoot`): `sidebar.addRepositoryAction = { ShellCommandHandlers.perform("file.addRepository", in: ctx) }`.
  Until then the item is dimmed (unbuilt features look unbuilt).
- **Accent colour.** The non-default scope tint uses `Color.accentColor` (system accent, lead decision), secondary text is
  `.secondary` so it turns white on a selected row. Final DS-04/05 tokens (qa-05) can replace these later.
