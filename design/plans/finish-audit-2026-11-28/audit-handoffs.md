# Plumb handoff audit: what is NOT done, checked against master 4806c4ca (2026-11-28)

Method: read the lead handovers (nd, nd-briefs, m89, greenfield, -6a, ea, c4, 27 Nov a-e), search-fix, b2-31b, the audit
file design/plans/ui-tests-audit.md, ~/plumb-scratch/lead-backlog.md, and the Not done / Remaining / Tests owed sections of
all 528 task handoffs that have them (unmarked items only; DONE marks trusted). Each item was spot-checked with grep or
git log. Read-only: nothing in the repo was touched.

Key fact: **nothing from the nd-03..nd-13 queue has started.** Master has no nd-03+ commits (only nd-01 721b55d4, nd-02
first commit 8002cb66, uit-01..05). Branch `nd/02-swift-gate` holds 2 uncompiled test files (116b494f) not on master.
So every nd-03 / nd-04..nd-10 / nd-12 item below is OPEN unless it says otherwise.

Legend. Status: OPEN, UNCLEAR, DONE-unmarked (done on master, handoff not marked). Kind: bug / feature / test / polish /
PO-decision / ops. Size: S under 2 h agent, M half-day, L multi-day. Impact: from a non-technical user's view.

---------------------------------------------------------------------------------------------------------------------

## A. Mac app UI bugs and polish

| ID | Item | Status | Kind | Sources | Evidence | Size | Impact |
|---|---|---|---|---|---|---|---|
| A1 | Sidebar activity footer reads "Checking main 849h 21m" (a long elapsed time means nothing; say "since 23 Oct" past a day) | OPEN | bug | nd-03; audit "Bugs found" (uit-01) | Activity/IndexActivityPresentation.swift:270 `duration()` allows hours; no day cut-over | S | med |
| A2 | Sidebar badge "Today 12" versus Briefing "Seven things are worth your judgment": two numbers, no reason shown | OPEN | bug | nd-03; audit | Resources/TodayBriefing.xcstrings:110; no nd-03 commit | S | high |
| A3 | Raw codes in card text: "(missing_file)", "(missing_anchor)", "(other)" in "Plumb is guessing what overview.md is for (other)" | OPEN | bug | nd-03; audit (uit-01, uit-02) | backend/internal/demo/world/cmd/derive-world/findings.go:372 builds the "(%s)" text; real-card path not re-checked | S | high |
| A4 | Briefing card title "Refutation re-derived: ..." is developer wording on the plain-register Briefing | OPEN | polish | nd-03; audit (uit-03) | Resources/TodayComponents.xcstrings:574; attention/weights.go:113 KindRefutation | S | med |
| A5 | Shortcut clash: ⇧⌘L Decide Later (proposal review) vs reader previous pin | OPEN | bug | nd-03; audit row 11; m89 §3 item 13 | Commands/ProposalCommands.swift:71 and Commands/CommandRegistry.swift:391 both `k("l", shiftCmd)` | S | med |
| A6 | Shortcut clash: ⌘1-⌘3 decide on a Today card vs Go > sidebar rows ⌘1-⌘3 | UNCLEAR | bug | nd-03; audit row 7b; b2-47 | uit-02 saw ⌘2 decide the card and the sidebar stay (works), but menu items still share the chord; no registry test yet | S | med |
| A7 | Sidebar footer / activity says "Other worktrees", "branches and worktrees" (jargon in plain register) | OPEN | polish | nd-03; audit (uit-02) | backend/internal/daemon/activity_copy.go:40,106,158,172; demo/shell/activity.go:100 | S | med |
| A8 | Briefing card marks (triangle, diamond, dot, circle) have no text beside them; tooltips/VoiceOver unchecked | UNCLEAR | polish | nd-03; audit (uit-02); CLAUDE.md every-mark-explains-itself | b2-42 added tooltip sweep; not re-verified on screen | S | high |
| A9 | Menu items missing from the command registry (Edit > Change Icon..., View > Show Mark Key / ⌥⌘K, Show Today List, As Cards/List/Gallery/Map, Group by/Sort by, Proposal menu, Go > Recent changes, Repository > Rebuild Saved Results...); registry dump shows one register's titles | OPEN | bug | nd-03; audit row 35; ui-02 | `grep markKey|changeIcon CommandRegistry.swift` finds nothing; so they are missing from Keyboard Shortcuts window and palette | M | med |
| A10 | Project areas: sidebar says 5, page says "6 project areas" (planned area counted on page only) | OPEN | bug | nd-03; audit (uit-03) | No fix commit | S | med |
| A11 | Settings > Intelligence shows "No model is connected yet" directly above "On-device AI is ready" | OPEN | bug | nd-03; audit (uit-03) | Resources/AIJudging.xcstrings:638; Settings/IntelligencePane.swift | S | high |
| A12 | Settings > Repositories > Remove... alert uses "index", "cache", "judgments" | OPEN | polish | nd-03; audit; b2-31b | Resources/RepositoriesSettings.xcstrings:186 | S | med |
| A13 | Settings > AI assistants & API: Remove button beside a link it did not install; must only remove what this copy installed | UNCLEAR | bug (safety) | nd-03; nd handover "Open questions"; audit (uit-03) | Not inspected in code; nobody pressed it. Could delete another install's `~/.local/bin/plumb` | S | high |
| A14 | Document > Verify... silently opens no sheet when `canVerify` is false (no reason shown) | OPEN | bug | nd-03; audit row 16 | mac/Sources/Features/Reader/Chrome/ReaderWindowModel.swift:320 `guard commandState.canVerify else { return }` | S | med |
| A15 | Reader seal shows no "Verified" after pressing Return in the Verify sheet | UNCLEAR | bug | m6b-27 | Never rechecked after m6b | S | med |
| A16 | Accessibility fixes written but never seen on screen: SettingRow doubled pop-up names, palette rows/lists named, folder page lists named, reader "Show links" as buttons, Thread pane named | OPEN (unverified) | polish | uit-04; audit "Bugs found" | Landed f01e90d2 compile-only | S (rerun) | med |
| A17 | Audit "Action is missing" on every SwiftUI pop-up / menu / switch (macOS 26 audit category, filed as strict expected failure) | OPEN | polish | uit-03; audit | ReaderHarness.audit known category | M | low |
| A18 | Project-area / Decision / Idea cards: VoiceOver button without press action | UNCLEAR | bug | uit-03 (corrected by uit-04: call sites already add `.accessibilityAction(.default)`) | SystemCardView.swift:82 etc. | S | low |
| A19 | Reduce Motion: drill flight reads NSWorkspace directly; no single motion policy or test hook (~22 places) | OPEN | polish | audit row 44; uit-04; -6a handover | WindowModel.swift:374; only 1 reduce-motion reference in PlumbShell sources | M | med |
| A20 | Drill-in navigation not built: nav-05 deeper drill, nav-06 Map node to page flight, nav-09 Documents, nav-10 Findings, nav-11 Agents | OPEN | feature | -6a handover §2; 27e §4 item 4; nav-01..08 | `git log --grep '^nav-(0[5-9]|1)'` empty | L | high |
| A21 | Drill-in gaps: no offline state in narrow column; "still reading" only when list empty; relaunch into a drill shows "Opening..."; View > as Cards/List menu for Decisions; one global icon store in tests | OPEN | polish | -6a handover §2; nav-04, nav-07, nav-08 | no commits since | M | med |
| A22 | Drill flight / sidebar slide never looked at on screen; "resize mid-flight jumps to end" not implemented | OPEN | polish | nav-01, nav-02, nav-12; -6a handover | decisions/nav-01-flight-geometry.md | M | med |
| A23 | Mark key: pages show static mark sets (Documents lists "Evidence broken" even when none); ⌥⌘K not in registry | OPEN | polish | -6a §3; ui-02 | see A9 | S | low |
| A24 | Today in "All repositories" shows no AI narrative (per-repo choice owed) | OPEN | feature | m89 §3 item 7; m89-03 | decision owed (see E-section) | S | med |
| A25 | Timeline explains only the selected change; Today list rows get no AI one-liner; card one-liners sit under the card, not inside | OPEN | polish | m89 §3 item 7; m89-15 | no PlumbDesign slot | M | low |
| A26 | Palette "How does X work?" is the only question UI; no gallery screen | OPEN | polish | m89-04, m89-15 decision 7 | PO to approve (E) | S | low |
| A27 | Agents > Sessions lens has no search field; Sessions strings are in-code English defaults, old "not built yet: ag-04" keys still used | OPEN | polish | c4 handover; m89 §3 item 10 | Agents/AgentContextScreen.swift | S | low |
| A28 | Sessions list wired (8002cb66) but never seen on screen; ShellSmokeTests.testAgentsSessionsList still carries a strict expected failure that will now report "unexpectedly passed" | OPEN | test | nd handover; audit row 30 | 8002cb66 | S | low |
| A29 | Sidebar Findings/window count (`window.count.findings`) may still disagree with the split sidebar count; Conflicts lens count vs sidebar conflicts count (one shared definition owed) | UNCLEAR | bug | ea handover; 27e §4 item 7 | decisions/lead-161-conflicts-count.md only explains | S | med |
| A30 | Repositories pane: Advanced pane items (index location, check interval, log level, Reset Plumb...) | UNCLEAR | feature | b2-31b; b2-31; nd-09 | Settings.xcstrings has "Index location", "Reset Plumb" strings; wiring not confirmed | M | low |
| A31 | Scope menu "Not indexed / Index now" row | OPEN | feature | b2-31b; nd-09; ix-02 | Scope.xcstrings has only scope.row.indexing and .merged | M | med |
| A32 | Privacy switches (private mode, link checking, remote images) have no backend; show "Coming in a later version" | OPEN | feature | b2-31, b2-31b | per no-hiding rule stays visible | M | low |
| A33 | Menu bar status item test: not hittable on a crowded menu bar (environment) | OPEN | test | audit row 34 | n/a | S | low |
| A34 | Sidebar repo switcher fix 92584b97 "not reproducible on this Mac"; PO to confirm on their screen | UNCLEAR | bug | c4 handover | | S | med |
| A35 | Toolbar leftovers: ⌘F and Return in the new Search Repository field; deep breadcrumb; no tooltip on system search field | OPEN | test | c4 handover | | S | low |
| A36 | Print blanks tables and diagrams | UNCLEAR | bug | lead-backlog 2026-11-28 | not checked | M | low |
| A37 | Hand not tried: qa-12b window drop, Dock drop with no window, Open With > Plumb | OPEN | test | ea handover | | S | med |
| A38 | Today: reader blank page when a document is not found | UNCLEAR | bug | lead-backlog "Reader empty states", lead-59 | b2-16 covers indexing, not "not found" | S | med |
| A39 | Link-probable "Probably <path>" banner on the destination page not built; `missing_anchor` does not navigate; code-file links without a page | OPEN | polish | b2-41, b2-45, b2-13 | | S | low |
| A40 | Mark/Index activity: "Show Log" in offline state not built (plumbd.log now exists at ~/Library/Logs/Plumb) | OPEN | feature | b2-25; search-fix | 96cf8118 made the log file | S | low |
| A41 | Index progress bar barely moves during small runs (no done/total counts); footer flashes "Indexing..." between symbol tiers | OPEN | bug | search-fix #2; mp-21; ix-02 | 3c108770 added text lines only | M | med |
| A42 | Unseen-on-screen aggregate: every M89 screen (Today narrative, proposals row + sheet, document cards, Folder page, reader header, Timeline, palette, Findings AI + Quiet Start lens, Map legend, idea dates, watches, Agents receipts, Settings Intelligence / Agents & Command Line) light, dark, VoiceOver, Reduce Motion | PARTLY (uit-02/03 saw Today Briefing, Settings Intelligence, Settings AI assistants, palette) | test | m89 §3 item 1; audit; every m89/nav/pp handoff "not seen" | audit rows 9-13, 21-29, 37-39 not green | L | high |
| A43 | Mac UI audit rows not green: 4 onboarding, 5 Add Repository, 7 Today keys, 9/10/11 proposals+AI+shortcuts, 12 Documents, 13/14 Folder/File, 15-19 reader (Claims lens pins, Verify, Refute, a11y), 21, 22-28 shell pages, 29, 31 palette, 32 search fields, 33 Scope menu, 34/35 menu bar + menu walk, 36 Repositories rename, 37-40, 41 offline, 43 audit, 44, 45 | OPEN (mostly "not run green") | test | audit file 46 rows; uit-02..05 | only rows 1,2,3,6,8,20,42 + parts of 15,19,36 are green; no full rerun since the last fixes (batch b6 not started) | L | high |
| A44 | Offline: window stops answering accessibility queries for 50 s (TimelineView redraws once a second) | OPEN | bug | audit row 41; uit-05 | ConnectionViews.swift, IndexActivityView.swift TimelineView(.periodic(by: 1)) | S | med |
| A45 | Snapshot reference reviews: 313 mismatches in PlumbShell + ~350 failing PlumbKit tests (mostly snapshots); stale MenuBar reference; 329 re-recorded PNGs unreviewed; 60 evidence-popover PNGs stale | OPEN | test | tq-01; nd-02; lead-83; b2-09 | nd-02 "Remaining" | L | low |
| A46 | Reader: wide-table pins overhang gutter, claim popover placement, sparkle glyph still an AI cue for "not checked"; reader scroll on a real trackpad unverified | OPEN | polish | b2-09, b2-10, qa-07a | | M | med |
| A47 | "Thinly documented" etc.: Documents descriptions exist only for Kind grouping; classifier gaps (*-brief/-status in notes/, README_A/B, ~71 Other pages, Research token) | OPEN | polish | ui-03; -6a §3 | handoffs/ui-03.md | M | low |
| A48 | Stack/lens capsules: Liquid Glass colours not seen in the real app; List view at 1100pt lens capsules cut to "R"; no View menu item for stacking replaced decisions | OPEN | polish | stk-01, stk-02, stk-03 | | S | low |
| A49 | Decision stacks / Today failed-judgment multi-op partial failure brings all items back | OPEN | polish | b2-51 | | S | low |
| A50 | Per-document "Prioritise" in indexing (indexing error pages offer no way to bump an item) | OPEN | feature | b2-16; backlog | design in decision file | M | low |
| A51 | Find: Use Selection for Find has no chord (⌘E taken); Print, Find highlight draw unseen | OPEN | PO-decision | b2-34; ea | see E | S | low |
| A52 | App-wide: file page lacks last-changed / impact / syntax colour; folder page lacks "documents about this folder" | OPEN | feature | b2-43, b2-48 | | M | low |
| A53 | Keyboard Shortcuts window (Help) untested; Verify mode (VM-1..4 design/verify-mode.md) not built; Timeline filters + Change Report deprioritised; Alignment, Quality Report, Agents history not built | OPEN | feature | b2-21; 27c; backlog | | L | med |
| A54 | Risk register (own page + System page section) decided but not scheduled; directory links first slice; architect mode; swarm product | OPEN | feature | lead-162/163; ideas.* | design/ideas.risk-register.md | L | med |

## B. Go daemon / backend bugs

| ID | Item | Status | Kind | Sources | Evidence | Size | Impact |
|---|---|---|---|---|---|---|---|
| B1 | Incremental index keeps rows a cold index does not (imports@1 edges, claims.evidence@1 of deleted worktree/branch views) | OPEN | bug | nd-12; nd-01 | backend/tests/invariant/invariant7_test.go:51 t.Skip | M | med |
| B2 | Refutation of "Our binnacle is S12X" not recorded for code-span/restated claim, so no "Known non-facts" section; also M3a finds no checkable token in such sentences | OPEN | bug | nd-12; m5-35 | invariant17_refutations_test.go:120; m5_fixtures_test.go:437 | M | med |
| B3 | get_authoritative has the worktree-snapshot subsystem lookup fault get_context had (no default-snapshot fallback) | OPEN | bug | nd-12; nd-01 | service/knowledge/authority.go:45,152,167 use t.Snapshot.Key only | S | med |
| B4 | get_context adds open findings ("Known issues") the stored capsule lacks (273 vs 231 tokens): decide which is right | OPEN | PO-decision / bug | nd-12; nd-01 | invariant16_sanitised_test.go:151 skip | S | low |
| B5 | Heading decisions ("## Decision" + paragraph, inferred) have no producer; investigation:live-updates cannot exist | OPEN | bug | m5-35; m5-17 | m5_fixtures_test.go:188 skip | M | low |
| B6 | claim_key and pattern_key disagree between the claims engine and the fixture generator (`<num>` vs `<number>`, S12X case); claim_lost_evidence cannot fire on rates.md | OPEN | bug | m5-35 | m5_eval_test.go:150 skip | M | low |
| B7 | TRIM_CONTROL.md classified `other`, so qualityGate warn names README.md | OPEN | bug | m5-35 | TestM5QualityGate/warn skip | S | low |
| B8 | consistency.doc_divergence not scored: m4env copies only the main repo | OPEN | test | m5-35 | | S | low |
| B9 | A line in docs/index.md "superseded by ADR-0025" beside a link to ADR-0010 made docs/index.md itself superseded | OPEN | bug | search-fix #4 | not investigated | S | med |
| B10 | Background derive refused on a full queue ("background derive not queued"); retried later, not lost | OPEN | bug | search-fix #5 | | S | low |
| B11 | Briefing "Not built yet" line is cut at TopN without saying so (fish-mfd has 10, shows 8) | OPEN | bug | greenfield §4 item 3 | engines/briefing/briefing.go:265 `capN(b.NotBuilt, TopN)`; sessionstart.go:61 | S | med |
| B12 | "Competing sources of truth: Subsystem topic around <path>" wording is jargon; four new items unjudged | OPEN | polish | greenfield §4 item 4 | engines/topics/topics.go:315 | S | med |
| B13 | Nothing writes `inbox_marks` when a person reads a document, so a document changed after adding stays "new" | OPEN | bug | gf-06 | | M | med |
| B14 | Today: Quiet-start field filled by daemon but Mac client rendering unchecked | UNCLEAR | polish | gf-06 | | S | low |
| B15 | One watch hit on "png" (fish-mfd) not checked for being true; 39 "proposed" ideas not read; demo data still names old rule ids; briefing says "System core: 0 source files" for planned systems; Mac Systems table shows "0" for planned | OPEN | polish | greenfield §4 items 5, 7, 8; gf-08 | | S | low |
| B16 | Gaps from settled backend: doc_scores outside the swap; no "viewing repo" op (SetViewing unwired); no battery check | OPEN | feature | b2-46; 27c | | M | low |
| B17 | Previous L2 rows not kept when an engine fails (staged BeginL2 write) | OPEN | bug | b2-36 | | M | med |
| B18 | Systems 5000-row cap silently under-counts open findings (count in SQL owed); demo `findings.list` with no states returns every state | OPEN | bug | c4 handover items 2, 3 | service/lists/systemfacts.go | M | low |
| B19 | The "34 missing-file findings on telltale" mystery unexplained | UNCLEAR | bug | c4 handover item 4 | | S | low |
| B20 | Incremental/cost: first publish still waits for full history walk on millions of commits; real d_ docs/links wait; symbol tiers each re-derive; per-snapshot derive cost; user writes have no lane priority (+5-10 ms) | OPEN | feature (scale) | b2-04, b2-08, ix-02, lead-84 paused, 27 backlog | rule "millions of commits" | L | med (perf pass) |
| B21 | AI: no pre-emption of a background job by interactive work; no streaming; availability re-read on 30 s tick not on wake | OPEN | feature | m89 §3 item 7; m89-02 decisions 5, 9 | intelligence/router.go has retry only | L | med |
| B22 | MCP spec deltas (get_context sections filter; get_history per-commit sections; get_agent_instructions conflicts; impact_of_changes gate; docs_for_paths line; before_create_doc body text; check_freshness score 0; destructiveHint false for idempotent writes) | OPEN | feature | m89 §3 item 8; nd-08; m89-05, m89-06 | tests/mcp/golden_test.go:85,111 stale-skipped | M | low |
| B23 | Proposals: not Today cards (one waiting row), none in All repositories; no live proposals topic; **no Undo of Apply**; no 3-way merge when base moved; rejected proposals do not feed prior_matches; `register_idea` and `verify` have no tool; per-repo access setting not enforced; report_session gate `not_checked` | OPEN | feature | m89 §3 item 5; nd-04, nd-10; m89-06 | grep undoApply / register_idea tool: none | L | med |
| B24 | Session receipts on Today (new card kind) | OPEN | feature | m89 §3 item 6; nd-05; m89-11 | receipts only on Agents page | M | med |
| B25 | CLI: `plumb impl-for` not built; nothing creates ~/.local/bin links on first launch; Connect-pane Copy buttons write no config | OPEN | feature | m89 §3 item 9; nd-07 | cli/app.go:79 notBuiltCmd | M | med |
| B26 | `plumb check --base/--headless/--index-dir` | DEFERRED TO v2 (PO 2026-11-28) | PO-decision (done) | m89 §3 item 4; nd-11 | handover | L | low |
| B27 | nav-ai-icon: on-device AI picks each system's icon (seam SystemIconPicking exists, picker not built) | OPEN | feature | -6a §2 | M9 now unblocked | M | low |
| B28 | Intelligence: one-liner cost on device not measured (every visible card; fix-prompt per selected finding) | OPEN | test/perf | m89 §3 item 3; nd-06 | no throttle | M | med |
| B29 | ix-01 owed tests: UpgradeIndex backup/rebuild/restore failure path, NewerThan, Swift RepoVersionIssue; no voluntary "Rebuild anyway"; corrupt-but-opens index not detected; backups cannot be removed in UI | OPEN | test/feature | ix-01; -6a §3 | no daemon test for UpgradeIndex (only demo/conformance coverage) | M | med |
| B30 | Local plumbd logging has no rotation test; search-fix tests for 15576a8c (settings re-index waits) and bf4b4f27 (empty-blob symbols) | OPEN | test | search-fix #1 | no test referencing reindexWhenRoom / empty blob in internal | S | low |
| B31 | Reader consistency: readers can see half-rewritten findings during L2 refresh | PARTLY (b2-46 staged swap, doc_scores excluded) | bug | lead-66 backlog | see B16 | M | low |
| B32 | No account of remaining M5 engine adapters never run end to end on real stores (derivetest lacks snapshot_files helper): m5-11, m5-16, m5-24..28 | UNCLEAR (nd-01 full run green) | test | many m5-* "Not done" | nd-01 721b55d4 | M | low |
| B33 | decisions_visible / ideas_visible: source-comment decisions; `service/docs/facts.go` front matter count | UNCLEAR (facts.go now reads a map) | bug | lead-87; m89-09 | facts.go:141 | S | low |
| B34 | Misc. daemon: `migrate.BackupBeforePending` writes directly (not .partial + rename); index swap closes pool before rename; repos topic sends no repo.added/removed | OPEN | bug | m2-go-12; mp-06 | | S | low |

## C. Tests and gates

| ID | Item | Status | Kind | Sources | Evidence | Size | Impact |
|---|---|---|---|---|---|---|---|
| C1 | Swift gate (nd-02): PlumbShell / PlumbKit / PlumbClient test targets compile and pass. PlumbKit ~350 failing (snapshots), PlumbShell never fully run; known reds FindingsLensTests (5 lenses), ChecksDemoTests:87, CommandRegistryTests (view.drillList, ⌃⌘L), ScopeModelTests/ScopeSnapshotTests, ShortcutsFollowSidebarTests (34), ConnectionFooter snapshots, SidebarModelTests:143 | OPEN | test | nd handover; nd-02; tq-01, tq-04; qa-01, qa-02 | branch nd/02-swift-gate; handoffs/nd-02.md Remaining | L | low |
| C2 | Two owed test files compiled never: IntelligenceModelTests (12), AgentsCommandLineModelTests (11) | OPEN | test | nd-02; m89-04, m89-12 | on branch only, commit 116b494f | S | low |
| C3 | Registry test: no two commands active on one screen share a shortcut (incl. proposal review) | OPEN | test | nd-02; m89 §3 item 13 | not written | S | med |
| C4 | Three test-file warnings that fail test-shell's no-warnings check on a clean build (CommandRegistryTests:257, Qa08ScopeTests:79, RepositoriesModelTests:75) | OPEN | test | commit 4806c4ca | | S | low |
| C5 | tq-05 IdeaCard bugs under withKnownIssue (bare "Revisit when" shown as a condition; reasoning line equal to the title not recognised) | OPEN | bug | tq-05 | DecisionIdeaCardTests.swift:170,195 | S | low |
| C6 | SidebarModel.followWindow does not resubscribe summary after scope/repository change (known issue, intermittent) | OPEN | bug | tq-06 | SidebarModelTests.swift:126,220 | S | med |
| C7 | DocumentsViewOptions does not round-trip its stored string (lens / attentionOnly) | UNCLEAR | bug | tq-01 | | S | low |
| C8 | Menu bar snapshot renders raw keys (harness or product) | UNCLEAR | bug | tq-01 | | S | low |
| C9 | tq-04 bugs: TriageController focus does not follow a removed card; TodayModel ignores update of never-added item | DONE-unmarked | bug | tq-04 | qa-14 42227765 "today-bugs" (withKnownIssue wrappers no longer in tree) | | |
| C10 | Go gate: one clean full `go test ./...` after everything (last full run 3.3 h, 5 reds fixed; no second run) | OPEN | test | nd handover item 13; nd-01 | | M | low |
| C11 | Go: TestAIFeedQueuesChangedDocs failure | DONE-unmarked | test | search-fix #3 | 721b55d4 (nd-01 updated ai_feed_test.go) | | |
| C12 | Go: TestM5Briefing 332 vs 300 tokens | DONE-unmarked | test | greenfield §4 item 10 | nd-01 721b55d4 "briefing back within 300 tokens" | | |
| C13 | Go: tests/mcp goldens stale (TestMCPGoldenCore, TestMCPGoldenKnowledge skipped) | OPEN | test | nd-01; nd-08 | golden_test.go:85,111 | S | low |
| C14 | Go: greenfield open item 11/12: other checkouts need `make fixtures`; whole suite not run after landings; fixtures git-ignored | OPEN | ops | greenfield §4 | | S | low |
| C15 | Go: tests owed from dg-01, dg-02, dw-01, dw-02 (tripwires SinceDecision, WatchHistory, decision_watches store, setWatch, Swift DecisionWatchModel); b2-46 settled swap; b2-48 folders; b2-43 files.page; b2-41 links.suggest; pp-04/05/06; ix-01 | UNCLEAR (tq-02/03/06 ran many; these lists not itemised) | test | 27/28 Nov handoffs | tq-02, tq-03 partly | L | low |
| C16 | Go: ui-gaps: lanes (user writes vs bulk), demo scheduler tests, findings.settled Run/forward half, sys-map unit tests | OPEN | test | tq-03; b2-04 | | M | low |
| C17 | Perf pass on a quiet machine (cold index 190 s wall for 27 s CPU idle in Lane.collect 50 ms window; PERF-WARN ledger; ix-05 baseline never taken; `make bench-index-dry` never run end to end; Lighthouse; reader first paint strict) | OPEN | test | nd-01; ix-05; mp-22; site-06 | no baseline in design/perf/index-bench.jsonl | M | med |
| C18 | Misc test infra: PlumbRenderTests intermittent SIGSEGV; `make approve-golden` is a stub ("humans only"); `eventually()` waits too short in TodayModel tests; lint-stubs/lint-apple not run; tools/agents/__pycache__ tracked | OPEN | test/ops | lead-backlog; lead-17; lead-03 | Makefile:652 | S | low |
| C19 | Swift: demo-daemon suites never reached .ready (TodayModelDemoTests etc.) | UNCLEAR | test | tq-01 | maybe fixed by nd-01 re-record | S | low |
| C20 | Mac app mac/Tests hosted tests hang; PlumbMacUITests only built | OPEN | test | b2-23, b2-14 | | S | low |
| C21 | Reader UI suites: 14/19 on 2026-11-26; Claims Lens pins, Verify, Refute, inspector tab hittability | OPEN | test | audit rows 15-19; m6b-28/29 | | M | med |
| C22 | m7a2-07 Today goldens and m7a2-08 M7a acceptance, m4-34 M4 acceptance, mp-18 MP acceptance (all paused / "after the test pass") | OPEN | test | 27 handover; lead-backlog | .worktrees/m7a2-08 | M | low |

## D. Features and engine work not built (spec says yes)

(See also A20, A30-A32, A50-A54, B20-B28.)

| ID | Item | Status | Kind | Sources | Evidence | Size | Impact |
|---|---|---|---|---|---|---|---|
| D1 | Greenfield WP7: open on the branch that is checked out (not the default branch) | OPEN - needs PO yes | PO-decision | greenfield handover | not built | M | med |
| D2 | Cheap symbol history extras: renamed_to, deletions beyond 64 MiB window, symbol-mention tier seeding, first symbol tier seeding | OPEN | feature | b2-05; lead-86 | | M | low |
| D3 | Indexing limits plan (history depth, "Index earlier history" button, worktree cap) | OPEN - PO has 5 unanswered questions | PO-decision | lead-114/115; design/plans/indexing-limits.md | | L | med |
| D4 | Directory links / generated folder index pages (first profiles slice) | OPEN | feature | ideas.directory-links.md; lead-111/112 | | L | med |
| D5 | Refusal report extras: Services menu entry, paraphrase tier, superseded-by-ADR, blame line, Save report / Copy patch | OPEN | feature | b2-30 | decisions/b2-30-refusal-report.md | M | low |
| D6 | Systems page extras: Planned/Removed status, locked deps, assumptions, AI paragraph, Alignment, Rename/Merge/Split, capsule on page | OPEN | feature | b2-24, b2-07 | | L | low |
| D7 | Findings: saved filters, "list of checks that ran", System filter, last confirmed dates | OPEN | feature | b2-26 | | M | low |
| D8 | Settings: editor "Choose..." and MRU auto-detect; "Default lens" (Learn is M13) | OPEN | feature | b2-14, b2-23 | | S | low |
| D9 | Real-daemon "viewing" op, `documents.verification` etc. | UNCLEAR | feature | mp-15 | lead-88 says served | S | low |
| D10 | Site: sign-in label before accounts open; PUBLIC_EARLY_ACCESS_ENDPOINT unset (no real endpoint); step captions and window labels for screen readers; AVIF in render script; Lighthouse on a quiet machine | OPEN | feature/ops | site-01..06 | copy in site/src/copy | S | med |
| D11 | Hooks: spool ingestion and plumb-hook never run end to end against a live plumbd; Stop-hook reminder unverified | UNCLEAR | test | ag-03; m89-08 | | S | med |
| D12 | iOS: not built (out of v1.0); iOS test targets still in gates (lead-44) | OPEN | ops | many m6b notes; lead-44 | | S | low |
| D13 | Note: M7b/M7c/M13 plans, "Learn" lens, accounts/privacy backend | OPEN | feature | 27 handover | | L | low |

## E. PO decisions waiting (nothing blocks the nd run)

| ID | Item | Status | Kind | Sources | Evidence | Size | Impact |
|---|---|---|---|---|---|---|---|
| E1 | WP7 open on the checked-out branch: yes/no | OPEN | PO-decision | greenfield §4 item 1 | | | med |
| E2 | Greenfield D1..D8 recommendations (lead decided, PO neither vetoed nor approved) | OPEN | PO-decision | greenfield §1 | design/plans/greenfield-detection-report.md | | med |
| E3 | `.worktrees/site-preview` (38 uncommitted site changes saved on branch site/preview-wip-2026-11-28): merge, keep or delete | OPEN | PO-decision | m89 §6 | 84fc48ed | | low |
| E4 | lead-84 (incremental overlay derive) and m7a2-08: PO-paused, resume or close | OPEN | PO-decision | m89 §6; 27e | worktrees exist | | med |
| E5 | Decisions "Replaced by" selects sibling (no nested drill); Space stays Quick Look; Ideas have no List view; intent classifier spec deltas (notes/ +1.5, ANALYSIS = guide) | OPEN | PO-decision | -6a §2 "departures" | decisions/nav-07, nav-08, ui-03 | | low |
| E6 | Spec deltas to approve: system accent, 150 ms spinner, no details chevron, Scope pill "main · 3 uncommitted", AGT-01 "Coming in a later version", menu bar spec 4.10, Add Repository on ⌘O, Settings global zoom, "New windows open on", Thread whole doc, ⌥⌘1-3 / ⌃⌥1-6 shortcuts, Repository menu for refusal report, table pins in gutter | OPEN | PO-decision | ea handover; 27c; b2-2x decisions | | | low |
| E7 | Help URL and feedback email are placeholders (feedback@plumb.app); ⌘E vs Use Selection for Find | OPEN | PO-decision | ea handover | Commands/HelpLinks.swift:9 | | med |
| E8 | m89-15 decision 7: gallery question hosted in the palette (no separate field); AI Today narrative in All repositories | OPEN | PO-decision | m89-15 | | | low |
| E9 | Lead decision owed for receipts: new Today card kind (nd-05) | OPEN | PO-decision | m89 §3 item 6; m89-11 | | | med |
| E10 | Should info `decision.tripwire_hit@1` from automatic watches show in Findings/Today? (rule B hides them from Today only) | OPEN | PO-decision | dw-01 | | | low |
| E11 | Today headline above ~100 items (b recommended, "Many things need your judgment") and app icon art | UNCLEAR (icon True Axis landed qa-11) | PO-decision | lead-backlog 27 Nov | | | low |
| E12 | Set fish-mfd worktrees to "Current" (indexing load) | OPEN | PO-decision | search-fix | | | med |
| E13 | Open question: Settings > AI assistants Remove button in Debug app (see A13) | OPEN | PO-decision / bug | nd handover | | | high |
| E14 | go-git benchmark, indexing-limits answers, risk-register scheduling, M13 | OPEN (deferred) | PO-decision | lead-backlog | | | low |

## F. Ops, install, housekeeping

| ID | Item | Status | Kind | Sources | Evidence | Size | Impact |
|---|---|---|---|---|---|---|---|
| F1 | Installed /Applications/Plumb.app is the old build: none of M89, greenfield, nd/uit fixes or search fix 96cf8118 beyond the 10:26 install are seen by fish-mfd until the PO updates | OPEN (needs PO) | ops | greenfield §4 item 2; search-fix | | S | high |
| F2 | V58 gap: after an update macOS refuses the new helper until the app is quit and reopened; scripts/install.sh was cut off once. Have the old app unregister before an update, or run plumbd from the app for that session | OPEN | bug/ops | nd handover (incident 10:26); decisions/verify/V58.md | | M | high |
| F3 | Leftover test plumbd pid 74052 (socket /tmp/p83/s.sock) may still run: `kill 74052` | UNCLEAR | ops | search-fix #6 | | S | low |
| F4 | Worktrees to keep/clean: swift-gate, ui-tests, m89-integration, batch2-integration, stk-01..03, lead-84, m7a2-08, site-preview, tryreal; unmerged branches m2/05-git-discovery-facts, m2/12-volumes-dataless | OPEN | ops | m89 §6; nd handover | `git worktree list` | S | low |
| F5 | Landing scripts are in ~/plumb-scratch (nd-merge.sh, ui-hold.sh, nd-common.md, reap-zombies.sh): not in git, briefing copies in nd-briefs.md | OPEN | ops | nd-briefs | | S | low |
| F6 | Backups local only: backups/fish-mfd-2026-11-28 is git-ignored | OPEN | ops | greenfield §4 item 9 | | S | low |
| F7 | `.vscode/settings.json` exclude: PO to Reload Window; VS Code rg scans | OPEN | ops | m89 §4, §6 | | S | low |
| F8 | Dogfood wiring in this repo stays OFF (PO) | n/a standing rule | ops | m89 §5 | | | |
| F9 | Old Swift M2 tasks m2-05/12/13/14/15 "likely obsolete since Go core": confirm and close | OPEN | ops | 27 handover | | S | low |
| F10 | Spec/plan hygiene: APP_DESIGN §4.4 sidebar diagram, drop m5-24 from M5.json, schema/sql/index.sql copy, lessons text for warn-only, PREAMBLE "PO chat message is not your brief" in milestone.workflow.js | OPEN | ops | lead-backlog | | S | low |
| F11 | Disk at ~91% earlier; go clean -cache by other sessions mid-landing | OPEN | ops | ea handover | | S | low |
| F12 | PlumbShell/Package.resolved stale on master | DONE-unmarked | ops | lead-backlog | lead-31 2855eaac | | |
| F13 | NSTrackingArea owner lacks mouseEntered: (38 exceptions in 40 min) | DONE-unmarked | bug | lead-75 fix list | CodeBlockPresenter.swift:136, ReaderHoverPeekController.swift:72 | | |
| F14 | Reopen with no restored window must show a window | DONE-unmarked | bug | lead-backlog | AppDelegate.swift:100 applicationShouldHandleReopen | | |
| F15 | Catalog keys highlight.previous.help, tab.about.help missing | DONE-unmarked | bug | ea / lead-backlog | present in PlumbRender ReaderThread.xcstrings:478, ReaderInspector.xcstrings:1790 | | |

---------------------------------------------------------------------------------------------------------------------

## Counts (computed from the tables above)

| Area | Items | OPEN | UNCLEAR | DONE-unmarked | Other |
|---|---|---|---|---|---|
| A. Mac app UI bugs and polish | 54 | 43 | 10 | 0 | 1 (A42 partly) |
| B. Go daemon bugs | 34 | 28 | 4 | 0 | 2 (B26 deferred to v2, B31 partly) |
| C. Tests and gates | 22 | 15 | 4 | 3 | 0 |
| D. Features | 13 | 11 | 2 | 0 | 0 |
| E. PO decisions | 14 | 13 | 1 | 0 | 0 |
| F. Ops | 15 | 9 | 1 | 4 | 1 (standing rule) |

Further DONE-unmarked items are listed in the tables with their commit or file: tq-04 Today bugs (C9, qa-14 42227765),
TestAIFeed (C11, 721b55d4), TestM5Briefing (C12, 721b55d4), Package.resolved (F12), mouseEntered (F13), reopen (F14),
catalog keys (F15).
