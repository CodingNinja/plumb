# Lead state: 2026-11-27 late evening (read this first; supersedes -27d)

Written for the next Plumb lead. Read in this order:
1. CLAUDE.md
2. this file
3. design/product-pages.md (the plan this session built)
4. the bottom 40 lines of ~/plumb-scratch/lead-backlog.md
5. ~/plumb-scratch/b2-common.md (the brief preamble for agents)

## 0. State in one paragraph
- Master is at 6441f0a8 (lead-157) and the Go backend builds.
- The full Mac app last built at dbb6daea. lead-157 is a one-line Go change, so the app is unaffected.
- No agents or workflows are running. Every planned task of the session has landed: pp-01..pp-19, sys-map-backend,
  sys-map, sys-nav, b2-51, b2-52, dw-01 and dw-02.
- Almost none of this was run on screen or tested. The PO chose token-limit mode, with tests and renders after the
  token reset.
- The last PO report was "Indexing stopped before it finished". It is fixed in code (section 1). The PO's running
  try-real still has the bug until it is restarted.

## 1. Last incident: "Indexing stopped before it finished" (fixed in code, needs a restart)
- **Symptom:** the app shows "Indexing stopped before it finished". That is the IndexRunStateFailed copy in
  backend/internal/daemon/activity_copy.go:88/99.
- **Evidence:** .build/logs/try-real-plumbd.log contained `derive: engine catalogue refused; nothing will be published
  ... layer violation: L2 engine tripwires writes decision_watches.snapshot_id, an L1 column: L1 must not depend on
  the ledger`. The same error appeared for decision_key, watch_id, ordinal, kind, pattern and text. Every derive run
  failed, so nothing was published.
- **Cause:** dw-01 added the decision_watches table (migration 0009_decision_watches in
  backend/internal/store/schema/index/index.go:138). It did not add the table to `l2Tables` in
  backend/internal/engines/engine/columns.go:105. The engine catalogue therefore treated its columns as L1, which an L2
  engine (tripwires) may not write.
- **Fix:** lead-157 6441f0a8 adds `"decision_watches"` to l2Tables. `go build ./...` passes, and
  `go test ./internal/indexer/derive/ -run TestFullCatalogueValidates` passes.
- **Still owed (found while fixing): `TestColumnTablesMatchTheSchema` fails** (backend/internal/engines/engine/
  schema_test.go:152). It failed before lead-157 too, and has done since sys-map-backend.
  - The test checks l2Tables against the embedded index.sql: the header's "Wholly [L2] tables:" list plus
    `-- [L2]` tags on CREATE lines.
  - Neither system_graphs (0008) nor decision_watches (0009) is in index.sql at all. They exist only as migrations in
    index.go.
  - Fix: add both CREATE TABLE statements, tagged `-- [L2]` or listed in the header, to
    backend/internal/store/schema/index/index.sql.
  - There is a second copy, backend/internal/store/schema/sql/index.sql, which already differs from the first. Find out
    which one is embedded and whether the other is generated or stale before editing.
  - Then run `go test ./internal/engines/engine/ ./internal/store/...`.
  - Lesson: every new L2 table needs l2Tables, index.sql and the dump.go note together. Add that to the
    b2-common.md checklist for backend briefs.
- **The PO's try-real needs a restart on the new build. Ask the PO first**, because restarting stops their daemon.
  - It was restarted at 21:02 with .build/bin/plumbd built at 21:02, which is before the fix.
  - Running pids at writing: make try-real 21772, its bash 22089, plumbd 22661 (data
    /tmp/plumb-try-real-b219bae9/r-9c210f460d07/data, repo /Users/davidmann/www/telltale), and app 22749.
  - An older app instance, pid 2050 (started 20:51), is still running against the same socket. Ask the PO whether to
    quit it, because two apps on one socket can confuse what they see.
  - A standalone plumbd, pid 17729, has run since 14:07 on .build/plumb-data. It isn't the PO's; it was likely left by
    an agent. It is a candidate for the zombie reaper, which the PO has authorised (memory zombie-reaper-authorised).
    Check it first.
  - After the restart, confirm the log no longer contains "engine catalogue refused" and that Activity reaches done.

## 2. PO direction this session (standing)
- **Priorities, in order:**
  1. users get a huge benefit;
  2. Apple Design Award (the PO: "submission is tomorrow, make no mistakes");
  3. Mac developer app of the year.

  Think about the main pages as one product. Memory: award-quality-bar, ive-and-award-winners. Research:
  design/award-research.md.
- **Token-limit mode:** no tests and no renders until the token reset. Briefs are compile-only, and each task's
  handoff lists its "Tests owed".
- **Models:** Sonnet by default, one task per agent, no broad exploration. Opus only for concept and design work.
  Never Fable. Haiku for chores.
- **Decisions:** the PO left the lead in charge, and the lead decided product questions by recommendation. Each
  decision is recorded so the PO can overrule it: decisions/lead-139-answers.md plus every decisions/<id>-*.md below.
- **Merging:** merge without review (memory merge-without-review). Land READY work at once.
- **Unbuilt features:** don't hide them (memory no-hiding-unbuilt). Let them look unbuilt and say which task builds
  them.
- **Questions:** notify first with terminal-notifier, then ask. Never use osascript.
- **Waiting:** never wait in a loop. Use `tools/agents/job`.
- **Timing checks:** they only warn.

## 3. What landed this session (on master, in order)
Each task has handoffs/<id>.md (including "Tests owed") and decisions/<id>-*.md.
- **Concept docs:**
  - lead-138 design/ideas.systems-redesign.md (the PO said yes to gallery + map + list).
  - lead-139 design/product-pages.md (whole-product review; build plan pp-01..pp-19).
  - lead-140 design/award-research.md (Ive and ADA winners).
  - lead-141 decisions/lead-139-answers.md (the lead took all four recommendations).
  - lead-145 design/ideas.merge-workspaces.md (PO idea: unify about ten decompile analyses; noted, not scheduled).
- **b2-51 3ad97f64:** a failed Today judgment returns the item in place, with "Couldn't save your answer" and Try
  Again.
  - Limit: when a multi-op partly fails, all items come back; the saved ones then leave via events.
- **b2-52 c0e85577:** Systems gallery, SystemCard, the seal, and the view switcher. lead-142 wired the View menu.
- **pp-11 7714d186:** Today ranking by reach (attention engine v2; reach 1–100 from inbound links, root links and
  agent instructions).
  - Ranker order: severity > kind > reach > stack > recency.
  - lead-143 regenerated the web TS.
- **pp-02 1a48fd30:** one StateView across Findings, Safe to Archive, Agent Context, Folder, File and the Knowledge
  pages.
- **sys-map-backend 4953ef27:** systems.graph, plus decision_count and summary on systems.list; migration 0008.
  - Edges come only from document links, because code imports are not indexed.
  - lead-144 put summary and decisionCount on the cards.
- **pp-01 4e8c0b91:** health words: five phrases plus "Kept as a record". The Freshness column became Health.
- **pp-14 122f7631:** the menu bar opens with Today's sentence plus the top 5 (frozen order).
  - Offline shows "Plumb isn't connected" and Reconnect Now.
  - Spec delta in decisions/pp-14-menubar-sentence.md.
- **pp-03 2f6b48ec:** one lens bar.
  - Findings lenses: All / Safe to archive / Conflicts / Agent files. The sidebar children are gone.
  - Decisions and Ideas have status lenses.
  - Systems: Gallery/Map/List on ⌥⌘1-3. Coverage is retired; it became a sort plus a "Thinly documented" lens.
- **pp-15 8bfa7219, pp-13 f6e11b08, pp-10 7fcd5cd6, sys-map 0fbd93dc, pp-09 0e66139b:**
  - the words and states sweep;
  - folder page gaps;
  - the reader sentence ("2 statements here may no longer be true", ⇧⌘J);
  - the Map view;
  - ⌘K reads the question back.

  lead-146 then added one View > Category menu (Documents too), made HealthWords the one source, and hooked in the
  Map.
- **lead-147:** the "Can't show this folder" bug. Folder/FolderTree.swift:163 asked documents.list for 500 per page;
  the maximum is 200, so the daemon returned invalid_params. Also new copy for shell.error.invalid_params.
- **lead-148:** plumb-hook's hello lacked `"capabilities":[]` (backend/internal/hook/client.go:120). The daemon closed
  the connection with 4400, so hooks never connected.
- **pp-12 314991aa, pp-16 0c96788a, pp-08 467c2e43, pp-04 857d8aaa, pp-05 af3efd4a, sys-nav 771ec490:**
  - one Agents page;
  - reader and folder finishing;
  - one KnowledgeCard;
  - one ItemView for Today and Findings;
  - Decisions as cards plus an article page, with the decisions.subsystem_key bug fixed and health fields added to
    decisions.list;
  - Systems "into a system", where the card zooms to a full-width page, other systems collapse to a left icon rail,
    and Back is ⌘[, Esc or a swipe.

  lead-149 patched window history and moved the Agents row into Sources.
- **pp-06 dc5149da:** Ideas redesign, with ideas linked to systems.
- **pp-07 ce43dafe, pp-17 35ec546c, pp-18 8f812298, pp-19 4a32d3e8:** plain names everywhere.
  - Reader profile names: Project areas / Things to check / Recent changes / AI assistants. The developer profile
    keeps the technical words.
  - One Edit > Copy for an AI Assistant/Agent (⇧⌘C) acts on what's in front. It replaced Copy Agent Context and Copy
    Fix.
  - lead-150 fixed the Agents copy button and patched a test expectation.
- **lead-152:** decision watches on by default (PO); decisions/lead-152-decision-watches.md.
- **lead-153:** ⌘K takes the keyboard. Palette/PaletteView.swift onAppear resigns the AppKit first responder, then
  focuses the field.
- **dw-01 3617840c:** decision watches backend.
  - tripwires.Suggest runs at index time.
  - The effective set is suggested watches, minus those switched off, plus the person's own.
  - New: the decision_watches table (0009), decisions.setWatch, and watches[] on decisions.get.
- **dw-02 177587b5:** decision watches UI.
  - An "Is it still true?" list with switches and "Suggested by Plumb".
  - Cards read "Still holds · Watching N things" instead of "Not checked yet".
  - Rule A: suggestions skip decision, design and idea docs, and the decision's own doc.
  - Rule B: hits from suggested watches never reach Today.
- **lead-154/155 (notes):** the PO bugs in section 4.
- **lead-156:** the -27d handover.
- **lead-157 6441f0a8:** the indexing fix (section 1).

## 4. Open work, in priority order
**Audit 2026-11-28 04:40 (next lead):** re-checked against master 02417b79. Done items carry **[DONE …]** with the commit; an item without a mark was still open then. Newer open lists: lead-handover-2026-11-28-ea.md, -c4.md, -m89.md and lead-6a-handover-2026-11-28.md.
1. **Restart try-real on the new build**, with the PO's OK (section 1). Indexing is broken on their running copy
   until then.
   **[NO LONGER APPLIES: the try-real job is not running; since 2026-11-28 the PO runs the installed
   /Applications/Plumb.app (`make install`).]**
2. **index.sql is missing system_graphs and decision_watches**, so TestColumnTablesMatchTheSchema fails (section 1).
   This is small, so do it before anything else in backend.
   **[DONE: 6441f0a8 (lead-157) and 7dba58d9 (lead-159: the schema test reads every index migration).]**
3. **BUG (PO): clicking "All repos" breaks repos.** Not investigated. Start where the scope changes to all repos (the
   Scope with no repoID). The hosts in Knowledge/KnowledgeHosts.swift build models from `scope.repoID` and the window
   gives each host a new identity per scope, so check what they and the Documents host do with an all-repos scope. A
   daemon op that needs a repo_id may be getting none (likely invalid_params, as in lead-147).
   **[DONE: 588ecaae (lead-160), All repositories keeps the sidebar.]**
4. **PO: the animations on Decisions and similar pages need serious work** (Ideas, Systems, cards, the article
   pages). Do one motion pass to the award bar:
   - motion explains a change and respects Reduce Motion;
   - no jank at 120 Hz;
   - matched geometry from card to page;
   - Back reverses the same path.

   Look on screen first. Nothing has been seen yet.
   **[PARTLY DONE: the drill-in motion is built for Systems, Decisions and Ideas (nav-01..04, nav-07, nav-08). Open:
   nav-05/06/09/10/11/12 and looking at it on screen (lead-6a-handover-2026-11-28.md §2).]**
5. **At the token reset:**
   - (a) The PlumbShell test target does not compile. It uses names removed today: SafeToArchiveScreen,
     findingsChildren, SystemsViewMode.coverage, SystemsViewState.bySize, and FindingsRenderTests, FindTests,
     SystemsRenderTests expectations. Fix it first.
     **[DONE: ebfbdece (tq-01). nav-02 broke it again later; that cause is fixed too. A compile on today's master is
     task nd-02.]**
   - (b) Then work through the "Tests owed" section of every handoffs/<id>.md from 2026-11-27: b2-51, b2-52, pp-01..19,
     sys-map-backend, sys-map, sys-nav, dw-01, dw-02.
     **[DONE: tq-01..tq-06 (lead-handover-2026-11-28-ea.md).]**
   - (c) Run the Go test suite. At least the engine schema test is red (item 2).
     **[DONE: 60ea377f (tq-02) and 990a0506 (tq-03). A fresh full run after M89 is task nd-01.]**
   - (d) Add an engine catalogue check to the merge script or gate (`go test ./internal/indexer/derive/
     ./internal/engines/engine/`). That would have stopped this incident at landing.
     **[DONE: in ~/plumb-scratch/tq-merge.sh and nd-merge.sh. m89-merge.sh does not run it.]**
6. **Look at it on screen:** renders in light and dark, VoiceOver, and Reduce Motion, for every page touched today.
7. **Small leftovers:**
   - the palette.kind.system VoiceOver word; **[DONE: 0c59fe10, lead-161]**
   - File/Folder system cards and the Findings group headings re-word only on reload or a row change; **[DONE: 0c59fe10]**
   - the unused mac Reader.xcstrings key evidence.changed; **[DONE: 0c59fe10]**
   - equality tests between PlumbKit's copies of names and PageNames/CommandText; **[DONE: 0c59fe10]**
   - the Conflicts lens count may differ from the sidebar conflicts count (unify them). **[PARTLY DONE: 0c59fe10 makes
     the lens tooltip say why they differ (decisions/lead-161-conflicts-count.md). One shared definition in the daemon
     is still open.]**
8. **Data gaps (honest in the UI, not yet built):**
   - decision watches check documents only; **[DONE: 28761c43 (m89-09) and 2d53c71f (m89-14)]**
   - "only text added after the decision" is not built; **[DONE: e6c4b24d, dg-02]**
   - systems.graph edges come only from document links; **[DONE: 28761c43 (m89-09), code-import edges]**
   - ideas have no dates; **[DONE: 28761c43 (m89-09), 2d53c71f (m89-14), shown by 664c71eb (m89-10)]**
   - Today's reach leaves out system centrality and briefing membership; **[DONE: 18bb289d, dg-01]**
   - Quiet Start has no per-finding data, so it has no lens. **[DONE: 28761c43 (m89-09) and 664c71eb (m89-10)]**
9. **Perf:** when the PO pastes perf-record summaries, group them by root cause and give each cause one Sonnet
   agent. No perf work otherwise (timing checks only warn).
10. **Ideas only, not scheduled:** design/ideas.merge-workspaces.md.

## 5. Processes and tools (how this session ran)
- **Starting a task:**
  `tools/agents/task-start <id> <slug> <scope globs>` creates .worktrees/<id> from master with an `.agent-scope` that
  the commit hook enforces. The brief preamble is ~/plumb-scratch/b2-common.md.
- **Landing a task:**
  - `tools/agents/job start land-<id> -- bash ~/plumb-scratch/b2-merge.sh <id>`, then
    `tools/agents/job wait land-<id> --for 9`.
  - The script squashes into batch2/integration, merges master, runs go build and the app build (APP now defaults to
    1), then fast-forwards master under .git/agent-land.lock.
  - **Never remove a worktree in the same command as its landing.** dw-01 broke this way and had to be finished by
    hand. Confirm with `git log master --grep="^<id>"` first, then remove the worktree and branch.
- **Building the app:**
  `xcodegen generate --spec clients/apple/project.yml && tools/agents/slot run -- xcodebuild -project
  clients/apple/Plumb.xcodeproj -scheme Plumb -configuration Debug -destination 'platform=macOS,arch=arm64'
  -derivedDataPath .build/dd CODE_SIGN_IDENTITY=- build`
- **Protocol changes:** edit protocol/plumb.v1, then `cd backend && go generate ./internal/protocol/gen/`. That writes
  Go, the PlumbClient Swift and clients/web/generated/plumb.v1.ts; commit the web TS too.
- **Question watcher:** `bash ~/plumb-scratch/watch-asks2.sh` (run_in_background).
  - It was still running at writing (task borpx3nrx). It dies with this session, so the next lead starts it again
    when agents run.
  - Re-arm it after every alert. One question waited for an hour because it wasn't re-armed.
- **Classifier and scope:** the permission classifier blocks agents' granted edits outside their .agent-scope, even
  after `grant`. The lead lands the work and makes those edits on master (lead-14x commits).
- **Merge script history:** ~/plumb-scratch/b2-merge.sh did not build the app from 14:58 to about 17:00, because its
  Swift-change detection failed. It now always builds (APP=1). A full master app build was checked afterwards
  (535 compiles).
- **`set -e` trap:** with `set -e`, a grep that matches nothing after a clean build counts as a failure. Don't wrap
  build-and-grep checks in `set -e`.
- **Disk:** 92 GB free now. Earlier a disk-full pause was cleared by deleting the .build of landed worktrees.
- **Worktrees left:**
  - batch2-integration (the landing worktree; keep it);
  - lead-84 and m7a2-08 (paused by the PO; don't touch);
  - mp-21 is off-limits;
  - the cleanup script is in the session scratchpad and is not needed again.
- **Off-limits:** the landing lock, and the PO's try-real data dir /tmp/plumb-try-real-b219bae9/... (read-only at
  most). Quitting the app with pkill also stops try-real's daemon, so ask first.

## 6. Where things live (quick map)
- **Engine layering:** backend/internal/engines/engine/columns.go (l2Tables, l1ColumnsOfL2Tables);
  schema_test.go checks it against the store schema in backend/internal/store/schema/index/{index.sql,index.go}.
- **Daemon activity copy:** backend/internal/daemon/activity_copy.go.
- **Hook client:** backend/internal/hook/client.go.
- **Mac shell:** clients/apple/packages/PlumbShell/Sources/PlumbShell/
  - Knowledge/ (hosts, Systems/Decisions/Ideas screens, Map)
  - Components/CategoryBarLens.swift (LensHeader, LensTarget, View > Category)
  - Palette/
  - Folder/
  - AgentContext/
  - Core/SidebarDestination.swift, Lenses/LensDefinition.swift
  - Core/WindowRoute.swift and Window/Views/ShellWindowRoot.swift (window history and system navigation)
- **Shared design:** PlumbKit (PlumbDesign: HealthWords/DSHealthPhrase, DSWording; PlumbRender: ReaderWording).
- **Names:** PageNames plus wordRegister (reader = plain, developer = technical); CommandText.copyForAI.

## 7. Memory updated this session
- award-quality-bar now holds the priority order.
- ive-and-award-winners is new.
- plumb-project-state should point at this file (updated with this handover).
