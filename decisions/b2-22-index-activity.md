# b2-22: index activity (a small, plain-words view of what indexing is doing)

## Context
The sidebar footer said "Indexing 412 of 2,300 files" with a bar, or "Indexing…" with an endless bar. PO (2026-11-27):
"It's hard to know what's happening... make it a small icon you click on the indexing bar that loads a small popup. Don't
log a ton in it, just enough to help a user understand where we are at."

## Decisions

1. **The popover** (Safari's Downloads popover, Xcode's activity viewer, Finder's copy progress): about 320 pt wide, one
   block per repository that is indexing (and always the window's repository). A block is a headline with the elapsed
   time ("Indexing 2 m 10 s"), a short checklist (glyph per state that differs by shape, not colour: check, filled
   circle, empty circle, warning triangle), each stage with its count and time, a determinate bar for the stage that
   can count, and "Recent" with the last 6 events and a time each. Idle: "Up to date", "Last indexed 2 minutes ago ·
   took 3 min 12 s", no checklist (a finished run is history, not status). Paused, stopped, folder missing, not connected,
   loading and unavailable each have their own words; "stopped" keeps the stage that stopped. No L1/L2, derive, snapshot,
   tier or engine ids anywhere.
2. **Opening it**: the whole sidebar footer is one plain button (HIG: one large hit target, one VoiceOver element, Space or
   Return when focused) with a `list.bullet.circle` glyph at its trailing edge as the affordance and the tooltip "Show
   indexing activity". Spec said "a small info button, clicking it or the footer opens it": one button over the footer does
   both with one focus stop. Window > Indexing Activity (**⌥⌘L**, like Safari's Show Downloads; unused in the registry)
   toggles the same popover; when the footer is hidden (idle) an empty 1 pt anchor at the bottom edge of the sidebar carries it.
3. **Data are structure, words are the daemon's.** The pipeline reports stage ids, status, counts and a subject
   (`Deps.Stage`, `Deps.Note`); `daemon/activity_copy.go` turns them into plain English in one reviewed file. The popover
   shows the stage titles as sent, so a new stage (ix-02) appears with no client change; only the counts ("2,171
   commits") are formatted on the Mac, through the Activity.xcstrings plural variations, and an unknown unit is shown as sent.
4. **Backend model** (`daemon/activity.go`): per repository, the latest run's stage list (status, done/total, count, start,
   end) plus a ring of at most 20 events. Nothing grows: a run clears the list, the ring drops the oldest. Events are
   user-meaningful only: "Started/Finished indexing" (cold and deep runs only, not each file save), "Skipped 66 merged
   worktrees" (lead-85's lightweight rows, counted after the snapshots sync), "Findings for main are ready" (b2-06's first
   per-snapshot publish), "Watching paused/resumed", "Indexing stopped before it finished". A repeat of the last event is dropped.
5. **Stages**: history, files, documents, checking (the default and the active worktree: what a reader sees first), others
   (the rest, counted while they run: "Other worktrees 85 waiting"), symbols (source code, lazy). Stages are declared
   waiting when a run starts so the checklist shows what is coming; a stage that reads several tiers (knowledge files, then
   other files) keeps one rising count. The later source tiers and L2-only refreshes do not restart "checking": they are
   not a new check of the repository (`Pipeline.deriveStages`).
6. **One op, no new topic**: `index.activity {repo_id?}` returns the model. It sits on the existing `index.progress`
   topic: a stage change publishes one `index.progress` event (at once for a status change, at most 4 a second for a count
   moving, the same 250 ms gate as mp-21's), and the Mac asks `index.activity` again when that moves and the popover is
   open (folded to one ask in flight). A closed popover costs nothing. A topic of its own would repeat the whole model on every
   tick for a view that is mostly closed. Elapsed times tick on the Mac from the start times (no traffic).
7. **Not built, on purpose**: "Indexing paused while on battery" (no such behaviour exists in the daemon yet); the footer does
   not show a "stopped" state (index.progress carries no failure; the popover and menu do).

## Spec deltas for PO approval
- The footer is one button, not a footer plus a separate info button (same behaviour, one tab stop).
- Window menu item and ⌥⌘L are new (registry entry `window.indexingActivity`, owner `system` so it needs no handler).

## Revisit if
- A user needs the popover while the footer is hidden and the menu is not enough (then show a quiet "Up to date" footer).
- ix-02 schedules background worktrees differently: add its stage ids in `daemon/activity_copy.go` (unknown ids already show).
