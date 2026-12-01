# Mac UI tests audit (uit track)

Started by uit-01 on 2026-11-28. **Later uit agents: continue from this file.** Keep every row's State true as you last
saw it on a run, with the date. One row per screen or flow of the Mac app.

How to run (from a worktree): `make ui SUITE=<Class>` (or `<Class>/<test>`) starts a demo plumbd for the worktree and
exports attachments to `design/Renders/ui/`; `make ui-reader` and `make ui-today` are the older per-area targets.
Every launch goes through `UITestApp` (clients/apple/uitests/MacUITests/UITestApp.swift), which refuses to start when
the app could touch the PO's installed Plumb (decisions/uit-01-debug-bundle-id.md). Never launch an app any other way.

State: **passes** (ran green, date) · **fails** (ran red: see Bugs found / the test's message) · **stale** (written for
a screen that changed; will not find its elements) · **missing** (no test) · **xfail** (written, marked
XCTExpectFailure for a named reason) · **not run** (written, not yet run on screen).
Priority: 1 = a person meets it in the first five minutes · 2 = first day · 3 = later or rare.

## Rows

| # | Screen / flow | What a person does there | UI test (file / class) | State | Pri | Covered by |
|---|---|---|---|---|---|---|
| 1 | Launch | Opens Plumb; a window appears | LaunchTests | passes (2026-11-28, 2/2) | 1 | uit-01 |
| 2 | Every sidebar destination shows content | Clicks each sidebar row; sees real content or a designed empty / loading / offline sentence, never blank, a raw key or an error | ShellSmokeTests | **passes** (uit-03 2026-11-28, batch uit03-b2 `make ui SUITE='ShellSmokeTests TodayBriefingTests SettingsRepositoriesTests ShellFlowTests ShellPagesTests'`: light and dark, every destination shows content) | 1 | uit-01, uit-02 |
| 3 | Every Settings pane shows content | ⌘, then each pane: General, Repositories, Intelligence, Notifications, Agents & Command Line, Annotations, Checks, Privacy, Advanced | ShellSmokeTests | **passes** (uit-03 2026-11-28, batch uit03-b2 `make ui SUITE='ShellSmokeTests TodayBriefingTests SettingsRepositoriesTests ShellFlowTests ShellPagesTests'`: 9 panes light and dark; screenshots now named by the pane) | 1 | uit-01, uit-02 |
| 4 | Onboarding / Welcome (no repository) | First launch with no repository: the greeting and Add Repository… | none | missing: needs a second demo daemon over an empty world (fixtures with no repositories) started by the make target, and its socket passed to the runner; no backend change seen as needed (internal/demo/world/load.go reads the files), not built | 1 | |
| 5 | Add Repository (⌘O, sidebar item, drop on window / Dock) | Picks a folder; sees progress, then the repository | none | missing (NSOpenPanel is automatable; drop is not with XCUITest) | 1 | |
| 6 | Today: Briefing (narrative opening, handful of cards, ending, LATER, RESOLVED) | Reads the morning briefing, opens a card on its own stage, Esc back | TodayBriefingTests | **passes** (uit-03 2026-11-28, batch uit03-b2 `make ui SUITE='ShellSmokeTests TodayBriefingTests SettingsRepositoriesTests ShellFlowTests ShellPagesTests'`: light and dark, open a card and come back, audit included) | 1 | uit-01 |
| 7 | Today: deciding on a card's stage (↩ main choice, ⌘1–⌘3 the three decisions, J/K, Undo) | Decides an item from the keyboard, undoes it | TodayTests (rewritten for the Briefing by uit-02): testStepThroughTheCardsByKeyboard, testCommandDigitOnTheStageDecidesAndUndoBringsItBack, testReturnOnTheStageTakesTheMainChoice | fails (uit-03 2026-11-28 09:12, batch uit03-b2 `make ui-today`, built before the last fix): J/K step; ↓ did nothing (arrow keys carry the numeric-pad flag, which the stage's key handler took for a modifier) and Esc after ↩ or ⌘2 did not leave the stage. Both fixed in BriefingFocusView after this run (Esc is now the Back button's key); not yet seen on screen | 1 | uit-02 |
| 7b | ⌘1–⌘3 on a card's stage vs Go › sidebar rows ⌘1–⌘3 | Presses ⌘1 on a card: does it decide or go to the first sidebar row? | TodayTests.testCommandDigitOnTheStageDecidesAndUndoBringsItBack | **settled on screen** (uit-02): ⌘2 on the stage decides the card and the sidebar stays on Today. The Esc that follows: fixed after uit03-b2 (see row 7), rerun | 1 | uit-02 |
| 8 | Today: Quiet Start notice | Sees "held back" notice, follows it to Findings | TodayTests.testQuietStartBanner | **passes** (uit-03 2026-11-28 09:12, batch uit03-b2 `make ui-today` and uit-02's run) | 2 | |
| 9 | Today: proposals row + review sheet (M89) | Sees "N changes waiting", opens the review sheet, Apply / Accept / Reject… / Decide Later | none | missing (demo world has no proposals? check fixtures-demo) | 1 | |
| 10 | Today: AI footnote / narrative (M89) | Reads the AI-written opening; footnote says it is AI-made | none | missing | 2 | |
| 11 | Proposal menu shortcuts (⌘↩, ⌘⌫, ⇧⌘L) | Uses the Proposal menu with keys | none | missing; possible clash: ⇧⌘L is also reader.previousPin (reader scope) | 2 | |
| 12 | Documents / Library | Browses documents; AI one-line summaries on cards (M89) | ShellSmokeTests (page shows content) | not run; one-liners missing | 1 | |
| 13 | Folder page (repository home, ⌘↑) | Reads the folder's documents, AI one-liner (M89), inspector | none | fails (uit-03 2026-11-28, batch uit03-b2 `make ui SUITE='ShellSmokeTests TodayBriefingTests SettingsRepositoriesTests ShellFlowTests ShellPagesTests'`: the docs folder page opens from its link and reads right; the audit finds two unnamed containers, Bugs found; ⌘↑ not reached). ShellPagesTests.testFolderPage{Light,Dark} | 2 | |
| 14 | File page | Reads what Plumb knows about one code file | none | missing | 3 | |
| 15 | Reader window: modes, chords, text size, Thread | Reads a document, switches Rendered / Source / Changes | ReaderFlowTests | 3 of 4 **pass** (uit-03 2026-11-28 09:27, batch uit03-b2 `make ui-reader`: reading modes, text size, Thread); Claims Lens + margin pins: "no evidence card opened under the claim" (pin click positions) | 1 | m6b |
| 16 | Reader: Verify sheet, seal drift | Verifies a document; the seal changes | ReaderVerifyTests | fails (uit-03 2026-11-28 09:27, batch uit03-b2 `make ui-reader`: the inspector's "Lock" tab not hittable; the Verify sheet opened in DesignGateTests but not in ReaderAccessibilityTests) | 2 | m6b |
| 17 | Reader: Record as refuted | Marks a claim refuted | ReaderRefuteTests | fails (uit-03 2026-11-28 09:27, batch uit03-b2 `make ui-reader`: "the evidence card has no Record as refuted action", follows from row 15's pin) | 3 | m6b |
| 18 | Reader: accessibility audit | — | ReaderAccessibilityTests | fails (uit-03 2026-11-28 09:27, batch uit03-b2 `make ui-reader`: real issues, Bugs found: 'Show links' label repeats its role; the Thread pane has no name) | 1 | m6b |
| 19 | Reader: one prominent action per state | — | DesignGateTests | 2 of 3 **pass** (uit-03 2026-11-28 09:27, batch uit03-b2 `make ui-reader`); every-state walk: the inspector's "Links" tab not hittable | 2 | m6b |
| 20 | Reader goldens (light, dark, contrast, transparency, en-XA, RTL) | — | GoldenReaderTests | **passes** (uit-03 2026-11-28 09:27, batch uit03-b2 `make ui-reader`: light, dark, increase contrast, reduce transparency, pseudo-localisation, right-to-left: 6 of 6) | 2 | m6b |
| 21 | Reader header AI summary (M89) | Reads the one-line summary in the header | none | missing | 2 | |
| 22 | Findings with lenses (All, Safe to archive, Conflicts, Agent files, Quiet Start lens M89) | Reviews findings by lens | ShellSmokeTests (page) | not run green (uit-03 2026-11-28, batch uit03-b2 `make ui SUITE='ShellSmokeTests TodayBriefingTests SettingsRepositoriesTests ShellFlowTests ShellPagesTests'`: the sidebar lookup was wrong, cells carry no label; fixed, rerun). ShellPagesTests.testFindingsLenses{Light,Dark} | 1 | |
| 23 | Findings AI panel (M89) | Reads the fix-prompt draft for a selected finding | none | not run green (same lookup; fixed, rerun). ShellPagesTests.testFindingCardAndAIPanel | 2 | |
| 24 | Systems gallery + drill-in page | Opens a system card, Back returns, sidebar hides and returns, ⌃⌘L Show List | ShellFlowTests.testSystemsDrillIn{Light,Dark} (written by uit-02; card id `systems.card` added) | not run green (uit-03 2026-11-28, batch uit03-b2 `make ui SUITE='ShellSmokeTests TodayBriefingTests SettingsRepositoriesTests ShellFlowTests ShellPagesTests'`: sidebar lookup "Systems" vs plain "Project areas"; fixed, rerun) | 1 | uit-02 |
| 25 | Systems Map + legend (M89) | Opens the map, reads the legend | none | not run green (same lookup; fixed, rerun). ShellPagesTests.testProjectAreasMap{Light,Dark} | 2 | |
| 26 | Decisions + drill-in, decision watches (M89) | Opens a decision, sees what it watches | ShellSmokeTests (page) | not run green (same lookup; fixed, rerun; card id `decisions.card` added). ShellPagesTests.testDecisionPage{Light,Dark} | 2 | |
| 27 | Ideas + drill-in, idea dates (M89) | Opens an idea, sees its dates | ShellSmokeTests (page) | not run green (same lookup; fixed, rerun; card id `ideas.card` added). ShellPagesTests.testIdeaPage{Light,Dark} | 2 | |
| 28 | Timeline + change explanation (M89) | Selects a change, reads why it changed | ShellSmokeTests (page) | not run green (same lookup; fixed, rerun). ShellPagesTests.testRecentChanges{Light,Dark} | 2 | |
| 29 | Agents page (Agent Context route + Agents route), receipts (M89) | Reads what assistants were told and did | ShellSmokeTests (page) | not run | 2 | |
| 30 | Agents › Sessions list (M89) | Sees the list of assistant sessions | ShellSmokeTests.testAgentsSessionsList | xfail as planned (uit-03 2026-11-28, batch uit03-b2 `make ui SUITE='ShellSmokeTests TodayBriefingTests SettingsRepositoriesTests ShellFlowTests ShellPagesTests'`: passed as an expected failure; nd-02 wires the list) | 2 | uit-01 |
| 31 | ⌘K palette, incl. "How does X work?" (M89) | Types a question or a name, opens a result | ShellFlowTests.testPalette{Light,Dark}, testPaletteHowDoesQuestion (uit-02) | partly: “How does trim work?” **passes**; palette light fails the audit only on the system's Emoji & Symbols button (now ignored as system UI); palette dark passed the 5-min default allowance (now 10). Rerun | 1 | uit-02 |
| 32 | Search fields ⌘F / ⇧⌘F / ⌥⌘F | Finds in page / repository / … | ShellFlowTests.testSearchFieldsTakeTheKeyboard (uit-02) | fails (uit-03 2026-11-28, batch uit03-b2 `make ui SUITE='ShellSmokeTests TodayBriefingTests SettingsRepositoriesTests ShellFlowTests ShellPagesTests'`: ⇧⌘F works; the audit finds a Project areas card "Trim calibration" whose press is missing and an unnamed 624×286 container: Bugs found) | 1 | uit-02 |
| 33 | Scope menu (branch / working copy / commit) | Switches what Plumb reads | none | missing | 2 | |
| 34 | Menu bar extra (status item + panel) | Glances at what needs them from the menu bar | TodayMenuTests.testMenuBarExtra / testMenuBarStatusItemExists | fails (uit-03 2026-11-28 09:12, batch uit03-b2 `make ui-today`): the panel's stats-line query timed out on a busy Mac (the text dump is now taken only on failure); the status item exists but is not hittable on the PO's crowded menu bar (environment) | 2 | m7a2-06 |
| 35 | Every menu item exists and is in the registry; every shortcut works | Uses the menus and keys | TodayMenuTests.testEveryMenuItemAndShortcut | fails (uit-03 2026-11-28 09:12, batch uit03-b2 `make ui-today`): real registry drift, sorted item by item in Bugs found (the test stays red until the registry and the dump cover them) | 1 | m7a2-06 |
| 36 | Settings › Repositories: File > Manage Repositories… opens the pane on the window's repository; rename Return / Esc; + and −; Remove… alert (title, message, Cancel default, Remove destructive) | Manages repositories | SettingsRepositoriesTests | 3 of 4 (uit-03 2026-11-28, batch uit03-b2 `make ui SUITE='ShellSmokeTests TodayBriefingTests SettingsRepositoriesTests ShellFlowTests ShellPagesTests'`: + picker and Remove alert **pass**; rename lost its field once renamed: lookup fixed, which also lets the teardown put the name back; Manage Repositories passed the 5-min allowance: now 10). Rerun | 1 | uit-01, uit-02 |
| 37 | Settings › Intelligence (M89) | Sees whether Apple Intelligence is available and what it does | ShellSmokeTests (pane) | not run | 2 | |
| 38 | Settings › Agents & Command Line (M89) | Installs the command line, copies MCP setup | ShellSmokeTests (pane; never presses Install: it writes ~/.local/bin) | not run | 2 | |
| 39 | Settings › General / Checks / Advanced / Notifications / Annotations / Privacy | Changes preferences | ShellSmokeTests (pane) | not run | 2 | |
| 40 | Window restoration | Quits with windows open; they come back | none | not run green (uit-03 2026-11-28, batch uit03-b2 `make ui SUITE='ShellSmokeTests TodayBriefingTests SettingsRepositoriesTests ShellFlowTests ShellPagesTests'`: same sidebar lookup; fixed, rerun). ShellPagesTests.testWindowComesBackAfterQuit (⌘Q with NSQuitAlwaysKeepsWindows on for that launch only) | 2 | |
| 41 | Offline state (daemon gone) | Sees "Plumb's service isn't running" with Reconnect Now | ShellFlowTests.testOffline{Light,Dark} (uit-02; launches against a socket nobody listens on, `UITestApp.make(deadSocket:)`) | fails (uit-03 2026-11-28, batch uit03-b2 `make ui SUITE='ShellSmokeTests TodayBriefingTests SettingsRepositoriesTests ShellFlowTests ShellPagesTests'`: the window's accessibility snapshot timed out (50 s) twice while offline: a picture is now taken first; to confirm whether the offline window stops answering accessibility) | 1 | uit-02 |
| 42 | Indexing state | Sees indexing progress in words | none | **passes** (uit-03 2026-11-28, batch uit03-b2 `make ui SUITE='ShellSmokeTests TodayBriefingTests SettingsRepositoriesTests ShellFlowTests ShellPagesTests'`: the sidebar says what Plumb is doing and how far, "N of M") | 1 | |
| 43 | Accessibility audit, light and dark, every covered screen | — | ShellSmokeTests.testAudit*, TodayBriefingTests, TodayAuditTests | fails (uit-03 2026-11-28, batch uit03-b2 `make ui SUITE='ShellSmokeTests TodayBriefingTests SettingsRepositoriesTests ShellFlowTests ShellPagesTests'`: ShellSmoke audits passed the 5-min allowance, now 10; named categories only so far, plus the new Bugs found) | 1 | uit-01 |
| 44 | Reduce Motion: drill flight, briefing focus | Opens a card with Reduce Motion on; no flight | none | missing (uit-04 2026-11-28 looked): motion is decided in ~22 places, not one; `dsOverrides.reduceMotion` exists but only reader windows set it from launch arguments, and the drill flight reads NSWorkspace directly (WindowModel.swift:374). Needs one motion policy fed by a DEBUG `-PlumbReduceMotion` argument in shell windows too (handoffs/uit-02.md uit-04) | 2 | |
| 45 | Keyboard Shortcuts window (Help) | Reads the shortcut map | none | missing | 3 | |

## What the old suites are worth (decided by uit-01)

- **TodayTests / TodayAuditTests**: written for the Today list screen qa-14 deleted (`today.card`, `today.empty`,
  progress dots, NEEDS YOU list). Their goals stay (judge by keyboard, undo, quiet start, audit), their element lookups
  do not. The Briefing rewrite replaces them; the paused acceptance work in .worktrees/m7a2-08 holds the same files as
  master and adds nothing to keep.
- **TodayMenuTests**: still meaningful (menu walk against the registry dump, menu bar extra). Only
  `TodayScreen.sidebar` and the launch path are shared with the stale part.
- **Reader suites** (m6b-28/29): still meaningful; never seen green after the rebase (14 of 19 on 2026-11-26).

## Gotchas for every UI test here

- The PO uses this Mac while suites run. A window of another app can cover Plumb, and then XCUITest's keys and clicks
  land in that app. `ShellHarness.front(app)` (sidebar hittable) and `ReaderHarness.choose` (menu bar item hittable)
  refuse to send anything unless Plumb is frontmost. Call `front` before every key or click in new tests.
- `element.screenshot()` captures the screen rectangle: if another window covers Plumb, the PNG shows that window.
  Look at every exported PNG before trusting it.
- The UI test runner is sandboxed: it cannot write files into the worktree. Screenshots are attachments; `make ui`
  exports them to design/Renders/ui/ and names them (scripts/ui-renders-name.py).
- The lead may run a UI hold (~/plumb-scratch/ui-hold.sh <epoch>): it kills any UI run until then (exit 2,
  "Terminated: 15"). Not a failure; run again after.
- Run ~/plumb-scratch/ui-focus-keeper.sh as a job while suites run (macOS 26 may launch the app with no window).

## Bugs found

(file:line, what a person would see)

- clients/apple/uitests/MacUITests/LaunchTests.swift (before uit-01): launched the Debug app with no `-PlumbSocket`,
  so it talked to the installed daemon; and the Debug app shared `app.plumb.mac`, so every UI launch could quit the
  PO's Plumb. Fixed (decisions/uit-01-debug-bundle-id.md). Same for `make test-mac` (unit tests hosted in the Debug app).
- Sidebar "Checking main 849h 21m" (seen 2026-11-28 on the demo world, smoke-today-light): the activity's elapsed time
  is real now minus a fixed-clock start, and a long duration is shown in hours. Under a real clock a stuck check would
  read the same way; a person can't tell what 849 hours means. Say "since 23 Oct" past a day. (Sidebar activity view.)
- Today: sidebar badge "Today 12" while the Briefing opens "Seven things … are worth your judgment today": two numbers
  for one place with no reason shown (CLAUDE.md "numbers never jump about without a reason").
- Today cards show raw kind codes in parentheses, "(missing_file)", "(missing_anchor)", in the Build lens. Developer
  register, but still snake_case codes rather than words.
- (uit-02, 2026-11-28) Today Briefing: the repository pop-up at the top right of the Briefing ("Renamed in a test ⌃"
  in the run) fails the accessibility audit with "Action is missing" and speaks its label twice ("Repository,
  Repository"). VoiceOver users hear a doubled name and cannot open it by its action. Briefing header, BriefingScreen.
- (uit-02, 2026-11-28) Today stage: after ⌘2 decided a card on its stage (the next card took the stage), Esc did not
  bring the Briefing back within 30 s (TodayTests.swift:73). A person who decides and then presses Esc stays on the
  stage. Likely the focus left the stage view (BriefingFocusView `.onExitCommand` needs focus; the view is rebuilt
  with `.id(focus.entryID)`). To confirm on the next run before fixing.
- (uit-02, 2026-11-28) Today cards: "Mark overview.md Historical? Plumb is guessing what overview.md is for (other)":
  another raw code in parentheses, same family as "(missing_file)" (given to the other track).
- (uit-02, 2026-11-28) Sidebar activity footer: "Other worktrees · 3 waiting". "Worktree" is the developer word
  CLAUDE.md names as the example to avoid; a plain-register person reads it cold. Say "Other copies you're working in".
- (uit-02, 2026-11-28) Today Briefing: the marks before each card title (red triangle, orange diamond, blue dot,
  hollow circle) have no text beside them; check they carry a tooltip and VoiceOver words saying what each means.
- (uit-02, 2026-11-28) Menu walk: items in the menus that the registry dump does not list (row 35).

- (uit-03, 2026-11-28) **Fixed** Today stage: after ⌘2, ↩, J or K the next card took the stage but the keyboard did
  not follow (the stage view was rebuilt with `.id(entryID)`, dropping its focus), so Esc or ↓ then did nothing.
  BriefingFocusView now keeps the stage and rebuilds only the card's content (BriefingFocusView.swift, BriefingScreen.swift).
- (uit-03, 2026-11-28) **Fixed** Today Briefing repository pop-up spoke "Repository, Repository": its own hidden label plus an
  `.accessibilityLabel` on top (TodayHeader.swift `repoFilter`). The modifiers are gone; the pop-up speaks its label and
  the ticked repository.
- (uit-03, 2026-11-28) Settings › General (and every `SettingRow`): each pop-up speaks its name twice, "Appearance,
  Appearance", "Reader style, Reader style", "New windows open on, New windows open on", "Open links in, Open links
  in", "Preferred editor, Preferred editor" (audit log, 2026-11-28 06:25). Same cause as the Briefing pop-up above:
  `SettingRow` (GeneralSettings.swift:16-19) puts `.accessibilityLabel(title)` on a control that already has that label.
  Give the Picker/Toggle the title as its own (hidden) label and drop the modifier, keep the hint.
- (uit-03, 2026-11-28) **Fixed** Settings › General profile cards ("I'm a developer" / "I'm not technical") could not be
  pressed with VoiceOver: `.accessibilityElement(children: .ignore)` wrapped the Button in a new element without its
  action (audit "Action is missing" on a button). ProfileCards.swift.
- (uit-03, 2026-11-28) Accessibility audit, every SwiftUI pop-up, menu and switch: "Action is missing" (the Scope pill,
  the sidebar's repository menu, the Lens menu, Settings pop-ups and switches). The plain toolbar Lens menu
  (WindowToolbar.swift `LensMenu`, no accessibility modifier at all) reads so too, so this is how the macOS 26 audit sees
  SwiftUI's controls, not one view's mistake. ReaderHarness.audit now files it as the named backlog category "Action
  missing on SwiftUI pop-ups, menus and switches" (expected failure, strict); a button with no action still fails.
- (uit-03, 2026-11-28) Project areas: the sidebar row says "Project areas 5" while the page says "6 project areas"
  (smoke-2-project-areas, light and dark). Two numbers for one place with no reason shown; the sixth is "Trim calibration:
  Planned, no code yet", so the sidebar likely counts only areas with code. Say why or count the same.
  (Sidebar count vs Knowledge/Gallery page subtitle.)
- (uit-03, 2026-11-28) Settings › Intelligence: "No model is connected yet. Plumb offers Apple's on-device model while
  the app is open." sits above "Apple's on-device model ✓ On-device AI is ready" (settings-intelligence-light). Two states
  that contradict each other on one pane. Settings/IntelligencePane.swift.
- (uit-03, 2026-11-28) Settings › AI assistants & API, in the Debug app under test: "Something else is already at
  ~/.local/bin/plumb, so Plumb left it alone. Move it away, then install again." with Install and **Remove** buttons
  beside it. The file is the installed Plumb's own tool; a second copy of Plumb reads it as "something else". Check
  that Remove can only take away what this Plumb installed (the test never presses it). Settings › Agents pane.
- (uit-03, 2026-11-28) Settings › Repositories › Remove… alert: "Plumb stops watching it and deletes its index and
  cache … Your judgments are kept." "Index", "cache" and "judgments" are developer words in the plain register.
- (uit-03, 2026-11-28) Menu walk (row 35), the strays sorted: **not in the registry at all** (items added by later
  tasks straight into ShellCommands / page menus): Edit › Change Icon…, View › Show Mark Key (also Help › Show Mark Key:
  the same item in two menus), View › Use Profile Default, View › Show as Overview, View › Show Today List, the page view
  options (As Cards / As List / As Folders / As Gallery / As Map / Needs a look / Group by / Sort by / Show summary /
  Category), Go › Recent changes, Go › <each repository>, the Proposal menu (Apply Change, Accept, Reject…, Decide
  Later), Repository › Rebuild Saved Results…; **in the registry under another title**: Edit › Copy for an AI Assistant
  (the dump writes one register's wording) and the Thing to Check menu's "Mark As" submenu titles (`cmd.<id>.markAs`,
  not in the dump). Fix in CommandRegistry.swift + ShellCommandDump.swift (dump every register's title and the markAs
  titles); the test stays red until then.
- (uit-03, 2026-11-28) Menu bar status item: `testMenuBarStatusItemExists` found the item but not hittable on the PO's
  crowded menu bar (macOS hides items that do not fit). Environment, not product; the test needs a quiet menu bar.
- (uit-03, 2026-11-28) Today Briefing card title "Refutation re-derived: CAPTURE_SUMMARY.md restates "our binnacle is
  S12X"" (today-briefing-light): "Refutation re-derived" is developer wording on the plain-register Briefing; a person
  reads "a document repeats something you marked wrong". Card title text comes from the daemon's item kind (Today item
  title for refuted-claim restatements).
- (uit-03, 2026-11-28) Reader, accessibility audit: the inspector's "Show links" control reads "Label duplicates role
  description" (VoiceOver: "Show links, show links button"-style repetition); the Thread pane (an element of 532×1026 pt
  beside the document) has no description at all, so VoiceOver announces an unnamed area. ReaderAccessibilityTests
  testThreadPassesTheAudit / testWindowAndEveryInspectorTabPassTheAudit. Reader inspector (mac/Sources/Features/Reader).
- (uit-03, 2026-11-28) Reader: Document › Verify… was clicked (the item exists) but no sheet opened (uit02-b1: three tests; uit03-b2: it
  opened in DesignGateTests and not in ReaderAccessibilityTests, so it depends on the document's state). `ReaderWindowModel.showVerify()` returns silently when
  `commandState.canVerify` is false; if the item is disabled there the menu should say why (tooltip), and if it is
  enabled the sheet should open. To look at with the reader screenshots of the next run.
- (uit-03, 2026-11-28) Project areas cards (and, by the same pattern, Decisions and Ideas cards): the audit reads
  "Action is missing" on the card "Trim calibration" (a button by trait): the cards are drawn views with
  `.accessibilityElement(children: .ignore)` + `.isButton`, so VoiceOver announces a button it cannot press.
  Knowledge/Gallery/SystemCardView.swift:82-86, Knowledge/DecisionCardView.swift:64-67, Knowledge/IdeaCard.swift:263-266.
  Same family as the profile cards fixed above: make them Buttons, or add `.accessibilityAction { open }`.
- (uit-03, 2026-11-28) Folder page and repository search: the audit finds unnamed containers ("Element has no
  description": a 914×710 scroll area and an 863×316 block on the docs folder page; a 624×286 block in the search
  results). VoiceOver announces an area with no name. Folder/FolderPageView.swift, Search.

- (uit-04, 2026-11-28) **Fixed, not yet seen on screen** (accessibility only, no pixel or word changed): `SettingRow`
  doubled names (GeneralSettings.swift); palette result rows had a button trait and no action, and the results list
  had no name (PaletteView.swift; this was the search audit's "Trim calibration" hit, not the Project areas cards,
  whose call sites already add `.accessibilityAction(.default)`); folder page list, areas grid and README block had no
  name (FolderPageView.swift, FolderPageParts.swift); the reader's "Show links"/"Show history"/"Show findings" were
  links to VoiceOver ("Show links, link"), now buttons (InspectorAbout.swift); the Thread's split pane had no name
  (ReaderWindowView.swift `SplitPaneLabel`).

