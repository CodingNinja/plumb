# b2-32: activity log (a console you can read, stages that are visibly alive)

## Context
The PO tried b2-22's popover and found it hard to understand: "Read files" was an empty circle with no timer and no count,
the log said only "Started indexing" after 29 s, and "Checking master" stayed a static blue dot with "claims, links,
findings" under it while "Findings for master are ready" was already logged. They want each part of the indexer to log a
few lines that show where it is as it works, a running stage that is unmistakably alive, and the stages to live in the
sidebar when the work is big.

## Decisions
1. **Two surfaces, split by job.** The stage checklist (the state of the run) lives **inline in the sidebar footer** while
   the work is big; the **log stream** (the history of the run) is what the footer's icon opens in the popover. Small or
   incremental updates keep the slim bar; the icon still opens the log.
2. **Big work** = the daemon says the run is `large` (a first index or a full re-check: new `large` on `index.activity`)
   or an estimate over 30 s. Once earned, the panel stays until that repository stops indexing (no flicker as an estimate
   wavers). It grows out of the bar (`.move(.bottom)` + opacity, 0.35 s smooth, none under Reduce Motion) as part of the
   footer's safe-area inset, so it **pushes** the rows and never overlays them. Offline keeps b2-25's own footer and shows
   no panel.
3. **Popover, not a window.** The log is a popover (up to 420 x 520, console scrolls inside) rather than a separate
   "Indexing Activity" window: it is a glance at a thing in the sidebar (Safari's Downloads), not a document to keep open
   (Xcode's Report navigator is a navigator pane, and this app's sidebar footer is that place). ⌥⌘L toggles it, as before.
   Revisit if people want the log beside their work: a window is a small addition (the view is already self-contained).
4. **A running stage is alive:** a spinner instead of an empty circle; elapsed time ticking every second from the stage's
   start (a local `TimelineView`, no daemon traffic); a live line ("1,240 of 4,310 files" with a determinate bar, or
   "1,240 commits so far" when the total is unknown); "Still working: checking main" when the count has not moved for
   10 s (daemon sends `moved_at`); "About 2 minutes left" only when the rate is steady (`IndexActivityEstimator`: 30 s window,
   at least 4 samples over 6 s, first-half and second-half rates within 40 %, the count moved in the last 10 s), as Finder's
   copy does; never a jumpy number. "Less than a minute left" under 60 s.
5. **The log is rolled up.** At most 30 lines. A stage of a big run writes a start line ("Reading 4,310 files in 3 branches
   and worktrees…") and one progress line that **updates in place** (same `id`, text and time change) and ends as the done
   line ("Read 4,310 files · 41s"), plus events (findings ready, skipped worktrees, paused, resumed, started, finished,
   stopped). A live line shows the time since it began ticking on the Mac (the timer-based line for an unknown total). Small
   runs write no stage lines (a file save is not worth a log). Newest at the bottom, follows the end unless the reader scrolled
   up (it follows again when they scroll back down), text selectable, "Copy Log" in the context menu and as a small button.
6. **Every stage reports counts** (pipeline emits through the existing `Deps.Stage`/`Note`; no ordering changes, so ix-02's
   work is untouched): history = commits so far; files = files of the total, now also for incremental runs (`ingestTier`);
   documents = documents so far; **checking = checks done of checks** ("6 of 14 checks": new optional `derive.Input.Progress`
   in the runner, counted per engine across both passes; the runner's engines are untouched); others = snapshots done of
   total, with the one in hand as `Current`; symbols = files of the tier. Counts throttle as before (status changes at once,
   counts at most 4 a second).
7. **No contradictions.** "Checking main" now means the default branch only and ends the moment its findings publish, in the
   same step that writes "Findings for main are ready". The working copy and the other branches belong to "Other
   worktrees" ("3 of 18 done", with ix-02's background batches slotting in as more of the same). The stage count and the
   log can no longer disagree.
8. **Words** stay the daemon's English for stage titles and log lines (one reviewed file, `daemon/activity_copy.go`); the Mac's
   own strings, counts, units, times and the estimate are catalogued (`Activity.xcstrings`). Units are separate one/many
   strings (xcstrings plural variations must reference the number).

## Protocol
`IndexActivityEvent` + `id`, `live`; `IndexActivityStage` + `moved_at`; `IndexActivityRepo` + `large`; log capped at 30.
Optional fields: an older client ignores them.

## Not done
- A separate window (see 3). Stage titles and log sentences are English from the daemon, not catalogued.
- The estimate is client-side from what the Mac has seen since it started watching, so a window opened mid-run needs ~6 s
  before it can say anything (by design: nothing is better than a jumpy number).
