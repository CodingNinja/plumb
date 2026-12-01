# Lead handover 2026-11-28: M89 (M8 core + M9 on-device AI + four data gaps)

Lead session: markdown-doc-app-dd, 2026-11-27 23:00 to 2026-11-28 04:30. Plan: `design/plans/M89.json` (15 tasks).
Every task's own handoff is `handoffs/m89-NN.md`; its decisions are `decisions/m89-NN-*.md`. Read those for detail.

## 1. State at handover
- **All 15 tasks are on master** (last landing 867b11ec, m89-15). Nothing is running; no M89 worktree has uncommitted work.
- **Mac app builds at 867b11ec** (lead check, Debug, `.worktrees/m89-integration/.build/logs/appcheck.log`: BUILD
  SUCCEEDED, 0 errors). The m89-15 lander skipped the app build, so this was checked by hand. It was an
  incremental build on warm DerivedData, not a clean build.
- **Nothing in M89 has been seen on screen**: no light/dark renders, no VoiceOver pass, no Reduce Motion check.
  Every UI task's cold-user check was by reading code only.
- **PO is starting a new project on Plumb now**: `make install REPO=<path>` (scripts/install.sh). Day-one
  conventions for that repo: `design/plans/greenfield-plumb-readiness.md` §3.

## 2. What landed
| Task | What | Commit |
|---|---|---|
| m89-01 | Go AI job queue: worker protocol (ai.*), router, persisted queue (cache migration 0003), validator, scheduler, Null/Replay providers, six task schemas, `ai.enabled` setting (app + per repo, default on) | ca0c5656 |
| m89-02 | Swift FoundationModels worker (PlumbIntelligence), started/stopped by AppDelegate | aeeef7f4, 014821d4 |
| m89-03 | AI reading views: summary line, change explanation, briefing narrative | 5f0cf643 |
| m89-04 | AI judging views: duplicate/contradiction reasoning, fix prompt, explainArea, Settings › Intelligence model | 9a803874 |
| m89-15 | Puts m89-03/04 on screen: Today narrative, card/Folder/reader-header summaries, Timeline explanation, palette "How does X work?", Settings › Intelligence wired to OnDeviceAI.status | 696a8f51 |
| m89-05 | MCP: 13 core read tools + 3 extended (all profile), default socket, bridge per-call connect, internal/mcp tests compile again | d01b165e |
| m89-06 | Write tools (propose_change, register_decision, supersede, report_session), proposals store + ops, Today waiting row + review sheet | 22b5b244 |
| m89-07 | `plumb` CLI (status, search, doc, decisions, add, hooks install/uninstall, doctor, integrations, check), `repos.add` op, helpers in the app bundle | 0ea9af25 |
| m89-08 | Hooks: hello from generated protocol (+test), receipts with MCP tools called + said-vs-git check, protocol 1.3.0 | da19699c |
| m89-09 | Data gaps backend: frontmatter one reader (fixes dead type/status/supersedes), watches check code, systems.graph code-import edges (kind doc/code), idea dates, findings `held_by_quiet_start` | 28761c43 |
| m89-10 | Data gaps UI: Quiet Start lens, Map legend doc vs code, idea dates, watches copy | 664c71eb |
| m89-11 | Agents page receipts, proposal review menu items, ProposalReview strings, SettingsTests fix | ddfcdae7 |
| m89-12 | Settings › Agents & Command Line pane: Install Command Line Tool, Connect snippets | e50dc3be |
| m89-13 | CLI: context, authoritative, docs-for, impact, history, freshness, instructions | 237d7f03 |
| m89-14 | Keyword watches match code symbol names, commit-sourced idea dates, dead map string removed | 2d53c71f |

## 3. NOT DONE (the list to work from)

**Audit 2026-11-28 04:35 (next lead):** every item below was re-checked against master 02417b79. An item that is
done carries **[DONE …]** with the commit; an item without a mark was still open at that time. Being worked now, one
agent at a time: `nd-NN` tasks (tests, then items 3 to 12) and `uit-NN` tasks (Mac UI tests: items 1 and 13). Each
task's handoff is `handoffs/nd-NN.md` / `handoffs/uit-NN.md`; this list gets a mark when a task lands. The queue
and state of that run: `handoffs/lead-handover-2026-11-28-nd.md`.

### Must do before showing anyone
1. **[PARTLY DONE 2026-11-28 (uit-02 / uit-03, UI runs on screen, landed 19780e78; pictures in design/Renders/ui/): seen in light and dark with the accessibility check: Today's Briefing, Settings › Intelligence, Settings › AI assistants & API; the palette's "How does trim work?" passes. Tests written, first run red on a test lookup, rerun in uit-04: Folder page, Findings lenses + AI panel, Project areas map and its key, decision watches, idea dates, change explanation. Not yet: proposals row + sheet (after nd-04), Agents receipts (after nd-02), Reduce Motion, VoiceOver by ear. State per screen: design/plans/ui-tests-audit.md]** **Look at every M89 screen on a running app**: light, dark, VoiceOver, Reduce Motion, and the CLAUDE.md
   cold-user test. Screens: Today (narrative, proposals row + sheet), document cards, Folder page, reader header,
   Timeline, palette "How does X work?", Findings (AI panel, Quiet Start lens), Systems Map legend, Ideas dates,
   decision watches, Agents page receipts, Settings › Intelligence, Settings › Agents & Command Line. No renders
   exist under design/Renders/ for any of them (m89-15 #1).
2. **Run the owed tests.** Each m89 handoff lists them. Known: get_context end to end on a fixture with
   subsystems (m89-05); `TestM89HeldByQuietStartAgrees` timed out at load 241, rerun on a quiet machine (m89-09);
   IntelligenceModel has no test (m89-04); symbol-reading derive path and commit-date lookup (m89-14); CLI text for
   populated results (m89-13); `internal/core/settings` TestLayersAndLock was already red before m89-01 (m89-01 #5)
   **[DONE: TestLayersAndLock fixed in 73977080, lead-166. The rest of this item: task nd-01 (Go), nd-02 (Swift)]**.
   **[GO HALF DONE 2026-11-28 (nd-01, 721b55d4): get_context end to end, the quiet-start test, the symbol-reading
   derive path, the commit-date lookup and the CLI's populated text are written and pass. Go build and vet clean;
   one full `go test ./...` run: 183 of 188 packages with tests passed, the 5 red ones fixed and rerun, except
   tests/mcp (two stale goldens skipped until the MCP task nd-08; package rerun by the lead, result in the run
   handover). Five tests are skipped with the bug named (run handover, task nd-12). Still owed: IntelligenceModel
   test and the Swift suites (nd-02, running), and one clean full run at the end of the queue.]**
3. **On-device cost not measured**: one-liners for every visible card, and a fix-prompt draft on every selected
   finding, run at visible priority (m89-04 #5, m89-15 #5). Measure, then keep or throttle.

### Product gaps (spec says yes, not built)
4. **[DEFERRED TO v2 (PO 2026-11-28 10:40, on the lead's suggestion): not built for v1. The three flags keep refusing with their plain "not built yet" sentence, and the pre-push hook keeps running without `--base`. Why: it needs a second index of the base commit (the largest open item), it serves CI use that a v1 for funding does not show, and the hook already works on the current state]** **`plumb check --base` / `--headless` / `--index-dir`** refuse with "not built yet"; the pre-push hook runs
   without `--base`. Needs a second index of the base commit. No task; PO decides if it is v1 (ship-if-green #8).
5. **Proposals**: not Today cards (one waiting row only; none in All repositories); no live updates (no proposals
   topic); **no Undo of Apply** (cheap path in handoffs/m89-06.md: reverse patch when the file sha still matches);
   no 3-way merge when the base moved; rejected proposals do not feed `prior_matches`; `register_idea` and agent
   `verify` have no tool.
6. **Session receipts on Today**: Today became the Briefing (qa-14), so there is no place for a receipt card
   without a new Today card kind (lead decision owed, m89-11). Receipts show on the Agents page.
   **[CORRECTION 2026-11-28 audit: they do NOT show yet. m89-11 built the list view, but its host wiring
   (decisions/m89-11-host-wiring.patch, 5 lines in AgentContextHost.swift and AgentContextScreen.swift) was never
   applied, so the Sessions lens still shows the "not built yet" note. Task nd-02 applies it and moves the test
   decisions/m89-11-AgentSessionsModelTests.swift.txt into Tests/.]**
   **[PARTLY DONE 2026-11-28: the wiring landed in 8002cb66 (nd-02), app build passed; the Sessions lens now shows
   the list. Not yet seen on screen (UI audit row 30) and its model test is not run yet. Receipts on Today are
   still not built (task nd-05).]**
7. **AI**: no pre-emption of a background job by interactive work and no streaming (router change, m89-02
   decisions 5 and 9); availability re-read on a 30 s tick, not on wake; Today in All repositories shows no
   narrative (per-repo choice needed); Timeline explains only the selected change, Today list rows none;
   QuestionsGallery has no screen of its own (palette is the one question field, m89-15 decision 7); card
   one-liners sit under KnowledgeCard, not inside it (no PlumbDesign slot); explainArea takes a folder, not a
   system name (full version is M13).
8. **MCP spec deltas** (decisions/m89-05-*): get_context has no `sections` filter; get_history has no per-commit
   sections/facts/headline; get_agent_instructions conflicts are same-subject opposite-modality pairs, not instrules
   findings; impact_of_changes has no `gate`; docs_for_paths no `line`; before_create_doc compares names and
   headings, not body text; check_freshness omits score 0.
9. **CLI**: `plumb impl-for` not built (no op); nothing creates ~/.local/bin links except the installer, `plumb
   install` or the new Settings button; Copy buttons in the Connect pane don't write any config (§12.10's "app
   writes after confirmation" not built).
10. **Strings**: the Sessions strings use in-code English defaults (no catalog); the old "not built yet: ag-04"
    keys are still used when there is no receipt model.

### Small
11. Stale "not built yet" comments in SystemsScreen.swift / SystemsViewMode.swift (comments only; session -6a was
    rewriting those files, so left alone).
12. Plain-register variants not written for the new M89 strings (one wording for both profiles).
13. ProposalReview has menu items now (m89-11) but check shortcuts don't clash once on screen.

## 4. How this ran (reuse it)
- **Runner**: Workflow script `plumb-m89` (in this session's workflows/scripts); builders per card (Opus for hard,
  Sonnet otherwise), a Sonnet lander per task, serial. Brief preamble `~/plumb-scratch/m89-common.md`.
- **Landing**: `~/plumb-scratch/m89-merge.sh <id>` squashes into `m89/integration`
  (`.worktrees/m89-integration`), merges master, go build, app build only when the landing touches
  clients/apple/, protocol/, *.swift, *.xcstrings or project.yml (PO 2026-11-28 "land quicker"; `APP=1` forces it),
  then under `.git/agent-land.lock` catches up with master again and fast-forwards. `.git/m89-int.lock` keeps two
  landers out of the integration worktree. Private GOCACHE (`~/plumb-scratch/gocache-m89`): something wiped the
  shared cache mid-build.
- **Lessons**:
  - Landers must WAIT for a held lock (`job watch --pid <holder>`), not retry 4 times: with 5+ leads landing, the
    4-try limit failed m89-02/06/07/08/12/13/14 once each.
  - Never edit a bash script that a running job is executing; write a new file and `mv` it into place.
  - Builder scope must include the host files where new views appear, or views get built and never shown (m89-03/04
    built views no screen hosted; m89-15 fixed it).
  - Questions: `~/plumb-scratch/watch-asks-m89.sh` (own seen-file; the shared watch-asks2.sh seen-file was
    consumed by another lead's watcher, so questions went unseen).
- **Machine**: a VS Code extension spawned 1,019 `rg --files --no-ignore --follow` scans over every worktree (load
  405-526). PO killed them. `.vscode/settings.json` (committed) excludes worktrees/build/DerivedData; PO to run
  Reload Window. If load climbs again, check Developer: Show Running Extensions.

## 5. Coordination with other sessions (as of handover)
- -c4: checks.off switch + instrules false positives; took the Systems open-findings and sidebar Agents counts.
- -d0: dg-01 (Today reach centrality), dg-02 (watch hits only after the decision; parses m89-09's ImportLine suffix
  `  // "<path>"`, so don't change that format).
- -6a (closed): nav-00..12 motion/drill-in rewrites of Knowledge/Library/Findings; m89-10/15 added only small
  hookups there.
- -ea (closed): tests tq-* and qa-*; qa-12 (app Add Repository) builds on m89-07's `repos.add`.
- Dogfood wiring in this repo stays OFF (PO): the PO committed it off in 62706009 (`.mcp.json.disabled`,
  `.claude/plumb-hooks.disabled.json`). Don't re-enable it.

## 6. Disk cleanup 2026-11-28 (end of this session, 102 GB free before, 118 GB after)
Each removal was checked first: clean worktree, and every change already on master (merge-tree against master, then
each branch compared with its own squash landing). Other sessions were asked for the full list at once; -26 owns
none, -95 named its keep list.
- **Removed**: worktrees m89-02..15, b2-31b, site-06, site-stage, tryreal; branches m89/*, b2/31b-repositories-pane,
  site/01..06.
- **m89-integration** was removed before -95 replied and recreated at once from master (b7e4c113); its old tip was
  already on master, nothing lost. -95 lands nd-* through it.
- **Kept, with work not on master** (PO decides):
  - `.worktrees/site-preview`: 38 uncommitted site changes (owner unknown, last edit 03:39). Saved as commit
    84fc48ed on branch `site/preview-wip-2026-11-28`, not reviewed, not merged. Merge, keep or delete it.
  - `lead-84`, `m7a2-08`: PO-paused (-95 reads m7a2-08).
  - Branches `m2/05-git-discovery-facts`, `m2/12-volumes-dataless`: two weeks old, never landed, no worktree.
- **Kept, in use**: m89-integration, nd-01, uit-01 (-95); batch2-integration (b2-merge.sh and tq-merge.sh cd into
  it); `~/plumb-scratch` incl. gocache-m89; the main checkout's `.build`.
- **`.vscode/settings.json`** is committed: it stops VS Code scanning worktrees, builds and DerivedData (the cause
  of the 1,019 rg scans).
