# Lead handover 2026-11-28 (session c4): Checks pane, false positives, counts, sidebar and toolbar

Written for the next lead session. Read /CLAUDE.md and your memory index first. Award submission is today.

## Landed on master (all squash commits)
| Commit | What |
|---|---|
| ec5835e4 | `rules.catalog` protocol op (seam 59) + Settings > Checks pane (packs left, checks right) + finding "Why?" link "Show the check behind this" |
| c66c6b9d | Instruction false positives: missing-file rule only claims real repo paths (refclaim.go); conditional clauses ("before/when/under X") don't count as asking for X; path/command are not pick-one categories; Agents header splits "need a look" vs "possible" |
| 0df0710f | Agents page: one count rule (`ProblemCounts`) for header, agent rows and list sections; "Possible" section |
| 5296acca | `checks.off` setting (via settings.update, no new op); findings view honours it; old-daemon state "Restart Plumb to see its checks" |
| 28bdecf5 | Systems counts honour checks.off (filter after the per-snapshot cache); `counts.agent_context` computed (confirmed instructions/agent findings) in service + demo |
| 5058c25b | PO decision: users can turn off ANY check (rules.Hideable deleted; anti-hiding binds packs/automation only, seam 60). Systems counts every severity like Findings. Demo Systems counts come from demo findings |
| 568fd105 | test: plain-folder walker skips nested repos/worktrees |
| 92584b97 | Sidebar repo switcher is the List's first row, not a top safeAreaInset (PO screenshot: switcher drawn over the traffic lights; NOT reproducible on this Mac, defensive fix; PO to confirm on their screen) |

## Toolbar: landed as 13228eaa (the master app build succeeds)
The toolbar now hangs off the detail column; there is one system `.searchable` per window; the breadcrumb has an ideal width. Measured with no overflow at 960, 1180 and 1454 pt. Not tested:
- ⌘F and Return in the new "Search Repository" field (folder, file and Timeline screens);
- a deep file or folder breadcrumb.
Leftovers:
- Agents › Sessions lens has no search field. The fix goes in Agents/AgentContextScreen.swift's sessions branch, `content.repositorySearch(window:)`, never alongside listSearch, because two searchables crash. That file is m89-08's.
- The system search field has no hover tooltip. The `find.repo.help` and `find.repo.button.*` strings are now unused.
- RepositorySearchRenderTests was edited but never compiled, because the test target is broken (item 1 below).

## Superseded: was in flight when the handover was written
- **Toolbar fix agent** (worktree `.claude/worktrees/agent-a35861add5bd2effd`, branch `worktree-agent-a35861add5bd2effd`). Task: at 1180+ pt no toolbar overflow (Scope pill and Lens menu were in the `»` overflow even at 1454; inspector toggle missing), one search field (Today showed two magnifiers: RepositorySearchToolbarItem in the sidebar strip + Today's `.searchable`), breadcrumb truncates before controls overflow. Files: Window/Chrome/WindowToolbar.swift (+ maybe a few lines in ShellWindowRoot.swift, which nav-04 also edits).
  - If the PO closed this session after it reported, it may already be landed: check `git log --oneline -5`. Otherwise read its commits (`git log master..worktree-agent-a35861add5bd2effd`), check the worktree for uncommitted work, verify the build, and land it.

## How I landed (shared lock with other sessions)
`/Users/davidmann/plumb-scratch/c4-land.sh <branch> <msgfile> <worktree>` takes `.git/agent-land.lock`, rebases the branch inside the lock, refuses only if uncommitted files in the main checkout overlap the branch, then squash-merges and commits. Expect rebase conflicts in generated protocol files and ShellError/ShellBackend+Library (ONB-05 uses `ShellError.ClientKey.notAvailable` for method-not-found; keep that key).

## Open items, nobody owns them
**Audit 2026-11-28 04:35 (next lead):** open items re-checked against master 02417b79. Done ones carry **[DONE …]** with the commit; an item without a mark was still open then.

1. **PlumbShell test target doesn't compile on master.** WindowSidebarAndHistoryTests.swift and several others use `WindowRoute.step`, removed by nav-02 (323b9f8a). Sidebar snapshot tests also need re-recording (qa-08, pp-03, 92584b97). The qa/tq session (-ea / -83) has closed, so I couldn't hand this over.
   **[DONE for this cause: no test uses WindowRoute.step since a3d01b40 (tq-06) and 5ae37e69 (nav-04). Open: a compile of
   the whole test target on today's master and the sidebar snapshot re-record, both in task nd-02.]**
2. **Systems 5000-row cap** (`factsFindings` in service/lists/systemfacts.go): above 5000 open findings the count is silently low (Low/Info drop first). Proper fix: count in SQL. Deferred until after the submission.
3. **Demo `findings.list` with no `states`** returns every state; the real service returns open only. The app always passes states, so no screen shows it. Fixing it breaks the demo paging test and the telltale-page1 fixture.
4. **The telltale "34" mystery.** The PO's app showed 34 missing-file findings on telltale's CLAUDE.md, while the harness gives 11 targets before the fix and 2 after. Not explained: there's no telltale index on this machine. Worktree duplication was ruled out (git lists files; findings read the default snapshot). If the count stays high after a rescan, look at that repo's index.
5. **Not seen live yet:** the "Show the check behind this" link from a finding, and turning a serious check off end to end. Both are covered by tests and renders only.
6. **Known red tests, not ours:** core/settings TestLayersAndLock; demo TestDemoServesEveryCatalogueOp; indexer/derive TestWithMonitoringAppendsObjectAndKeepsBytes and TestDecisionsSpecsValidate; indexer/searchproj (fakeIndex missing Names).
   **[DONE: TestLayersAndLock fixed in 73977080 (lead-166); indexer/searchproj compiles and vets on 02417b79. The other
   three are being run and fixed by task nd-01.]**
   **[DONE 2026-11-28: nd-01 landed 721b55d4; these packages (demo, indexer/derive) passed in its full Go run.]**

## Handed to other sessions (status when I left)
- The qa session (now closed) owned: the Findings "N need a look · M possible" split (landed in qa-04, 8435e053); qa-13, the sidebar Findings total split (in progress, `.worktrees`, branch qa/13-findings-total-split); and qa-12 Add Repository (in progress). Check whether these landed.
  **[DONE: all landed. qa-13 a0cb92db, qa-12 83dc0186, qa-12b 0c290a31.]**
- The M89 lead (-dd, session markdown-doc-app-18) runs m89-* (MCP, CLI, hooks, on-device AI). It's aware of checks.off and seam 60.

## PO decisions this session (also in memory)
- Users decide: any check can be turned off, even Critical/High. The no-hiding rule binds packs, defaults and automatic filters only (memory: user-decides-not-plumb).
- Systems counts the same findings as the Findings list (all severities).
