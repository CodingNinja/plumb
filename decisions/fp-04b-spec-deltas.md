# fp-04b: spec deltas folded into APP_DESIGN (built behaviour wins)

Settled by convention (plan section 3; the built behaviour follows the platform). The PO can overrule any row. No code changed.
Evidence paths are under `clients/apple/packages/`.

| # | Delta | APP_DESIGN section changed | Built behaviour (evidence) | Decision file |
|---|---|---|---|---|
| 1 | Scope pill reads `main · 3 uncommitted` (repo name not repeated; tint is the system accent) | §4.2 Scope pill | PlumbShell/Sources/PlumbShell/Scope/ScopeModel.swift:248; Sidebar/SidebarView.swift:262 | qa-08-sidebar-scope.md |
| 2 | Accent follows the system accent | §5.4 colour table (`accent` row) | PlumbKit/Sources/PlumbDesign/Tokens/DSPlatformColorTokens.swift:42 | qa-05-accent.md |
| 3 | Spinner after ~150 ms for loads (was "never a spinner") | §4.5.24 rules for every cell | PlumbKit/Sources/PlumbRender/Reader/Screen/ReaderStateViews.swift:17,40 | qa-06-reader-screen.md |
| 4 | `<details>` draws no chevron, body always shown | §10 HTML subset (line "HTML: safe subset") | PlumbKit/Sources/PlumbRender/Build/Extras/DetailsExtension.swift:9 | qa-07b-details-no-chevron.md |
| 5 | Unbuilt screens say "Coming in a later version." | §4.4 (after the Search bullet) | PlumbShell/Sources/PlumbShell/Resources/Library.xcstrings:1883 | qa-04-lists.md |
| 6 | Menu bar panel: Watching switch + gear menu, Today's sentence + 5 items, frozen order, offline/empty/lost-access states, Open Today ⌘1 | §4.10 (new "As built" list; ⏸ mock label changed) | PlumbShell/Sources/PlumbShell/MenuBar/MenuBarPanel.swift:8 | qa-09-menubar-gear-and-states.md, pp-14-menubar-sentence.md |
| 7 | Add Repository… is ⌘O (Open Quickly keeps ⇧⌘O) | §4.8 already said so; no edit needed | Commands/CommandRegistry.swift:234 | qa-12-add-repository.md |
| 8 | Settings: reader style and size are global (menu writes the setting) | §4.5.21 General row | Settings/ReaderPreferences.swift:10; Commands/CommandRegistry.swift:313-314 | b2-23-settings-general.md |
| 9 | "New windows open on" replaces "Default lens" | §4.5.21 General row | Settings/StartScreen.swift:3 | b2-23-settings-general.md |
| 10 | Thread lists the whole document, grouped by section, with All/This section filter | §4.5.9 The Thread bullet | PlumbKit/Sources/PlumbRender/Reader/Thread/ThreadGroups.swift:10,18 | b2-20-thread-whole-doc.md |
| 11 | Sidebar diagram (F10): repo switcher is a menu in the list's first row (no ⓘ; Repository page is Go › ⇧⌘U), system section headers, footer behaviour, count explanations | §4.4 diagram and the paragraph after it | Sidebar/SidebarView.swift:17-27, 235-299; Core/SidebarDestination.swift:163 | qa-08-sidebar-scope.md |
| 12 | ⌥⌘1-3 are Rendered/Source/Changes in the reader and View as Cards/List/Folders in Documents; ⌃⌥1-6 are View › Category | §4.7 shortcut table (⌥⌘1/2/3 row, new ⌃⌥ row) | Commands/CommandRegistry.swift:286-288; Components/CategoryBarLens.swift:63 | b2-27-document-cards.md, pp-03-lenses.md |
| 13 | Why Did It Say No? lives in the Repository menu (⇧⌘R) | §4.5.11 purpose line (§4.8 Repository row already listed it) | RefusalReport/RefusalReportModel.swift:6 | b2-30-refusal-report.md |
| 14 | Command Palette… is also in the Go menu | §4.8 Go row | Commands/CommandRegistry.swift:329 | b2-28-palette.md |
| 15 | Table/diagram/image pins stand beside the block, not in the text gutter | §4.5.9 Margin bullet | PlumbKit/Sources/PlumbRender/Gutter/GutterLayout.swift:127-134 | b2-10-reader-popover-and-scroll.md |

Not done: §4.5.9 still lists other long-standing differences found in the b2-2x files that E6 does not name (Copy Agent Context naming, Refusal Report's missing paraphrase tier; both are "not built" lists in their decision files). Section numbers for rows 4 and 7 were found by text, not number.
