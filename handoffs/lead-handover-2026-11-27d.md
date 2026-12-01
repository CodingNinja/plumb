# Lead state: 2026-11-27 evening (SUPERSEDED by lead-handover-2026-11-27e.md)

Nothing is running. Master 057b55fe builds (Go + full Mac app). Nothing was run on screen or tested
(PO: token-limit mode, tests after the reset). Live log: ~/plumb-scratch/lead-backlog.md (bottom).

## PO direction this session
- Priorities, in order: (1) users get a huge benefit, (2) Apple Design Award, (3) Mac developer app of the year.
  Think about the main pages as one product. In memory: award-quality-bar, ive-and-award-winners.
- No tests until the token reset. Briefs are compile-only and list the tests owed.
- The lead was left in charge and decided the product questions. Every decision is recorded and can be overruled:
  decisions/lead-139-answers.md, plus each task's decisions/<id>-*.md.

## What landed (design/product-pages.md is the plan; all of pp-01..pp-19 are done)
- **Concepts:** design/product-pages.md (whole-product review), design/ideas.systems-redesign.md,
  design/award-research.md (Ive and award winners), design/ideas.merge-workspaces.md (PO idea, not scheduled).
- **Shared language:**
  - pp-01 health words (5 phrases + "Kept as a record").
  - pp-02/pp-15 one StateView.
  - pp-03 one lens bar (Findings children are now lenses; Coverage retired).
  - pp-08 one card.
  - pp-04 one ItemView for Today and Findings.
- **Pages:**
  - Systems: b2-52 gallery, sys-map-backend (systems.graph + decision_count + summary), sys-map Map,
    sys-nav "into a system" with a left rail and Back.
  - pp-05 Decisions and pp-06 Ideas, as cards plus an article page; both are now linked to their systems.
  - pp-12 one Agents page; pp-13/pp-16 folder and reader gaps.
- **Signature moments:** pp-10 the reader sentence ("2 statements here may no longer be true", ⇧⌘J);
  pp-09 ⌘K reads the question back ("why sqlite" brings back the decision and its reason).
- **Smaller items:** pp-11 Today ranking by reach, pp-14 the menu bar sentence.
- **Plain names (pp-07, pp-17-19):** the reader profile says Project areas / Things to check / Recent changes /
  AI assistants. There is one copy command, Edit > Copy for an AI Assistant/Agent (⇧⌘C).
- **Fixes:**
  - b2-51 a failed Today judgment.
  - lead-147 "Can't show this folder": documents.list was asked for 500 per page; the maximum is 200.
  - lead-148 plumb-hook hello lacked "capabilities", so hooks never connected.

## First at the token reset
1. The PlumbShell test target does not compile: it uses names removed today (SafeToArchiveScreen, findingsChildren,
   SystemsViewMode.coverage, SystemsViewState.bySize, ...). Fix that, then the "Tests owed" list in every
   handoffs/<id>.md from today.
2. Look at it on screen (renders, light/dark, VoiceOver). None of today's UI has been seen.
3. Small leftovers:
   - palette.kind.system VoiceOver word;
   - File/Folder system cards and the Findings group headings re-word only on reload;
   - the unused mac Reader.xcstrings evidence.changed;
   - equality tests between PlumbKit copies of names and PageNames/CommandText.
4. BUG (PO): clicking "All repos" breaks repos (not yet investigated).
   PO: animations on Decisions and similar pages (Ideas, Systems, cards, pages) need serious work: one motion pass to
   the award bar (motion explains a change, respects Reduce Motion, no jank), done by looking at the screen.
5. Data gaps:
   - decision watches (dw-01/dw-02) check documents only; "only text added after the decision" not built;
   - systems.graph edges come only from document links, because code imports aren't indexed;
   - ideas have no dates.

## Process notes
- ~/plumb-scratch/b2-merge.sh did not build the app from 14:58 to ~17:00, because its Swift-change detection failed.
  It now defaults APP=1. A full master build was checked after that.
- Worktree cleanup: only batch2-integration, lead-84 and m7a2-08 remain (the last two were paused by the PO).
- The PO's try-real app (started 16:54) runs an old build. Restart it only with the PO's OK, because it stops their
  daemon.
- Re-arm ~/plumb-scratch/watch-asks2.sh after every alert. One question waited because the watcher wasn't re-armed.
- The permission classifier blocks agents' granted edits outside their .agent-scope (grant didn't update the scope).
  The lead lands the work and makes those edits on master.
