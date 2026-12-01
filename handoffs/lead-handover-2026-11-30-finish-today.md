# Lead handover, 2026-11-30 07:00: the finish-today push

Written for: the next lead session on Plumb (and the PO). Session markdown-doc-app-bf ran from 2026-11-29 22:30.

## The situation
PO, 2026-11-30: money has run out; the investor pitch is today. **Finish FP3 today; build only, no tests.**
The PO tests by hand and reports bugs; turn those into small Sonnet tickets at once.

## State at 06:57
- markdown-doc-app: base green at 47290589, 524 landed, 23 ready, 12 waiting, 4 building, 45 hold.
- FP3 left: 4 building, 4 ready, 11 waiting, 7 hold. About 12 landings an hour at the peak, so FP3 finishes this morning.
- fish-mfd: base RED since last night (fix-1 still on it). PO chose to keep its agents running.

## What this session changed
- **Holds (until the PO says the demo is done):** all 29 FP4 tickets (UI test sweep); fp-41b (Add Repository sheet);
  fp-52a..f (the plumb command-line tool). Deps on them were removed from fp-52g, fp-53b, fp-55f, ac-04.
- **FP3 + its 18 open deps:** priority p1, model Sonnet, accept = build only (`go build` / `swift build`), and a
  "PO 2026-11-30 ... no tests" paragraph appended to each brief. Everything else p3. (`priority=0` is not valid; it reads as p2.)
- **swairm.json (both repos):** brief_common's TESTS rule replaced by FINISH TODAY (no tests, build only, low tokens);
  lanes 6 (now shows 4); `heavy_slots: 5` in both repos (fish-mfd commit b4933652).
- **swairm itself (1ed4617, deployed):** checks take a heavy slot only when a check command contains a heavy word
  (`heavy_checks`, default "swift ", xcodebuild, test, playwright, cargo, gradle, "mvn ", --heavy). swairm-f5 told.
- **New tickets:** dp-01..03 (decision page), sp-01 (project area page), ip-01/ip-02 (idea page), all award-level
  briefs; ct-units-01 in fish-mfd (unit suffixes generated from units.yaml). dp-*, sp-01, ip-* have landed.
  e10-25 (fish-mfd Weather screen) had a cancelled dep (t-138); replaced with fix-guard-1.
- **Disk (PO: "out of disk space", 2.5 GB free):** removed the worktrees of every landed ticket (108 in this repo)
  and the cancelled ones in fish-mfd. Kept: `_gate`, m89-integration, site-preview, swift-gate, ui-tests and every
  open ticket's worktree. Go cache (~30 GB) and DerivedData (~8 GB) were left alone.

## Open for the PO
- AI-written project area descriptions (labelled with their sources) were proposed, never answered. Without them
  sp-01 shows "No description yet" on most fish-mfd areas.
- After the demo: un-hold FP4, fp-41b, fp-52a..f; restore the test rule in brief_common
  (memory basic-tests-while-building); consider a shared Swift build cache (each worktree compiles PlumbShell from scratch).
- Older items still due: `swairm migrate --finish` (2026-11-30 or later).
