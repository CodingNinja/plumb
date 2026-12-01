# Mac app quality audit against the Apple Design Award bar (b2-18, 2026-11-27)

This audit checks the Mac app against `design/quality-bar.md` (PO 2026-11-27). It only lists problems; nothing is fixed here.

- **Method:** read-only code review of `clients/apple/mac/Sources`, `PlumbShell`, `PlumbKit/PlumbRender` and `PlumbKit/PlumbDesign` (about 42,600 lines), screen by screen, with the strings read from the `.xcstrings` catalogs. Nothing was built and no XCUITest was run (UI tests are on hold).
- **Renders:** `design/Renders/` holds only `m0/ios-launch-light.png`, so no screen could be checked visually. That missing proof is itself item X-01.
- **What was not checked:** items marked "(runtime)" depend on SwiftUI or AppKit behaviour that only a running app shows. Check them in the UI pass.
- **Backlog folded in:** the a11y and UI items from `~/plumb-scratch/lead-backlog.md` (m7a2-06 and m6b-28 audits, PO screenshots). Each is mapped to its item in "Backlog fold-in".

**Paths** are relative to `clients/apple/`:
- `M/` = `mac/Sources/`
- `PS/` = `packages/PlumbShell/Sources/PlumbShell/`
- `PR/` = `packages/PlumbKit/Sources/PlumbRender/`
- `PD/` = `packages/PlumbKit/Sources/PlumbDesign/`
- `PSR/` = `PS/Resources/`, `PRR/` = `PR/Resources/`

**Severity (Sev):**
- **D** = a judge sees it in a demo
- **P** = power users notice
- **polish** = polish

**Size:** S = under half a day, M = 1-2 days, L = more than 2 days.

**Bar §:** the section of `design/quality-bar.md` the item falls short of: §1 native, §2 commands, §3 states, §4 words, §5 accessibility, §6 craft, §7 unbuilt.

**In flight (not audited in depth, marked "in flight: b2-NN"):**

| Task | Area |
|---|---|
| b2-13 | Reader link clicks |
| b2-14 | Settings window, reader tabs, back/forward |
| b2-16 | Indexing and not-ready states, including "can't find" while indexing |
| b2-17 | Sidebar badges and label truncation |

## Top 10 (by demo impact)

| Rank | What a judge sees | Items | Task |
|---|---|---|---|
| 1 | ⌘F does nothing anywhere. There is no Find menu, no search field, and the Find bar in the reader is never reachable. | APP-03, SRC-01, SRC-02, RDR-08, RDR-09 | qa-01, qa-10 |
| 2 | The reader stops scrolling over a table: wheel events are swallowed. Text jumps when a diagram finishes drawing. A huge table can beachball. | ENG-01, ENG-02, ENG-06 | qa-07 |
| 3 | On the Today home screen:<br>• the arrow keys do nothing until you click the list<br>• the count reads "2,363 → 2,363" and the headline reads "2,363 things need your judgment"<br>• titles truncate before the subject<br>• evidence chips are dead | TOD-01 to TOD-05, TOD-24 | qa-03 |
| 4 | Right-clicking a row in Documents, Timeline, Today, Findings or Decisions does nothing. No list supports ⌘C, Quick Look (Space) or dragging a document out. | DOC-01, TML-01, TOD-11, FND-03, KNW-06 | qa-03, qa-04 |
| 5 | Windows:<br>• they don't come back where you left them: restoration is a stub<br>• a second ⌘N on the same screen opens nothing<br>• every window and tab is titled "Plumb" | WIN-01 to WIN-04 | qa-02 |
| 6 | First run:<br>• there is no way to add a repository<br>• when the background service needs Login Items approval, nothing says so<br>• the connection pane has no spinner and no Try Again | ONB-01 to ONB-05 | qa-02 |
| 7 | VoiceOver:<br>• about 25 custom elements read as "Unknown"<br>• "Drifting, Drifting"<br>• the scope pill reports "Action missing"<br>• sidebar rows have no selected state | DS-01, DS-02, TOD-06, TOD-07, SB-01, SCP-01 | qa-05, qa-03, qa-08 |
| 8 | Grey secondary text on a selected row fails contrast. The app's indigo ignores the user's accent colour, so selected text is blue while tints are indigo. | DS-04, DS-05, TOD-08, ENG-08 | qa-05 |
| 9 | Internal names and raw errors in visible text:<br>• "plumbd" in 10 strings<br>• rule ids in the Findings "Check" column<br>• catalog keys under sheet errors<br>• raw Mermaid and TeX errors<br>• "HEAD", "sig/body" and the "Lock" tab in Verify<br>• a "Judge" menu | RDR-03, RDR-04, FND-02, SHT-01, ENG-05, SHT-02, APP-06 | qa-06, qa-04, qa-07, qa-01 |
| 10 | No app icon: the Dock, About and notifications show the generic icon. | ONB-09 | qa-11 (needs art) |

Next in line: the main-thread work that can beachball on big repos (DOC-02, DOC-03, TML-02, ENG-03, TOD-23), and no Undo for reader judgments (INS-01).

## Cross-cutting (X)

| # | Pattern | Count / where | Bar § | Fix | Size | Sev |
|---|---|---|---|---|---|---|
| X-01 | No screen renders exist for review. `design/Renders/` has only `m0/`. | All screens | §8 | Each qa task renders its changed screens in light and dark to `design/Renders/<area>/`. | S per task | D |
| X-02 | Custom glyphs and rows use `.accessibilityElement(children: .ignore/.combine)` with a label and no trait, so they read as "Unknown". | About 25 sites: DS 10, Today 10, Sidebar, Scope, Decisions, Ideas | §5 | Add a shared `dsA11yGlyph(label:)` modifier that sets `.isImage` or `.isStaticText`. Rows get `.isButton` or `.isSelected`. | S | D |
| X-03 | Fixed `Color.ds.label*` and `Color.ds.accent` don't adapt to selection prominence or the system accent. | 60+ uses in Today, 7 in Sidebar, and the reader tints | §5 | Make the tokens adaptive (DS-04, DS-05), then sweep the call sites. | M | D |
| X-04 | Every type token is a fixed `.system(size:)`, so text never follows Text Size settings. | 15 tokens, plus about 25 component and 2 engine literals | §5, §6 | Map the tokens to `Font.TextStyle` with weights (DS-06). | M | P |
| X-05 | No list wires context menus, ⌘C, Quick Look or drag-out. The commands exist in `PS/Commands/CommandRegistry.swift:289-299,332`. | 8 lists | §2 | Add one shared `rowActions` modifier (Open, Open in New Tab, Reveal, Copy Path, Copy Link, Quick Look). | M | D |
| X-06 | Sorting, grouping or section building runs in `body` over thousands of rows. | `PS/Library/DocumentsDestination.swift:38`, `PS/Knowledge/SystemsScreen.swift:15`, `DecisionsScreen.swift:17`, `IdeasScreen.swift:15`, `PS/Library/TimelineDestination.swift:21` | §3, §6 | Cache the result in the model and recompute on change, off the main actor. | M | P |
| X-07 | Internal names in user copy: "plumbd" (10), "snapshot", "lockfile", "HEAD", "tier", "hypothesis", "Gate", "Peek", "Judge", "reconcile", "ledger", "deterministic", "Exempt". | About 40 catalog keys | §4 | Each task rewrites its own catalogs in the voice of `design/copy/finding-cards.md`. | S each | D |
| X-08 | Hand-built plurals: no `variations` in 8 Reader catalogs, plus Panels, Signals and Knowledge. Results read "1 dependencies" and "1 items". | About 15 keys | §4 | Use `.xcstrings` plural variations. | S each | polish |
| X-09 | Errors are swallowed with `try?` or `catch { return }`, so a click does nothing or the pane goes blank. | `PR/Reader/Inspector/ReaderInspector.swift:242,248,255`, `PR/Reader/Screen/ReaderTextRepresentable.swift:146`, `M/Features/Reader/Content/ReaderModeContent.swift:175`, `PS/Commands/RepositoryCommandModel.swift:55-70`, `M/Features/Shell/ShellAppModel.swift:233-255`, `M/PlumbApp.swift:11` | §3 | Surface each one as a plain sentence with a recovery action. | S each | P |
| X-10 | Literal spacing, radius and frame numbers instead of `DS.Space` tokens. | About 60 sites: MenuBar, Window, Sidebar, Scope, Knowledge, Timeline, Today, Reader sheets | §6 | Replace them in each task's own files. | S | polish |
| X-11 | Custom chrome where a system component exists:<br>• fixed-width HStack splits (Today, Knowledge)<br>• custom disclosure headers<br>• custom sheet scaffold<br>• custom empty state<br>• custom focus ring<br>• key-cap buttons | About 10 components | §1 | Use `NavigationSplitView` or `.inspector`, `DisclosureGroup`, `Form(.grouped)`, `ContentUnavailableView` and `.buttonStyle(.bordered)`. | M-L | P |
| X-12 | About 70 user-facing strings are Swift literals, not catalog entries. | `PS/Knowledge/KnowledgeWords.swift:10-205`, `KnowledgeText.swift:29-42`, `KnowledgeGrouping.swift:27` | §4 | Move them to `Knowledge.xcstrings`. | M | P |

## App / menus / commands (APP)

| # | file:line | Falls short (§) | What Apple's apps do | Fix | Size | Sev |
|---|---|---|---|---|---|---|
| APP-01 | `PS/Commands/CommandRegistry.swift:215-219`, `PS/Commands/ShellCommands.swift:38-92` | §2. There is no Edit > Find group at all: Find, Find Next, Find Previous and Use Selection for Find are all reserved for m7b. The reader's `NSTextView` sets `usesFindBar` (`PR/TextKit/ReaderTextView.swift:145`), but no menu item sends `performTextFinderAction`. (runtime) | Every document or list app has Edit > Find with ⌘F, ⌘G and ⇧⌘G. | Add the standard Find submenu, sent to the first responder as `NSTextFinder.Action`. This is the cheapest high-impact fix. | S | D |
| APP-02 | `PS/Commands/ShellCommands.swift:43-46`, `CommandRegistry.swift:212` | §2. "Copy Link" is bound to ⌘C beside the system Copy, so two items share one key. | One Copy; Copy Link on ⌥⌘C (Safari: ⇧⌘C). | Make Copy Link ⌥⌘C. Lists produce the `plumb://` link through `.copyable`. | S | P |
| APP-03 | `PS/Commands/CommandRegistry.swift:197-198` | §2, §3. The File menu has no Open… or Add Repository… item, so nothing in the menus explains how to get a repository. | File > Open… (⌘O) | Add File > Add Repository… (⌘O) with `NSOpenPanel`. This needs a daemon op: there is no `repos.add` today, only `repos.list/summary/reconcile`. | M | D |
| APP-04 | `PS/Commands/ShellCommands.swift:8-92` | §1. There is no Settings… item and no ⌘, shortcut. | | In flight: b2-14. | - | D |
| APP-05 | `PS/Commands/CommandRegistry.swift:302-313`, `PS/Today/Triage/TriageKey.swift:93-102` | §2. Done, Snooze, Mark Session Reviewed, Keep, Mark Working Notes, Archive Candidate and Finding Only have no menu item and no shortcut. They are reachable only by swipe or card button. | Mail's Message menu holds every row action (Archive is ⌃⌘A). | Add them to the triage menu with shortcuts, calling the existing `TriageController` actions. | M | D |
| APP-06 | `PS/Commands/ShellCommands.swift:75-88`, `PSR/Commands.xcstrings` (`cmd.judge.*`) | §4. A top-level menu is called "Judge", with "Confirm Problem", "Mark as History", "Back to Possible" and "Mark Intentional in Similar Documents". | Mail: Message > Mark ▸ | Rename the menu to "Finding". Group the items under "Mark As ▸" with plain verbs. | S | P |
| APP-07 | `PSR/Commands.xcstrings`: `cmd.repository.reconcile` "Reconcile Now", `cmd.go.notYetInMain`, `cmd.view.hypotheses` "Show Hypotheses", `cmd.view.reader.style` "Technical or Editorial Style", `cmd.reader.nextPin` "Next Margin Pin" | §4. Internal vocabulary in menu titles. | Safari: "Reload Page" | Use "Refresh Repository", "Not Merged Yet", "Show AI Suggestions", "Text Style" and "Next Note". | S | P |
| APP-08 | `PS/Commands/ShellCommands.swift:111-122`, `PS/Window/Chrome/WindowToolbar.swift:82-97` | §7. View > Lens and the toolbar's "Lens: Build" are menus with one choice, which is a control that does nothing. | Apple's apps don't show a control with a single option. | Hide both until a second lens ships, and keep the registry entry. | S | D |
| APP-09 | `PS/Commands/ShellCommands.swift:39-42`, `PS/Window/Chrome/WindowToolbar.swift:18,24,43` | §2. ⌘[, ⌘] and ⌥⌘I are bound twice, on the toolbar buttons and on the menu items. | The menu owns the key; the toolbar tooltip shows it. | Drop `keyboardShortcut` from the toolbar buttons and put the chord in `.help`. | S | polish |
| APP-10 | `PS/Commands/ShellCommands.swift:89-91` | §2. Help has only "Keyboard Shortcuts": no Plumb Help and no Send Feedback. | Help ▸ with search, the app's help and feedback | Add "Plumb Help" (a docs URL) and "Send Feedback…". | S | polish |
| APP-11 | `PS/Commands/KeyboardShortcutsView.swift:41-60` | §1. The shortcuts list is a fixed window with no search. | Apple's apps put keyboard settings in Settings > Keyboard. | Fold it into Settings after b2-14, or add `.searchable`. | S | polish |
| APP-12 | `M/Features/Reader/Chrome/ReaderMenuCommands.swift:13-47` | §2. The "Reader" submenu duplicates the "Document" menu, and there is no File > Print… for documents. | Preview and Safari: File > Print (⌘P) | Add Print for the reader (an `NSPrintOperation` of the text view). Merge the Reader toggles into View. | M | P |

## Window & navigation (WIN)

| # | file:line | Falls short (§) | What Apple's apps do | Fix | Size | Sev |
|---|---|---|---|---|---|---|
| WIN-01 | `M/Scenes/MainWindowScenes.swift:13-14,61-65`, `PS/Window/Model/WindowModel.swift:140-171` | §1. State restoration is a stub. `ShellWindowHost` takes `route` by value and never writes back to `$route`, and `WindowModel.restoration` is never used. On relaunch the destination, scope, sidebar and inspector are lost. | Windows reopen exactly as they were left. | Write the route back to the scene binding on change. Persist `Restoration` with `@SceneStorage`. | M | D |
| WIN-02 | `PS/Commands/CommandHandlers.swift:29-34` | §1. ⌘N and ⌘T call `openWindow(value: currentRoute)`. SwiftUI brings an existing window with an equal value to the front, so ⌘N on the same screen opens nothing. Tabs are in flight: b2-14. | Every ⌘N opens a fresh window. | Give `WindowRoute` a per-window seed that is ignored for restoration equality, or use a `WindowSeed` value. | M | D |
| WIN-03 | `M/Scenes/MainWindowScenes.swift:13` | §6. Every window and tab is titled "Plumb", with no `navigationTitle` or subtitle, so the Window menu, Mission Control and the tab bar all read "Plumb". | Mail's title is the mailbox and its subtitle the count. | Set `.navigationTitle(destination)` and `.navigationSubtitle(repo · scope)`. | S | D |
| WIN-04 | `PS/Window/Views/ShellWindowRoot.swift:41-56` | §1. There is no minimum or default window size; the window can be dragged down to a sliver. | Mail keeps a sensible minimum. | Add `.frame(minWidth:minHeight:)` and `.defaultSize`. | S | P |
| WIN-05 | `M/Scenes/MainWindowScenes.swift:98-100`, `M/App/AppDelegate.swift:56-62` | §3. At launch a window with no route shows an unlabelled `ProgressView` while it waits for the daemon. The delegate also sleeps a guessed 700 ms and may then open a second window. | The window appears at once with content or a skeleton. | Open "All repositories" synchronously and upgrade when `reposList` answers. Drop the sleep. | M | P |
| WIN-06 | `M/App/AppDelegate.swift:40-45,66-72` | §1, backlog. On reopen, `hasDocumentLikeWindow` counts reader and Shortcuts windows, so a Dock click with only those open shows no main window. | A Dock click always shows the main window. | Count only `ShellWindowRoot` windows, tagged with an `NSWindow.identifier`. | S | P |
| WIN-07 | `M/Features/Reader/Chrome/ReaderWindowView.swift:194-239` | §5, §6. `WindowContainerLabel` is a test workaround: a 1 s `Timer` walks the view tree on the main thread and labels every container with the document title. | Containers are not labelled with the page title. | Delete it. Fix the audit roles at the source (X-02). | S | P |
| WIN-08 | `M/Features/Reader/Chrome/ReaderWindowView.swift:35-37` | §6. `.toolbar(removing: .title)` hides the reader title and subtitle. There is no proxy icon (`representedURL`) and no drag-out of the document. | Preview shows the title and a draggable proxy icon. | Show the title again, set `representedURL` when the local root is known, and add `.draggable`. | M | P |
| WIN-09 | `PS/Window/Chrome/WindowToolbar.swift:13-77`, `M/Features/Reader/Chrome/ReaderWindowView.swift:99-151` | §1. The toolbars can't be customised (no `.toolbar(id:)`), and the breadcrumb is a custom HStack of buttons. | Finder: Customize Toolbar…, a title, and a path menu. | Convert to `.toolbar(id:)`. Replace the breadcrumb with the title plus a path Menu. | M | polish |
| WIN-10 | `PS/Window/Views/ShellWindowRoot.swift:50-56` | §3. The inspector is `Color.clear` for every destination except Today, yet ⌥⌘I still toggles it. | An inspector with nothing to show is disabled. | Disable the command for those destinations, or show "No selection". | S | polish |
| WIN-11 | `PS/Commands/ShellCommands.swift:28-31` | §1. New Tab sets `tabbingMode` on the key window, not on the new one. | | In flight: b2-14. | - | P |
| WIN-12 | Back/forward (⌘[ ⌘], swipe) | §1 | | In flight: b2-14. | - | - |

## Sidebar (SB)

Badges, counts and truncation are in flight in b2-17, which covers the PO screenshot: "⚠ 0" on Agent Context, "notComputed" shown as 0 (`PS/Sidebar/SidebarModel.swift:125-161`), the Agent Context count meaning agent files rather than directives, and the T…/Syste… truncation. The footer's indexing states are in flight in b2-16.

| # | file:line | Falls short (§) | What Apple's apps do | Fix | Size | Sev |
|---|---|---|---|---|---|---|
| SB-01 | `PS/Sidebar/SidebarView.swift:113-114` (and :81-83) | §5, backlog ("Unknown role"). Rows use `.accessibilityElement(children: .ignore)` with a label only: no selected trait and no value. | Mail's sidebar rows read "selected" and the count. | Drop `.ignore`. Let the List row supply the role, and add `.isSelected`. | S | D |
| SB-02 | `PS/Sidebar/SidebarView.swift:57,73,76,88,132,145,180` | §5. `labelSecondary` and `labelTertiary` stay grey on the selected row's accent highlight. | `.secondary` turns white on selection. | Use the adaptive label styles from DS-05. | S | D |
| SB-03 | `PS/Sidebar/SidebarView.swift:66-84` | §1, §2. In "All repositories" each repository is a plain Button, not a selectable row, so the arrow keys skip it. | Finder and Mail: tagged, selectable rows | Make them tagged rows with selection bound to `selectRepo`. | M | P |
| SB-04 | `PS/Sidebar/SidebarView.swift:46-52` | §1. The saved Findings filters are faked as children with `.padding(.leading, 16)` and can't collapse. | Mail's smart mailboxes sit under a disclosure. | Use `DisclosureGroup` with the system indent. | S | polish |
| SB-05 | `PS/Sidebar/SidebarView.swift:55-57,87-88` | §1, §5. The section header is custom: tertiary text on the sidebar material, and it can't collapse. | The system `Section` header | Use a plain `Section("…")`. | S | polish |
| SB-06 | `PS/Sidebar/SidebarView.swift:172-220` | §2. The repository switcher has no "Add Repository…" item. It uses `accent.opacity(0.08)` and literal paddings. | Account switchers include an "Add…" item. | Add the item once APP-03 exists. Use `DS.Space`. | S | polish |

## Today (TOD)

| # | file:line | Falls short (§) | What Apple's apps do | Fix | Size | Sev |
|---|---|---|---|---|---|---|
| TOD-01 | `PS/Today/Screen/TodayList.swift:96-101`; nothing in `Today/**` sets `@FocusState` or `.defaultFocus` | §2. Triage focus is model state only, so the List is not first responder and ↑↓, Return and the letter keys may do nothing until you click. (runtime) | Mail's list takes the arrow keys as soon as the window opens. | Add `@FocusState` and `.defaultFocus` on the List. Keep focus there after an item is removed. | S | D |
| TOD-02 | `PS/Today/Components/ProgressDots.swift:30`, `PS/Today/Model/TodayModel.swift:201` | §4, backlog. The NEEDS YOU header always prints "start → remaining", so with nothing judged it reads "2,363 → 2,363". | Mail shows "2,363 unread". | Show one number until progress is made. | S | D |
| TOD-03 | `PS/Today/Model/TodayText.swift:25`, `PSR/Today.xcstrings` `today.headline.mostly_in_plumb` | §4, backlog. There is no threshold: the headline reads "2,363 things need your judgment." | A calm sentence | Above about 100, use "Many things need your judgment. Start with the most urgent." The wording is a PO choice (recommended option b). | S | D |
| TOD-04 | `PS/Today/Components/TodayItemRow.swift:122-137` (title `lineLimit(1)`), `PS/Today/Screen/TodayScreen.swift:8` (400 pt list) | §5, backlog. The title shares one line with the repository pill, the age and "by Claude Code", so it truncates before the subject. | Mail puts the subject on its own line. | Move repository, age and actor to line 2, or allow 2 title lines. Add `.help(title)`. | S | D |
| TOD-05 | `PS/Today/Model/TodayModel.swift:174-185`, `PS/Today/Model/TodayModel+Events.swift:25-32`, `PS/Sidebar/SidebarModel.swift:157` | §3, backlog. The "Findings" chip counts Today-queue findings, while the sidebar's "Findings" counts all findings (2,169 vs 2,160). `adjust()` never updates the chips. | One badge has one source. | Use one shared count type, or rename the chip "Findings in Today". Update the chips on local moves. | M | D |
| TOD-06 | `PS/Today/Screen/TodayDetailColumn.swift:99-108`, `PD/Components/Signals/FreshnessDot.swift:30` | §5, backlog. VoiceOver reads "Drifting, Drifting": a labelled dot next to the same word inside `.combine`. | A state is spoken once. | Mark the dot decorative (DS-01) and give the row one label, "Docs, drifting". | S | D |
| TOD-07 | `PS/Today/Screen/TodayDetailColumn.swift:70,85,107` (and 7 more `.combine` sites: `TodayNotices.swift:96,137`, `TodayPrompts.swift:53`, `TodaySectionHeader.swift:28`, `TodayHeader.swift:79`, `TodayCard.swift:208`, `TodayCard+Kinds.swift:85`) | §5, backlog ("Unknown role"). Combined static rows have no role, and `.combine` also hides child buttons: the notice close button and the "Why?" popover. | Rows read as "row"; their buttons stay operable. | Use `LabeledContent` or a `Form`, or `.ignore` with a label and `.isStaticText`. Use `.contain` where there are buttons. | M | D |
| TOD-08 | `PS/Today/Components/SessionReceiptGroup.swift:45,99,103-104`, `PS/Today/Components/TodayItemRow.swift:124,152,163,177`, `PS/Today/Screen/TodayList.swift:109,168,200-203` | §5, backlog. The selected session row's secondary text fails contrast: the branch line, "+0 docs" and "(2 stale)" are fixed DS colours on the accent highlight. A custom 3 pt accent bar is drawn as well. | Mail flips every label to white on selection. | Use `.secondary`, `.primary` or DS-05. Drop the custom bar. | M | D |
| TOD-09 | `PS/Today/Screen/TodayDetailColumn.swift:22`, `PS/Today/Screen/TodayList.swift:149-159` | §3. The detail column is blank (`Color.clear`) while loading, on failure, and when NEEDS YOU is empty. "Loading Today…" is plain text with no spinner. | Mail: "No Message Selected" | Use `ContentUnavailableView` for each state, plus a `ProgressView`. | S | D |
| TOD-10 | `PS/Today/Screen/TodayDetailColumn.swift:41-78`, `PSR/TodayScreen.xcstrings` `screen.overview.none` (unused) | §3. Overview modules show an empty titled box when they have no data. | "Nothing to show" | Use the existing `screen.overview.none` string. | S | P |
| TOD-11 | No `.contextMenu` anywhere in `PS/Today/**` | §2. Right-clicking a row or card does nothing, and you can't drag the subject document out. | Mail and Finder rows have a context menu. | Add a context menu with the triage actions, Open and Copy Link. Add `.draggable`. | M | D |
| TOD-12 | `PS/Today/Card/TodayCard.swift:122-128`, `PS/Today/Screen/TodayDetailColumn.swift:12-16` | §2. The evidence chips on the detail card are dead because `openEvidence` is never passed. | A link opens. | Wire the chips to the reader. | S | D |
| TOD-13 | `PS/Today/Screen/TodayPrompts.swift:5-31` | §2. The "Mark intentional" sheet opens with no focused field, and its width is fixed at 380. | Sheets focus their first field. | Add `@FocusState` and set it on appear. | S | D |
| TOD-14 | `PSR/TodayCard.xcstrings` `card.hint`, `PSR/TodayScreen.xcstrings` `screen.chips.hint` | §4. The footer hints read "? Why · ␣ Peek · P copy fix" and "⇧⌘H hypotheses". | Shortcuts live in menus and tooltips. | Use plain words ("Preview", "AI suggestions"), or remove the hints once APP-05 lands. | S | D |
| TOD-15 | `PSR/TodayCard.xcstrings` (`card.suggested` "Suggested (never automatic): %@", "(strongest evidence)", "WHY", "PEEK"), `PSR/Today.xcstrings` ("NEEDS YOU", "LATER", "RESOLVED THIS WEEK"), `PSR/TodayScreen.xcstrings` ("SOURCES OF TRUTH") | §4. Headers are ALL CAPS in the catalog text itself, and the asides are defensive. | Sentence-case headers; styling does the rest. | Rewrite them in sentence case and drop the asides. | S | P |
| TOD-16 | `PSR/TodayComponents.xcstrings` ("Refutation re-derived", "Déjà vu", "Gate passed: %@", "...", NEW/CHG/DEL), `PSR/TodayCard.xcstrings` `card.refuted.note` | §4. Jargon. | Plain nouns | Use "Already ruled out", "Check passed", "Changed" and "Added/Changed/Removed". | S | P |
| TOD-17 | `PS/Today/Undo/UndoTypes.swift:51-70`, `PSR/Undo.xcstrings` `undo.name.*` | §2, §4, backlog. Undo is registered in the window's `UndoManager` (good), but the names are terse: "Undo Dismiss", "Undo Judgment". "Mark Working Notes" also differs in case from the action title. | "Undo Archive Message" | Name the object: "Undo Dismiss Finding". Match the case. | S | P |
| TOD-18 | `PS/Today/Undo/JudgmentUndoController.swift:78-84`, `PS/Window/Views/ShellWindowRoot.swift:143-165` | §2. After you leave Today or switch repository, the controller is freed but its undo entries stay. Edit > Undo is enabled and does nothing. (runtime) | Undo stays valid, or the entry is removed. | Call `removeAllActions(withTarget:)` in `deinit`, or hold the controller at window level. | M | P |
| TOD-19 | `PS/Today/Triage/TriageController.swift:280-283,351`, `PS/Today/Card/TodayCard.swift:228-230` | §2. Space toggles an in-app "PEEK" layer, not Quick Look. It shows "Nothing to compare" for a plain file, and Esc does not close layers 2 and 3. | Space opens Quick Look in Finder and Mail. | Open `QLPreviewPanel` for `quickLookURL`. Make Esc close every layer. | M | P |
| TOD-20 | `PS/Today/Screen/TodayScreen.swift:15-30`, `PS/Window/Content/TodayWindowWiring.swift:36-42` | §1. A fixed 400 pt HStack plus Divider instead of a split view, and the focused card appears twice: in the detail column and in the inspector. | Mail's split view shows the message once. | Use a resizable split. Show the card in one place. | M | P |
| TOD-21 | `PS/Today/Card/TodayCardParts.swift:5-52`, `PS/Today/Components/KeycapHint.swift` | §1, §2. The card buttons are custom `.plain` buttons with a fake border and no focus ring. There are two key-cap components. | System bordered buttons | Use `.buttonStyle(.bordered)` and delete the duplicate. | S | P |
| TOD-22 | `PS/Window/Content/TodayDestination.swift:68-84` | §4. The confirmation dialogs have no explicit Cancel, and one choice reads "Finding only". | Cancel role; clear choices | Add `Button(role: .cancel)`. Rename the choice "Only this finding". | S | P |
| TOD-23 | `PS/Window/Content/TodayDestination.swift:62-63`, `PS/Today/Screen/TodayScreenData.swift:80-100`, `PS/Today/Screen/TodayList.swift:41-43` | §6. Every `body` pass builds a card per NEEDS YOU row (2,000+), runs O(n) lookups and rebuilds `actionsByItem` on each selection change. | Lazy rows | Feed the List lazily and cache by id. | M | P |
| TOD-24 | `PS/Today/Screen/TodayList.swift:205-211` | §5. Open is a double-click gesture only, with no accessibility action. Nothing announces a toast or an item leaving the list. | Rows expose "Open"; changes are announced. | Add `.accessibilityAction(named: "Open")` and post `AccessibilityNotification.Announcement`. | S | P |
| TOD-25 | `PS/Today/Screen/TodayHeader.swift:53-80` | §1. The repository filter is a Menu of Buttons with no checkmark, and the fallback is a label plus chevron that looks like a control. | A Picker in menu style | Use a `Picker`. | S | P |
| TOD-26 | `PS/Today/Screen/TodayList.swift:170,239,256`, `PS/Today/Card/TodayCardParts.swift:127` | §5, §6. LATER and RESOLVED rows dim to 0.7 and 0.85 opacity, which fails contrast. Removal has no animation: the `.transition` has nothing driving it. | Dim with `.secondary`; animated removal unless Reduce Motion is on. | Replace the opacity with styles. Animate removal under `dsAnimation`. | S | polish |

## Findings (FND)

| # | file:line | Falls short (§) | What Apple's apps do | Fix | Size | Sev |
|---|---|---|---|---|---|---|
| FND-01 | `PS/Knowledge/KnowledgeHosts.swift:112-115`, `PS/Window/Views/ShellWindowRoot.swift:19,45` | §3. All four saved filters (Safe to archive, Conflicts, Agent files, Held by quiet start) open a placeholder showing only a count. | A smart mailbox shows its messages. | Filter the Findings table by the saved filter (add the filter to `KnowledgeFetch.findings`). | M | D |
| FND-02 | `PS/Knowledge/KnowledgeScreens.swift:156` | §4. The "Check" column prints the raw `ruleID` (`Text(verbatim: $0.row.ruleID)`). | Xcode shows the issue message. | Show the plain title from `design/copy/finding-cards.md`, or drop the column. | S | D |
| FND-03 | `PS/Knowledge/KnowledgeScreens.swift:149-158` | §2. The table has no `sortOrder`, no context menu, no Return or double-click open of the subject at its line, and no Copy. | Columns sort; double-click opens. | Add `sortOrder` and `contextMenu(forSelectionType:primaryAction:)` (X-05). | M | D |
| FND-04 | `PS/Knowledge/KnowledgeListModel.swift:128-131,217-222` | §3. Row ids are positions, so selection and the open detail jump after an index reload. Findings show a manual "Load more" button. | Stable row identity | Key rows by `finding_id` and the directive key. Auto-load like the designed screens do. | M | P |
| FND-05 | `PS/Knowledge/KnowledgeScreens.swift:24-37` | §1. The detail is a custom 240 pt strip under the table. | Mail and Xcode use a split. | Use `.inspector`, or a split like Decisions. | M | polish |
| FND-06 | `PS/Knowledge/KnowledgeScreens.swift:151-152` | §5. Severity and Status are words only, with no glyph. | Symbol plus word | Add `SeverityGlyph`. | S | polish |

## Documents / Library (DOC)

| # | file:line | Falls short (§) | What Apple's apps do | Fix | Size | Sev |
|---|---|---|---|---|---|---|
| DOC-01 | `PS/Library/DocumentsDestination.swift:96-100` | §2. The context menu is an empty closure, so right-click does nothing. There is no ⌘C, no Quick Look on Space and no drag-out. | Finder: Open, Quick Look, Reveal, Copy Path, drag | Use X-05. Add `.copyable`, `.quickLookPreview` and `.draggable(fileURL)`. | M | D |
| DOC-02 | `PS/Library/DocumentsModel.swift:126-132`, `PS/Backend/PlumbClientShellBackend.swift:226-237` | §3, §6. `documentsList` walks every page before showing a row, then sorts everything on the main actor. | Finder shows the first screenful at once. | Show page 1 immediately and stream the rest. Sort off the main actor. | M | D |
| DOC-03 | `PS/Library/DocumentsModel.swift:165-175`, `PS/Library/DocumentsDestination.swift:37-39` | §6. Each `document.listed` event runs an O(n) `firstIndex` and a full re-sort, and `body` re-sorts too. An index storm on a big repo can beachball. | | Insert by binary search. Cache the sorted rows. | M | P |
| DOC-04 | `PS/Library/DocumentsDestination.swift:64,78-81`, `PS/Library/DocumentsModel.swift:208-216` | §4. Columns named "Intent", "Authority", "Freshness" and "Validity" show raw API words with underscores replaced (for example "design proposal"). Kind shows the raw file kind. | Plain column names and values | Map them to plain words and rename the columns. | S | D |
| DOC-05 | `PS/Library/DocumentsDestination.swift:43-82` | §1. Column state isn't saved, and two `Table` branches swap their columns, which resets identity. | Finder remembers columns, widths and sort. | Use `TableColumnCustomization` in `@SceneStorage`, and always declare the columns. | M | P |
| DOC-06 | `PS/Library/DocumentsDestination.swift:66-69` | §4. Changed is an absolute date with no time. | "Today", "Yesterday" | Use a relative or named date style. | S | polish |
| DOC-07 | `PS/Library/DocumentsDestination.swift:29-35`, `PS/Library/DocumentsModel.swift:34-37` | §3. "No Markdown found in …" appears while indexing, and "That item is no longer there" appears for a repository that isn't indexed yet. | | In flight: b2-16. | - | D |

## Systems / Decisions / Ideas / Agent Context (KNW)

| # | file:line | Falls short (§) | What Apple's apps do | Fix | Size | Sev |
|---|---|---|---|---|---|---|
| KNW-01 | `PS/Knowledge/DecisionsScreen.swift:95`, `PS/Knowledge/IdeasScreen.swift:90` | §5. Selectable rows use `.combine` with no trait, so they read as "Unknown". The status meaning in `.help` is not spoken. | "Subject, sender, unread" | Add a row trait and the status as a value. | S | D |
| KNW-02 | `PS/Knowledge/KnowledgeWords.swift:10-205`, `KnowledgeText.swift:29-42`, `KnowledgeGrouping.swift:27` | §4. About 70 literal strings are outside the catalog, with hand-made plurals (`count(n, noun)` just adds "s"). | | X-12 | M | P |
| KNW-03 | `PS/Knowledge/KnowledgeText.swift:41-42`, `KnowledgeWords.swift:45-46,81` | §4. Fallbacks show "Rule madr-options" and "Rule alternatives-section". `ai_extracted` reads "Possible decision found by AI", which is right only if AI really ran. | Never show engine ids. | Fall back to "Found automatically". Use the AI label only for real AI output. | S | P |
| KNW-04 | `PS/Knowledge/DecisionsScreen.swift:17-19,29`, `IdeasScreen.swift:15-16,27` | §6. `groups` re-filters up to 5,000 entries two or three times per `body` pass. | | X-06 | S | P |
| KNW-05 | `PS/Knowledge/DecisionsScreen.swift:33`, `IdeasScreen.swift:31` | §4. The header is `Text(verbatim: "\(title)  \(count)")`: two spaces and an ungrouped number. | A localised count | Use a formatted count. | S | polish |
| KNW-06 | `PS/Knowledge/KnowledgeParts.swift:32-44`, `PS/Knowledge/DecisionsScreen.swift:28-37`, `PS/Knowledge/KnowledgeScreens.swift:104-133` | §1, §2. A custom HSplitView with fixed widths 320/460/480. There are no context menus, no ⌘C and no open-source action: Directives and Stacks show "Where" as plain text. | System split; click opens | Use `NavigationSplitView` or `.inspector`, X-05 and open-at-line. | M | P |
| KNW-07 | `PS/Knowledge/SystemsScreen.swift:15,39-61` | §6. The whole table re-sorts in `body`. Five columns clip in a 320-460 pt pane. | | X-06 and column customisation | M | P |
| KNW-08 | `PSR/Knowledge.xcstrings` `knowledge.systems.unbuilt`, `PS/Knowledge/KnowledgeParts.swift:204-211` | §7. "Not shown yet: the capsule (the summary AI agents receive…)" is long and uses jargon ("capsule", "daemon"). | One calm line | "More detail comes in a later version." | S | polish |
| KNW-09 | `PS/Knowledge/KnowledgeScreens.swift:81-88` | §1. The Rules / "What each agent reads" switch is a segmented picker in the content area. | A toolbar segmented control | Move it to the toolbar. | S | polish |
| KNW-10 | `PS/Knowledge/KnowledgeParts.swift:100-105` | §5. The status pill's spoken label is the title only; the hint is lost. | | Add `.accessibilityHint(help)`. | S | polish |

## Timeline (TML)

| # | file:line | Falls short (§) | What Apple's apps do | Fix | Size | Sev |
|---|---|---|---|---|---|---|
| TML-01 | `PS/Library/TimelineDestination.swift:31,45-47`, `PS/Library/TimelineModel.swift:193` | §2, §3. The context menu is empty, with no Copy commit id. Opening a commit with no Markdown does nothing and says nothing. | Right-click menu; feedback on every click | Use X-05. Say "No documents changed in this commit." | M | D |
| TML-02 | `PS/Library/TimelineDestination.swift:21,41-63`, `PS/Library/TimelineModel.swift:135-150` | §6, scale rule. Sections are rebuilt in `body` over every loaded entry. The footer `.task` auto-chains the next page with no bound, so cost grows quadratically on millions of commits. | A lazy window | Build sections incrementally in the model. Load on demand near the end. | M | P |
| TML-03 | `PS/Library/TimelineDestination.swift:103-122` | §4, §5. Unknown kinds show the raw string (for example "branch_merged"). Rows have no combined label and icons have no text, with literal sizes 24 and 18. | | Map kinds to words. Label each row ("Added README.md, 14:20"). | S | polish |
| TML-04 | `PS/Library/TimelineDestination.swift:50-63`, `PSR/Library.xcstrings` `library.timeline.load_more` | §3. "Couldn't load more" offers no real retry. | "Try Again" | Rename the button and retry. | S | polish |

## Agents (AGT)

| # | file:line | Falls short (§) | What Apple's apps do | Fix | Size | Sev |
|---|---|---|---|---|---|---|
| AGT-01 | `PS/Window/Content/ScaffoldDestination.swift:54-66` | §7. The Agents screen is a `ContentUnavailableView` with only a count sentence ("An agent session is live"). It reads like an empty list, not a planned screen. The daemon doesn't serve `agents.activity` yet. | | Add the calm line "Coming in a later version", with the task id in the tooltip only. | S | D |

## Scope menu (SCP)

| # | file:line | Falls short (§) | What Apple's apps do | Fix | Size | Sev |
|---|---|---|---|---|---|---|
| SCP-01 | `PS/Scope/ScopePill.swift:33-34` | §5, backlog ("Action is missing"). The Menu's label is flattened with `.accessibilityElement(children: .ignore)`, which drops the press action. (likely cause, runtime) | "menu button" | Put the label on the Menu itself, and add the hint "Choose a branch or worktree". | S | D |
| SCP-02 | `PS/Scope/ScopePill.swift:83-91` | §5. Items mix `Label` with a checkmark and plain `Text`. | A single-choice `Picker` in a Menu | Use `Picker(selection:)` inside the Menu. | S | D |
| SCP-03 | `PS/Scope/ScopePill.swift:39-75`, `PS/Scope/ScopeModel.swift:64-70` | §3, backlog. The menu shows only the pages loaded so far, so merged rows and tags go missing. On error it shows only "Pick a commit or tag…". | The full list, or "More…" | Load all pages up to a cap, then a "More…" item. Show a disabled "Couldn't load branches" item on error. | M | D |
| SCP-04 | `PS/Scope/ScopeModel.swift:78-103,181-185` | §6. The menu and picker share `rows` and `query`, so typing in the picker filters the menu. Rows reload and flicker on every dismiss. | | Give the picker its own model. | M | P |
| SCP-05 | `PS/Scope/ScopePill.swift:121-153` | §2. The picker is a sheet of plain buttons. Return picks only the first row, and there is no highlighted selection, default button or spinner. | Xcode's Open Quickly | Use `List(selection:)` with Return and double-click, plus a default "Switch" button. | M | P |
| SCP-06 | `PS/Scope/ScopeModel.swift:219-227`, `PSR/Scope.xcstrings` `scope.pill.title` | §4. The pill reads "Telltale ▸ main · working tree ● 3 uncommitted", with glyphs inside the string. | A short title | "main · 3 uncommitted" | S | polish |

## Search (SRC)

| # | file:line | Falls short (§) | What Apple's apps do | Fix | Size | Sev |
|---|---|---|---|---|---|---|
| SRC-01 | There is no `.searchable` anywhere. `knowledgeSearch` exists only in the generated client, with no `ShellBackend` wrapper. `edit.searchRepository` (⇧⌘F) is reserved for m7c (`PS/Commands/CommandRegistry.swift:219`). | §2. There is no search UI at all. | Mail, Finder and Notes have a toolbar search field. | Add a toolbar `.searchable`: filter the current list locally, and search the repository with `knowledge.search`. | L | D |
| SRC-02 | `PS/Library/DocumentsDestination.swift`, `PS/Knowledge/*Screen.swift` | §2. No list has a filter or type-to-select. | Finder's type-select | Add a local filter and `List(selection:)` type-select (part of SRC-01). | M | P |
| SRC-03 | `PR/Reader/Session/PagedLoader.swift`, `M/Features/Reader/Content/ReaderModeContent.swift:152-188` | §2. The reader's Find searches only the pages installed so far, so it reports "not found" for text further down. | Preview searches the whole document. | Install the remaining pages when Find opens, or say "Searching loaded text". | M | P |

## Reader: rendered and source (RDR: screen, modes, thread)

Link clicks are in flight: b2-13. Tabs and back/forward are in flight: b2-14.

| # | file:line | Falls short (§) | What Apple's apps do | Fix | Size | Sev |
|---|---|---|---|---|---|---|
| RDR-01 | `PR/Reader/Screen/ReaderStateViews.swift:57-66`, `PR/Reader/Screen/ReaderScreen.swift:111-121` | §3. The error banner offers only "Locate…", with no Try Again even though `ReaderError.retryable` exists. With no document, the pane is blank. | A centred state with a recovery button | Show a full-pane `ContentUnavailableView` with Try Again when retryable. | M | D |
| RDR-02 | `PR/Reader/Screen/ReaderTextRepresentable.swift:146`, `M/Features/Reader/Content/ReaderModeContent.swift:175` | §3. `catch { return }`: an install failure leaves a blank pane. | "Can't display", with a reason | Route it to `ReaderError(.render)` and the error view. | S | D |
| RDR-03 | `M/Features/Reader/ReaderAppModel.swift:140-141`, `mac/Resources/Reader.xcstrings` `route.*` | §3, §4. Raw `rpc.message` reaches the user. The copy names the daemon: "This repository is not one plumbd knows: %@." | Plain words with a recovery action | Map through `ReaderError`. Use "Plumb can't open this document…" with a button. | S | D |
| RDR-04 | `PRR/ReaderSession.xcstrings` (`error.rate_limited`, `unavailable`, `connection_lost`, `stopped`, `protocol`, `reader.problem.encoding`, `reader.problem.blob_unavailable`) | §4. "plumbd is busy.", "Lost the connection to plumbd.", "Update Plumb or plumbd.", "isn't valid UTF-8" and "isn't stored yet". | "Plumb can't reach its background service." | Rewrite all 7 strings in plain words. | S | D |
| RDR-05 | `PRR/ReaderSession.xcstrings` (`error.render`, `error.cancelled`) | §4. "Showing nothing is safer than showing it wrong." "Cancelled." can reach the screen. | | "Plumb can't show this document. Try Source view." Never show cancellation. | S | P |
| RDR-06 | `PR/Reader/Screen/ReaderScreen.swift:80-91`, `M/Features/Reader/Content/ReaderModeContent.swift:105-127`, `mac/Resources/Reader.xcstrings` `mode.loading` | §3. Loading is a static "Loading…" with no indicator. Source and Changes failures are a bare caption with no retry. "Loading" has no ellipsis. | A spinner within about 100 ms | Add a `ProgressView` after 150 ms. Spec delta: the design says "never a spinner", which needs PO approval. Reuse RDR-01 for errors. | S | P |
| RDR-07 | `PR/Reader/Screen/ReaderScreen.swift:57-76`, `PR/Reader/Screen/ReaderHeader.swift:17-44` | §6. The title, meta line, status row, properties and frontmatter form a fixed band above the scroller and never scroll away. | Notes, Pages and Preview scroll the title with the text. | Put the header inside the scrolling content, or collapse it on scroll. | L | D |
| RDR-08 | `M/Features/Reader/Chrome/ReaderMenuCommands.swift` (no Find, no Print) | §2. See APP-01 and APP-12. | | qa-01 | - | D |
| RDR-09 | `PR/Reader/Screen/ReaderBanner.swift:184` | §1. "Open current" has a hand-typed "⌘↓" in its label and no `.keyboardShortcut`. | Chords appear in menus and tooltips. | Move it to `.help`. | S | P |
| RDR-10 | `PR/Gutter/GutterLayout.swift:50`, `PR/Accessibility/ReaderAccessibilityModel.swift:103` | §4 ("never call non-AI output AI"). `isHypothesis` is true for `.claim(.aiUnchecked)`, which is deterministic, so turning AI off hides those pins. VoiceOver can say "AI hypothesis, not verified". (b2-10 leftover) | | Return false unless `basis == .hypothesis`. Rename `aiUnchecked` to `notChecked`. | S | D |
| RDR-11 | `PR/Reader/Screen/ReaderStateViews.swift:88`, `PR/Reader/Thread/ThreadCodeView.swift:36,40` | §5. `labelQuaternary` is used for text (line numbers) at 2.3-2.6:1, and it has no Increase Contrast variant. | Line numbers at 4.5:1 or better | Use `labelTertiary`. | S | polish |
| RDR-12 | `PR/Reader/Screen/ReaderHeader.swift:120,125-138,158`, `PR/Reader/Screen/ReaderStateViews.swift:89` | §5. Chips are fixed at 20-24 pt high and clip at larger reader sizes. The frontmatter disclosure has no expanded state. `signalAct` text on `bgSunken` is 4.36:1 in light mode. | | Use `minHeight` and `DisclosureGroup`. Darken the light `signalAct` token (DS-13). | S | polish |
| RDR-13 | `PR/Reader/Thread/ReaderHoverPeekController.swift:96-114,141` | §2, §5. Hover peeks are mouse-only, and `popover.animates = true` ignores Reduce Motion. | Keyboard and VoiceOver paths too | Add a "Show Preview" context item and a VoiceOver action. Gate `animates`. | M | P |
| RDR-14 | `PR/TextKit/ReaderNSTextView.swift:40-47` | §2. The text context menu has no Copy Link, no "Copy Link to Section", no Open in New Tab for references and no Show Claim. | Safari: Open in New Tab, Copy Link | Add these items. Coordinate with b2-13 on the link routing. | M | P |
| RDR-15 | `PR/Accessibility/ReaderAccessibilityModel.swift:5-8` | §5. Rotors cover headings, claims and findings only: no code blocks, tables, diagrams or explicit links. Results cover installed pages only. | Safari's rotors | Add rotors for code, tables and diagrams. | M | polish |
| RDR-16 | All 8 `PRR/Reader*.xcstrings` and `mac/Resources/Reader.xcstrings` | §4. There are no plural variations: "1 dependencies", "%lld evidence items", "Show frontmatter (%lld keys)". | | X-08 | M | polish |
| RDR-17 | `PRR/ReaderScreen.xcstrings` `reader.banner.*`, `M/Features/Reader/Content/ReaderContentView.swift:50-60`, `PR/Reader/Screen/ReaderScreen.swift:61-78` | §4, §6. The banners use em dashes ("Superseded — you're reading history"). The AI-off footnote sits on every document permanently and can't be dismissed. | One short sentence; dismissible | Reword the banners. Move the footnote to the inspector. | S | polish |

### Reader rendering engine and blocks (ENG)

| # | file:line | Falls short (§) | What Apple's apps do | Fix | Size | Sev |
|---|---|---|---|---|---|---|
| ENG-01 | `PR/Tables/TableGridView.swift:60`, `PR/TextKit/ReaderNSTextView.swift:64-67` | §6, PO report. A table is a SwiftUI `ScrollView(.horizontal)`. `scrollWheel` forwards only code-block scrolls, so a vertical wheel or flick over a table is swallowed and the page stops scrolling. | A table that scrolls sideways never blocks vertical scrolling. | Host the grid in a scroll view that passes the event to `nextResponder` when \|dy\| > \|dx\|. | M | D |
| ENG-02 | `PR/Tables/TableGridView.swift:23-41`, `PR/Tables/TableModel.swift:50-64`, `PR/Tables/TableAttachmentProvider.swift:33-43` | §6. For every cell, `alignment(column:)` and `isNumeric(column:)` scan all rows, so one pass is O(rows² × cols). The non-lazy `Grid` and the `NSHostingView` `fittingSize` run on the main thread inside TextKit layout. | Numbers virtualises rows. | Precompute per-column facts once. Cache the model per attachment. Use a lazy or `NSTableView` body over about 200 rows. | L | D |
| ENG-03 | `PR/Code/CodeBlockPresenter.swift:300-306` (from hover, :143) | §6. Every mouse move calls `ensureLayout` on the whole block range, so the first hover over a 10,000-line block lays it all out. | | Lay out only the first character's range. | S | D |
| ENG-04 | `PR/Diagrams/MermaidAttachmentProvider.swift:55,63-72`, `PR/Diagrams/MermaidWellView.swift:142-143`, `PR/Diagrams/OffscreenWebRenderer.swift:54` | §3. A diagram starts as an empty box with no spinner and flashes blank each time it re-enters the viewport, even when cached. Renders are serial, a hang waits 60 s, and after an appearance flip the old theme stays until the re-render lands. | Progress within 100 ms; cached images never blank | Take the cached state synchronously. Show a spinner labelled "Drawing diagram…". | M | D |
| ENG-05 | `PR/Diagrams/MermaidRenderer.swift:91-111`, `PR/Diagrams/OffscreenWebRenderer.swift:18-24`, `PRR/Diagrams.xcstrings` `diagram.failure`, `PR/Math/MathTypesetter.swift:64,69`, `PR/Math/MathLayout.swift:20`, `PRR/Math/Math.xcstrings` `math.failure` | §3, §4. "Diagram couldn't render: %@" shows raw Mermaid or developer text ("the renderer produced no SVG", `localizedDescription`). Math shows SwiftMath's NSError text. There is no recovery. | What happened and what to do | Use plain copy and keep the raw detail in a tooltip or Copy Details. Add Try Again for renderer faults. | M | D |
| ENG-06 | `PR/Composition/RenderExtensions+Standard.swift:45,92-101`, `PR/Diagrams/MermaidAttachmentProvider.swift:28,43-50,88-91` | §6. A finished diagram invalidates the whole layout with no scroll anchoring, so the text under the eye jumps. It happens again on every relaunch because the measured size is kept in memory only. | Safari keeps the top visible element fixed. | Invalidate only that range and anchor on the top fragment. Store the measured size with the cached PDF. | M | D |
| ENG-07 | `PR/TextKit/ReaderNSTextView.swift:50-62`; attachments in `PR/Tables/TableExtension.swift:37`, `PR/Diagrams/MermaidExtension.swift:37`, `PR/Math/MathExtension.swift:44` | §2. Tables, diagrams and math are each one U+FFFC character, so ⌘F can't find text inside them and ⌘C copies U+FFFC. | Notes copies a table as a table. | In `writeSelection`, substitute TSV or Markdown, TeX or Mermaid source. Search the attachment text. | M | D |
| ENG-08 | `PD/Resources/DS.xcassets/DS/accent.colorset`, used at `PR/Build/Core/TaskMarker.swift:48`, `PR/TextKit/ReaderOverlayStyle.swift:30`, `PR/Gutter/ReaderGutter.swift:396`, `PR/TextKit/ReaderTextView+Evidence.swift:92` | §5 ("every accent colour"). Checkboxes, search tint, evidence tint and the pin focus ring are fixed indigo, while text selection follows the system accent. | Follow the user's accent. | Covered by DS-05. Spec delta: record it in a decision file for PO approval. | M | D |
| ENG-09 | `PR/Tables/TableCellText.swift:31,45`, `PR/Tables/TableGridView.swift:41` | §2. Links in table cells look clickable but the target is dropped, so they do nothing. Cell text can't be selected. | | Route the links to the reader's link router once b2-13 lands. Add `.textSelection(.enabled)`. | M | D |
| ENG-10 | `PR/Diagrams/MermaidWellView.swift:56-57,127-133,200-212`, `PR/Math/MathView.swift:26-31` | §5. A diagram's label is just "Diagram", with no text alternative, and it isn't focusable (Space and Return can't zoom). A formula's label is raw TeX ("backslash frac…"). | A description and a hint | Build the label from the diagram type and node text, and make it focusable. Speak math as "Equation: a over b". | M | P |
| ENG-11 | `PR/Diagrams/MermaidWellView.swift:200-206`, `PR/Tables/TableGridView.swift:64-67`, `PR/Math/MathView.swift` | §2. Diagrams and math have no Copy Image, Copy Source, Save as PDF or Copy TeX. Tables offer "Copy as TSV", which is jargon. | Preview's image menu | Add the items. Rename it "Copy as Tab-Separated Text". | M | P |
| ENG-12 | `PR/Code/CodeBlockPresenter.swift:75-109,186-191,311-321`, `PR/Code/CodeBackgroundDecoration.swift:93-95,142-146` | §2, §5. The code Copy button exists only on hover: it isn't in the accessibility tree and can't be reached by keyboard. Copying gives no announcement. The language label is drawn as pixels, so code isn't announced as "Swift code block". Clipped long lines have no scroller. | Copy on focus; "Copied" announced | Add per-block accessibility actions and an Edit > Copy Code item. Add a prefix label and a thin scroller. | M | P |
| ENG-13 | `PR/Code/CodeBackgroundDecoration.swift:78,89`, `PR/Build/Extras/CalloutDecoration.swift:48`, `PR/Diagrams/MermaidWellView.swift:137-139`, `PR/Math/MathFailure.swift:55`, `PR/Diagrams/MermaidAttachmentProvider.swift:62` | §5. Code, callout, diagram and math wells ignore Increase Contrast. The high-contrast Mermaid themes exist but are never used. | A border under Increase Contrast | Stroke the wells with a 1 pt strong separator, and pick the high-contrast themes. | S | P |
| ENG-14 | `PR/TextKit/ReaderOverlayStyle.swift:30-32`, `PR/TextKit/ReaderTextView+Evidence.swift:92` | §5. Diff added, changed and removed are a 16% tint only, with no shape cue under Differentiate Without Colour, and the current search hit differs only by alpha. The tints also resolve once against the system appearance, so they can be wrong in a window whose appearance differs. | Xcode's +/- gutter | Add an underline, strike or bar when Differentiate is on. Use the dynamic provider from `PR/Gutter/ClaimsLensStyle.swift:46-59`. | M | P |
| ENG-15 | `PR/Build/Extras/DetailsExtension.swift:28-37,53` | §7. A `<details>` block draws a disclosure chevron that does nothing, and VoiceOver says "Expanded". | A disclosure toggles. | Build collapse (small), or drop the chevron. | S | P |
| ENG-16 | `PR/Diagrams/MermaidTheme.swift:41-42`, `PR/Code/CodeBackgroundDecoration.swift:130`, `PR/Code/CodeBlockPresenter.swift:93` | §5. Diagram text is a fixed 14 px. The code language label and format switch use fixed sizes. | Text scales with the reader size. | Pass the reader size into the theme and the cache key. | S | P |
| ENG-17 | `PR/Gutter/GutterDecoration.swift:57-62`, `PR/Gutter/ReaderGutter.swift:350-370,530-570`, `PR/TextKit/ReaderLayoutFragment.swift:70-91,134-183`, `PR/Code/CodeModel.swift:112-125`, `PR/TextKit/ReaderTextView.swift:329-364` | §6. Per-event and per-fragment work: `hitTest` recomputes pin groups on every mouse move, each code line re-reads its attributes and scans every overlay, and every overlay change re-applies the attributes over the whole document. | | Exit early outside the gutter. Cache per block and per overlay generation. Diff overlays by id. | M | P |
| ENG-18 | `PR/Diagrams/MermaidRenderer.swift:60-61,116-119,144-149`, `PR/Math/MathLayout.swift:33`, `PR/Math/MathTypesetter.swift:56` | §6. The 5.5 MB `mermaid.min.js` is read on the main actor, and a cached PDF is parsed there just to get its size. Math builds a stylesheet on every call, and its cache wipes everything at 512 entries. Wide formulas are clipped silently. | | Load and parse off the main actor. Use LRU eviction. Scroll or fade overflowing formulas. | S | P |
| ENG-19 | `PR/Tables/TableModel.swift:98-113`, `PR/Tables/TableGridView.swift:18-27,68-69` | §5. Tables aren't exposed as an AXTable, so VoiceOver can't navigate by cell. The first data row is called "row 2". | Native tables expose rows and headers. | Use custom `NSAccessibilityElement` rows and columns, or `NSTableView`. | L | P |
| ENG-20 | `PR/Code/CodeWrap.swift`, `PR/TextKit/ReaderNSTextView.swift:49-62` | §2. With Wrap Lines on, invisible break markers sit after `,` and `;`, so Find misses "a, b". | Find sees the text you see. | Use line-break hints instead of characters, or a matching hook that ignores the markers. | M | P |
| ENG-21 | `PR/Core/RenderDocument.swift:383-390`, `PR/Build/Core/RenderService.swift:100` | §6. Each page re-sorts `bySource` and copies the document, so later pages cost more. | | Merge the sorted segments and mutate in place. | M | P |
| ENG-22 | `PR/TextKit/ReaderTextView.swift:596-648` | §6. The accessory API is dead code: it builds an `NSHostingController` per measure and lays out the whole document above the viewport. | | Delete it (the claim card is a popover now). | S | P |
| ENG-23 | `PR/Gutter/ReaderGutter.swift:393-401`, `PR/Gutter/GutterDecoration.swift:55-79` | §2, §5. Pins are reachable only by ⌘L stepping, not Tab. The focus ring is a custom stroke, and the focused pin is not an accessibility element. | The system focus ring | Use `keyboardFocusIndicatorColor` and expose the pin as an accessibility element. | M | P |

## Inspector (INS)

The Links tab saying "Plumb can't find that." while indexing is in flight: b2-16.

| # | file:line | Falls short (§) | What Apple's apps do | Fix | Size | Sev |
|---|---|---|---|---|---|---|
| INS-01 | `PR/Reader/Inspector/ReaderInspector.swift:242-256` | §2, §3. `try?` drops every failure. Copy fix shows no "Copied". Judging a finding ("Still true", "It's wrong now") gives no feedback and can't be undone. | ⌘Z undoes flag changes in Mail. | Register undo for judgments. Show the notice the evidence card uses, and show errors under the card. | M | D |
| INS-02 | `PR/Reader/Inspector/InspectorFindings.swift:94` | §2, §5. Finding cards select by `.onTapGesture`: they aren't focusable, have no button trait and ignore Tab and Space. | `List(selection:)` | Use a List, or a Button with the trait and `.focusable()`. | M | D |
| INS-03 | `PR/Reader/Inspector/ReaderInspector.swift:17-22`, `PRR/ReaderInspector.xcstrings` (`tab.lock`, `lock.loading` "Reading the lockfile…", `tier.*`, "Connections" vs "Links") | §4. A "Lock" tab, "lockfile", the raw tiers "direct / structural / semantic", and two names for one concept. | One plain name per concept | Rename the tab "Verification". Use "Links" throughout. Use plain tier words or a tooltip. | S | D |
| INS-04 | `PRR/ReaderSession.xcstrings` `action.describes_past` "Describes v1", `PRR/ReaderInspector.xcstrings` `claims.summary` "%lld of %lld supported", `PRR/ReaderAccessibility.xcstrings` `marker.hypothesis` | §4. "v1" reads like an internal version, and "supported" overstates certainty. | | Use "Describes an earlier version" and "%lld of %lld claims have evidence". | S | P |
| INS-05 | `PR/Reader/Inspector/InspectorAbout.swift:46-90`, `PR/Reader/Inspector/ReaderInspector.swift:146-148` | §1. Custom section stacks in a ScrollView. | Xcode and Finder inspectors use `Form` and `LabeledContent`. | Use `Form { Section }` with `LabeledContent`. | L | P |
| INS-06 | `PR/Reader/Inspector/ReaderInspector.swift:30-52,124-127` | §1. Five text-only segments that collapse to a menu, with no ⌘-number shortcuts. Failures show as a tiny caption. | Xcode uses icon tabs with tooltips. | Use SF Symbol tabs with labels. | M | polish |
| INS-07 | `PR/Reader/Inspector/InspectorLinks.swift:78-88` | §2, §5. Link rows have no context menu, and rows that can't open have no trait. | | Add a context menu and `.isStaticText`. | S | polish |

## Sheets / alerts (SHT)

| # | file:line | Falls short (§) | What Apple's apps do | Fix | Size | Sev |
|---|---|---|---|---|---|---|
| SHT-01 | `PR/Reader/Sheets/SheetParts.swift:21-25` | §3 ("never an error code"). Every sheet error shows the raw catalog key, for example "error.verify.head_moved". Failed phases have no Retry (`PR/Reader/Sheets/VerifySheetContent.swift:48`). | A sentence plus a recovery action | Move the key to `.help` or the log. Add Try Again. | S | D |
| SHT-02 | `PRR/ReaderSheets.xcstrings` (`verify.intro`, `verify.warning.*`, `verify.hash.symbol`, `verify.confirm`, `verify.loading`) | §4. "…correct as of %@ (HEAD).", "Working tree has uncommitted changes in locked files — verifying against HEAD.", "sig %@ body %@", "Verify against 1a2b3c4". | Plain words | Use "…correct as of the latest commit on main." Put the hashes behind a disclosure. The button is "Verify". | S | D |
| SHT-03 | `PR/Reader/Sheets/RefuteSheetContent.swift:71-73`, `PRR/ReaderSheets.xcstrings` `refute.*` | §4. Three editable fields named Subject, Predicate and Object (a data model shown as a form), a long explanation paragraph, and the same title and button. | Forms use the user's words. | Show the claim read-only, with an "Edit details" disclosure. The button is "Record". | M | D |
| SHT-04 | `PR/Reader/Sheets/RefuteSheetContent.swift:62-75`, `PR/Reader/Sheets/VerifySheetContent.swift:48-100` | §2. Reason isn't focused on open. The dependency rows are plain buttons with no focus ring. | First field focused; checkbox toggles | Add `@FocusState` and use `Toggle(.checkbox)` rows. | S | P |
| SHT-05 | `PR/Reader/Evidence/EvidenceParts.swift:112-141,166` | §1, §2. Hand-drawn key-cap buttons. ⌘E inside the popover collides with the system "Use Selection for Find". | Never rebind standard chords. | Use `.bordered` buttons. Change the chord to ⌥⌘E. | S | P |
| SHT-06 | `PR/Reader/Sheets/SheetParts.swift:119-165` | §1. A custom scaffold at a fixed width of 560. | Sheets size to their content. | Use `Form(.grouped)` with `.presentationSizing(.fitted)`. | M | polish |
| SHT-07 | `PR/Reader/Evidence/ClaimPopoverView.swift:83-85` | §3. When a claim fails to load, the popover shows the error caption with no retry. | | Add Try Again. | S | polish |
| SHT-08 | `M/Features/Reader/Chrome/ReaderWindowView.swift:155-191` | §5. The diagram zoom sheet's `PDFView` has no accessibility label. | | Label it with the diagram description (ENG-10). | S | polish |
| SHT-09 | `PS/Notifications/NotificationPermissionOffer.swift`, `PSR/Notifications.xcstrings` `notifications.offer.title` | §4. "Want a daily summary at 9:00?" has a hard-coded time, and denied permission has no path to fix it. | Locale time format | Format the time. Link to System Settings when permission is denied. | S | polish |

## Onboarding: first launch, no repository, service not running, offline (ONB)

| # | file:line | Falls short (§) | What Apple's apps do | Fix | Size | Sev |
|---|---|---|---|---|---|---|
| ONB-01 | `M/PlumbApp.swift:11`, `M/Support/DaemonController.swift:7-14,57-100` | §3. The result of `ensureRunning()` is discarded, so "requires approval" (Login Items off) and failures never reach the user, who sees "Connecting…" until the client gives up. | "Plumb needs permission to run in the background. Open Login Items…" | Publish `DaemonState`. Show a state with "Open Login Items…" (`SMAppService.openSystemSettingsLoginItems()`) and Try Again. | M | D |
| ONB-02 | `M/Features/Shell/ShellRouting.swift:8-12`, `PSR/Today.xcstrings` `today.empty.message` | §3. With no repositories the app shows "Nothing needs your judgment. Plumb will let you know." There is no welcome and no way to add a repository. | A welcome pane with one primary action | Add a first-run state with "Add a repository to get started" and an "Add Repository…" button (APP-03). | M | D |
| ONB-03 | `PS/Window/Views/ShellWindowRoot.swift:90-93`, `PS/Backend/ConnectionModel.swift:68-81`, `PSR/Connection.xcstrings` | §3, §4. Connecting, refused and out-of-step all show a bolt icon and a sentence: no spinner, no Try Again and no Quit. The copy includes "(attempt %lld)". | A spinner, then Try Again | Add a `ProgressView`, plus "Try Again" and "Quit Plumb" buttons. Drop the attempt count. | S | D |
| ONB-04 | `PS/Window/Views/ShellWindowRoot.swift:90`, `PS/Sidebar/SidebarView.swift:262` | §3. Losing the connection shows only in the sidebar footer, so with the sidebar hidden nothing says the data is stale. | Mail's offline banner | Add an offline banner in the content area when `connection.isOffline`. | S | D |
| ONB-05 | `PS/Core/ShellError.swift:29-37,59-77`, `PSR/ShellCore.xcstrings` (`shell.error.repo_not_registered`, `protocol_fault`) | §3, backlog. The copy says "Choose Add Repository in Plumb", a command that doesn't exist. "Out of step. Quit and reopen Plumb." has no button, and -32601 (method not found) maps to "out of step". | An alert with Relaunch | Add a "Relaunch Plumb" action. Map -32601 to "Not available in this version". Fix the copy until APP-03 ships. | S | P |
| ONB-06 | `M/Support/DaemonController.swift:23-100` (default MainActor isolation) | §6. `SMAppService` calls and the synchronous `connect()` wait (up to 15 s) run on the main actor. The file's own comment warns about this. | Launch never blocks. | Mark the controller `nonisolated` and move the waiting into a detached task. | S | P |
| ONB-07 | `PS/Commands/RepositoryCommandModel.swift:55-70`, `M/Features/Shell/ShellAppModel.swift:233-255` | §3. A failed Reconcile Now and a failed Open in Editor are silent: they are only logged. | "Can't open file" | Show a toast or alert with `ShellError.copy`. | S | P |
| ONB-08 | `project.yml` (no `CFBundleURLTypes`), `M/Scenes/MainWindowScenes.swift:102` | §2. `.onOpenURL` handles `plumb://`, but the app declares no URL scheme, so links from the CLI or other apps can't launch it. | | Register the `plumb` scheme. | S | P |
| ONB-09 | `project.yml:48,102` (`ASSETCATALOG_COMPILER_APPICON_NAME: ""`), `mac/Resources/Assets.xcassets` (only AccentColor) | §6. There is no app icon: the Dock, About and notifications show the generic icon. | | Add an AppIcon set (needs art from the brand work in `design/brand`) and set the build setting. | M | D |
| ONB-10 | `PS/Window/Views/ShellWindowRoot.swift` (no restart state), `M/Support/DaemonController.swift` (`running(restarted:)`) | §3. A service restart or update is never shown. | | Show a toast: "Plumb's background service restarted." | S | polish |

## Menu bar extra (MBX)

| # | file:line | Falls short (§) | What Apple's apps do | Fix | Size | Sev |
|---|---|---|---|---|---|---|
| MBX-01 | `PS/MenuBar/MenuBarPanel.swift:94-99`, `PS/MenuBar/MenuBarModel.swift:191` | §3. When the service is down the panel is blank, and with zero repositories it says "No repositories yet." with no action. It never reads `ConnectionModel`. | "Not connected", with a recovery action | Show "Plumb isn't running" with Try Again, and "Add a repository…". | M | D |
| MBX-02 | `PS/MenuBar/MenuBarPanel.swift:82-90`, `M/MenuBar/MenuBarScene.swift:10-19` | §2, backlog. Pause Watching exists only in the panel. The panel has no Settings or Quit, there is no Dock menu, and the extra can't be hidden (no `isInserted`). | Status panels have a menu with Settings… and Quit. | Add Pause/Resume Watching to the Repository menu and a Dock menu. Add a gear menu. Bind `isInserted` to a setting (with b2-14). | M | D |
| MBX-03 | `PS/MenuBar/MenuBarPanel.swift:35-45,207` | §5. The whole panel is one `.focusable()` with `.focusEffectDisabled()`: there is no focus ring, Tab skips the buttons, and the selected row is announced only as a hover tint. | Arrows move; selection is announced. | Use `List(selection:)`, or add `.isSelected` and a visible selection. | M | P |
| MBX-04 | `PS/MenuBar/MenuBarPanel.swift:64-75` | §5. The header shows "Watching" with a pause icon, so the visible label is the state while the icon is the action. | A toggle | Use `Toggle("Watching", isOn:)` with the switch style. | S | P |
| MBX-05 | `PS/MenuBar/MenuBarPanel.swift:166-170`, `PSR/MenuBar.xcstrings` `menubar.lost_access` | §3. "Lost access to <repo>" has no action. | Locate… | Add Show in Finder, or say "Reconnect the disk". | S | P |
| MBX-06 | `PSR/MenuBar.xcstrings` `menubar.stats`, `PS/MenuBar/MenuBarPanel.swift:29,59-61,145-152` | §4, §6. "0 broken refs" is jargon, and the panel uses literal radius and padding values. | | Say "broken links" and use the DS tokens. | S | polish |
| MBX-07 | Status item under the notch (m7a2-06 log) | §1. On a notched MacBook with a full menu bar the item hides behind the notch, and its actions are reachable nowhere else. | | Covered by MBX-02: the Dock and app menus become the fallback. | - | P |

## Settings (SET)

| # | file:line | Falls short (§) | What Apple's apps do | Fix | Size | Sev |
|---|---|---|---|---|---|---|
| SET-01 | `M/PlumbApp.swift:14-23`, `M/Scenes/MainWindowScenes.swift:9-20` | §1. There is no `Settings {}` scene, no ⌘, and no Settings… item. | | In flight: b2-14. Once it lands, also add "Show in menu bar" (MBX-02) and the keyboard shortcuts pane (APP-11). | - | D |

## Design system (DS, PlumbDesign; used by every screen)

| # | file:line | Falls short (§) | What Apple's apps do | Fix | Size | Sev |
|---|---|---|---|---|---|---|
| DS-01 | `PD/Components/Signals/FreshnessDot.swift:30`, `PD/Components/Panels/FreshnessPopover.swift:66-70,93`, `PD/Components/Cards/FindingCard.swift:88-98`, `PD/Components/Signals/SeverityGlyph.swift:18` | §5, backlog. A glyph next to its own word is read twice: "Drifting, Drifting", "Fix soon, Fix soon". | A glyph beside its text is decorative. | Add a `decorative:` option, `.accessibilityHidden` when text follows. | S | D |
| DS-02 | `PD/Components/Basis/DSBasisMark.swift:24-26`, `DSHypothesisMark.swift:22`, `DSIntentLabel.swift:24`, `DSAuthorityBadge.swift:33`, `PD/Components/Signals/FreshnessDot.swift:30`, `FreshnessRing.swift:87`, `FindingDot.swift:19`, `SeverityGlyph.swift:18`, `ClaimMarker.swift:20,71` | §5, backlog ("Unknown role", evidence dot). The label has no trait. Only `ValidityMark.swift:22-24` gets this right. | Images are `.isImage`; badges are `.isStaticText`. | Add a shared `dsA11yGlyph(label:)` modifier for all 10 sites. | S | D |
| DS-03 | `PD/Resources/Basis.xcstrings` `basis.*.a11y`, `hypothesis.help` | §4. VoiceOver reads "Observed: a deterministic fact from files or git" and "a human decision in the ledger". The tooltip shows "prompt v3 · 2026-11-27". | Say what it means for the user. | "Seen in your files or git history", "You decided this". Use a formatted date and no prompt version. | S | D |
| DS-04 | `PD/Tokens/DSColorTokens.swift:13-16` | §5, backlog (selection contrast). `Color.ds.label*` are fixed asset colours that don't flip on a selected row. | `.secondary` adapts to `backgroundProminence`. | Add `.dsSecondary` and `.dsTertiary` styles that return `.secondary` and `.tertiary` when prominence is increased. Sweep the call sites per screen. | M | D |
| DS-05 | `PD/Tokens/DSColorTokens.swift:19,27`, `mac/Resources/Assets.xcassets/AccentColor.colorset`, 30+ call sites | §5 ("every accent colour"). `Color.ds.accent` is a fixed indigo (#4A52D4, #8188FF in dark) next to system controls that follow the user's accent. | `Color.accentColor` and `.tint` everywhere | Resolve `accent` to `Color.accentColor` or `controlAccentColor`, keeping indigo as the AccentColor default. Spec delta: decision file. | M | D |
| DS-06 | `PD/Typography/DSFonts.swift:6-20` and about 25 component literals | §5, §6. Every token is `.system(size:)` with no text style. Badges are 10 pt and glyphs 6-9 pt, and pills are fixed at 18 pt high. | `.body`, `.callout`, `.caption`, `.headline` | Map the tokens to text styles with weights. Set an 11 pt floor. Size glyphs relative to the text. | M | P |
| DS-07 | `PD/Components/Panels/EmptyState.swift:33-60` | §1. A custom empty state with `lineLimit(2)` and a fixed 48 pt symbol. | `ContentUnavailableView` | Wrap `ContentUnavailableView` and keep the strings. | S | D |
| DS-08 | `PD/Tokens/DSPlatformColorTokens.swift:19-21` | §3. A missing asset calls `preconditionFailure`, which crashes the app. This is the "missing design-system colour DS/reader.text" snapshot crash: the colorset exists, so the catalog is probably not compiled into the test bundle. (runtime) | Never crash on a missing colour. | Fall back to the `DSColorTable` hex and log it. Make the test target compile the catalog. | S | P |
| DS-09 | `PD/Components/Basis/DSWhy.swift:23-39` | §2. The "Why" popover opens only after a 450 ms hover dwell or on ⌥-click, with no keyboard path. | A real button with a popover; `.help` for hover | Make it a focusable Button. | M | P |
| DS-10 | `PD/Components/Panels/InspectorSection.swift:96-124`, `PD/Resources/Panels.xcstrings` `inspector.countValue` | §1, §4. A custom disclosure header, and "1 items". | `DisclosureGroup` | Replace it with `DisclosureGroup` and add plural variants. | M | P |
| DS-11 | `PD/Components/Cards/DSFocusRing.swift:27-60` | §5. A custom focus ring replaces the system one: it ignores Increase Contrast and is clipped by List cells. | The system focus ring | Use the default focus effect. | S | P |
| DS-12 | `PD/Components/Cards/FindingCard.swift:57-63,194-206`, `PD/Components/Panels/FreshnessPopover.swift:47` | §1, §5. Custom card chrome: 11 pt text footer buttons duplicated in a "More actions" menu, dismissed cards at 0.6 opacity, and the popover painting `bgRaised` over the system material. | GroupBox or rows; system popover material | Use `.buttonStyle(.link)`, remove the duplication, and drop the background. | M | P |
| DS-13 | `PD/Resources/DS.xcassets/DS` (`label.tertiary` light, `signal.act` light, `label.quaternary`, `hypothesis`) | §5. Tertiary is 4.6:1, only just AA. `signalAct` on `bgSunken` is 4.36:1 in light mode, which fails. `label.quaternary` and `hypothesis` have no Increase Contrast variants. | 4.5:1 or better with margin | Darken the light tertiary about 10% and `signalAct` slightly. Add high-contrast variants. | S | P |
| DS-14 | `PD/Components/Signals/EvidenceChip.swift:30-46`, `PD/Components/Basis/DSBasisMark.swift:20`, `PD/Components/Signals/FreshnessRing.swift:26-31,113` | §5 (Differentiate Without Colour). "Changed since verified" is a colour-only dot. Basis labels show only when the switch is on. The ring word is 8 pt and scales down to about 4 pt. | Shape plus word | Add a visible glyph or word. Show labels at row size. Put the word beside the ring. | M | P |
| DS-15 | `PD/Components/Rows/CompositeText.swift:25-92`, `PD/Resources/Composites.xcstrings` `age.unit.*` | §4. Hand-rolled relative time ("3w", "2 mo", "1 y"). | `Date.RelativeFormatStyle` | Use the system formatter. | M | P |
| DS-16 | `PD/Resources/Panels.xcstrings` (`why.title` "Why 57", `monitoring.title`, `clock.freshnessValue` "Drifting (57)", "−22.0"), `PD/Resources/Signals.xcstrings` (`freshness.exempt`, `claim.stack.count`) | §4. Internal scores, "Exempt" and "1 claims". | Plain sentences | Use "What changed", whole numbers or none, "Not tracked", and plurals. | S | polish |
| DS-17 | `PD/Components/Signals/ValidityMark.swift:34`, `PD/Components/Panels/InspectorSection.swift:91` | §6. `.symbolEffect(.replace)` runs even under Reduce Motion. | | Use `.identity` when Reduce Motion is on. | S | polish |
| DS-18 | `KnowledgeCard`, `DocumentRow`/`DocumentRowModel`, `FreshnessRing`/`FreshnessPopover`, `dsGlass`, `DSFocusRing` | §6. About 700 lines are unused outside the catalog and tests. | | Delete them or mark them catalog-only. Low priority. | S | polish |

## Backlog fold-in

| Backlog item (`~/plumb-scratch/lead-backlog.md`) | Item |
|---|---|
| m7a2-06: Unknown role on `.combine` rows (sidebar, NEEDS YOU, timeline, evidence dot) | SB-01, TOD-07, DS-02, X-02 |
| m7a2-06: health chips read "Drifting, Drifting" | TOD-06, DS-01 |
| m7a2-06: contrast on the selected session row's secondary text and "(2 stale)" | TOD-08, DS-04 |
| m7a2-06: "Action is missing" on the Repository scope pill | SCP-01, SCP-02 |
| m7a2-06: remove the `XCTExpectFailure` wrappers | Each of qa-03, qa-05 and qa-08 removes its own wrappers once its fix lands. |
| m6b-28: reader secondary-label contrast (meta, Active chip, tags, "Never verified", "Drifting") | RDR-11, RDR-12, DS-13. Measured: meta, tags and Active pass; "Never verified" is marginal; `signalAct` fails in light mode. |
| Menu bar extra not required: Pause in app menus and Dock menu; reopen always shows a window | MBX-02, WIN-06 |
| On reopen with no window, always present the main window | WIN-06 |
| `ShellError` maps -32601 to "out of step" | ONB-05 |
| PO screenshot: "Mostly in plumb." headline / "2,363 → 2,363" / chip vs sidebar count / truncated titles | TOD-03, TOD-02, TOD-05, TOD-04 (the shipped headline string is already gone, b2-03) |
| PO screenshot: sidebar truncation and Agent Context "⚠ 0" | In flight: b2-17 |
| b2-09/b2-10 leftovers: sparkle as an AI cue, `isHypothesis` hiding deterministic pins, table pins | RDR-10. No sparkle remains on deterministic output. Pins are a PO spec choice. |
| b2-10: suspected horizontal table ScrollView swallowing vertical wheel | ENG-01 (confirmed in code) |
| b2-09: snapshot crash "missing design-system colour DS/reader.text" | DS-08 |

## Proposed fix tasks

The tasks come in two waves. Each wave's scopes don't overlap, so its 4-6 agents can run in parallel. A task's catalog (`.xcstrings`) belongs to the task that owns the screen. Every task proves its work per quality-bar §8: renders in `design/Renders/<area>/` in light and dark, plus a keyboard and VoiceOver check in code.

### Wave 1 (start now; ordered by demo impact)

| Id | Title | Scope globs (under `clients/apple/`) | Covers | Size | Model | Waits for |
|---|---|---|---|---|---|---|
| qa-01 | Menus and commands: Find, Print, Copy, plain menu words | `packages/PlumbShell/Sources/PlumbShell/Commands/**`, `packages/PlumbShell/Sources/PlumbShell/Resources/Commands.xcstrings`, `mac/Sources/Features/Reader/Chrome/ReaderMenuCommands.swift` | APP-01, APP-02, APP-05 (menu entries call the existing `TriageController` API), APP-06, APP-07, APP-08 (menu side), APP-10, APP-12, RDR-08, MBX-02 (Repository menu and Dock menu items) | M | Sonnet | b2-14 if it edits `ReaderMenuCommands.swift`; otherwise none |
| qa-03 | Today: focus, counts, copy, contrast, context menu, a11y | `packages/PlumbShell/Sources/PlumbShell/Today/**`, `packages/PlumbShell/Sources/PlumbShell/Window/Content/Today*.swift`, `packages/PlumbShell/Sources/PlumbShell/Resources/{Today,TodayScreen,TodayCard,TodayComponents,Triage,Undo}.xcstrings` | TOD-01 to TOD-26 (TOD-03 needs the PO's headline choice; default option b) | L, split into qa-03a (TOD-01 to TOD-13) and qa-03b (the rest) if it passes 150 turns | Sonnet | DS-01 and DS-04 helpers from qa-05, or use `.secondary` directly |
| qa-04 | Lists: Documents, Findings, Timeline, Knowledge | `packages/PlumbShell/Sources/PlumbShell/{Library,Knowledge}/**`, `packages/PlumbShell/Sources/PlumbShell/Window/Content/ScaffoldDestination.swift`, `packages/PlumbShell/Sources/PlumbShell/Resources/{Library,Knowledge}.xcstrings` | X-05, X-06, X-12, FND-01 to FND-06, DOC-01 to DOC-06, KNW-01 to KNW-10, TML-01 to TML-04, AGT-01 | L | Sonnet | Rebase after b2-16 (same models) |
| qa-05 | Design system: a11y roles, adaptive colours, type, empty state | `packages/PlumbKit/Sources/PlumbDesign/**` | DS-01 to DS-18, X-02 (DS side), X-03 and X-04 (tokens), ENG-08 (token side). Spec delta for the system accent: decision file. | M-L | Opus (tokens touch every screen) | none |
| qa-06 | Reader screen, inspector and sheets: states, copy, undo | `packages/PlumbKit/Sources/PlumbRender/Reader/**`, `packages/PlumbKit/Sources/PlumbRender/Accessibility/**`, `packages/PlumbKit/Sources/PlumbRender/Resources/Reader*.xcstrings`, `mac/Sources/Features/Reader/{Content/**,ReaderAppModel.swift,ReaderText.swift}`, `mac/Resources/Reader.xcstrings` | RDR-01 to RDR-07, RDR-09, RDR-11 to RDR-17, INS-01 to INS-07, SHT-01 to SHT-07, SRC-03 | L | Sonnet | Rebase after b2-13 and b2-16 (`Reader/Session`, Links tab) |
| qa-07 | Reader engine: table scrolling, beachballs, diagrams, copy and find in blocks | `packages/PlumbKit/Sources/PlumbRender/{TextKit,Gutter,Code,Diagrams,Tables,Math,Composition,Core,Build}/**`, `packages/PlumbKit/Sources/PlumbRender/Resources/{Code,Diagrams,Tables,Extras,RenderBuild,RenderCore}.xcstrings`, `packages/PlumbKit/Sources/PlumbRender/Resources/Math/**` | ENG-01 to ENG-23, RDR-10 (`GutterLayout`) | L, split into qa-07a (Tables, TextKit, Code, Gutter: ENG-01, 02, 03, 07, 09, 12, 14, 17, 20, 22, 23, RDR-10) and qa-07b (Diagrams, Math, Build, Core: ENG-04, 05, 06, 10, 11, 13, 15, 16, 18, 19, 21) | Opus for 07a (TextKit layout), Sonnet for 07b | 07a: rebase after b2-13 (`ReaderNSTextView`) |

Wave 1 has 6 tasks (8 if qa-03 and qa-07 split), with no shared files. qa-01 only registers commands; the handlers it calls already exist in Today and Reader.

### Wave 2 (after b2-14, b2-16 and b2-17 land)

| Id | Title | Scope globs | Covers | Size | Model | Waits for |
|---|---|---|---|---|---|---|
| qa-02 | Window, launch, onboarding, connection | `mac/Sources/{PlumbApp.swift,App/**,Scenes/**,Support/**,Features/Shell/**}`, `mac/Sources/Features/Reader/Chrome/ReaderWindowView.swift`, `packages/PlumbShell/Sources/PlumbShell/Window/{Model,Views,Chrome}/**`, `packages/PlumbShell/Sources/PlumbShell/{Core,Backend}/**`, `packages/PlumbShell/Sources/PlumbShell/Resources/{Window,Connection,ShellCore}.xcstrings` | WIN-01 to WIN-10, ONB-01 to ONB-07, ONB-10, APP-09, SHT-08 | L | Opus (scenes, restoration, launch concurrency) | b2-14 (same scene and window files) |
| qa-08 | Sidebar and Scope menu | `packages/PlumbShell/Sources/PlumbShell/{Sidebar,Scope}/**`, `packages/PlumbShell/Sources/PlumbShell/Resources/{Sidebar,Scope}.xcstrings` | SB-01 to SB-06, SCP-01 to SCP-06 | M | Sonnet | b2-17 (Sidebar) |
| qa-09 | Menu bar extra | `packages/PlumbShell/Sources/PlumbShell/MenuBar/**`, `mac/Sources/MenuBar/**`, `packages/PlumbShell/Sources/PlumbShell/Resources/MenuBar.xcstrings` | MBX-01, MBX-03 to MBX-06, MBX-02 (`isInserted` and the gear menu) | M | Sonnet | b2-14 (the "Show in menu bar" setting) |
| qa-10 | Search: a toolbar field, local filters, repository search | `packages/PlumbShell/Sources/PlumbShell/Window/Chrome/WindowToolbar.swift`, a new `packages/PlumbShell/Sources/PlumbShell/Search/**`, `packages/PlumbShell/Sources/PlumbShell/Backend/ShellBackend+Search.swift` | SRC-01, SRC-02 | L | Sonnet | qa-02 (toolbar) and qa-04 (list models) |
| qa-11 | App identity: icon and URL scheme | `clients/apple/project.yml` (hot file: the lead or the wiring task), `mac/Resources/Assets.xcassets/**` | ONB-09, ONB-08 | M | Lead | The PO approves the icon art |
| qa-12 | Add Repository flow | `backend/internal/service/repos/**` (new `repos.add`), protocol, then `PS/Commands` and Onboarding hooks | APP-03, ONB-02, SB-06, MBX-01 ("Add a repository…") | M | Sonnet | qa-01 and qa-02 merged (shared files) |

### Decisions for the PO

1. **System accent:** follow the user's accent colour (HIG) instead of the fixed indigo (DS-05, ENG-08). This is a spec delta, recorded by qa-05.
2. **Today headline above about 100 items:** recommended option (b), "Many things need your judgment. Start with the most urgent." (TOD-03).
3. **Reader loading:** a spinner after 150 ms, against the design's "never a spinner" (RDR-06).
4. **App icon art** (ONB-09).
