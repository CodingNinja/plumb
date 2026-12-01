# Plumb apps audit: what v1 promises that is not built, stubbed or placeholder

Audited 2026-11-28 on master 4806c4ca. Read-only: no builds, no UI runs, nothing installed. Code and docs only.

**Path shorthand** (all under `/Users/davidmann/www/markdown-doc-app/clients/apple/`):
- `PS/` = `packages/PlumbShell/Sources/PlumbShell/`
- `PR/` = `packages/PlumbKit/Sources/PlumbRender/`
- `M/` = `mac/Sources/`
- `PSR/` = `PS/Resources/`

**Scope used for "v1":** `design/plans/V1-SCOPE-AUDIT.md` with the PO's 2026-11-26 block. That block says:
- The iPhone app is deferred entirely to after v1.0.
- The funding-demo path is M4, M5, MP, M7b, M7c, M8 core, M9 (richer on-device AI), M13 #1 (Refusal Report), then demo hardening.
- M13 #8 comes if green. Alignment, the Learn lens, the Quality Report and Session review are after funding or v1.1.
- Notarised DMG with Sparkle comes before early users.

**Size:** S under half a day, M 1-2 days, L more than 2 days.

**Counts used below:**
- ~50,400 lines in PlumbShell.
- ~24,000 in PlumbRender.
- ~5,400 in PlumbDesign.
- 45 lines in the iOS app target.
- 71 `.xcstrings` catalogs.

---

## Checklist: v1 screen and feature verdicts

| Screen / feature | Verdict | Code |
|---|---|---|
| Sidebar (rows, counts, indexing footer, repository switcher) | BUILT | `PS/Sidebar/` (1,080 lines) |
| Today / Briefing (narrative, cards, stage, undo, quiet start, proposals row) | BUILT | `PS/Today/` (7,600 lines) |
| Systems: gallery, list, page, map | BUILT | `PS/Knowledge/` |
| Decisions: cards, page, stacks, watches | BUILT | `PS/Knowledge/` |
| Ideas | BUILT | `PS/Knowledge/` |
| Documents (cards, table, groups) | BUILT | `PS/Library/` |
| Timeline | PARTIAL (day list of commits plus one AI explanation) | `PS/Library/TimelineDestination.swift` |
| Findings with five lenses and the AI fix-prompt panel | BUILT | `PS/Findings/` |
| Folder page and File page | BUILT | `PS/Folder/`, `PS/File/` |
| Reader (modes, pins, Thread, Verify, Refute, inspector, print, Find) | BUILT | `PR/Reader/`, `M/Features/Reader/` |
| Proposal review (Apply, Accept, Reject, Decide Later, menu) | BUILT | `PS/Today/ProposalReview/`, `PS/Commands/ProposalCommands.swift` |
| Agents page: What They Read, Rules, Sessions | BUILT (Sessions wired 8002cb66, never seen on screen) | `PS/AgentContext/`, `PS/Agents/` |
| Refusal Report ("Why did it say no?") | BUILT | `PS/RefusalReport/` |
| Palette ⌘K with "How does X work?" | BUILT | `PS/Palette/` |
| Repository search ⇧⌘F, Find ⌘F | BUILT | `PS/Search/`, `PS/Find/` |
| Scope menu (branch, working copy, commit, Not Yet in Main) | BUILT | `PS/Scope/` |
| Menu bar extra and panel | BUILT | `PS/MenuBar/`, `M/MenuBar/` |
| Dock menu | BUILT | `PS/Commands/DockMenu.swift` |
| Notifications engine (permission offer, delivery, routing) | BUILT (no Settings controls) | `PS/Notifications/` |
| Settings: General, Repositories, Intelligence, Agents & Command Line, Checks | BUILT | `PS/Settings/` |
| Settings: Notifications, Annotations, Privacy, Advanced | PLACEHOLDER (text only) | `PS/Settings/SettingsPane.swift:63-96` |
| Add Repository | PARTIAL (one folder at a time) | `PS/AddRepository/` |
| First launch / Welcome | PARTIAL (one greeting, one button) | `PS/Window/Views/WelcomeView.swift` |
| Offline, indexing, connection states | BUILT | `PS/Core/`, `PS/Backend/`, `PS/Activity/` |
| Help menu | PARTIAL | `PS/Commands/ShellCommands.swift:163-169` |
| Keyboard Shortcuts window | BUILT | `PS/Commands/KeyboardShortcutsView.swift` |
| Briefing "Understand this repository", first-scan aha card | MISSING | no code |
| Repository page (Briefing, Quality, Integrations) | MISSING | no code; registry only `CommandRegistry.swift:302` |
| Change Report, version compare, Export menu, Share | MISSING | registry only `CommandRegistry.swift:220-224` |
| Open Quickly ⇧⌘O | MISSING (palette covers the job) | `CommandRegistry.swift:215` |
| Check for Updates (Sparkle) | MISSING | `CommandRegistry.swift:200`, no Sparkle in project |
| Alignment view | MISSING (v1.1 by PO) | `CommandRegistry.swift:303` |
| Quality Report | MISSING (after funding) | none |
| Session review | MISSING (after funding) | `CommandRegistry.swift:320,392-394` |
| Learn lens | MISSING (v1.1) | `CommandRegistry.swift:256` |
| Spotlight, App Intents, Services, Handoff, ShareLink | MISSING (Should or Could) | grep finds none |
| iPhone/iPad companion | PLACEHOLDER (deferred by PO) | `ios/Sources/CompanionApp.swift:9` |
| Website | BUILT (5 pages) but closed or unlinked | `site/` |

---

## 1. Missing v1 screens/features

Only items the v1 scope audit keeps in the demo or early-user path are ranked high. Later-scope items are in the last table of this section.

**M-1. Add Repository takes one folder, no "found 6 repositories" sheet**
- Spec: APP_DESIGN §4.5.1. Demo beat 1 in V1-SCOPE-AUDIT §5: "Drag ~/code into Plumb. Six repos appear."
- Evidence:
  - `PS/AddRepository/AddRepositoryModel.swift`: a folder goes straight to `repos.add`.
  - A non-repository folder is an error (`.notARepository`, line 10).
  - No folder scan, no checklist, no "Mark confidential", no git-missing sheet, no `safe.directory` help, no "about five minutes a day" line.
  - Several dropped folders are added one by one (line 43).
- Size: M (scan op in the daemon, sheet in the app). Impact: high.

**M-2. First-run "Understand this repository" briefing and the aha card**
- Spec: §4.5.2, V1-SCOPE-AUDIT §5 ("the aha card arrives within 20 seconds"). m5-26..28 briefing.
- Evidence: no Swift code and no strings for "understand", "aha" or a first-scan briefing. Only `WelcomeView.swift` (title, message, Add button) exists.
- Size: M-L. Impact: high.

**M-3. Repository page (Briefing, Quality, Integrations tabs) and Go › Repository ⇧⌘U**
- Spec: §4.5.23, StateMatrix "Repository page" M7c, V1-SCOPE-AUDIT M7c "Keep".
- Evidence: `CommandRegistry.swift:302` (`go.repositoryPage`, owner m7c) and `:317-318` (`repository.understand`, `repository.agentContext`) are reserved only. `CommandOwner.shipsInShell` (line 30) is true only for m7a and system. No view exists.
- Size: L. Impact: med-high.

**M-4. Notifications settings, Privacy, Annotations, Advanced panes are text only**
- Spec: §4.5.21, §4.12. "Users can turn off any check" (memory: user-decides).
- Evidence:
  - `PS/Settings/SettingsPane.swift:63-96` (`plannedSections`) renders each section as an unlabelled description under the header "Coming in a later version" (`SettingsView.swift:120-130`, key `settings.comingLater`).
  - Notification delivery code is live (`PS/Notifications/`) but has no master switch, summary time, category or per-repo mute controls.
  - The Privacy pane's "0 bytes sent" and egress log do not exist, and neither does Export diagnostic bundle.
  - Ledger export and import are missing from Annotations.
  - Reset Plumb is missing from Advanced.
- Size: L (four panes). Impact: high for Notifications and Privacy (trust and control), med for the others.

**M-5. Per-repository privacy switches (private mode, link checking, remote images)**
- Spec: §4.5.21 Repositories row.
- Evidence: `PS/Settings/Repositories/RepositoryDetail.swift:184-195` shows one calm line, key `repos.privacy.planned` = "Coming in a later version" (`PSR/RepositoriesSettings.xcstrings`).
- Size: M (needs daemon honouring first). Impact: med.

**M-6. Hooks and integrations management in the app**
- Spec: §4.5.21 Agents & API, §4.8 Repository menu.
- Evidence:
  - The pane has CLI Install/Remove (`AgentsCommandLinePane.swift:16-19`) and Connect snippets with Copy only (`:62`).
  - There is no per-repository "Install Claude Code hooks…" with a diff preview, no "Install Pre-push Check…", and no "Remove Plumb Integrations…" (`CommandRegistry.swift:322-325`, owners m8, m13, m7c).
  - Copy buttons do not write any config (m89 handover §3 item 9).
- Size: M-L. Impact: med.

**M-7. Change Report, Export and Share menu items**
- Spec: §4.5.12, §4.8 File (Export ▸ Briefing, Change Report, Capsule), §4.9 Share.
- Evidence: `CommandRegistry.swift:220-224` are placeholders only. `ChangeReport` appears only in the registry and in `ScopeModel`. Timeline has no report page.
- Size: M-L. Impact: med.

**M-8. Check for Updates (Sparkle)**
- Spec: §4.8 Plumb menu, V1-SCOPE-AUDIT B7 (thin notarised DMG with Sparkle before early users; V58 open).
- Evidence: no Sparkle dependency in `project.yml`. `CommandRegistry.swift:200` is the only mention. `DaemonController.swift:197` has a comment only.
- Size: M (needs the PO's Developer ID). Impact: high for early users, none for the demo.

**M-9. Document menu is a subset of the spec**
- Spec: §4.8 Document.
- Evidence: `M/Features/Reader/Chrome/ReaderMenuCommands.swift:51-60` has only Verify, Statements, Show Implementation, Open in Editor, Go to Successor and the pins.
- Missing: Open in… ⌥⌘E, History ⌘Y, Compare With… ⇧⌘D, Mark as ▸, Record Claim as Refuted…, Reveal in Finder (`CommandRegistry.swift:333-343`, owner m7b, so never drawn).
- Size: M. Impact: med. Mark As and Refute are reachable from the evidence card but have no menu path.

**M-10. Help menu is Plumb Help, Keyboard Shortcuts, Show Mark Key, Send Feedback only**
- Spec: §4.8 Help.
- Missing: How Plumb Measures, Privacy, Export Diagnostic Bundle…, Index Inspector (`CommandRegistry.swift:376-379`, owner m12).
- The Help target `https://plumb.app/help` does not exist on the website (see "Website").
- Size: S-M. Impact: med.

**M-11. Open Quickly ⇧⌘O, Services, Spotlight, App Intents, Handoff, ShareLink**
- Spec: §4.9 (Must: Handoff and URL scheme; Should: Spotlight, App Intents, Services, Share).
- Evidence: grep finds no `NSServices`, `CSSearchableIndex`, `AppIntent`, `NSUserActivity` or `ShareLink` in the Swift code.
- The `plumb://` scheme is built (`M/Features/Shell/ShellRouting.swift`, `PS/Window/Model/PlumbLink.swift`).
- V1-SCOPE-AUDIT puts Spotlight, App Intents and widgets in v1.1.
- Size: M each. Impact: low for v1.

**M-12. Interface for Learn lens, Alignment, Quality Report, Session review, Map focused, pairing, what-if**
- Spec: §3.4 ship-if-green. PO moved #2, #3, #4, #6 and #9 to after funding and #5, #7, #10-#14 to v1.1. Companion pairing is deferred with the iPhone.
- Evidence: all reserved in `CommandRegistry.swift`: `view.lens.learn:256`, `go.alignment:303`, `repository.reviewAgentSession:320`, `repository.whatIf:321`, `app.pairDevice:203`, `global.map:386`.
- Size: L each. Impact: low for v1. Listed only to show the registry reserves them correctly and the menu does not show them.

**M-13. Proposals: no Undo of Apply, no live updates, not Today cards**
- Spec: §4.5.20, V1-SCOPE-AUDIT M8 ("Apply needs a user-intent token, refuses a changed base, **has Undo**").
- Evidence: m89 handover §3 item 5. Apply Undo is not built. Proposals show as one waiting row only, none in "All repositories", with no proposals topic for live updates.
- Size: M. Impact: high (the demo's beat 6 says "nothing touches the repo without you"; Undo is a hard-gate promise).

**M-14. Session receipts on Today**
- Spec: m89 §3 item 6, `ideas.today-redesign.md`.
- Evidence: receipts show only on the Agents › Sessions lens. Today is the Briefing, which has no receipt card kind.
- Size: M. Impact: low-med.

**M-15. Companion pane, entitlement self-check, Pair iPhone**
- Deferred by the PO. Nothing to build for v1.

---

## 2. Partial / placeholder

Stubs found by grepping the Swift code and the `.xcstrings` catalogs for "Coming in a later version", "not built", "unbuilt" and similar.

| # | Item | file:line | What a person sees | Fix | Size | Impact |
|---|---|---|---|---|---|---|
| P-1 | Scaffold destination | `PS/Window/Content/ScaffoldDestination.swift:68-87`; `PSR/Library.xcstrings:1877` | "Coming in a later version." under the row's title, with a tooltip "Planned for M7b/M7c". Reached only when a destination has no repository (All repositories shows only Today, so rare) or via a stale restored route. | Delete the scaffold and route to Today. | S | low |
| P-2 | Settings panes text-only | `PS/Settings/SettingsView.swift:93-96,120-130`; `SettingsPane.swift:63-96`; `PSR/Settings.xcstrings` `settings.comingLater` and `.help` ("Not built yet: Settings panes (M7c)") | Four whole panes of grey description with a "Coming in a later version" header. | see M-4 | L | high |
| P-3 | Repository privacy | `PS/Settings/Repositories/RepositoryDetail.swift:184-195`; `PSR/RepositoriesSettings.xcstrings` `repos.privacy.planned` | Calm line, no switches. | see M-5 | M | med |
| P-4 | Welcome with no Add handler | `PS/Window/Views/WelcomeView.swift:42`; `PSR/Window.xcstrings` `window.welcome.coming` | Never shown in the real app (the Add flow is set at `M/Features/Shell/ShellAppModel.swift:62`); shown in previews. | Remove the dead branch. | S | low |
| P-5 | Menu bar "Add repository" tooltip | `PS/MenuBar/MenuBarPanel.swift:177`; `PSR/MenuBar.xcstrings` `menubar.add_repository.unbuilt` = "Adding a repository from here isn't built yet (task qa-12)" | Dead in the real app (`MenuBarScene.swift:33` passes the action). The string names a task id in a tooltip. | Delete the string and branch. | S | low |
| P-6 | Sessions note fallback | `PS/AgentContext/AgentContextScreen.swift:7,76,281-290`; `PSR/AgentContext.xcstrings` `agents.sessions.title` "Sessions aren't built yet", `.message` "Not built yet: ag-04…" | Shown only when no sessions model exists. The model is wired now (8002cb66), so the live app shows the list. A task id is in user text in the fallback. | Remove the fallback and keys. | S | low |
| P-7 | Systems Map "not built" | `PS/Knowledge/SystemsScreen.swift:299-301`; `PS/Knowledge/Gallery/SystemsGalleryView.swift:129-140`; `PSR/SystemsGallery.xcstrings` `systems.map.message` "Not built yet: sys-map-backend…" | Falls back to this note when the map model is nil. The map itself is built (`PS/Knowledge/Map/`, 11 files). Stale comments also in `SystemsScreen.swift:6` and `SystemsViewMode.swift:4`. | Confirm the model is always set; delete the note. | S | low |
| P-8 | Decision page "Not shown yet" | `PS/Knowledge/DecisionPage.swift:50`; `PSR/Knowledge.xcstrings` `knowledge.decisions.unbuilt` = "Not shown yet: the code that carries the decision out, and how its status changed over time." | Footer note on every decision page. Honest, but it tells the person the page is unfinished. | Build, or drop the note. | M | med |
| P-9 | Idea page note | `PS/Knowledge/IdeaPage.swift:29`; `knowledge.ideas.unbuilt` = "Plumb shows when to look at an idea again but does not watch for that moment yet." | Footer note. | Same. | M | med |
| P-10 | Tripwire setup | `PSR/Knowledge.xcstrings:5154` `decision.tripwires.unbuilt` "Setting up what Plumb watches for is not built yet." No call site found. | Dead string. | Delete. | S | low |
| P-11 | File page "Last changed" | `PS/File/FilePageView.swift:394`; `PSR/File.xcstrings` `file.inspector.changed.notYet` = "Not shown yet" | One inspector row always reads "Not shown yet". `design/product-pages.md` says the data does not exist. | Add the data (a daemon op) or remove the row. | M | low-med |
| P-12 | Profile settings | `PS/Profile/ProfileCards.swift:81`; `PSR/Profile.xcstrings` `profile.settings.changes.empty` = "Nothing follows your profile yet. Not built yet: the folder page…is the first to use it." | Shown under the profile cards when no setting follows the profile. | Reword; the folder page already uses it. | S | low |
| P-13 | Timeline | `PS/Library/TimelineDestination.swift`; `design/product-pages.md` | Thin: a day list of commits and one explanation. No Change Report, no version compare, no "view at commit". | Decision needed: "Don't invest in v1" (product-pages) versus V1-SCOPE M7c "Keep" (Timeline, Change Report, view at commit). | L | med |
| P-14 | Today "All repositories" | `PS/Today/Briefing/BriefingScreen.swift:77`; m89 handover §3 item 7 | No AI narrative. | Per-repo choice owed. | S | low |
| P-15 | Quick Look (Space) in lists | `PS/Today/Triage/TriageController.swift` only uses Quick Look | Documents, Findings, Timeline have a context menu and drag-out (`PS/Library/RowCommands.swift:104`) but Space is a Today-only peek. Spec §4.7 says Space is Quick Look on all lists. | Add `QLPreviewPanel` to the shared row actions. | M | med |
| P-16 | Help links | `PS/Commands/HelpLinks.swift:7,9` | `https://plumb.app/help` (page does not exist) and `feedback@plumb.app` (mailbox unconfirmed). `decisions/qa-01-menus.md:23` calls both placeholders awaiting the PO. | PO supplies real addresses; site needs `/help`. | S | high (a dead link in the Help menu) |
| P-17 | `example.com` | Only in tests and site test data: `mac/Tests/Shell/ShellRoutingTests.swift:28`, `site/src/lib/earlyAccess.test.ts`, `site/src/copy/earlyAccess.ts:10` (a placeholder attribute). | No placeholder domains in shipping Swift code. | none | none | none |
| P-18 | Empty or no-op code | grep found no `TODO`/`FIXME`/`lorem` in shipping Swift. `fatalError` appears only in `init(coder:)` stubs: `PS/Commands/DockMenu.swift:54`, `PR/TextKit/ReaderTextView+Links.swift:407`, `PR/Accessibility/ReaderAccessibility.swift:258`. Empty-handler grep clean. | none | none | none | none |

---

## 3. Quality-bar gaps (marks, states, plain words, keyboard/menu, a11y)

### 3a. Seen versus unseen (ui-tests-audit.md)

Tally of the 46 rows (2026-11-28): 8 pass, 10 fail, 13 "not run green", 10 missing, 4 partial, 1 expected-fail. Many "fails" were lookup errors, fixed but not rerun. No suite has run on the code as it is now (`handoffs/lead-handover-2026-11-28-nd.md`).

- **Passed in a run:** Launch, every sidebar destination shows content, every Settings pane shows content, Today Briefing, Quiet Start notice, Reader goldens (six appearances), indexing state, ⌘2 on a stage decides a card.
- **Never seen on screen:**
  - Agents page and Sessions list.
  - Proposals row and review sheet.
  - Today AI narrative and footnote.
  - Reader header AI summary.
  - Document one-liners.
  - Proposal-menu shortcuts.
  - Scope menu.
  - File page.
  - Window restoration.
  - Settings › Intelligence and Agents (a screenshot exists, the run is unconfirmed).
  - Reduce Motion (no test; motion is decided in ~22 places and the drill flight reads `NSWorkspace` directly, `WindowModel.swift:374`).
  - Keyboard Shortcuts window.
- **Failed with real findings (open):**
  - Menu registry drift (row 35).
  - Reader accessibility audit (row 18).
  - Reader Verify sheet not opening in some states (row 16).
  - Reader pin to evidence card (row 15).
  - Offline window accessibility snapshot timed out twice (row 41; "to confirm whether the offline window stops answering accessibility").
  - Search fields (row 32).
  - Folder page audit (row 13).
  - Menu-bar item (row 34, environment).
- **UI test coverage not written:** Welcome/first launch (row 4), Add Repository (row 5), proposals (rows 9, 11), File page (14), Scope menu (33), Reduce Motion (44), Keyboard Shortcuts window (45).
- Screen renders: `design/Renders/` on master holds only `m0` and `reader-links`. quality-audit X-01 ("no screen renders exist for review") is still true in the main checkout.

### 3b. Open product bugs on screen (from ui-tests-audit "Bugs found")

| # | Bug | Evidence | Status | Size | Impact |
|---|---|---|---|---|---|
| Q-1 | Menu items missing from the command registry and the command dump (Change Icon…, Show Mark Key, Use Profile Default, view options, Go › Recent changes, Proposal menu, Repository › Rebuild Saved Results…, Copy for an AI Assistant, Mark As titles) | audit row 35; fix `PS/Commands/CommandRegistry.swift`, `M/Features/Shell/ShellCommandDump.swift` | open (nd-03) | M | med (a11y/keyboard bar §2) |
| Q-2 | "Checking main 849h 21m" in the sidebar | audit Bugs found, sidebar activity | open (nd-03) | S | med |
| Q-3 | Two numbers for one place: "Today 12" versus "Seven things worth your judgment"; "Project areas 5" versus the page's "6" | audit Bugs found | open | S | med (CLAUDE.md "numbers never jump about") |
| Q-4 | Raw codes on cards: "(missing_file)", "(missing_anchor)", "(other)", "Refutation re-derived" | audit Bugs found; `PSR/TodayComponents.xcstrings` `todaycomp.kind.refutation_rederived` | open | S | high (plain words) |
| Q-5 | Marks (red triangle, orange diamond, blue dot, hollow circle) on Briefing cards: tooltips and VoiceOver words unchecked | audit Bugs found | open | S | high (CLAUDE.md "every mark explains itself") |
| Q-6 | Settings pop-ups speak their name twice ("Appearance, Appearance") | `GeneralSettings.swift:16-19` | fixed in uit-04, not seen on screen | S | med |
| Q-7 | Reader: "Show links" repeats its role; Thread pane unnamed; Verify… silently does nothing when disabled | `ReaderWindowModel.showVerify()`; `InspectorAbout.swift` | partly fixed, not rerun | S | med |
| Q-8 | Settings › Intelligence shows "No model is connected yet" above "On-device AI is ready" | `PS/Settings/IntelligencePane.swift` | open | S | med (contradictory states) |
| Q-9 | Remove… alert in Repositories uses "index", "cache", "judgments" | `PSR/RepositoriesSettings.xcstrings` | open | S | med |
| Q-10 | Settings › Agents pane: Remove button next to the installed copy's `~/.local/bin/plumb` ("Something else is already at…") | `AgentsCommandLinePane.swift` | open; nd-03 must check Remove only removes what this copy installed | S | high (safety) |
| Q-11 | Sidebar footer "Other worktrees · 3 waiting" and Scope menu say "worktree" (9 catalog values) | `PSR/Scope.xcstrings:35,41,123,224,324,335,434`, `Sidebar.xcstrings:588`, `RepositoriesSettings.xcstrings:582`, sidebar footer | open | S | med (CLAUDE.md names it as the example to avoid) |
| Q-12 | Shortcut clashes: ⇧⌘L is both Decide Later (Proposal menu) and Reader previous pin; ⌘1-⌘3 on a card page vs sidebar rows | audit rows 7b, 11; `CommandRegistry.swift:296,380` | ⌘1-3 settled; ⇧⌘L unresolved (nd-03 item 13) | S | med |
| Q-13 | Offline window may stop answering VoiceOver; offline views redraw once a second (`TimelineView` in `ConnectionViews.swift` and `IndexActivityView.swift`) | audit row 41, uit-05 notes | unconfirmed | S-M | high (a11y of the offline state) |

### 3c. State matrix (design/StateMatrix.yaml) versus what is on screen

The file has 36 screen rows. Its own header says snapshots are "empty until the screen's milestone writes it". Of 35 cells with a snapshot field, 28 are `""` and 7 point at Reader snapshots. `Config/CurrentMilestone` is `M1`, so `StateMatrixTests` does not enforce M7a/M7b/M7c rows yet.

State views that DO exist in code (no snapshot references them from the matrix):
- Connection and offline: `PS/Core/` and `PS/Window/Views/ConnectionViews`.
- Indexing: `PS/Activity/`.
- Library: `PS/Library/LibraryStateViews.swift`.
- Knowledge: `PS/Knowledge/KnowledgeViewStates.swift`.
- Findings detail: `FindingDetailPane.swift:85`.
- Today: checking and quiet-start notices.
- Repo version: `RepoVersionNotice`.

Gaps:

| # | Screen | Matrix state not backed by a matrix snapshot or a view | Size | Impact |
|---|---|---|---|---|
| S-1 | Systems | "Finding systems… 3 of 5 manifests read"; "Couldn't read Package.swift… [Open in Editor]" | M | med |
| S-2 | Decisions | ai-off: "AI-extracted decisions are off." footnote and no "Possible decisions" group | S | low |
| S-3 | Ideas | "source missing since a83f21d" struck chip | S | low |
| S-4 | Documents | loading caption "Indexing 412/2,300", ai-off ● quoted summary | S | med |
| S-5 | Agent Context | loading "≈ …" token estimates; error "Couldn't read .cursor/rules/arch.mdc…"; ai-off footnote "Other conflicts need Apple Intelligence" | M | med |
| S-6 | Timeline | partial: "History starts 1 Sep (shallow clone). [How to fetch full history]"; error: "git couldn't read history… [Copy command]" | M | med |
| S-7 | Agents | partial "inferred ◐ … Connect your agent for exact receipts" | M | med |
| S-8 | Findings | "23 checks running" static caption; Safe-to-archive "Counting…" | S | low |
| S-9 | Search/palette | error "The search index is rebuilding. Results may be incomplete"; ai-off Ask footnote | S | med (CLAUDE "not indexed" must not read as "not found") |
| S-10 | Menu bar extra | empty "No repositories yet. [Add Repository…]"; error "Lost access to telltale [Locate…]" | S | med |
| S-11 | Repository page / Companion / Session review / Change Report | screens missing, so states missing | – | – |

V1-SCOPE audit A8 asks for light and dark only on minor screens, all four appearances on the six golden screens. Only the Reader goldens (row 20) pass.

### 3d. Words (CLAUDE.md "plain words first", quality-bar §4)

- Catalog scan: "plumbd" no longer appears in English values. Developer words left: "worktree" (9), "Snapshot from %@" (`Today.xcstrings` `today.repo_missing.snapshot`), "deterministic checks" (`TodayScreen.xcstrings` `screen.ai.why_body`), "Engine" (a system-icon name), "Refutation re-derived".
- Task ids in user-visible text or tooltips: `agents.sessions.message` "Not built yet: ag-04", `systems.map.message` "sys-map-backend", `menubar.add_repository.unbuilt` "task qa-12", `settings.comingLater.help` "(M7c)", the scaffold tooltip "Planned for M7b". quality-bar §7 says the task id goes in the decision file, never in visible text or tooltips.
- ~23 `Text("…")` call sites were keys, not literals (spot-check clean). quality-audit X-12 (about 70 literals in `KnowledgeWords.swift`) is unchecked here.
- The plain register has no variants for several M89 strings (m89 handover §3 item 12), and Scope menu/footer strings.
- Plurals: quality-audit X-08 ("1 dependencies") not rechecked.

### 3e. Keyboard and menu versus spec §4.7 and §4.8

- **Present (spot-checked in `CommandRegistry.swift` + `ShellCommands.swift`):**
  - File: New Window, New Tab, Add Repository ⌘O, Manage Repositories…, Open in New Window ⌥⌘O (reader), Print (reader).
  - Edit: Copy Link ⌥⌘C (deliberately moved off ⌘C, decision qa-01), Copy for an AI Assistant ⇧⌘C, Find ▸ with ⌘F/⌘G/⇧⌘G, Search Repository ⇧⌘F, ⌥⌘F.
  - View: Sidebar ⌃⌘S, Inspector ⌥⌘I, Hypotheses ⇧⌘H, Show List ⌃⌘L, reader modes, Zoom.
  - Go: ⌘K palette, Back/Forward/Up, ⌘1-⌘9 positional, Safe to Archive, Not Yet in Main, Switch Repository, Switch Scope ⇧⌘B.
  - Repository: Reconcile ⌘R, Rebuild Index, Pause/Resume, Why did it say no ⇧⌘R, Reveal in Finder, Open in Terminal, Repository Settings.
  - Finding menu: full Mail-style Mark As ▸ and ⌃⌘ chords, plus the Proposal menu and Help.
  - Settings ⌘, comes from the `Settings` scene.
  - Dock menu is built.
- **Missing from menus (spec lists them; registry reserves owner m7b/m7c/m8/m12/m13):**
  - ⇧⌘O Open Quickly.
  - Check for Updates….
  - Install Command-Line Tool… in the Plumb menu (it is in Settings only).
  - Export ▸ (Briefing, Change Report, Capsule).
  - Share.
  - Repository ▸ Understand This Repository, Agent Context, Review Agent Session…, What If…, Install Claude Code Hooks…, Install Pre-push Check…, Remove Plumb Integrations…, Export Annotations….
  - Document ▸ Open in…, History, Compare With…, Mark as, Record Refuted, Reveal in Finder.
  - Go ▸ Repository ⇧⌘U, Alignment.
  - Help ▸ How Plumb Measures, Privacy, Export Diagnostic Bundle….
- **Convention deltas to record for PO approval (per CLAUDE.md, follow the platform):**
  - Copy Link ⌥⌘C instead of spec ⌘C.
  - Help is ⇧⌘/.
  - "Judge" renamed "Finding" / "Thing to Check".
  - View › Lens hidden until a second lens ships.
  - Settings ⌘, is a system scene, not a registry owner.
- **Keyboard path gaps on built screens:**
  - Space = Quick Look on lists (P-15).
  - No "keyboard path" check exists for Add Repository, the Scope menu, or the menu-bar panel beyond `MenuBarModel+Keyboard.swift`.
  - Accessibility-audit "Action is missing on SwiftUI pop-ups, menus and switches" is filed as a backlog category (strict xfail), so every Settings pop-up and the Scope pill read oddly to the macOS 26 audit.

### 3f. Accessibility, motion, contrast

- VoiceOver labels in PlumbShell: 202 `.accessibilityLabel`/`Hint` sites, 252 `.help` tooltips. The Reader has custom rotors (Headings, Claims, Findings).
- Reduce Motion: 30 files read `reduceMotion`, but the audit finds no test and no single policy (row 44). The drill flight reads `NSWorkspace` directly.
- Dynamic type: quality-audit X-04/DS-06 (every font token a fixed `.system(size:)`) and DS-05 (fixed indigo accent versus the system accent) are not re-verified. `decisions/qa-05-accent.md` and `qa-05-type-and-colour.md` exist, so likely fixed; confirm on a run.
- Pseudo-localised long strings and right-to-left appear only in the Reader goldens (row 20).
- Unverified (runtime): focus rings, Differentiate Without Colour for the Briefing's coloured marks (Q-5), Increase Contrast and Reduce Transparency on every screen except the Reader.

---

## 4. iOS companion

- **Exists as a 45-line scaffold.** `ios/Sources/CompanionApp.swift` shows the brand name and tagline. Line 9: `// SCAFFOLD(M10): replaced by the five-tab companion shell.`
- Other pieces:
  - `packages/PlumbKit/Sources/PlumbCompanion` (109 lines): a self-signed identity helper.
  - One test file (`ios/Tests/PlumbCompanionTests.swift`).
  - A launch-only UI test (`uitests/iOSUITests/LaunchTests.swift`).
  - A Makefile target `test-ios`, deliberately out of `make test` and every gate (Makefile:37).
- **Built: none of spec §6/§7:** no Today, Knowledge, Library, Activity or Search tabs; no Reader on iOS; no pairing, no LAN transport, no widgets, no handoff, no companion settings, no Away Access.
- **PO decision:** deferred to after v1.0 (V1-SCOPE-AUDIT "PO decisions 2026-11-26"), including any simulator preview. APP_DESIGN §6 carries a banner saying so. M10 about 32 tasks, M11 about 22. Nothing for v1.
- **Open point:** the PO's approvals (`decisions/po-approvals-2026-11-26b.md`) dropped the "iPhone reader in the simulator on demo data" demo extra. If the pitch needs "an iPhone app" on a slide, there is nothing to show. Cost of the simulator preview was estimated at about 3 tasks. Size L, impact low for v1 (PO decided).

---

## 5. Website

`site/` is an Astro static site with Preact islands. Branch landing: site-01..06 are all on master, plus `7ed2cc4f` copy fixes. Gate `cd site && npm run check`; a11y via axe is clean on 7 pages (handoff site-06). SITE.json lists exactly six tasks, and all six landed.

**Built:**
- `/` (hero, live "Truth" example island, sections), `/how-it-works`, `/privacy`, `/early-access` (form plus every state), `/signin` and `/signup` (closed, noindex), `/404`.
- sitemap, robots, manifest, icons, social image.

**Not built, stubbed or unresolved:**

| # | Item | Evidence | Size | Impact |
|---|---|---|---|---|
| W-1 | Early-access form is closed. The endpoint comes from `PUBLIC_EARLY_ACCESS_ENDPOINT` at build time and is unset, so the page shows the closed notice, not the form. | `site/src/lib/earlyAccess.ts:13-25`; handoff site-06 ("closed and open (endpoint set)") | S (PO picks a form backend) | high (no way to collect interest) |
| W-2 | No `/help` page. The app's Help menu opens `https://plumb.app/help`. | `PS/Commands/HelpLinks.swift:7`; pages list has no help | M | high |
| W-3 | No download, release or changelog page, and no appcast for Sparkle. | pages list | M | med (needed before early users) |
| W-4 | Accounts and web portal closed by design (`PUBLIC_ACCOUNTS_OPEN`). | `site/src/lib/auth.ts:19` | – | low |
| W-5 | No deploy or hosting config (no CI deploy, Netlify, Cloudflare or similar). | no match in `site/README.md`/`package.json` | S-M | high (the domain `plumb.app` is the spec's, ownership unconfirmed) |
| W-6 | `site-preview` worktree holds 38 uncommitted changes saved as commit 84fc48ed on branch `site/preview-wip-2026-11-28`, unreviewed, unmerged, owner unknown. | m89 handover §6; `git worktree list` | S (decide) | low-med |
| W-7 | site-06 follow-ups: step-5 picture has no caption (needs copy), DocumentRow truncation on phones, LayeredShot on phones sits below the form. Lighthouse only measured once on a loaded machine. | `handoffs/site-06.md:48-52` | S | low |
| W-8 | Feedback mailbox `feedback@plumb.app` and "Contact" copy: no confirmation the mailbox exists. | `HelpLinks.swift:9` | S | med |

---

## 6. PO decisions pending

1. **WP7 Open on the checked-out branch** (greenfield D6; `handoffs/lead-handover-2026-11-28-greenfield.md:27,47,88,127`). Only unbuilt work package of the greenfield report. Needs a yes/no.
2. **Real help site URL and feedback mailbox** (`decisions/qa-01-menus.md:23`; `HelpLinks.swift:7,9`). Both are placeholders; `plumb.app/help` does not exist on the site.
3. **Early-access form backend / endpoint**, whether accounts stay closed, and whether `plumb.app` is the real domain (site W-1, W-5).
4. **Developer ID and notarised DMG with Sparkle** (V1-SCOPE B7; V58 open: does the LaunchAgent survive a Sparkle update?). Needed before early users, and for the Check for Updates item.
5. **Timeline and Change Report scope:** `design/product-pages.md` says "Don't invest in v1", V1-SCOPE keeps Timeline, Change Report and view-at-commit for M7c. Pick one.
6. **Repository page and first-run briefing (M7c "Keep"):** build for v1, or fold into the Folder root page ("Make it the project's front door", pp-13)? Spec says tabs of a separate page.
7. **Add Repository multi-repository scan sheet:** the demo's beat 1 needs it; confirm scope.
8. **Settings panes still to build:** the PO's B10 list says "drop activity-retention and entitlement panes"; Notifications, Annotations (ledger export/import is a hard gate: no data loss), Privacy and Advanced are not covered by a cut decision. Confirm which of the four are v1.
9. **Proposals Undo of Apply** (m89 handover §3 item 5): it is in the V1-SCOPE gates, not built; confirm it is a v1 gate.
10. **Convention spec deltas to approve** (CLAUDE.md "follow the convention and note the spec change for my approval"): ⌥⌘C Copy Link (spec ⌘C), Help ⇧⌘/, Judge→Finding menu, hidden single-choice Lens menu, accent follows the system (qa-05), Reader loading spinner after 150 ms against "never a spinner" (quality-audit decision 3, RDR-06), Today headline above ~100 items (quality-audit TOD-03 option b).
11. **App icon art approval** (qa-11; an AppIcon.appiconset with 1024 art exists in `mac/Resources/Assets.xcassets`, approval not recorded).
12. **Proposals in All repositories / Today receipts card kind** (m89-11, §3 item 6): "lead decision owed".
13. **Keep or delete `lead-84`, `m7a2-08`, `site-preview` worktrees; `m2/05`, `m2/12` branches** (m89 handover §6).
14. **On-device AI cost** (m89-04 #5): one-liners on every card and fix-prompt per finding unmeasured; keep or throttle.
15. **iPhone preview for the pitch:** PO said "don't bother till later"; if a simulator preview is wanted for the funding demo, say so (~3 tasks).
16. **`plumb check --base`:** already decided, deferred to v2 (10:40 today); recorded here for completeness.

---

## Top items by user impact (ranked)

| Rank | Item | Size | Impact |
|---|---|---|---|
| 1 | M-1 Add Repository: no multi-repo scan sheet (demo beat 1) | M | high |
| 2 | M-2 No first-run briefing / aha card | M-L | high |
| 3 | M-4 Four Settings panes are text only (Notifications, Privacy, Annotations, Advanced) | L | high |
| 4 | M-13 No Undo of Apply on proposals | M | high |
| 5 | P-16 / W-2 Help menu points at a page that doesn't exist; feedback mailbox unconfirmed | S | high |
| 6 | Q-4, Q-5 Raw kind codes and unexplained marks on Today cards | S | high |
| 7 | Q-10 Remove button beside the installed copy's `plumb` (safety) | S | high |
| 8 | 3a Most M89 screens never seen green on screen; 13 audit rows "not run green"; offline window possibly unreadable by VoiceOver (Q-13) | M | high |
| 9 | M-3 Repository page (Briefing, Quality, Integrations) | L | med-high |
| 10 | M-8 No Sparkle / Check for Updates / DMG pipeline | M | high for early users |
| 11 | W-1, W-5 Website: form closed, no deploy | S-M | high |
| 12 | P-13 Timeline thin, no Change Report (scope call) | L | med |
| 13 | Q-1 Menu items outside the registry; Document, Repository and Help menus incomplete (M-9, M-10) | M | med |
| 14 | P-15 Space = Quick Look only on Today | M | med |
| 15 | Q-11 "worktree" in Scope menu and footer; P-8/P-9 "Not shown yet" notes on Decision and Idea pages | S | med |
